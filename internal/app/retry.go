package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Mencoba lagi balasan yang gagal, dan mengulang percakapan testing.

type RetryPreview struct {
	ReplyID int64 `json:"reply_id"`
	// Queued: sudah disetujui dan masuk antrean kirim. Hasil kirimnya di riwayat.
	Queued bool `json:"queued"`
	// Reply: teks yang akan dikirim persis seperti ini. Result: siap, atau alasan
	// AI tetap tidak bisa menjawab.
	Reply string `json:"reply,omitempty"`
	// Incoming: pesan pelanggan yang dijawab.
	Incoming    string `json:"incoming,omitempty"`
	Result      string `json:"result"`
	Error       string `json:"error,omitempty"`
	To          string `json:"to"`
	Session     string `json:"session"`
	ConfirmCode string `json:"confirm_code,omitempty"`
	Note        string `json:"note"`
	// Class dan alasannya. Tidak menghalangi draft.
	Class       string `json:"classification,omitempty"`
	ClassReason string `json:"classification_reason,omitempty"`
	store.ReplyAbility
	// Attachments: jenis lampiran di pesan yang dijawab; AI tidak membukanya.
	Attachments []string `json:"attachments,omitempty"`
	// Warning: hal di Reply yang harus dicek sebelum dikirim.
	Warning string `json:"warning,omitempty"`
}

type pendingRetry struct {
	Reply   store.Reply // isi dan versi yang disetujui
	Expires time.Time
	// Want: hanya untuk AnswerLead; pesan yang dijawab saat pratinjau dibuat.
	Want  *store.Unanswered
	Usage []store.AIUsage // belum tercatat karena barisnya belum ada
}

var errRetryCode = errors.New("kode konfirmasi salah, sudah dipakai, atau kedaluwarsa; panggil lagi tanpa confirm_code")

const retryQueued = "Masuk antrean, biasanya terkirim dalam beberapa detik. Cek hasilnya di auto_reply_history."

// contactLimit: batas balasan otomatis per kontak.
func (a *App) contactLimit(ctx context.Context, cfg ReplyConfig, server, session, contact string) error {
	for _, c := range []struct {
		max  int
		span time.Duration
	}{{cfg.MaxPerHour, time.Hour}, {cfg.MaxPerDay, 24 * time.Hour}} {
		sent, err := a.Store.CountAutoReplies(ctx, server, session, contact, a.now().Add(-c.span))
		if err != nil {
			return err
		}
		if sent >= c.max {
			return errors.New("batas balasan otomatis untuk kontak ini sudah tercapai")
		}
	}
	return nil
}

// checkRetry: alasan balasan ini tidak boleh dicoba lagi, dan data terbarunya.
func (a *App) checkRetry(ctx context.Context, id int64) (*store.Reply, *store.Lead, *store.ReplyNumber, error) {
	fail := func(e error) (*store.Reply, *store.Lead, *store.ReplyNumber, error) { return nil, nil, nil, e }
	j, err := a.Store.GetReply(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return fail(errors.New("balasan tidak ditemukan; lihat auto_reply_history"))
	}
	if err != nil {
		return fail(err)
	}
	switch j.Status {
	case store.ReplyHandover, store.ReplyDiscarded:
	case store.ReplySent:
		return fail(errors.New("balasan ini sudah terkirim"))
	case store.ReplyUncertain:
		return fail(errors.New("hasil kirimnya tidak pasti dan pesannya mungkin sudah sampai; cek chatnya, jangan dikirim ulang"))
	default:
		return fail(errors.New("balasan ini masih diproses atau menunggu ditinjau"))
	}
	if a.now().Sub(time.Unix(j.LastTS, 0)) > replyDraftAge {
		return fail(errors.New("pesan pelanggannya sudah lebih dari 12 jam; balas lewat Chat"))
	}
	if strings.Contains(j.Contact, "@") {
		return fail(errors.New("nomor kontaknya disembunyikan WhatsApp, jadi permintaan berhentinya tidak bisa dicek"))
	}
	n, err := a.replyNumber(ctx, j.Server, j.Session)
	if err != nil {
		return fail(errors.New(store.ReplyBlocks["nomor_mati"]))
	}
	l, err := a.Store.GetLead(ctx, j.LeadID)
	if err != nil {
		return fail(errors.New("data kontaknya tidak ditemukan"))
	}
	// Balasan CS atau pesan baru yang webhook-nya terlewat harus terbaca dulu.
	a.syncReplyChat(ctx, j, l)
	why, err := a.Store.BlockReply(ctx, id, a.now())
	if err != nil {
		return fail(err)
	}
	if why != "" {
		return fail(errors.New(store.ReplyBlocks[why]))
	}
	switch why, err := a.Store.RetryBlocked(ctx, id); {
	case err != nil:
		return fail(err)
	case why == "baru":
		return fail(errors.New("kontak sudah mengirim pesan yang lebih baru; yang itu yang harus dijawab"))
	case why == "dijawab":
		return fail(errors.New("sudah ada pesan kita setelah pesan ini"))
	}
	if why, _ := a.replyUnable(ctx, n, j.Contact); why != "" {
		return fail(errors.New(why))
	}
	cfg, err := a.ReplyConfig(ctx)
	if err != nil {
		return fail(err)
	}
	if err := a.contactLimit(ctx, cfg, j.Server, j.Session, j.Contact); err != nil {
		return fail(err)
	}
	return j, l, n, nil
}

