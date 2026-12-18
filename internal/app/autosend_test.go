package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/config"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Jeda antarpesan diacak dalam rentang supaya pola kirimnya tidak seperti
// metronom. Tapi acaknya harus tetap untuk kiriman terakhir yang sama, supaya
// jadwal "boleh kirim lagi" di dashboard tidak berubah tiap menit dan jeda
// yang terpakai tidak bias ke batas bawah.
func TestAutoGapAcakTapiTetap(t *testing.T) {
	a := &App{Cfg: &config.Config{}}
	n := NumberPlan{Account: store.Account{Server: "vps1", Session: "nomor1"}, IntervalMinutes: 60, IntervalMaxMinutes: 90}
	base := time.Date(2026, 12, 18, 8, 0, 0, 0, WIB)

	// Tetap: dipanggil berkali-kali untuk kiriman terakhir yang sama.
	first := a.autoGap(n, base)
	for i := 0; i < 50; i++ {
		if got := a.autoGap(n, base); got != first {
			t.Fatalf("jeda harus tetap untuk kiriman terakhir yang sama: %v lalu %v", first, got)
		}
	}

	// Selalu di dalam rentang, dan benar-benar beragam.
	seen := map[time.Duration]int{}
	for i := 0; i < 400; i++ {
		g := a.autoGap(n, base.Add(time.Duration(i)*time.Minute))
		if g < 60*time.Minute || g > 90*time.Minute {
			t.Fatalf("jeda di luar rentang 60-90 menit: %v", g)
		}
		seen[g]++
	}
	if len(seen) < 20 {
		t.Fatalf("jeda kurang beragam, cuma %d nilai berbeda dari rentang 31 menit", len(seen))
	}

	// Nomor berbeda tidak kompak mengirim di menit yang sama.
	other := NumberPlan{Account: store.Account{Server: "vps1", Session: "nomor2"}, IntervalMinutes: 60, IntervalMaxMinutes: 90}
	sama := 0
	for i := 0; i < 100; i++ {
		at := base.Add(time.Duration(i) * time.Minute)
		if a.autoGap(n, at) == a.autoGap(other, at) {
			sama++
		}
	}
	if sama > 30 {
		t.Fatalf("dua nomor terlalu sering berjeda sama persis: %d dari 100", sama)
	}
}

func TestAutoGapTanpaRentang(t *testing.T) {
	a := &App{Cfg: &config.Config{}}
	acc := store.Account{Server: "vps1", Session: "nomor1"}
	base := time.Date(2026, 12, 18, 8, 0, 0, 0, WIB)

	// Maks 0 atau lebih kecil dari min: jeda tetap, perilaku lama.
	for _, max := range []int{0, 30, 60} {
		n := NumberPlan{Account: acc, IntervalMinutes: 60, IntervalMaxMinutes: max}
		if got := a.autoGap(n, base); got != 60*time.Minute {
			t.Fatalf("maks %d harus memberi jeda tetap 60 menit, dapat %v", max, got)
		}
	}
	// Belum pernah mengirim: boleh langsung, tidak perlu diacak.
	n := NumberPlan{Account: acc, IntervalMinutes: 60, IntervalMaxMinutes: 90}
	if got := a.autoGap(n, time.Time{}); got != 60*time.Minute {
		t.Fatalf("nomor yang belum pernah kirim: %v", got)
	}
}

// COLD_SEND_INTERVAL adalah batas bawah yang keras: pengaturan dashboard tidak
// boleh membuat jeda lebih pendek dari itu.
func TestAutoGapHormatiColdSendInterval(t *testing.T) {
	a := &App{Cfg: &config.Config{ColdSendInterval: config.Duration{Duration: 2 * time.Hour}}}
	n := NumberPlan{Account: store.Account{Server: "vps1", Session: "nomor1"}, IntervalMinutes: 60, IntervalMaxMinutes: 90}
	base := time.Date(2026, 12, 18, 8, 0, 0, 0, WIB)
	for i := 0; i < 50; i++ {
		if g := a.autoGap(n, base.Add(time.Duration(i)*time.Minute)); g < 2*time.Hour {
			t.Fatalf("jeda %v lebih pendek dari COLD_SEND_INTERVAL 2 jam", g)
		}
	}
}

func acc(session string) store.Account { return store.Account{Server: "vps1", Session: session} }

