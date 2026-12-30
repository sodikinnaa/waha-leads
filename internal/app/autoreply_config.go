package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/phone"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Pengaturan, status, dan tindakan manual auto balas.

// ReplyConfig: pengaturan umum. Pengaturan per nomor di store.ReplyNumber.
type ReplyConfig struct {
	Enabled bool `json:"enabled"`
	// HumanPauseMinutes: lama auto balas diam setelah CS membalas sendiri.
	HumanPauseMinutes int `json:"human_pause_minutes"`
	// Batas balasan otomatis per kontak; lewat dari ini dianggap bot.
	MaxPerHour int `json:"max_per_hour"`
	MaxPerDay  int `json:"max_per_day"`
	// AIPerDay: batas permintaan AI per hari untuk semua nomor.
	AIPerDay int `json:"ai_per_day"`
	// TestMode: hanya TestPhones yang dibalas, juga kalau bukan leads. STOP, jeda,
	// dan semua batas tetap berlaku.
	TestMode   bool     `json:"test_mode"`
	TestPhones []string `json:"test_phones"`
}

// testing: nomor ini sedang dipakai mencoba.
func (c ReplyConfig) testing(phone string) bool {
	return c.TestMode && slices.Contains(c.TestPhones, phone)
}

func (a *App) ReplyConfig(ctx context.Context) (ReplyConfig, error) {
	cfg := ReplyConfig{HumanPauseMinutes: 720, MaxPerHour: 10, MaxPerDay: 30, AIPerDay: 300}
	_, err := a.Store.GetSetting(ctx, store.ReplyKey, &cfg)
	if cfg.TestPhones == nil {
		cfg.TestPhones = []string{}
	}
	return cfg, err
}

// ReplyChange: perubahan yang diminta. Yang nil tidak diubah.
type ReplyChange struct {
	Enabled           *bool              `json:"enabled"`
	HumanPauseMinutes *int               `json:"human_pause_minutes"`
	MaxPerHour        *int               `json:"max_per_hour"`
	MaxPerDay         *int               `json:"max_per_day"`
	AIPerDay          *int               `json:"ai_per_day"`
	TestMode          *bool              `json:"test_mode"`
	TestPhones        *[]string          `json:"test_phones"`
	Number            *ReplyNumberChange `json:"number"`
}

type ReplyNumberChange struct {
	Server    string  `json:"server"`
	Session   string  `json:"session"`
	Enabled   *bool   `json:"enabled"`
	Auto      *bool   `json:"auto"`
	PersonaID *int64  `json:"persona_id"`
	Audience  *string `json:"audience"`
	Delay     *int    `json:"delay_seconds"`
	MaxWait   *int    `json:"max_wait_seconds"`
	StartHour *int    `json:"start_hour"`
	EndHour   *int    `json:"end_hour"`
}

// ErrReplyConfirm: perubahan ini membuat pesan terkirim tanpa ditinjau, jadi
// butuh persetujuan pemilik. Belum ada yang diubah.
type ErrReplyConfirm struct{ Effects []string }

func (e *ErrReplyConfirm) Error() string {
	return "perubahan ini mengaktifkan pengiriman otomatis dan perlu disetujui pemilik: " + strings.Join(e.Effects, " ")
}

type replyState struct {
	Config  ReplyConfig         `json:"config"`
	Numbers []store.ReplyNumber `json:"numbers"`
}

type pendingReplyChange struct {
	Key     string // keadaan sebelum dan sesudah, supaya kodenya hanya untuk perubahan itu
	Expires time.Time
}

