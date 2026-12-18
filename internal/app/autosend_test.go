package app

import (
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
	cfg := AutoSendConfig{IntervalMinutes: 60, IntervalMaxMinutes: 90}
	n := store.Account{Server: "vps1", Session: "nomor1"}
	base := time.Date(2026, 12, 18, 8, 0, 0, 0, WIB)

	// Tetap: dipanggil berkali-kali untuk kiriman terakhir yang sama.
	first := a.autoGap(cfg, n, base)
	for i := 0; i < 50; i++ {
		if got := a.autoGap(cfg, n, base); got != first {
			t.Fatalf("jeda harus tetap untuk kiriman terakhir yang sama: %v lalu %v", first, got)
		}
	}

	// Selalu di dalam rentang, dan benar-benar beragam.
	seen := map[time.Duration]int{}
	for i := 0; i < 400; i++ {
		g := a.autoGap(cfg, n, base.Add(time.Duration(i)*time.Minute))
		if g < 60*time.Minute || g > 90*time.Minute {
			t.Fatalf("jeda di luar rentang 60-90 menit: %v", g)
		}
		seen[g]++
	}
	if len(seen) < 20 {
		t.Fatalf("jeda kurang beragam, cuma %d nilai berbeda dari rentang 31 menit", len(seen))
	}

	// Nomor berbeda tidak kompak mengirim di menit yang sama.
	other := store.Account{Server: "vps1", Session: "nomor2"}
	sama := 0
	for i := 0; i < 100; i++ {
		at := base.Add(time.Duration(i) * time.Minute)
		if a.autoGap(cfg, n, at) == a.autoGap(cfg, other, at) {
			sama++
		}
	}
	if sama > 30 {
		t.Fatalf("dua nomor terlalu sering berjeda sama persis: %d dari 100", sama)
	}
}

func TestAutoGapTanpaRentang(t *testing.T) {
	a := &App{Cfg: &config.Config{}}
	n := store.Account{Server: "vps1", Session: "nomor1"}
	base := time.Date(2026, 12, 18, 8, 0, 0, 0, WIB)

	// Maks 0 atau lebih kecil dari min: jeda tetap, perilaku lama.
	for _, max := range []int{0, 30, 60} {
		cfg := AutoSendConfig{IntervalMinutes: 60, IntervalMaxMinutes: max}
		if got := a.autoGap(cfg, n, base); got != 60*time.Minute {
			t.Fatalf("maks %d harus memberi jeda tetap 60 menit, dapat %v", max, got)
		}
	}
	// Belum pernah mengirim: boleh langsung, tidak perlu diacak.
	cfg := AutoSendConfig{IntervalMinutes: 60, IntervalMaxMinutes: 90}
	if got := a.autoGap(cfg, n, time.Time{}); got != 60*time.Minute {
		t.Fatalf("nomor yang belum pernah kirim: %v", got)
	}
}

// COLD_SEND_INTERVAL adalah batas bawah yang keras: pengaturan dashboard tidak
// boleh membuat jeda lebih pendek dari itu.
func TestAutoGapHormatiColdSendInterval(t *testing.T) {
	a := &App{Cfg: &config.Config{ColdSendInterval: config.Duration{Duration: 2 * time.Hour}}}
	cfg := AutoSendConfig{IntervalMinutes: 60, IntervalMaxMinutes: 90}
	n := store.Account{Server: "vps1", Session: "nomor1"}
	base := time.Date(2026, 12, 18, 8, 0, 0, 0, WIB)
	for i := 0; i < 50; i++ {
		if g := a.autoGap(cfg, n, base.Add(time.Duration(i)*time.Minute)); g < 2*time.Hour {
			t.Fatalf("jeda %v lebih pendek dari COLD_SEND_INTERVAL 2 jam", g)
		}
	}
}