// sendHold: alasan AI tidak boleh mengirim sekarang walau draftnya boleh
// ditulis. Manual = orang tetap bisa mengirimnya dari kotak ketik.
type sendHold struct {
	Reason string
	Manual bool
}

// approvedText: isi yang diubah orang sebelum menyetujuinya; kosong = tetap.
func approvedText(s string) (string, error) {
	if s = strings.TrimSpace(s); len([]rune(s)) > 4000 {
		return "", errors.New("pesan maksimal 4000 karakter")
	}
	return s, nil
}

// RetryReply mencoba lagi satu balasan yang gagal atau dilewati. Tanpa kode: AI
// menulis ulang dan hasilnya ditunjukkan. Dengan kode: teks itu persis masuk
// antrean kirim (atau text, kalau orang mengubahnya), setelah semua syarat dicek ulang.
func (a *App) RetryReply(ctx context.Context, id int64, code, text string) (*RetryPreview, error) {
	text, err := approvedText(text)
	if err != nil {
		return nil, err
	}
	if code != "" {
		a.replyMu.Lock()
		p, ok := a.retries[code]
		delete(a.retries, code)
		a.replyMu.Unlock()
		if !ok || a.now().After(p.Expires) || p.Want != nil || p.Reply.ID != id {
			return nil, errRetryCode
		}
		if text != "" {
			p.Reply.Body = text
		}
		if _, _, _, err := a.checkRetry(ctx, id); err != nil {
			return nil, err
		}
		ok, err := a.Store.RetryReply(ctx, &p.Reply, a.now().Add(-replyDraftAge), a.now())
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New("keadaannya berubah sejak pratinjau; panggil lagi tanpa confirm_code")
		}
		return &RetryPreview{ReplyID: id, Queued: true, Reply: p.Reply.Body, Result: "disetujui", To: p.Reply.Contact, Session: p.Reply.Session,
			Note: retryQueued}, nil
	}
	j, l, n, err := a.checkRetry(ctx, id)
	if err != nil {
		return nil, err
	}
	return a.previewReply(ctx, j, l, n, "Dicoba lagi", nil, sendHold{})
}

// previewReply meminta AI menulis draft balasan j dan menyimpan teksnya di memori
// sampai disetujui CS. Draft terpisah dari izin kirim otomatis: pesan mesin pun
// boleh dijawab kalau CS yang memintanya. want: lihat pendingRetry.
func (a *App) previewReply(ctx context.Context, j *store.Reply, l *store.Lead, n *store.ReplyNumber, label string, want *store.Unanswered, hold sendHold) (*RetryPreview, error) {
	cfg, err := a.ReplyConfig(ctx)
	if err != nil {
		return nil, err
	}
	if used, err := a.Store.CountAIUsage(ctx, usageReply, a.startOfDay()); err != nil || used >= cfg.AIPerDay {
		return nil, errors.Join(err, errors.New("batas permintaan AI hari ini sudah habis"))
	}
	persona, err := a.Store.GetPersona(ctx, n.PersonaID)
	if err != nil {
		return nil, errors.New("persona nomor ini tidak ditemukan")
	}
	prov, err := a.Store.MainAIProvider(ctx)
	if err != nil {
		return nil, errors.New("belum ada penyedia AI utama")
	}
	msgs, fresh, err := a.replyContext(ctx, cfg, j, l.ID)
	if err != nil {
		return nil, err
	}
	a.trace(ctx, j, store.StagePersona, store.TraceOK, label+" · "+persona.Name)
	var usage []store.AIUsage
	d, err := a.composeReply(ctx, aiCall{Purpose: usageReply, Track: func(u store.AIUsage) {
		if j.ID == 0 {
			usage = append(usage, u)
			return
		}
		_ = a.Store.AddReplyUsage(context.WithoutCancel(ctx), j.ID, u)
	}}, prov, persona, l, msgs, j.FirstTS, fresh, true)
	if err != nil {
		return nil, err
	}
	a.traceDecision(ctx, j, d, prov, persona.Name, true)
	out := &RetryPreview{ReplyID: j.ID, Incoming: j.Incoming, Reply: d.Body, Result: d.Reason, Error: d.Err, To: j.Contact, Session: j.Session, Note: "Tidak ada yang dikirim. AI tidak membuat draft; balas lewat Chat.",
		Class: d.Class, ClassReason: d.ClassReason, Warning: d.Warn, ReplyAbility: d.ability(), Attachments: d.Attach}
	if hold.Reason != "" {
		out.CanAutoSend, out.NeedsReview, out.BlockerReason, out.BlockerSource = false, out.CanDraft, hold.Reason, BlockBackend
		out.CanManualSend = out.CanManualSend && hold.Manual
	} else if out.CanAutoSend && !n.Auto {
		out.CanAutoSend, out.NeedsReview, out.BlockerReason, out.BlockerSource = false, true, "Mode nomor ini Tinjau dulu.", BlockBackend
	}
	if !d.draft() {
		return out, nil
	}
	if hold.Reason != "" {
		// Draft untuk dipakai orang; AI sendiri tidak boleh mengirim sekarang.
		out.Result, out.Note = "siap", "DRAFT. AI tidak bisa mengirimnya sekarang: "+hold.Reason
		return out, nil
	}
	code, err := randomCode()
	if err != nil {
		return nil, err
	}
	j.Body, j.Persona, j.Provider, j.Model = d.Body, persona.Name, prov.Name, prov.Model
	a.replyMu.Lock()
	defer a.replyMu.Unlock()
	for k, p := range a.retries {
		if a.now().After(p.Expires) {
			delete(a.retries, k)
		}
	}
	if a.retries == nil {
		a.retries = map[string]pendingRetry{}
	}
	a.retries[code] = pendingRetry{Reply: *j, Expires: a.now().Add(10 * time.Minute), Want: want, Usage: usage}
	out.Result, out.ConfirmCode = "siap", code
	out.Note = "DRAFT, BELUM dikirim. Tunjukkan teks beserta warning-nya ke pemilik; hanya setelah pemilik setuju, panggil lagi dengan reply_id atau lead_id yang sama dan confirm_code. Kode berlaku 10 menit dan sekali pakai."
	return out, nil
}