// Nomor yang tidak mengatur apa pun ikut pengaturan umum; yang mengatur
// sendiri memakai angkanya sendiri, tanpa mengganggu nomor lain.
func TestPlanTurunDariPengaturanUmum(t *testing.T) {
	jam := func(h int) *int { return &h }
	cfg := AutoSendConfig{
		IntervalMinutes: 60, IntervalMaxMinutes: 90, StartHour: 8, EndHour: 20,
		Numbers: []AutoSendNumber{
			{Account: acc("ikut")},
			{Account: acc("jeda-sendiri"), IntervalMinutes: 120, IntervalMaxMinutes: 180},
			{Account: acc("jam-sendiri"), StartHour: jam(3), EndHour: jam(23)},
		},
	}
	p := cfg.Plans()
	if p[0].IntervalMinutes != 60 || p[0].IntervalMaxMinutes != 90 || p[0].StartHour != 8 || p[0].EndHour != 20 {
		t.Fatalf("nomor tanpa pengaturan harus ikut umum: %+v", p[0])
	}
	if p[0].Custom {
		t.Fatal("nomor tanpa pengaturan tidak boleh ditandai custom")
	}
	if p[1].IntervalMinutes != 120 || p[1].IntervalMaxMinutes != 180 || p[1].StartHour != 8 {
		t.Fatalf("jeda sendiri, jam ikut umum: %+v", p[1])
	}
	if !p[1].Custom || !p[2].Custom {
		t.Fatal("nomor yang mengatur sendiri harus ditandai custom")
	}
	if p[2].StartHour != 3 || p[2].EndHour != 23 || p[2].IntervalMinutes != 60 {
		t.Fatalf("jam sendiri, jeda ikut umum: %+v", p[2])
	}
	// Jam 0 adalah jam yang sah, bukan "tidak diatur".
	cfg.Numbers = []AutoSendNumber{{Account: acc("tengah-malam"), StartHour: jam(0), EndHour: jam(6)}}
	if got := cfg.Plans()[0]; got.StartHour != 0 || got.EndHour != 6 {
		t.Fatalf("jam mulai 0 harus dihormati: %+v", got)
	}
}

// Jeda min nomor bisa lebih besar dari jeda maks umum. Kalau begitu jedanya
// jadi tetap, bukan rentang terbalik yang mustahil.
func TestPlanJedaMinNomorLebihBesarDariMaksUmum(t *testing.T) {
	cfg := AutoSendConfig{IntervalMinutes: 60, IntervalMaxMinutes: 90, StartHour: 8, EndHour: 20,
		Numbers: []AutoSendNumber{{Account: acc("lambat"), IntervalMinutes: 180}}}
	p := cfg.Plans()[0]
	if p.IntervalMinutes != 180 || p.IntervalMaxMinutes != 0 {
		t.Fatalf("harus jadi jeda tetap 180: %+v", p)
	}
	a := &App{Cfg: &config.Config{}}
	if g := a.autoGap(p, time.Date(2026, 12, 18, 8, 0, 0, 0, WIB)); g != 180*time.Minute {
		t.Fatalf("jeda efektif: %v", g)
	}
}

// Konfigurasi lama hanya berisi server & sesi. Harus tetap terbaca dan jatuh
// ke pengaturan umum, tanpa migrasi.
func TestConfigLamaTetapTerbaca(t *testing.T) {
	lama := `{"enabled":true,"numbers":[{"Server":"vps1","Session":"nomor1"}],"interval_minutes":60,"start_hour":3,"end_hour":23}`
	cfg := defaultAutoSend()
	if err := json.Unmarshal([]byte(lama), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Numbers) != 1 || cfg.Numbers[0].Session != "nomor1" {
		t.Fatalf("nomor tidak terbaca: %+v", cfg.Numbers)
	}
	p := cfg.Plans()[0]
	if p.IntervalMinutes != 60 || p.StartHour != 3 || p.EndHour != 23 || p.Custom {
		t.Fatalf("harus ikut pengaturan umum: %+v", p)
	}
}

// Lampu "Berjalan" menyala kalau ada satu saja nomor yang sedang di jam
// aktifnya, karena tiap nomor punya jam sendiri.
func TestAnyInHours(t *testing.T) {
	jam := func(h int) *int { return &h }
	cfg := AutoSendConfig{StartHour: 8, EndHour: 20, Numbers: []AutoSendNumber{
		{Account: acc("pagi")},
		{Account: acc("malam"), StartHour: jam(20), EndHour: jam(24)},
	}}
	at := func(h int) time.Time { return time.Date(2026, 12, 18, h, 0, 0, 0, WIB) }
	if !anyInHours(cfg, at(10)) {
		t.Fatal("jam 10: nomor pagi aktif")
	}
	if !anyInHours(cfg, at(21)) {
		t.Fatal("jam 21: nomor malam aktif")
	}
	if anyInHours(cfg, at(5)) {
		t.Fatal("jam 5: tidak ada yang aktif")
	}
	// Per nomor tetap dibedakan, bukan ikut lampu global.
	p := cfg.Plans()
	if inHours(p[0], at(21)) || !inHours(p[1], at(21)) {
		t.Fatal("jam 21 harusnya cuma nomor malam")
	}
}
