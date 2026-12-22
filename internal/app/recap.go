package app

// Rekap leads otomatis: tiap jam (di jam aktif WIB) satu pesan ringkasan
// dikirim lewat WAHA ke grup WhatsApp internal.
//
// Kiriman ini sengaja tidak lewat PrepareSend/ConfirmSend: tujuannya grup
// sendiri, jadi tidak kena jeda kontak baru dan tidak dihitung di statistik.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/sodikinnaa/waha-leads/internal/store"
	"github.com/sodikinnaa/waha-leads/internal/waha"
)

const (
	recapKey      = "recap"
	recapStateKey = "recap_state"
	recapPhoneKey = "recap_phones"
	// Batas panjang satu pesan; di atas ini rekap dipecah per baris.
	recapMaxLen = 60000
	// Jeda dan batas coba ulang di jam yang sama kalau tidak ada nomor yang berhasil.
	recapRetryGap = 10 * time.Minute
	recapMaxTries = 3
)

// RecapConfig diatur dari dashboard.
type RecapConfig struct {
	Enabled bool `json:"enabled"`
	// Nomor pengirim utama; server kosong = satu-satunya server.
	Server  string `json:"server"`
	Session string `json:"session"`
	// Backups dicoba berurutan kalau nomor utama mati. Harus anggota grup.
	Backups []store.Account `json:"backups"`
	ChatID  string          `json:"chat_id"`
	// Jam aktif WIB: mulai <= jam < selesai.
	StartHour int `json:"start_hour"`
	EndHour   int `json:"end_hour"`
}

func defaultRecap() RecapConfig {
	return RecapConfig{
		Session: "sodikin-leads-4",
		Backups: []store.Account{{Session: "sodikin-leads-4-realme-2"}, {Session: "sodikin-leads-2"}},
		ChatID:  "120363415167558414@g.us", // grup "All Sodikin Nomor"
		// Sama dengan jam auto kirim yang dipakai sekarang.
		StartHour: 5, EndHour: 21,
	}
}

func (a *App) RecapConfig(ctx context.Context) (RecapConfig, error) {
	cfg := defaultRecap()
	_, err := a.Store.GetSetting(ctx, recapKey, &cfg)
	if cfg.Backups == nil {
		cfg.Backups = []store.Account{}
	}
	return cfg, err
}

func (a *App) SetRecapConfig(ctx context.Context, cfg RecapConfig) (RecapConfig, error) {
	cfg.ChatID = strings.TrimSpace(cfg.ChatID)
	if !strings.HasSuffix(cfg.ChatID, "@g.us") {
		return cfg, errors.New("tujuan rekap harus chat id grup (diakhiri @g.us)")
	}
	if err := checkHours(cfg.StartHour, cfg.EndHour, "rekap"); err != nil {
		return cfg, err
	}
	main, err := a.LeadAccount(cfg.Server, cfg.Session)
	if err != nil {
		return cfg, err
	}
	cfg.Server, cfg.Session = main[0], main[1]
	if cfg.Enabled && cfg.Session == "" {
		return cfg, errors.New("pilih nomor pengirim sebelum menyalakan rekap")
	}
	seen := map[store.Account]bool{{Server: cfg.Server, Session: cfg.Session}: true}
	backups := []store.Account{}
	for _, b := range cfg.Backups {
		acc, err := a.LeadAccount(b.Server, b.Session)
		if err != nil {
			return cfg, err
		}
		k := store.Account{Server: acc[0], Session: acc[1]}
		if k.Session == "" || seen[k] {
			continue
		}
		seen[k] = true
		backups = append(backups, k)
	}
	cfg.Backups = backups
	return cfg, a.Store.SetSetting(ctx, recapKey, cfg)
}

// ---- Isi rekap ----