// ---- Reset konteks testing ----

type TestReset struct {
	Phone   string `json:"phone"`
	Server  string `json:"server"`
	Session string `json:"session"`
	Since   string `json:"context_since"`
	// StillPaused: jeda yang sengaja tidak diakhiri.
	StillPaused string `json:"still_paused,omitempty"`
	OptedOut    bool   `json:"opted_out"`
	Note        string `json:"note"`
}

// ResetTestContext membuat AI menganggap percakapan dengan satu nomor testing
// baru dimulai. Riwayat, permintaan berhenti, dan batas pengiriman tidak berubah.
func (a *App) ResetTestContext(ctx context.Context, server, session, raw string) (*TestReset, error) {
	cfg, err := a.ReplyConfig(ctx)
	if err != nil {
		return nil, err
	}
	num, err := a.ContactPhone(ctx, raw)
	if err != nil {
		return nil, err
	}
	if !cfg.testing(num) {
		return nil, errors.New("hanya untuk nomor testing selama mode testing menyala; atur lewat configure_auto_reply (test_mode, test_phones)")
	}
	if strings.TrimSpace(session) == "" {
		if l, err := a.Store.GetLeadByPhone(ctx, num); err == nil {
			server, session = l.WAServer, l.WASession
		}
	}
	acc, err := a.LeadAccount(server, session)
	if err != nil {
		return nil, err
	}
	if acc[1] == "" {
		return nil, errors.New("sebutkan session (nomor WhatsApp) yang dipakai testing")
	}
	out := &TestReset{Phone: num, Server: acc[0], Session: acc[1], Since: at(a.now().Unix()), Note: "AI hanya membaca pesan setelah ini, tanpa ingatan lama. Tidak ada riwayat yang dihapus; batas balasan per jam dan per hari tetap dihitung."}
	if out.StillPaused, err = a.Store.ResetReplyContext(ctx, acc[0], acc[1], num, a.now()); err != nil {
		return nil, err
	}
	if out.StillPaused != "" {
		out.Note += fmt.Sprintf(" Kontak ini masih dijeda (%s) dan perlu dilanjutkan dengan pause_auto_reply resume=true.", strings.TrimSuffix(out.StillPaused, "."))
	}
	if out.OptedOut, err = a.Store.OptedOut(ctx, num); err != nil {
		return nil, err
	}
	if out.OptedOut {
		out.Note += " Nomor ini pernah minta berhenti (STOP), jadi tetap tidak akan dibalas."
	}
	return out, nil
}

// ReplyHistory: riwayat beserta jejak tahapannya.
func (a *App) ReplyHistory(ctx context.Context, f store.ReplyFilter, limit int) ([]store.Reply, error) {
	list, err := a.Store.ReplyHistory(ctx, f, limit)
	for i := range list {
		if err == nil {
			list[i].Trace, err = a.Store.ReplyTrace(ctx, list[i].ID)
		}
	}
	return list, err
}
