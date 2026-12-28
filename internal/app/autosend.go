package app

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

// WIB: jam aktif auto kirim dan statistik harian memakai waktu Indonesia Barat.
var WIB = store.WIB

// SetClock mengganti sumber waktu (untuk tes).
func (a *App) SetClock(now func() time.Time) { a.now = now }

// ---- Template ----

var (
	multiSpace = regexp.MustCompile(`[ \t]{2,}`)
	spaceComma = regexp.MustCompile(` +([,.!?])`)
)

// RenderTemplate mengisi {nama}, {kategori}, {alamat}, {nomor} dari data leads.
// Isian kosong dihapus beserta spasi berlebihnya ("Halo Kak {nama}," → "Halo Kak,").
func RenderTemplate(body string, l *store.Lead) string {
	r := strings.NewReplacer("{nama}", l.Name, "{kategori}", l.Category, "{alamat}", l.Address, "{nomor}", l.Phone)
	out := r.Replace(body)
	lines := strings.Split(out, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimRight(spaceComma.ReplaceAllString(multiSpace.ReplaceAllString(ln, " "), "$1"), " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// ApplyDrafts mengisi pesan auto kirim di calon leads: dari template
// (diisi per leads) atau teks yang sama. Mengembalikan jumlah leads yang diisi.
func (a *App) ApplyDrafts(ctx context.Context, templateID int64, text string, t store.DraftTarget) (int, error) {
	body := strings.TrimSpace(text)
	if templateID > 0 {
		tpl, err := a.Store.GetTemplate(ctx, templateID)
		if err != nil {
			return 0, fmt.Errorf("template: %w", err)
		}
		body = tpl.Body
	}
	if body == "" {
		return 0, errors.New("pilih template atau isi teks pesan")
	}
	leads, err := a.Store.QueueCandidates(ctx, t)
	if err != nil {
		return 0, err
	}
	drafts := make(map[int64]string, len(leads))
	for i := range leads {
		if d := RenderTemplate(body, &leads[i]); d != "" {
			drafts[leads[i].ID] = d
		}
	}
	return a.Store.SetDrafts(ctx, drafts)
}

// ---- Pengaturan auto kirim ----

// AutoSendNumber: satu nomor pengirim. Jeda dan jam aktifnya boleh diatur
// sendiri; field yang dibiarkan kosong (0 / null) mengikuti pengaturan umum di
// AutoSendConfig. Dengan begitu konfigurasi lama yang cuma berisi server &
// sesi tetap terbaca apa adanya, tanpa perlu migrasi.
type AutoSendNumber struct {
	store.Account
	IntervalMinutes    int  `json:"interval_minutes,omitempty"`
	IntervalMaxMinutes int  `json:"interval_max_minutes,omitempty"`
	StartHour          *int `json:"start_hour,omitempty"`
	EndHour            *int `json:"end_hour,omitempty"`
}

// NumberPlan: pengaturan efektif sebuah nomor setelah digabung dengan
// pengaturan umum. Inilah yang dipakai worker dan ditampilkan di dashboard.
type NumberPlan struct {
	store.Account
	IntervalMinutes    int `json:"interval_minutes"`
	IntervalMaxMinutes int `json:"interval_max_minutes"`
	StartHour          int `json:"start_hour"`
	EndHour            int `json:"end_hour"`
	// Custom: nomor ini mengatur sendiri, tidak sekadar ikut pengaturan umum.
	Custom bool `json:"custom"`
}

type AutoSendConfig struct {
	Enabled bool             `json:"enabled"`
	Numbers []AutoSendNumber `json:"numbers"`
	// Pengaturan umum, dipakai nomor yang tidak mengatur sendiri.
	// Jeda minimal antarpesan per nomor, menit (minimal 60).
	IntervalMinutes int `json:"interval_minutes"`
	// Jeda maksimal, menit. Kalau lebih besar dari IntervalMinutes, jeda tiap
	// kiriman diacak di rentang itu supaya jaraknya tidak selalu sama.
	// 0 atau <= IntervalMinutes berarti jeda tetap.
	IntervalMaxMinutes int `json:"interval_max_minutes"`
	// Jam aktif WIB: mulai <= jam < selesai.
	StartHour int `json:"start_hour"`
	EndHour   int `json:"end_hour"`
}

// Plan menggabungkan pengaturan sebuah nomor dengan pengaturan umum.
func (cfg AutoSendConfig) Plan(n AutoSendNumber) NumberPlan {
	p := NumberPlan{Account: n.Account,
		IntervalMinutes: cfg.IntervalMinutes, IntervalMaxMinutes: cfg.IntervalMaxMinutes,
		StartHour: cfg.StartHour, EndHour: cfg.EndHour}
	if n.IntervalMinutes > 0 {
		p.IntervalMinutes, p.Custom = n.IntervalMinutes, true
		// Jeda maks umum bisa jadi lebih kecil dari jeda min nomor ini;
		// biarkan jadi jeda tetap sampai nomornya mengisi maksnya sendiri.
		if p.IntervalMaxMinutes < p.IntervalMinutes {
			p.IntervalMaxMinutes = 0
		}
	}
	if n.IntervalMaxMinutes > 0 {
		p.IntervalMaxMinutes, p.Custom = n.IntervalMaxMinutes, true
	}
	if n.StartHour != nil {
		p.StartHour, p.Custom = *n.StartHour, true
	}
	if n.EndHour != nil {
		p.EndHour, p.Custom = *n.EndHour, true
	}
	return p
}

// Plans: pengaturan efektif semua nomor pengirim.
func (cfg AutoSendConfig) Plans() []NumberPlan {
	out := make([]NumberPlan, 0, len(cfg.Numbers))
	for _, n := range cfg.Numbers {
		out = append(out, cfg.Plan(n))
	}
	return out
}

const autoSendKey = "autosend"

func defaultAutoSend() AutoSendConfig {
	return AutoSendConfig{Numbers: []AutoSendNumber{}, IntervalMinutes: 60, IntervalMaxMinutes: 90, StartHour: 8, EndHour: 20}
}

func (a *App) AutoSend(ctx context.Context) (AutoSendConfig, error) {
	cfg := defaultAutoSend()
	_, err := a.Store.GetSetting(ctx, autoSendKey, &cfg)
	if cfg.Numbers == nil {
		cfg.Numbers = []AutoSendNumber{}
	}
	return cfg, err
}

// checkInterval memeriksa sepasang jeda. Dipakai untuk pengaturan umum dan
// untuk tiap nomor, supaya aturannya persis sama di kedua tempat.
func checkInterval(min, max int, what string) error {
	if min != 0 && min < 60 {
		return fmt.Errorf("jeda %s minimal 60 menit", what)
	}
	if max != 0 {
		if max > 1440 {
			return fmt.Errorf("jeda maksimal %s paling lama 1440 menit (24 jam)", what)
		}
		if min != 0 && max < min {
			return fmt.Errorf("jeda maksimal %s tidak boleh lebih kecil dari jeda minimalnya", what)
		}
	}
	return nil
}

func checkHours(start, end int, what string) error {
	if start < 0 || end > 24 || start >= end {
		return fmt.Errorf("jam aktif %s tidak valid (mulai harus lebih kecil dari selesai, 0-24)", what)
	}
	return nil
}

func (a *App) SetAutoSend(ctx context.Context, cfg AutoSendConfig) (AutoSendConfig, error) {
	if cfg.IntervalMinutes < 60 {
		return cfg, errors.New("jeda per nomor minimal 60 menit")
	}
	if err := checkInterval(cfg.IntervalMinutes, cfg.IntervalMaxMinutes, "umum"); err != nil {
		return cfg, err
	}
	if err := checkHours(cfg.StartHour, cfg.EndHour, "umum"); err != nil {
		return cfg, err
	}
	seen := map[store.Account]bool{}
	nums := []AutoSendNumber{}
	for _, n := range cfg.Numbers {
		acc, err := a.LeadAccount(n.Server, n.Session)
		if err != nil {
			return cfg, err
		}
		if acc[1] == "" {
			continue
		}
		k := store.Account{Server: acc[0], Session: acc[1]}
		if seen[k] {
			continue
		}
		seen[k] = true
		n.Account = k
		if err := checkInterval(n.IntervalMinutes, n.IntervalMaxMinutes, "nomor "+k.Session); err != nil {
			return cfg, err
		}
		// Jam aktif per nomor: kalau salah satu diisi, pasangannya diambil
		// dari pengaturan umum lalu dicek sebagai satu kesatuan.
		if n.StartHour != nil || n.EndHour != nil {
			p := cfg.Plan(n)
			if err := checkHours(p.StartHour, p.EndHour, "nomor "+k.Session); err != nil {
				return cfg, err
			}
		}
		nums = append(nums, n)
	}
	cfg.Numbers = nums
	if cfg.Enabled && len(nums) == 0 {
		return cfg, errors.New("pilih minimal satu nomor pengirim sebelum menyalakan auto kirim")
	}
	return cfg, a.Store.SetSetting(ctx, autoSendKey, cfg)
}

// AssignLeads memindahkan banyak leads ke satu nomor WA; server & sesi kosong
// melepaskan kepemilikannya.
func (a *App) AssignLeads(ctx context.Context, ids []int64, server, session string) (int, error) {
	acc, err := a.LeadAccount(server, session)
	if err != nil {
		return 0, err
	}
	return a.Store.AssignAccount(ctx, ids, store.Account{Server: acc[0], Session: acc[1]})
}

// ---- Status & log ----

type AutoEvent struct {
	At      string `json:"at"`
	Server  string `json:"server"`
	Session string `json:"session"`
	LeadID  int64  `json:"lead_id,omitempty"`
	Name    string `json:"name,omitempty"`
	Phone   string `json:"phone,omitempty"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type AutoNumberState struct {
	Server  string `json:"server"`
	Session string `json:"session"`
	// Plan: jeda & jam aktif yang benar-benar dipakai nomor ini.
	Plan    NumberPlan `json:"plan"`
	InHours bool       `json:"in_hours"`

	LastSent string `json:"last_sent,omitempty"`
	NextAt   string `json:"next_at"`
}

type AutoSendStatus struct {
	Config AutoSendConfig    `json:"config"`
	Active bool              `json:"active"` // menyala dan sedang di jam aktif
	Queued int               `json:"queued"`
	Now    string            `json:"now"`
	Number []AutoNumberState `json:"numbers"`
	Events []AutoEvent       `json:"events"`
}

// logAuto menyimpan kejadian auto kirim: di memori untuk ditampilkan langsung,
// dan di database supaya statistik harian tetap ada setelah server restart.
func (a *App) logAuto(ctx context.Context, e AutoEvent) {
	e.At = a.now().In(WIB).Format(time.RFC3339)
	a.autoMu.Lock()
	a.autoEvents = append([]AutoEvent{e}, a.autoEvents...)
	if len(a.autoEvents) > 30 {
		a.autoEvents = a.autoEvents[:30]
	}
	a.autoMu.Unlock()
	a.logSend(ctx, store.Event{Source: store.SourceAuto, OK: e.OK, LeadID: e.LeadID,
		Server: e.Server, Session: e.Session, Detail: e.Message})
	slog.Info("auto kirim", "nomor", e.Server+"/"+e.Session, "leads", e.LeadID, "ok", e.OK, "pesan", e.Message)
}

// interval efektif: pengaturan, tapi tidak lebih cepat dari jeda kontak dingin.
func (a *App) autoInterval(minutes int) time.Duration {
	d := time.Duration(minutes) * time.Minute
	if a.Cfg.ColdSendInterval.Duration > d {
		d = a.Cfg.ColdSendInterval.Duration
	}
	return d
}

// autoGap: jeda yang harus dilewati sebuah nomor sebelum boleh mengirim lagi.
// Diacak dalam rentang [min, maks] karena jarak yang presisi 60 menit terus
// menerus adalah pola yang gampang dikenali sebagai bot. Angka acaknya
// diturunkan dari nomor + waktu kirim terakhir, bukan diundi tiap kali
// dipanggil: selama kiriman terakhirnya belum berubah nilainya tetap, jadi
// jadwal "boleh kirim lagi" di dashboard tidak loncat-loncat tiap menit, dan
// jeda yang benar-benar terpakai tidak bias ke batas bawah.
func (a *App) autoGap(p NumberPlan, last time.Time) time.Duration {
	lo := a.autoInterval(p.IntervalMinutes)
	hi := time.Duration(p.IntervalMaxMinutes) * time.Minute
	if hi <= lo || last.IsZero() {
		return lo
	}
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%s|%d", p.Server, p.Session, last.Unix())
	spread := int64(hi-lo)/int64(time.Minute) + 1
	return lo + time.Duration(int64(h.Sum64()%uint64(spread)))*time.Minute
}

// avgGap: jeda rata-rata, dipakai untuk memperkirakan kapasitas per hari
// sekarang jedanya tidak lagi satu angka tetap.
func (a *App) avgGap(p NumberPlan) time.Duration {
	lo := a.autoInterval(p.IntervalMinutes)
	hi := time.Duration(p.IntervalMaxMinutes) * time.Minute
	if hi <= lo {
		return lo
	}
	return (lo + hi) / 2
}

// inHours: jam aktif sebuah nomor.
func inHours(p NumberPlan, t time.Time) bool {
	h := t.In(WIB).Hour()
	return h >= p.StartHour && h < p.EndHour
}

// anyInHours: ada nomor yang sedang di jam aktifnya. Dipakai untuk lampu
// "Berjalan" di dashboard, karena tiap nomor kini punya jamnya sendiri.
func anyInHours(cfg AutoSendConfig, t time.Time) bool {
	for _, p := range cfg.Plans() {
		if inHours(p, t) {
			return true
		}
	}
	return false
}

func (a *App) AutoSendStatus(ctx context.Context) (*AutoSendStatus, error) {
	cfg, err := a.AutoSend(ctx)
	if err != nil {
		return nil, err
	}
	q, err := a.Store.CountQueued(ctx)
	if err != nil {
		return nil, err
	}
	now := a.now()
	st := &AutoSendStatus{Config: cfg, Active: cfg.Enabled && anyInHours(cfg, now), Queued: q,
		Now: now.In(WIB).Format(time.RFC3339), Number: []AutoNumberState{}}
	for _, p := range cfg.Plans() {
		last, err := a.Store.LastColdSend(ctx, p.Server, p.Session)
		if err != nil {
			return nil, err
		}
		ns := AutoNumberState{Server: p.Server, Session: p.Session, Plan: p,
			InHours: inHours(p, now), NextAt: now.In(WIB).Format(time.RFC3339)}
		if !last.IsZero() {
			ns.LastSent = last.In(WIB).Format(time.RFC3339)
			if next := last.Add(a.autoGap(p, last)); next.After(now) {
				ns.NextAt = next.In(WIB).Format(time.RFC3339)
			}
		}
		st.Number = append(st.Number, ns)
	}
	a.autoMu.Lock()
	st.Events = append([]AutoEvent{}, a.autoEvents...)
	a.autoMu.Unlock()
	return st, nil
}

// ---- Worker ----

// KeepEvents: riwayat statistik disimpan selama ini, lalu dibuang supaya
// database tidak tumbuh tanpa batas.
const KeepEvents = 120

// RunAutoSend memeriksa antrian tiap menit sampai ctx selesai, dan sekali
// sehari membuang riwayat statistik yang sudah terlalu tua.
func (a *App) RunAutoSend(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	purged := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if day := store.Day(a.now()); day != purged {
				purged = day
				if n, err := a.Store.PurgeEvents(ctx, a.now(), KeepEvents); err != nil {
					slog.Warn("gagal membersihkan riwayat statistik", "error", err)
				} else if n > 0 {
					slog.Info("riwayat statistik lama dibuang", "baris", n, "simpan_hari", KeepEvents)
				}
			}
			a.AutoSendTick(ctx)
		}
	}
}

// AutoSendTick: satu putaran. Setiap nomor terpilih yang jedanya sudah lewat
// mengirim satu pesan ke leads antrian berikutnya. Mengembalikan jumlah terkirim.
func (a *App) AutoSendTick(ctx context.Context) int {
	if !a.autoRun.TryLock() {
		return 0 // putaran sebelumnya masih jalan
	}
	defer a.autoRun.Unlock()
	cfg, err := a.AutoSend(ctx)
	if err != nil || !cfg.Enabled || len(cfg.Numbers) == 0 {
		return 0
	}
	plans := cfg.Plans()
	// Rotasi: nomor pertama bergeser tiap putaran supaya antrian terbagi rata.
	a.autoMu.Lock()
	start := a.autoRotor % len(plans)
	a.autoRotor++
	a.autoMu.Unlock()

	sent := 0
	for i := range plans {
		p := plans[(start+i)%len(plans)]
		// Jam aktif dicek per nomor: tiap nomor punya jamnya sendiri.
		if !inHours(p, a.now()) {
			continue
		}
		last, err := a.Store.LastColdSend(ctx, p.Server, p.Session)
		if err != nil || (!last.IsZero() && a.now().Sub(last) < a.autoGap(p, last)) {
			continue
		}
		if a.autoSendOne(ctx, p.Account) {
			sent++
		}
	}
	return sent
}

// autoSendOne mengirim ke satu leads dari satu nomor. Leads yang nomornya tidak
// ada di WhatsApp ditandai dan dilewati (dicoba sampai 5 leads per putaran).
func (a *App) autoSendOne(ctx context.Context, n store.Account) bool {
	var skip []int64
	for try := 0; try < 5; try++ {
		l, err := a.Store.NextQueued(ctx, n.Server, n.Session, skip)
		if errors.Is(err, store.ErrNotFound) {
			return false
		}
		if err != nil {
			a.logAuto(ctx, AutoEvent{Server: n.Server, Session: n.Session, Message: err.Error()})
			return false
		}
		ev := AutoEvent{Server: n.Server, Session: n.Session, LeadID: l.ID, Name: l.Name, Phone: l.Phone}
		prev, err := a.PrepareSend(ctx, n.Server, n.Session, l.Phone, l.Draft)
		if err != nil {
			msg := err.Error()
			if strings.Contains(msg, "tidak terdaftar di WhatsApp") || strings.Contains(msg, "nomor tidak valid") {
				_ = a.Store.SetWACheck(ctx, l.Phone, "invalid", a.now())
				_ = a.Store.SetAutoError(ctx, l.ID, msg)
				ev.Message = "dilewati: " + msg
				a.logAuto(ctx, ev)
				skip = append(skip, l.ID)
				continue
			}
			// Masalah di nomor/server (sesi mati, jeda, jaringan): coba lagi putaran berikutnya.
			ev.Message = "ditunda: " + msg
			a.logAuto(ctx, ev)
			return false
		}
		_ = a.Store.SetWACheck(ctx, l.Phone, "ok", a.now())
		a.markAutoSend(prev.ConfirmCode)
		msg, _, err := a.ConfirmSend(ctx, prev.ConfirmCode)
		if err != nil && msg == nil {
			ev.Message = "gagal kirim: " + err.Error()
			var maybe *maybeSentError
			if errors.As(err, &maybe) {
				ev.Message = "hasil kirim tidak pasti: " + err.Error()
				a.holdUncertain(ctx, l.ID, prev)
			}
			a.logAuto(ctx, ev)
			return false
		}
		if err := a.Store.MarkAutoSent(ctx, l.ID, prev.Server, prev.Session, a.now()); err != nil {
			ev.Message = "terkirim, tapi gagal dicatat: " + err.Error()
		} else {
			ev.Message = "terkirim"
		}
		ev.OK = true
		a.logAuto(ctx, ev)
		return true
	}
	return false
}

// uncertainNote tampil di panel leads sebagai alasan auto kirim melewatinya.
const uncertainNote = "Hasil kirim tidak pasti, pesan mungkin sudah sampai. Cek dulu chatnya; kalau belum terkirim, simpan ulang pesannya untuk mengantre lagi."

// holdUncertain menahan leads yang pesannya mungkin sudah terkirim supaya tidak
// dikirimi dobel, dan memakai jatah jeda nomornya. Leads dipasangkan ke nomor
// itu supaya chatnya bisa dicek dari panel leads.
func (a *App) holdUncertain(ctx context.Context, leadID int64, prev *SendPreview) {
	// Tetap dicatat walau kiriman terputus karena server dimatikan.
	ctx = context.WithoutCancel(ctx)
	_, err := a.Store.AssignAccount(ctx, []int64{leadID}, store.Account{Server: prev.Server, Session: prev.Session})
	err = errors.Join(err,
		a.Store.SetAutoError(ctx, leadID, uncertainNote),
		a.Store.RecordSend(ctx, prev.Server, prev.Session, prev.To, true, a.now()))
	if err != nil {
		slog.Error("gagal menahan leads yang hasil kirimnya tidak pasti", "leads", leadID, "error", err)
	}
}

// ImportLeads: impor dari CSV. Kolom template diganti isi template tersimpan
// (kalau kolom pesan kosong), lalu pesan diisi per leads ({nama} dst.).
// Pesan hanya disimpan untuk leads baru atau calon leads yang pesannya kosong.
func (a *App) ImportLeads(ctx context.Context, leads []store.Lead) (store.ImportResult, []string, error) {
	tpls, err := a.Store.ListTemplates(ctx)
	if err != nil {
		return store.ImportResult{}, nil, err
	}
	byName := map[string]string{}
	for _, t := range tpls {
		byName[strings.ToLower(t.Name)] = t.Body
	}
	var warn []string
	missing := map[string]bool{}
	for i := range leads {
		l := &leads[i]
		if l.Draft == "" && l.TemplateName != "" {
			body, ok := byName[strings.ToLower(strings.TrimSpace(l.TemplateName))]
			if !ok {
				if !missing[l.TemplateName] {
					missing[l.TemplateName] = true
					warn = append(warn, fmt.Sprintf("template %q tidak ditemukan; pesan untuk leads dengan template ini dikosongkan", l.TemplateName))
				}
				continue
			}
			l.Draft = body
		}
		if l.Draft != "" {
			l.Draft = RenderTemplate(l.Draft, l)
		}
	}
	res, err := a.Store.ImportLeads(ctx, leads)
	return res, warn, err
}