// RecapNumber: hasil satu nomor pengirim pada satu hari WIB.
type RecapNumber struct {
	Server  string `json:"server"`
	Session string `json:"session"`
	Phone   string `json:"phone,omitempty"`
	Status  string `json:"status,omitempty"`
	Sent    int    `json:"terkirim"`
	Failed  int    `json:"gagal"`
	Replies int    `json:"balasan"`
	Stop    int    `json:"stop"`
}

// RecapFollowup: satu leads yang masih terbuka.
type RecapFollowup struct {
	ID      int64  `json:"id"`
	Name    string `json:"nama,omitempty"`
	Phone   string `json:"nomor"`
	Status  string `json:"status"`
	Server  string `json:"server,omitempty"`
	Session string `json:"session,omitempty"`
	LastAt  string `json:"tanggal_terakhir,omitempty"`
	Topic   string `json:"topik,omitempty"`
	// LastFrom: "leads" = menunggu balasan kita, "kita" = menunggu mereka.
	LastFrom string `json:"pesan_terakhir_dari,omitempty"`
}

type Recap struct {
	At      string        `json:"at"`
	Day     string        `json:"day"`
	Numbers []RecapNumber `json:"numbers"`
	Total   struct {
		Sent     int `json:"terkirim"`
		Failed   int `json:"gagal"`
		Replies  int `json:"balasan"`
		Repliers int `json:"leads_membalas"`
		Stop     int `json:"stop"`
		Minat    int `json:"minat"`
		NoMinat  int `json:"tidak_minat"`
	} `json:"total"`
	Queued    int             `json:"antrian"`
	AutoSend  bool            `json:"auto_kirim"`
	Followups []RecapFollowup `json:"follow_up"`
	Warnings  []string        `json:"warnings,omitempty"`
}

// recapPhones: nomor HP tiap sesi. Disimpan supaya sesi yang sedang mati (WAHA
// tidak memberi nomornya) tetap tampil dengan nomornya.
func (a *App) recapPhones(ctx context.Context, accounts []Account) (map[string]string, error) {
	phones := map[string]string{}
	if _, err := a.Store.GetSetting(ctx, recapPhoneKey, &phones); err != nil {
		return nil, err
	}
	changed := false
	for _, acc := range accounts {
		k := acc.Server + "/" + acc.Session
		if acc.Phone != "" && phones[k] != acc.Phone {
			phones[k], changed = acc.Phone, true
		}
	}
	if changed {
		return phones, a.Store.SetSetting(ctx, recapPhoneKey, phones)
	}
	return phones, nil
}