func setIf[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func defaultReplyNumber(server, session string) store.ReplyNumber {
	return store.ReplyNumber{Server: server, Session: session, Audience: store.AudienceLeads, Delay: 20, MaxWait: 90, StartHour: 0, EndHour: 24}
}

// planReply menghitung keadaan setelah perubahan dan memeriksanya. n = nomor
// yang diubah (nil = hanya pengaturan umum).
func (a *App) planReply(ctx context.Context, ch ReplyChange) (before, after replyState, n *store.ReplyNumber, err error) {
	fail := func(e error) (replyState, replyState, *store.ReplyNumber, error) { return before, after, nil, e }
	if before.Config, err = a.ReplyConfig(ctx); err != nil {
		return fail(err)
	}
	if before.Numbers, err = a.Store.ReplyNumbers(ctx); err != nil {
		return fail(err)
	}
	after = replyState{before.Config, slices.Clone(before.Numbers)}
	c := &after.Config
	setIf(&c.Enabled, ch.Enabled)
	setIf(&c.HumanPauseMinutes, ch.HumanPauseMinutes)
	setIf(&c.MaxPerHour, ch.MaxPerHour)
	setIf(&c.MaxPerDay, ch.MaxPerDay)
	setIf(&c.AIPerDay, ch.AIPerDay)
	setIf(&c.TestMode, ch.TestMode)
	if ch.TestPhones != nil {
		if c.TestPhones, err = cleanPhones(*ch.TestPhones); err != nil {
			return fail(err)
		}
	}
	switch {
	case c.HumanPauseMinutes < 10 || c.HumanPauseMinutes > 30*24*60:
		return fail(errors.New("jeda setelah CS membalas antara 10 menit dan 30 hari"))
	case c.MaxPerHour < 1 || c.MaxPerHour > 60:
		return fail(errors.New("batas balasan per jam untuk satu kontak antara 1 dan 60"))
	case c.MaxPerDay < c.MaxPerHour || c.MaxPerDay > 300:
		return fail(errors.New("batas balasan per hari untuk satu kontak minimal sama dengan batas per jam, maksimal 300"))
	case c.AIPerDay < 1 || c.AIPerDay > 5000:
		return fail(errors.New("batas permintaan AI per hari antara 1 dan 5000"))
	}
	if ch.Number != nil {
		if n, err = a.planReplyNumber(ctx, &after, *ch.Number); err != nil {
			return fail(err)
		}
	}
	if c.Enabled && !before.Config.Enabled || n != nil && n.Enabled {
		if _, err := a.Store.MainAIProvider(ctx); err != nil {
			return fail(errors.New("tambahkan penyedia AI di dashboard sebelum menyalakan auto balas"))
		}
	}
	return before, after, n, nil
}

func (a *App) planReplyNumber(ctx context.Context, st *replyState, ch ReplyNumberChange) (*store.ReplyNumber, error) {
	acc, err := a.LeadAccount(ch.Server, ch.Session)
	if err != nil {
		return nil, err
	}
	if acc[1] == "" {
		return nil, errors.New("sebutkan session (nomor WhatsApp); lihat auto_reply_status")
	}
	i := slices.IndexFunc(st.Numbers, func(n store.ReplyNumber) bool { return n.Server == acc[0] && n.Session == acc[1] })
	if i < 0 {
		st.Numbers = append(st.Numbers, defaultReplyNumber(acc[0], acc[1]))
		i = len(st.Numbers) - 1
	}
	n := &st.Numbers[i]
	was := n.Enabled
	setIf(&n.Enabled, ch.Enabled)
	setIf(&n.Auto, ch.Auto)
	setIf(&n.PersonaID, ch.PersonaID)
	setIf(&n.Audience, ch.Audience)
	setIf(&n.Delay, ch.Delay)
	setIf(&n.MaxWait, ch.MaxWait)
	setIf(&n.StartHour, ch.StartHour)
	setIf(&n.EndHour, ch.EndHour)
	if !n.Enabled && was {
		return n, nil // mematikan selalu boleh
	}
	switch {
	case n.Audience != store.AudienceLeads && n.Audience != store.AudienceAll:
		return nil, errors.New("yang dibalas: leads atau semua")
	case n.Delay < 5 || n.Delay > 600:
		return nil, errors.New("jeda respons antara 5 dan 600 detik")
	case n.MaxWait < n.Delay || n.MaxWait > 1800:
		return nil, errors.New("tunggu paling lama tidak boleh kurang dari jeda respons, maksimal 1800 detik")
	}
	if err := checkHours(n.StartHour, n.EndHour, "auto balas"); err != nil {
		return nil, err
	}
	if n.PersonaID > 0 {
		if _, err := a.Store.GetPersona(ctx, n.PersonaID); err != nil {
			return nil, errors.New("persona tidak ditemukan; lihat list_personas")
		}
	}
	if n.Enabled {
		if n.PersonaID == 0 {
			return nil, errors.New("pilih persona untuk nomor ini sebelum menyalakannya")
		}
		if !was {
			if _, err := a.inboxAccount(ctx, n.Server, n.Session); err != nil {
				return nil, errors.New("webhook sistem ini belum terpasang di nomor itu, jadi pesan masuknya tidak terbaca")
			}
		}
	}
	return n, nil
}

// maxTestPhones: daftar nomor testing sengaja pendek.
const maxTestPhones = 20

func cleanPhones(in []string) ([]string, error) {
	out := []string{}
	for _, s := range in {
		if strings.TrimSpace(s) == "" {
			continue
		}
		n, err := phone.Normalize(s)
		if err != nil {
			return nil, fmt.Errorf("nomor testing %q: %w", strings.TrimSpace(s), err)
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	if len(out) > maxTestPhones {
		return nil, fmt.Errorf("nomor testing maksimal %d", maxTestPhones)
	}
	return out, nil
}

func armed(n store.ReplyNumber) bool { return n.Enabled && n.Auto }

// sendsMore: setelah perubahan ini ada pesan yang bisa terkirim tanpa ditinjau
// yang sebelumnya tidak bisa, atau isinya berasal dari persona lain.
func sendsMore(before, after replyState) bool {
	any := false
	for _, n := range after.Numbers {
		if !armed(n) {
			continue
		}
		any = true
		i := slices.IndexFunc(before.Numbers, func(o store.ReplyNumber) bool { return o.Server == n.Server && o.Session == n.Session })
		if i < 0 || !armed(before.Numbers[i]) {
			return true
		}
		// Lebih banyak orang, jam lebih panjang, atau isi balasan dari persona lain.
		o := before.Numbers[i]
		if o.Audience != store.AudienceAll && n.Audience == store.AudienceAll || n.StartHour < o.StartHour || n.EndHour > o.EndHour || n.PersonaID != o.PersonaID {
			return true
		}
	}
	if !any || !after.Config.Enabled {
		return false
	}
	if !before.Config.Enabled || before.Config.TestMode && !after.Config.TestMode {
		return true
	}
	// Nomor testing dibalas walau bukan leads, jadi tiap tambahan disetujui dulu.
	return after.Config.TestMode && slices.ContainsFunc(after.Config.TestPhones, func(p string) bool { return !before.Config.testing(p) })
}

// replyEffects menjelaskan nomor yang akan mengirim otomatis.
func (a *App) replyEffects(ctx context.Context, st replyState) []string {
	out := []string{}
	for _, n := range st.Numbers {
		if !armed(n) {
			continue
		}
		name := "(tidak ada)"
		if p, err := a.Store.GetPersona(ctx, n.PersonaID); err == nil {
			name = p.Name
		}
		who := "leads saja"
		if st.Config.TestMode {
			who = fmt.Sprintf("hanya %d nomor testing (%s)", len(st.Config.TestPhones), strings.Join(st.Config.TestPhones, ", "))
		} else if n.Audience == store.AudienceAll {
			who = "SEMUA orang yang chat, termasuk chat pribadi"
		}
		out = append(out, fmt.Sprintf("Nomor %s/%s membalas %s secara otomatis TANPA ditinjau, memakai persona %q, %d detik setelah pesan terakhir, jam %02d-%02d WIB.",
			n.Server, n.Session, who, name, n.Delay, n.StartHour, n.EndHour))
	}
	if p, err := a.Store.MainAIProvider(context.WithoutCancel(ctx)); err == nil {
		out = append(out, "Isi chat yang dibalas dikirim ke penyedia AI \""+p.Name+"\".")
	}
	if !st.Config.Enabled {
		out = append(out, "Auto balas secara umum masih mati, jadi belum ada yang terkirim sampai dinyalakan.")
	}
	return out
}

// ConfigureReply menerapkan perubahan. Yang mengaktifkan pengiriman otomatis
// ditolak dengan *ErrReplyConfirm kecuali confirmed.
func (a *App) ConfigureReply(ctx context.Context, ch ReplyChange, confirmed bool) error {
	a.replyMu.Lock()
	defer a.replyMu.Unlock()
	before, after, n, err := a.planReply(ctx, ch)
	if err != nil {
		return err
	}
	if sendsMore(before, after) && !confirmed {
		return &ErrReplyConfirm{a.replyEffects(ctx, after)}
	}
	return a.saveReply(ctx, before, after, n)
}

func (a *App) saveReply(ctx context.Context, before, after replyState, n *store.ReplyNumber) error {
	if !reflect.DeepEqual(after.Config, before.Config) {
		if err := a.Store.SetSetting(ctx, store.ReplyKey, after.Config); err != nil {
			return err
		}
	}
	if n != nil {
		if err := a.Store.SaveReplyNumber(ctx, *n); err != nil {
			return err
		}
	}
	const off = "Auto balas dimatikan sebelum sempat membalas."
	if !after.Config.Enabled {
		return a.Store.CloseReplies(ctx, "", "", "", store.ReplyHandover, off, a.now())
	}
	if n != nil && !n.Enabled {
		return a.Store.CloseReplies(ctx, n.Server, n.Session, "", store.ReplyHandover, off, a.now())
	}
	return a.Store.SettleReplies(ctx, a.now())
}

type ReplyPreview struct {
	Applied bool `json:"diterapkan"`
	// DryRun: hanya simulasi; NeedsConfirm: kalau diterapkan sungguhan, perlu
	// persetujuan pemilik dulu.
	DryRun       bool     `json:"dry_run,omitempty"`
	NeedsConfirm bool     `json:"perlu_konfirmasi,omitempty"`
	Before       any      `json:"sebelum,omitempty"`
	After        any      `json:"sesudah,omitempty"`
	Effects      []string `json:"yang_akan_terjadi,omitempty"`
	ConfirmCode  string   `json:"confirm_code,omitempty"`
	Note         string   `json:"catatan,omitempty"`
}

// confirmChange memutuskan apakah perubahan before -> after boleh diterapkan
// sekarang. Hasil nil = boleh; selain itu pratinjau untuk pemilik, dan belum
// ada yang berubah. what membedakan kode tiap fitur. Butuh replyMu.
func (a *App) confirmChange(what string, before, after any, code string, dry, needs bool, effects []string) (*ReplyPreview, error) {
	if dry {
		return &ReplyPreview{DryRun: true, NeedsConfirm: needs, Before: before, After: after, Effects: effects, Note: "Simulasi. Tidak ada yang diubah."}, nil
	}
	b, err := json.Marshal([]any{what, before, after})
	if err != nil {
		return nil, err
	}
	now := a.now()
	if code != "" {
		p, ok := a.replyCodes[code]
		delete(a.replyCodes, code)
		if !ok || now.After(p.Expires) || p.Key != string(b) {
			return nil, errors.New("kode konfirmasi salah, sudah dipakai, kedaluwarsa, atau untuk perubahan lain; panggil lagi tanpa confirm_code untuk pratinjau baru")
		}
		return nil, nil
	}
	if !needs {
		return nil, nil
	}
	if code, err = randomCode(); err != nil {
		return nil, err
	}
	for k, p := range a.replyCodes {
		if now.After(p.Expires) {
			delete(a.replyCodes, k)
		}
	}
	if a.replyCodes == nil {
		a.replyCodes = map[string]pendingReplyChange{}
	}
	a.replyCodes[code] = pendingReplyChange{Key: string(b), Expires: now.Add(10 * time.Minute)}
	return &ReplyPreview{NeedsConfirm: true, Effects: effects, ConfirmCode: code,
		Note: "BELUM diterapkan. Tunjukkan ini ke pemilik; hanya setelah pemilik setuju, panggil lagi dengan parameter yang persis sama ditambah confirm_code. Kode berlaku 10 menit dan sekali pakai."}, nil
}

// ConfigureReplyWithCode: seperti ConfigureReply, untuk MCP. Perubahan yang
// mengaktifkan pengiriman otomatis dipratinjau dulu, lalu diterapkan kalau
// dipanggil lagi persis sama dengan kodenya. dry = pratinjau saja.
func (a *App) ConfigureReplyWithCode(ctx context.Context, ch ReplyChange, code string, dry bool) (*ReplyPreview, error) {
	a.replyMu.Lock()
	defer a.replyMu.Unlock()
	before, after, n, err := a.planReply(ctx, ch)
	if err != nil {
		return nil, err
	}
	if p, err := a.confirmChange("auto_balas", before, after, code, dry, sendsMore(before, after), a.replyEffects(ctx, after)); err != nil || p != nil {
		return p, err
	}
	if err := a.saveReply(ctx, before, after, n); err != nil {
		return nil, err
	}
	return &ReplyPreview{Applied: true}, nil
}

// SavePersonaWithCode menyimpan persona yang sudah ada, untuk MCP. Kalau isinya
// langsung dipakai mengirim tanpa ditinjau, perubahannya dipratinjau dulu dan
// baru diterapkan dengan kodenya. Hasil pertama nil = tersimpan.
func (a *App) SavePersonaWithCode(ctx context.Context, p store.Persona, code string) (*ReplyPreview, *store.Persona, error) {
	a.replyMu.Lock()
	defer a.replyMu.Unlock()
	old, err := a.Store.GetPersona(ctx, p.ID)
	if err != nil {
		return nil, nil, err
	}
	p.UpdatedAt = old.UpdatedAt
	effects, err := a.personaSends(ctx, p.ID)
	if err != nil {
		return nil, nil, err
	}
	prev, err := a.confirmChange("persona", old, p, code, false, len(effects) > 0 && *old != p, effects)
	if err != nil || prev != nil {
		return prev, nil, err
	}
	saved, err := a.Store.SavePersona(ctx, p)
	return nil, saved, err
}

// PersonaSends: persona ini sedang dipakai mengirim tanpa ditinjau.
func (a *App) PersonaSends(ctx context.Context, id int64) (bool, error) {
	effects, err := a.personaSends(ctx, id)
	return len(effects) > 0, err
}

func (a *App) personaSends(ctx context.Context, id int64) ([]string, error) {
	out := []string{}
	cfg, err := a.ReplyConfig(ctx)
	if err != nil {
		return nil, err
	}
	numbers, err := a.Store.ReplyNumbers(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range numbers {
		if cfg.Enabled && armed(n) && n.PersonaID == id {
			out = append(out, fmt.Sprintf("Isi barunya langsung dipakai auto balas di nomor %s/%s, terkirim TANPA ditinjau.", n.Server, n.Session))
		}
	}
	follow, err := a.FollowUp(ctx)
	if err != nil {
		return nil, err
	}
	if follow.Enabled && follow.Auto && follow.PersonaID == id {
		out = append(out, "Isi barunya langsung dipakai auto follow up, terkirim TANPA ditinjau.")
	}
	return out, nil
}

// replyInUse: ada nomor menyala yang memakai persona ini (0 = persona apa pun).
func (a *App) replyInUse(ctx context.Context, persona int64) (bool, error) {
	list, err := a.Store.ReplyNumbers(ctx)
	return slices.ContainsFunc(list, func(n store.ReplyNumber) bool { return n.Enabled && (persona == 0 || n.PersonaID == persona) }), err
}

// forgetReplyNumber dipanggil saat sesi atau servernya dihapus, supaya nomor
// baru dengan nama yang sama tidak langsung membalas otomatis.
func (a *App) forgetReplyNumber(ctx context.Context, server, session string) error {
	a.replyMu.Lock()
	defer a.replyMu.Unlock()
	return a.Store.DeleteReplyNumber(ctx, server, session, a.now())
}

// ---- Jeda ----

// ReplyPauseInput: satu kontak (LeadID atau Phone) atau, kalau keduanya kosong,
// seluruh nomor.
type ReplyPauseInput struct {
	Server  string `json:"server"`
	Session string `json:"session"`
	LeadID  int64  `json:"lead_id"`
	Phone   string `json:"phone"`
	// Minutes: lama jeda; 0 = sampai dilanjutkan.
	Minutes int  `json:"minutes"`
	Resume  bool `json:"resume"`
}

type ReplyPauseResult struct {
	Server  string `json:"server"`
	Session string `json:"session"`
	// Contact kosong = seluruh nomor.
	Contact string `json:"phone,omitempty"`
	LeadID  int64  `json:"lead_id,omitempty"`
	Paused  bool   `json:"paused"`
	// Until kosong = sampai dilanjutkan (kalau Paused).
	Until   string `json:"until,omitempty"`
	Message string `json:"message"`
}

// PauseReply menjeda atau melanjutkan auto balas.
func (a *App) PauseReply(ctx context.Context, in ReplyPauseInput) (*ReplyPauseResult, error) {
	contact, who, out := "", "", &ReplyPauseResult{}
	if in.LeadID > 0 || strings.TrimSpace(in.Phone) != "" {
		var l *store.Lead
		var err error
		if in.LeadID > 0 {
			l, err = a.Store.GetLead(ctx, in.LeadID)
		} else if contact, err = a.ContactPhone(ctx, in.Phone); err == nil {
			if l, err = a.Store.GetLeadByPhone(ctx, contact); errors.Is(err, store.ErrNotFound) {
				err = nil
			}
		}
		if err != nil {
			return nil, err
		}
		if who = "kontak ini"; l != nil {
			contact, out.LeadID = l.Phone, l.ID
			if l.Name != "" {
				who = l.Name
			}
			if strings.TrimSpace(in.Session) == "" {
				in.Server, in.Session = l.WAServer, l.WASession
			}
		}
	}
	acc, err := a.LeadAccount(in.Server, in.Session)
	if err != nil {
		return nil, err
	}
	if acc[1] == "" {
		return nil, errors.New("sebutkan session (nomor WhatsApp) yang dijeda")
	}
	out.Server, out.Session, out.Contact = acc[0], acc[1], contact
	number := acc[0] + "/" + acc[1]
	if who == "" {
		who = "semua kontak"
	}
	if in.Resume {
		if err := a.Store.ResumeReply(ctx, acc[0], acc[1], contact, a.now()); err != nil {
			return nil, err
		}
		out.Message = fmt.Sprintf("Auto balas untuk %s di nomor %s dilanjutkan.", who, number)
		return out, nil
	}
	if in.Minutes < 0 || in.Minutes > 365*24*60 {
		return nil, errors.New("lama jeda antara 1 menit dan 365 hari; 0 = sampai dilanjutkan")
	}
	until, label := int64(-1), "sampai dilanjutkan"
	if in.Minutes > 0 {
		t := a.now().Add(time.Duration(in.Minutes) * time.Minute)
		out.Until = at(t.Unix())
		until, label = t.Unix(), "sampai "+t.In(WIB).Format("2006-01-02 15:04")+" WIB"
	}
	if err := a.Store.PauseReply(ctx, acc[0], acc[1], contact, until, "Dijeda manual.", a.now()); err != nil {
		return nil, err
	}
	out.Paused, out.Message = true, fmt.Sprintf("Auto balas untuk %s di nomor %s dijeda %s.", who, number, label)
	return out, nil
}

// ---- Draft ----

// ApproveReply menyetujui draft atau teks yang tertahan di daftar CS, dengan isi
// baru kalau diubah. Alasan yang menghalangi pengiriman langsung diberitahukan.
func (a *App) ApproveReply(ctx context.Context, id int64, body string) error {
	if body = strings.TrimSpace(body); len([]rune(body)) > 4000 {
		return errors.New("pesan maksimal 4000 karakter")
	}
	j, err := a.Store.GetReply(ctx, id)
	if err != nil {
		return err
	}
	why, err := a.Store.BlockReply(ctx, id, a.now())
	if err != nil {
		return err
	}
	if why != "" {
		return errors.New(store.ReplyBlocks[why] + " Balas lewat Chat kalau tetap perlu.")
	}
	if a.now().Sub(time.Unix(j.LastTS, 0)) > replyDraftAge {
		return errors.New("pesan pelanggannya sudah lebih dari 12 jam; balas lewat Chat")
	}
	ok, err := a.Store.ApproveReply(ctx, id, body, a.now())
	if err == nil && !ok {
		err = errors.New("balasan ini sudah dikirim, dibuang, atau belum ada isinya; muat ulang halamannya")
	}
	return err
}

// DiscardReply membuang draft, atau menandai permintaan CS sudah ditangani.
func (a *App) DiscardReply(ctx context.Context, id int64) error {
	if _, err := a.Store.GetReply(ctx, id); err != nil {
		return err
	}
	ok, err := a.Store.DiscardReply(ctx, id, a.now())
	if err == nil && !ok {
		err = errors.New("balasan ini sudah dikirim atau selesai; muat ulang halamannya")
	}
	return err
}

// ---- Status ----

type ReplyNumberStatus struct {
	store.ReplyNumber
	Phone   string `json:"phone"`
	Mode    string `json:"mode"` // draft atau otomatis
	Persona string `json:"persona"`
	// Active: pesan yang masuk sekarang akan diproses. Problem: alasannya kalau tidak.
	Active    bool   `json:"active"`
	Problem   string `json:"problem,omitempty"`
	SentToday int    `json:"sent_today"`
}

type ReplyStatus struct {
	Config  ReplyConfig         `json:"config"`
	Numbers []ReplyNumberStatus `json:"numbers"`
	// Open: sedang diproses atau menunggu ditinjau. NeedsHuman: perlu dijawab CS.
	Open       []store.Reply      `json:"open"`
	NeedsHuman []store.Reply      `json:"needs_human"`
	Paused     []store.ReplyPause `json:"paused"`
	AIToday    int                `json:"ai_today"`
	Now        int64              `json:"now"`
}

// ReplyStatus: keadaan auto balas. Nomor yang belum diatur tampil dengan
// pengaturan bawaan (mati).
func (a *App) ReplyStatus(ctx context.Context) (*ReplyStatus, error) {
	cfg, err := a.ReplyConfig(ctx)
	if err != nil {
		return nil, err
	}
	st := &ReplyStatus{Config: cfg, Numbers: []ReplyNumberStatus{}, Now: a.now().Unix()}
	saved, err := a.Store.ReplyNumbers(ctx)
	if err != nil {
		return nil, err
	}
	accs := a.InboxAccounts(ctx)
	for _, acc := range accs {
		if !slices.ContainsFunc(saved, func(n store.ReplyNumber) bool { return n.Server == acc.Server && n.Session == acc.Session }) {
			saved = append(saved, defaultReplyNumber(acc.Server, acc.Session))
		}
	}
	personas, err := a.Store.ListPersonas(ctx)
	if err != nil {
		return nil, err
	}
	if st.Paused, err = a.Store.ReplyPauses(ctx, a.now()); err != nil {
		return nil, err
	}
	for _, n := range saved {
		s := ReplyNumberStatus{ReplyNumber: n, Mode: "draft"}
		if n.Auto {
			s.Mode = "otomatis"
		}
		for _, p := range personas {
			if p.ID == n.PersonaID {
				s.Persona = p.Name
			}
		}
		i := slices.IndexFunc(accs, func(acc Account) bool { return acc.Server == n.Server && acc.Session == n.Session })
		if i >= 0 {
			s.Phone = accs[i].Phone
		}
		h := a.now().In(WIB).Hour()
		switch {
		case !n.Enabled:
		case !cfg.Enabled:
			s.Problem = "Auto balas dimatikan."
		case i < 0:
			s.Problem = "Webhook tidak terpasang."
		case accs[i].Status != "WORKING":
			s.Problem = "Nomor tidak tersambung (" + accs[i].Status + ")."
		case slices.ContainsFunc(st.Paused, func(p store.ReplyPause) bool {
			return p.Contact == "" && p.Server == n.Server && p.Session == n.Session
		}):
			s.Problem = "Dijeda."
		case h < n.StartHour || h >= n.EndHour:
			s.Problem = "Di luar jam aktif."
		default:
			s.Active = true
		}
		if s.SentToday, err = a.Store.CountAutoReplies(ctx, n.Server, n.Session, "", a.startOfDay()); err != nil {
			return nil, err
		}
		st.Numbers = append(st.Numbers, s)
	}
	if st.Open, err = a.Store.OpenReplies(ctx); err != nil {
		return nil, err
	}
	if st.NeedsHuman, err = a.Store.NeedsHuman(ctx); err != nil {
		return nil, err
	}
	st.AIToday, err = a.Store.CountAIUsage(ctx, usageReply, a.startOfDay())
	return st, err
}

// ChatReplyState: keadaan auto balas di satu ruang chat.
type ChatReplyState struct {
	// Available: nomor ini memakai auto balas dan kontaknya termasuk yang dibalas.
	Available bool   `json:"available"`
	Paused    bool   `json:"paused"`
	Until     int64  `json:"until"` // -1 = sampai dilanjutkan
	Reason    string `json:"reason,omitempty"`
}

func (a *App) ChatReplyState(ctx context.Context, server, session string, leadID int64) (*ChatReplyState, error) {
	l, err := a.Store.GetLead(ctx, leadID)
	if err != nil {
		return nil, err
	}
	why, err := a.Store.ReplyBlocked(ctx, server, session, l.Phone, l.ID, a.now())
	if err != nil {
		return nil, err
	}
	st := &ChatReplyState{Available: why == "" || why == "dijeda" || why == "cs", Paused: why == "dijeda" || why == "cs", Reason: store.ReplyBlocks[why]}
	list, err := a.Store.ReplyPauses(ctx, a.now())
	for _, p := range list {
		if p.Server == server && p.Session == session && p.Contact == l.Phone {
			st.Until, st.Reason = p.Until, p.Reason
		}
	}
	return st, err
}

// ---- Coba ----

type ReplyTestInput struct {
	Message string `json:"message"`
	Server  string `json:"server"`
	Session string `json:"session"`
	// PersonaID 0 = persona nomor itu. LeadID 0 = kontak baru tanpa riwayat.
	PersonaID int64 `json:"persona_id"`
	LeadID    int64 `json:"lead_id"`
}

type ReplyTest struct {
	// Result: kirim, draft, serahkan_ke_cs, atau tidak_dibalas; seandainya tidak
	// ada penghalang di Blockers.
	Result    string   `json:"result"`
	Reply     string   `json:"reply"`
	Reason    string   `json:"reason,omitempty"`
	Error     string   `json:"error,omitempty"`
	Persona   string   `json:"persona"`
	Blockers  []string `json:"blockers"`
	AICalled  bool     `json:"ai_called"`
	TokensIn  int      `json:"tokens_in"`
	TokensOut int      `json:"tokens_out"`
	LatencyMS int64    `json:"latency_ms"`
	// Jenis pesannya, dan izin menurut isinya.
	Class       string `json:"classification,omitempty"`
	ClassReason string `json:"classification_reason,omitempty"`
	store.ReplyAbility
}

// TestReply mensimulasikan satu pesan masuk. Tidak mengirim, tidak mengantre,
// dan tidak mencatat pesannya.
func (a *App) TestReply(ctx context.Context, in ReplyTestInput) (*ReplyTest, error) {
	in.Message = strings.TrimSpace(in.Message)
	if in.Message == "" || len([]rune(in.Message)) > 4000 {
		return nil, errors.New("isi pesan contoh dari pelanggan, maksimal 4000 karakter")
	}
	cfg, err := a.ReplyConfig(ctx)
	if err != nil {
		return nil, err
	}
	numbers, err := a.Store.ReplyNumbers(ctx)
	if err != nil {
		return nil, err
	}
	l := &store.Lead{Name: "Kontak contoh"}
	if in.LeadID > 0 {
		if l, err = a.Store.GetLead(ctx, in.LeadID); err != nil {
			return nil, err
		}
		if strings.TrimSpace(in.Session) == "" {
			in.Server, in.Session = l.WAServer, l.WASession
		}
	}
	if strings.TrimSpace(in.Session) == "" && len(numbers) == 1 {
		in.Server, in.Session = numbers[0].Server, numbers[0].Session
	}
	acc, err := a.LeadAccount(in.Server, in.Session)
	if err != nil {
		return nil, err
	}
	n := defaultReplyNumber(acc[0], acc[1])
	for _, o := range numbers {
		if o.Server == acc[0] && o.Session == acc[1] {
			n = o
		}
	}
	if in.PersonaID == 0 {
		in.PersonaID = n.PersonaID
	}
	if in.PersonaID == 0 {
		return nil, errors.New("pilih persona, atau nomor yang sudah punya persona")
	}
	p, err := a.Store.GetPersona(ctx, in.PersonaID)
	if err != nil {
		return nil, errors.New("persona tidak ditemukan; lihat list_personas")
	}
	out := &ReplyTest{Persona: p.Name, Blockers: []string{}}

	private := false
	if acc[1] == "" {
		if !cfg.Enabled {
			out.Blockers = append(out.Blockers, store.ReplyBlocks["mati"])
		}
	} else {
		if !cfg.Enabled {
			out.Blockers = append(out.Blockers, store.ReplyBlocks["mati"])
		}
		if !n.Enabled {
			out.Blockers = append(out.Blockers, store.ReplyBlocks["nomor_mati"])
		}
		if why, _ := a.replyUnable(ctx, &n, l.Phone); why != "" {
			out.Blockers = append(out.Blockers, why)
		}
		if l.ID > 0 {
			codes, err := a.Store.ReplyContactBlocks(ctx, n, l, a.now())
			if err != nil {
				return nil, err
			}
			for _, c := range codes {
				out.Blockers = append(out.Blockers, store.ReplyBlocks[c])
				private = private || c == "bukan_leads" || c == "stop" || c == "mode_tes"
			}
		}
	}
	if used, err := a.Store.CountAIUsage(ctx, usageReply, a.startOfDay()); err == nil && used >= cfg.AIPerDay {
		out.Blockers = append(out.Blockers, "Batas permintaan AI hari ini sudah habis.")
	}
	if private {
		// Chat pribadi dan kontak yang minta berhenti tidak dikirim ke AI, juga saat mencoba.
		out.Result, out.Reason = "tidak_dibalas", out.Blockers[len(out.Blockers)-1]
		return out, nil
	}
	prov, err := a.FindAI(ctx, "")
	if err != nil {
		return nil, err
	}
	msgs, fresh := []store.Message{}, false
	if l.ID > 0 {
		if msgs, fresh, err = a.replyContext(ctx, cfg, &store.Reply{Server: acc[0], Session: acc[1], Contact: l.Phone, FirstTS: a.now().Unix()}, l.ID); err != nil {
			return nil, err
		}
	}
	since := a.now().Unix()
	for _, m := range msgs {
		since = max(since, m.TS+1)
	}
	msgs = append(msgs, store.Message{Body: in.Message, TS: since})
	d, err := a.composeReply(ctx, aiCall{Purpose: usageReplyTest, Track: func(u store.AIUsage) {
		out.AICalled, out.TokensIn, out.TokensOut, out.LatencyMS = true, out.TokensIn+u.TokensIn, out.TokensOut+u.TokensOut, out.LatencyMS+u.Latency.Milliseconds()
	}}, prov, p, l, msgs, since, fresh, false)
	if err != nil {
		return nil, err
	}
	out.Reply, out.Reason, out.Error = d.Body, d.Reason, d.Err
	out.Class, out.ClassReason, out.ReplyAbility = d.Class, d.ClassReason, d.ability()
	switch {
	case d.Status == store.ReplyDiscarded:
		out.Result = "tidak_dibalas"
	case d.Status == store.ReplyHandover:
		out.Result = "serahkan_ke_cs"
	case n.Auto && d.Status == store.ReplyReady:
		out.Result = "kirim"
	default:
		out.Result = "draft"
	}
	return out, nil
}
