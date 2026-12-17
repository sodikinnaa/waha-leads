package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// wibAt membuat waktu pada tanggal & jam WIB tertentu.
func wibAt(day string, hour int) time.Time {
	t, err := time.ParseInLocation("2006-01-02", day, WIB)
	if err != nil {
		panic(err)
	}
	return t.Add(time.Duration(hour) * time.Hour)
}

// Hari dihitung dalam WIB, bukan UTC: pesan jam 7 pagi WIB (= tengah malam UTC)
// harus masuk hari itu, dan jam 06.00 WIB keesokan harinya tidak boleh bocor
// ke hari sebelumnya.
func TestStatsHariWIB(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	if _, err := s.ImportLeads(ctx, []Lead{{Phone: "6281111", Name: "A"}}); err != nil {
		t.Fatal(err)
	}
	l, _ := s.GetLeadByPhone(ctx, "6281111")

	pagi := wibAt("2026-12-17", 7) // 2026-12-17T00:00Z
	if got := Day(pagi); got != "2026-12-17" {
		t.Fatalf("jam 7 WIB harus tanggal 17, dapat %s", got)
	}
	if err := s.LogEvent(ctx, Event{Kind: EventSend, Source: SourceAuto, OK: true, LeadID: l.ID,
		Server: "vps1", Session: "nomor1", Detail: "terkirim"}, pagi); err != nil {
		t.Fatal(err)
	}
	// Besok pagi: tidak boleh ikut terhitung di tanggal 17.
	if err := s.LogEvent(ctx, Event{Kind: EventSend, Source: SourceAuto, OK: true,
		Server: "vps1", Session: "nomor1", Detail: "terkirim"}, wibAt("2026-12-18", 6)); err != nil {
		t.Fatal(err)
	}
	// Balasan masuk jam 23 WIB tanggal 17 (= 16.00 UTC).
	if _, err := s.RecordMessage(ctx, "m1", "6281111",
		Message{Server: "vps1", Session: "nomor1", ChatID: "x@c.us", TS: wibAt("2026-12-17", 23).Unix()}); err != nil {
		t.Fatal(err)
	}

	d, err := s.StatsDay(ctx, "2026-12-17")
	if err != nil {
		t.Fatal(err)
	}
	if d.SentAuto != 1 {
		t.Fatalf("terkirim auto tanggal 17 harus 1, dapat %d", d.SentAuto)
	}
	if d.Replies != 1 {
		t.Fatalf("balasan tanggal 17 harus 1, dapat %d", d.Replies)
	}
}

func TestStatsHitunganDanTren(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	if _, err := s.ImportLeads(ctx, []Lead{{Phone: "6281111", Name: "A"}, {Phone: "6282222", Name: "B"}}); err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetLeadByPhone(ctx, "6281111")

	day, prev := "2026-12-17", "2026-12-16"
	log := func(d string, hour int, e Event) {
		e.Kind = EventSend
		if err := s.LogEvent(ctx, e, wibAt(d, hour)); err != nil {
			t.Fatal(err)
		}
	}
	log(day, 9, Event{Source: SourceAuto, OK: true, LeadID: a.ID, Server: "vps1", Session: "nomor1", Detail: "terkirim"})
	log(day, 10, Event{Source: SourceAuto, OK: true, Server: "vps1", Session: "nomor2", Detail: "terkirim"})
	log(day, 11, Event{Source: SourceAuto, LeadID: a.ID, Server: "vps1", Session: "nomor1",
		Detail: "dilewati: nomor tidak terdaftar di WhatsApp"})
	log(day, 12, Event{Source: SourceManual, OK: true, Server: "vps1", Session: "nomor1", Detail: "terkirim"})
	log(prev, 9, Event{Source: SourceAuto, OK: true, Server: "vps1", Session: "nomor1", Detail: "terkirim"})

	d, err := s.StatsDay(ctx, day)
	if err != nil {
		t.Fatal(err)
	}
	if d.SentAuto != 2 || d.FailedAuto != 1 || d.SentManual != 1 {
		t.Fatalf("hari ini: auto=%d gagal=%d manual=%d, harusnya 2/1/1", d.SentAuto, d.FailedAuto, d.SentManual)
	}

	// Perubahan status dicatat UpdateLead dan masuk hitungan hari berjalan.
	minat := "minat"
	if _, err := s.UpdateLead(ctx, a.ID, LeadUpdate{Status: &minat}); err != nil {
		t.Fatal(err)
	}
	today, err := s.StatsDay(ctx, Day(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if today.Minat != 1 {
		t.Fatalf("perubahan status ke minat harus tercatat, dapat %d", today.Minat)
	}

	// Tren: hari kosong tetap muncul supaya grafik tidak bolong.
	series, err := s.StatsSeries(ctx, day, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(series) != 3 {
		t.Fatalf("tren 3 hari harus 3 titik, dapat %d", len(series))
	}
	if series[0].Day != "2026-12-15" || series[2].Day != day {
		t.Fatalf("urutan tren salah: %s..%s", series[0].Day, series[2].Day)
	}
	if series[1].Sent != 1 || series[2].Sent != 3 || series[2].Failed != 1 {
		t.Fatalf("tren: kemarin=%d hari ini=%d gagal=%d", series[1].Sent, series[2].Sent, series[2].Failed)
	}

	// Per nomor: nomor1 dua terkirim (1 auto + 1 manual) dan satu gagal.
	nums, err := s.StatsNumbers(ctx, day)
	if err != nil {
		t.Fatal(err)
	}
	if len(nums) != 2 {
		t.Fatalf("harus 2 nomor, dapat %d", len(nums))
	}
	if nums[0].Session != "nomor1" || nums[0].Sent != 2 || nums[0].Failed != 1 {
		t.Fatalf("nomor1: %+v", nums[0])
	}
	if nums[0].LastError == "" {
		t.Fatal("nomor1 harus punya error terakhir")
	}
	if nums[0].LastSent == "" {
		t.Fatal("nomor1 harus punya waktu kirim terakhir")
	}

	// Kegagalan terakhir ikut membawa nama & nomor leads.
	fails, err := s.RecentFailures(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(fails) != 1 || fails[0].Phone != "6281111" || fails[0].Name != "A" {
		t.Fatalf("kegagalan: %+v", fails)
	}
}

func TestPurgeEvents(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	now := wibAt("2026-12-17", 12)
	for _, d := range []string{"2026-10-01", "2026-12-16"} {
		if err := s.LogEvent(ctx, Event{Kind: EventSend, OK: true}, wibAt(d, 9)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.PurgeEvents(ctx, now, 30)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("yang dihapus harus 1 (yang lebih tua dari 30 hari), dapat %d", n)
	}
	if got, _ := s.StatsDay(ctx, "2026-12-16"); got.SentAuto+got.SentManual != 1 {
		t.Fatal("riwayat dalam 30 hari tidak boleh ikut terhapus")
	}
}