// Recap menyusun rekap. day kosong = hari ini. Daftar follow up, antrian, dan
// status auto kirim selalu keadaan sekarang, juga untuk tanggal yang lalu.
func (a *App) Recap(ctx context.Context, day string) (*Recap, error) {
	now := a.now()
	if day == "" {
		day = store.Day(now)
	}
	today, err := a.Store.StatsDay(ctx, day, store.StatsFilter{})
	if err != nil {
		return nil, err
	}
	perNumber, err := a.Store.StatsNumbers(ctx, day)
	if err != nil {
		return nil, err
	}
	stops, stopTotal, err := a.Store.StopCounts(ctx, day)
	if err != nil {
		return nil, err
	}
	auto, err := a.AutoSend(ctx)
	if err != nil {
		return nil, err
	}
	r := &Recap{At: now.In(WIB).Format(time.RFC3339), Day: day, Numbers: []RecapNumber{}, Followups: []RecapFollowup{}}
	r.Total.Sent = today.SentAuto + today.SentManual
	r.Total.Failed = today.FailedAuto
	r.Total.Replies, r.Total.Repliers = today.Replies, today.Repliers
	r.Total.Stop, r.Total.Minat, r.Total.NoMinat = stopTotal, today.Minat, today.TidakMinat
	r.AutoSend = auto.Enabled
	if r.Queued, err = a.Store.CountQueued(ctx); err != nil {
		return nil, err
	}

	accounts := a.Accounts(ctx)
	for _, acc := range accounts {
		if acc.Error != "" {
			r.Warnings = append(r.Warnings, fmt.Sprintf("server %s tidak bisa dihubungi", acc.Server))
		}
	}
	phones, err := a.recapPhones(ctx, accounts)
	if err != nil {
		return nil, err
	}

	// Baris per sesi: nomor auto kirim, nomor yang webhook-nya terpasang (nomor
	// leads), dan nomor yang ada aktivitas hari itu. Sesi aplikasi lain tidak ikut.
	rows := map[store.Account]*RecapNumber{}
	row := func(server, session string) *RecapNumber {
		k := store.Account{Server: server, Session: session}
		if rows[k] == nil {
			rows[k] = &RecapNumber{Server: server, Session: session}
		}
		return rows[k]
	}
	for _, n := range auto.Numbers {
		row(n.Server, n.Session)
	}
	for _, acc := range accounts {
		if acc.Session != "" && (acc.Webhook == WebhookOn || acc.Webhook == WebhookOutdated) {
			row(acc.Server, acc.Session)
		}
	}
	for _, n := range perNumber {
		x := row(n.Server, n.Session)
		x.Sent, x.Failed, x.Replies = n.Sent, n.Failed, n.Replies
	}
	for k, n := range stops {
		row(k.Server, k.Session).Stop = n
	}
	for k, x := range rows {
		x.Phone = phones[k.Server+"/"+k.Session]
		for _, acc := range accounts {
			if acc.Server == k.Server && acc.Session == k.Session {
				x.Status = acc.Status
			}
		}
		r.Numbers = append(r.Numbers, *x)
	}
	sort.Slice(r.Numbers, func(i, j int) bool {
		if r.Numbers[i].Session != r.Numbers[j].Session {
			return r.Numbers[i].Session < r.Numbers[j].Session
		}
		return r.Numbers[i].Server < r.Numbers[j].Server
	})

	ours := map[string]bool{}
	for _, p := range phones {
		ours[p] = true
	}
	open, err := a.Store.OpenLeads(ctx, store.Day(now))
	if err != nil {
		return nil, err
	}
	for _, l := range open {
		if ours[l.Phone] { // nomor kita sendiri yang saling chat bukan leads
			continue
		}
		f := RecapFollowup{ID: l.ID, Name: oneLine(l.Name, 60), Phone: l.Phone, Status: l.Status,
			Server: l.WAServer, Session: l.WASession, Topic: oneLine(l.LastBody, 90)}
		if at := max(l.LastInboundAt, l.LastOutboundAt); at > 0 {
			f.LastAt = time.Unix(at, 0).In(WIB).Format(time.RFC3339)
			f.LastFrom = "leads"
			if l.LastOutboundAt > l.LastInboundAt {
				f.LastFrom = "kita"
			}
		}
		if l.LastBody != "" {
			if f.Topic == "" {
				f.Topic = "[media]"
			}
			f.LastFrom = "leads"
			if l.LastFromMe {
				f.LastFrom = "kita"
			}
		}
		r.Followups = append(r.Followups, f)
	}
	return r, nil
}

// oneLine merapikan teks dari luar jadi satu baris pendek tanpa tanda format
// WhatsApp, supaya isi chat kontak tidak merusak susunan rekap.
func oneLine(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune("*_~`", r):
			return -1
		case unicode.IsControl(r):
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if runes := []rune(s); len(runes) > limit {
		return strings.TrimSpace(string(runes[:limit])) + "…"
	}
	return s
}

var (
	hariID  = []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	bulanID = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
)

func tanggal(t time.Time) string {
	return fmt.Sprintf("%d %s", t.Day(), bulanID[t.Month()-1])
}

