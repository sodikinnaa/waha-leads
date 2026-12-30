package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

// answerMaxAge: pesan pelanggan yang lebih lama dari ini tidak dijawab lewat
// "Balas dengan AI". Lebih longgar dari auto balas karena orang menyetujuinya.
const answerMaxAge = 7 * 24 * time.Hour

var answerStops = map[string]string{
	"kosong":   "tidak ada pesan pelanggan yang belum dijawab",
	"proses":   "AI sedang menyiapkan atau mengirim balasan untuk chat ini; tunggu sebentar",
	"tinjau":   "sudah ada draft yang menunggu ditinjau; kirim atau buang di halaman Auto balas",
	"terkirim": "balasan untuk pesan ini sudah terkirim",
	"pasti":    "hasil kirim terakhir tidak pasti dan pesannya mungkin sudah sampai; cek chatnya, lalu balas sendiri kalau belum",
}

// checkAnswer: pesan yang belum dijawab, atau alasan AI tidak boleh membacanya
// sama sekali. hold = draftnya boleh ditulis, tapi AI tidak boleh mengirimnya.
func (a *App) checkAnswer(ctx context.Context, ref HandlerRef) (l *store.Lead, n *store.ReplyNumber, u *store.Unanswered, hold sendHold, err error) {
	fail := func(e error) (*store.Lead, *store.ReplyNumber, *store.Unanswered, sendHold, error) {
		return nil, nil, nil, sendHold{}, e
	}
	if l, err = a.Store.GetLead(ctx, ref.LeadID); err != nil {
		return fail(err)
	}
	if strings.TrimSpace(ref.Session) == "" {
		ref.Server, ref.Session = l.WAServer, l.WASession
	}
	acc, err := a.LeadAccount(ref.Server, ref.Session)
	if err != nil {
		return fail(err)
	}
	if acc[1] == "" {
		return fail(errors.New("leads ini belum dipegang nomor WhatsApp mana pun"))
	}
	// Pesan atau balasan CS yang webhook-nya terlewat harus terbaca dulu.
	a.syncReplyChat(ctx, &store.Reply{Server: acc[0], Session: acc[1]}, l)
	cfg, err := a.ReplyConfig(ctx)
	if err != nil {
		return fail(err)
	}
	n, err = a.replyNumber(ctx, acc[0], acc[1])
	switch {
	case err != nil && !errors.Is(err, store.ErrNotFound):
		return fail(err)
	case !cfg.Enabled:
		return fail(errors.New(store.ReplyBlocks["mati"]))
	case err != nil || !n.Enabled:
		return fail(errors.New(store.ReplyBlocks["nomor_mati"]))
	}
	codes, err := a.Store.ReplyContactBlocks(ctx, *n, l, a.now())
	if err != nil {
		return fail(err)
	}
	for _, c := range codes {
		switch c {
		case "nomor_dijeda", "dijeda", "cs":
			hold = sendHold{Reason: "Chat ini sedang dipegang CS. Pakai draftnya di kotak ketik, atau pilih AI dulu.", Manual: true}
			if c == "nomor_dijeda" {
				hold.Reason = store.ReplyBlocks[c] + " Pakai draftnya di kotak ketik."
			}
		default: // STOP, perlu diputuskan, chat pribadi, mode testing: isinya tidak dikirim ke AI
			return fail(errors.New(store.ReplyBlocks[c]))
		}
	}
	if u, err = a.Store.Unanswered(ctx, acc[0], acc[1], l); err != nil {
		return fail(err)
	}
	if u.Stop != "" {
		return fail(errors.New(answerStops[u.Stop]))
	}
	if a.now().Sub(time.Unix(u.Messages[len(u.Messages)-1].TS, 0)) > answerMaxAge {
		return fail(errors.New("pesan pelanggannya sudah lebih dari 7 hari; balas sendiri"))
	}
	if why, own := a.numberUnable(ctx, n, l.Phone); own {
		return fail(errors.New(why))
	} else if why != "" {
		hold = sendHold{Reason: why}
	}
	if hold.Reason == "" {
		if err := a.contactLimit(ctx, cfg, acc[0], acc[1], l.Phone); err != nil {
			hold = sendHold{Reason: "Batas balasan AI untuk kontak ini sudah tercapai. Pakai draftnya di kotak ketik.", Manual: true}
		}
	}
	return l, n, u, hold, nil
}

// AnswerLead: AI menjawab semua pesan leads yang belum dijawab. Tanpa kode
// hasilnya hanya ditunjukkan dan tidak ada yang disimpan; dengan kode teks itu
// persis dikirim, sekali. text = isi yang diubah orang, kosong = teks AI.
func (a *App) AnswerLead(ctx context.Context, ref HandlerRef, code, text string) (*RetryPreview, error) {
	text, err := approvedText(text)
	if err != nil {
		return nil, err
	}
	if code != "" {
		a.replyMu.Lock()
		p, ok := a.retries[code]
		delete(a.retries, code)
		a.replyMu.Unlock()
		if !ok || a.now().After(p.Expires) || p.Want == nil || p.Reply.LeadID != ref.LeadID {
			return nil, errRetryCode
		}
		if text != "" {
			p.Reply.Body = text
		}
		ref.Server, ref.Session = p.Reply.Server, p.Reply.Session
		l, _, _, hold, err := a.checkAnswer(ctx, ref)
		if err != nil {
			return nil, err
		}
		if hold.Reason != "" {
			return nil, errors.New(hold.Reason)
		}
		id, ok, err := a.Store.AnswerNow(ctx, l, p.Want, &p.Reply, a.now())
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New("ada pesan baru atau keadaannya berubah sejak pratinjau; buat balasan baru")
		}
		for _, u := range p.Usage {
			_ = a.Store.AddReplyUsage(context.WithoutCancel(ctx), id, u)
		}
		return &RetryPreview{ReplyID: id, Queued: true, Incoming: p.Reply.Incoming, Reply: p.Reply.Body, Result: "disetujui", To: p.Reply.Contact, Session: p.Reply.Session, Note: retryQueued}, nil
	}
	l, n, u, hold, err := a.checkAnswer(ctx, ref)
	if err != nil {
		return nil, err
	}
	last, bodies := u.Messages[len(u.Messages)-1], []string{}
	for _, m := range u.Messages {
		bodies = append(bodies, m.Body)
	}
	j := &store.Reply{ID: u.ID, Rev: u.Rev, Server: last.Server, Session: last.Session, ChatID: last.ChatID, Contact: l.Phone, LeadID: l.ID, FirstTS: u.Messages[0].TS, LastTS: last.TS, Incoming: strings.Join(bodies, "\n")}
	return a.previewReply(ctx, j, l, n, "Diminta orang", u, hold)
}