// Text menyusun pesan WhatsApp.
func (r *Recap) Text() string {
	at, _ := time.Parse(time.RFC3339, r.At)
	at = at.In(WIB)
	servers := map[string]bool{}
	for _, n := range r.Numbers {
		servers[n.Server] = true
	}
	name := func(server, session string) string {
		if len(servers) > 1 {
			return server + "/" + session
		}
		return session
	}

	var b strings.Builder
	fmt.Fprintf(&b, "*Rekap Leads — %s, %s %d %02d:%02d WIB*\n", hariID[at.Weekday()], tanggal(at), at.Year(), at.Hour(), at.Minute())
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "⚠️ %s\n", w)
	}
	b.WriteString("\n*Per nomor (hari ini)*\n")
	for _, n := range r.Numbers {
		num := n.Phone
		if num == "" {
			num = "nomor belum diketahui"
		}
		state := ""
		if n.Status != "" && n.Status != "WORKING" {
			state = " ⚠️" + n.Status
		}
		fmt.Fprintf(&b, "• %s (%s)%s: terkirim %d, gagal %d, balasan %d, STOP %d\n",
			name(n.Server, n.Session), num, state, n.Sent, n.Failed, n.Replies, n.Stop)
	}
	if len(r.Numbers) == 0 {
		b.WriteString("• belum ada nomor\n")
	}
	t := r.Total
	fmt.Fprintf(&b, "\n*Total hari ini*\nTerkirim %d · Gagal %d · Balasan %d (dari %d leads) · STOP %d\n",
		t.Sent, t.Failed, t.Replies, t.Repliers, t.Stop)
	auto := "mati"
	if r.AutoSend {
		auto = "nyala"
	}
	fmt.Fprintf(&b, "Minat %d · Tidak minat %d\nAntrian %d · Auto kirim %s\n", t.Minat, t.NoMinat, r.Queued, auto)

	fmt.Fprintf(&b, "\n*Perlu di-follow up (%d)*\n", len(r.Followups))
	if len(r.Followups) == 0 {
		b.WriteString("Tidak ada leads terbuka.\n")
	}
	for i, f := range r.Followups {
		who := f.Name
		if who == "" {
			who = "(tanpa nama)"
		}
		via := "belum dipegang"
		if f.Session != "" {
			via = "via " + name(f.Server, f.Session)
		}
		last := "belum ada chat"
		if t, err := time.Parse(time.RFC3339, f.LastAt); err == nil {
			t = t.In(WIB)
			last = fmt.Sprintf("%s %02d:%02d", tanggal(t), t.Hour(), t.Minute())
		}
		fmt.Fprintf(&b, "%d. %s — %s\n   %s · %s", i+1, who, f.Phone, via, last)
		if f.Topic != "" {
			from := "Leads"
			if f.LastFrom == "kita" {
				from = "Kita"
			}
			fmt.Fprintf(&b, " · %s: \"%s\"", from, f.Topic)
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// splitMessage memecah pesan panjang di pergantian baris.
func splitMessage(s string, limit int) []string {
	var out []string
	for len(s) > limit {
		cut := strings.LastIndex(s[:limit], "\n")
		if cut <= 0 {
			cut = limit
		}
		out = append(out, s[:cut])
		s = strings.TrimPrefix(s[cut:], "\n")
	}
	return append(out, s)
}

// ---- Jadwal & kirim ----

type recapState struct {
	Slot  string `json:"slot"`
	Tries int    `json:"tries"`
	Last  int64  `json:"last"`
	Done  bool   `json:"done"`
}

// RunRecap memeriksa jadwal tiap menit sampai ctx selesai.
func (a *App) RunRecap(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.RecapTick(ctx)
		}
	}
}

// RecapTick mengirim rekap kalau jam ini (WIB) belum dikirim. Mengembalikan
// true kalau ada yang terkirim. Hanya dipanggil dari satu goroutine.
func (a *App) RecapTick(ctx context.Context) bool {
	cfg, err := a.RecapConfig(ctx)
	if err != nil {
		slog.Warn("rekap: baca pengaturan", "error", err)
		return false
	}
	now := a.now().In(WIB)
	if !cfg.Enabled || now.Hour() < cfg.StartHour || now.Hour() >= cfg.EndHour {
		return false
	}
	slot := now.Format("2006-01-02 15")
	var st recapState
	if _, err := a.Store.GetSetting(ctx, recapStateKey, &st); err != nil {
		slog.Warn("rekap: baca jadwal", "error", err)
		return false
	}
	if st.Slot != slot {
		st = recapState{Slot: slot}
	}
	if st.Done || st.Tries >= recapMaxTries || (st.Tries > 0 && now.Sub(time.Unix(st.Last, 0)) < recapRetryGap) {
		return false
	}
	// Dicatat sebelum mengirim: restart di tengah jalan tidak membuat rekap dobel.
	st.Tries, st.Last, st.Done = st.Tries+1, now.Unix(), true
	if err := a.Store.SetSetting(ctx, recapStateKey, st); err != nil {
		slog.Warn("rekap: simpan jadwal", "error", err)
		return false
	}
	sent, retry := a.sendRecap(ctx, cfg, slot)
	if retry {
		st.Done = false
		if err := a.Store.SetSetting(ctx, recapStateKey, st); err != nil {
			slog.Warn("rekap: simpan jadwal", "error", err)
		}
	}
	return sent
}

// sendRecap mencoba nomor utama lalu cadangan. retry=true kalau pasti tidak ada
// yang terkirim, jadi aman dicoba lagi.
func (a *App) sendRecap(ctx context.Context, cfg RecapConfig, slot string) (sent, retry bool) {
	log := func(acc store.Account, ok bool, errText, text string) {
		l := store.RecapLog{Slot: slot, Server: acc.Server, Session: acc.Session, ChatID: cfg.ChatID, OK: ok, Error: errText, Text: text}
		if err := a.Store.LogRecap(ctx, l, a.now()); err != nil {
			slog.Warn("rekap: gagal mencatat log", "error", err)
		}
		slog.Info("rekap leads", "nomor", acc.Server+"/"+acc.Session, "ok", ok, "error", errText)
	}
	r, err := a.Recap(ctx, "")
	if err != nil {
		log(store.Account{}, false, "gagal menyusun rekap: "+err.Error(), "")
		return false, true
	}
	parts := splitMessage(r.Text(), recapMaxLen)
	done := 0 // bagian yang sudah terkirim; cadangan melanjutkan, tidak mengulang
	unreachable := map[string]bool{}
	for _, acc := range append([]store.Account{{Server: cfg.Server, Session: cfg.Session}}, cfg.Backups...) {
		server, c, err := a.Client(acc.Server)
		if err != nil {
			log(acc, false, err.Error(), "")
			continue
		}
		acc.Server = server
		if unreachable[server] {
			continue
		}
		s, err := c.GetSession(ctx, acc.Session)
		if err != nil {
			log(acc, false, "cek sesi: "+err.Error(), "")
			continue
		}
		if s.Status != "WORKING" {
			log(acc, false, "sesi tidak aktif: "+s.Status, "")
			continue
		}
		for done < len(parts) {
			if _, err = c.SendText(ctx, acc.Session, cfg.ChatID, parts[done]); err != nil {
				break
			}
			log(acc, true, "", parts[done])
			done++
		}
		if done == len(parts) {
			return true, false
		}
		log(acc, false, "gagal kirim: "+err.Error(), parts[done])
		var apiErr *waha.APIError
		if !errors.As(err, &apiErr) {
			// Koneksi putus/timeout: pesan bisa saja sudah sampai. Jangan kirim
			// ulang lewat server yang sama, supaya grup tidak dapat dobel.
			unreachable[server] = true
		}
	}
	return done > 0, done == 0 && len(unreachable) == 0
}
