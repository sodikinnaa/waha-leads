package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

func TestRecap(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	// Perubahan status dicatat dengan jam asli, jadi "hari ini" di tes harus hari ini.
	y, mo, dd := time.Now().In(app.WIB).Date()
	now := time.Date(y, mo, dd, 17, 0, 0, 0, app.WIB)
	today := now.Format("2006-01-02")
	e.app.SetClock(func() time.Time { return now })
	st := e.app.Store

	msg := func(id, phone, session string, fromMe bool, body string, at time.Time) *store.Lead {
		t.Helper()
		l, err := st.RecordMessage(ctx, id, phone, store.Message{Server: "vps1", Session: session, ChatID: phone + "@c.us", FromMe: fromMe, Body: body, TS: at.Unix()})
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	// Terbuka: yang lama menunggu harus di atas.
	msg("a", "6282000000001", "nomor1", false, "berapa *harganya*?\n\nterima kasih", now.Add(-72*time.Hour))
	msg("b", "6282000000002", "nomor1", false, "boleh info", now.Add(-time.Hour))
	// Tidak ikut: STOP, tidak minat, dan nomor kita sendiri.
	msg("c", "6282000000003", "nomor1", false, "STOP🙏", now.Add(-2*time.Hour))
	d := msg("d", "6282000000004", "nomor1", false, "tidak dulu", now.Add(-3*time.Hour))
	no := "tidak_minat"
	if _, err := st.UpdateLead(ctx, d.ID, store.LeadUpdate{Status: &no}); err != nil {
		t.Fatal(err)
	}
	msg("e", "6281111111111", "nomor1", false, "tes antar nomor", now.Add(-time.Hour))

	cfg, err := e.app.RecapConfig(ctx)
	if err != nil || cfg.Enabled || !slices.Equal(cfg.ChatIDs, []string{"120363415167558414@g.us"}) {
		t.Fatalf("bawaan: %+v %v", cfg, err)
	}
	cfg.Session, cfg.Backups = "nomor1", []store.Account{{Session: "nomor2"}}
	cfg.StartHour, cfg.EndHour = 8, 20

	// Bawaannya mati.
	if e.app.RecapTick(ctx) || len(e.waha.sent) != 0 {
		t.Fatal("rekap mati tidak boleh mengirim")
	}
	cfg.Enabled = true
	if _, err := e.app.SetRecapConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if !e.app.RecapTick(ctx) || e.app.RecapTick(ctx) {
		t.Fatal("harus terkirim tepat sekali per jam")
	}
	if len(e.waha.sent) != 1 || e.waha.sent[0]["session"] != "nomor1" || e.waha.sent[0]["chatId"] != cfg.ChatIDs[0] {
		t.Fatalf("kiriman: %+v", e.waha.sent)
	}
	text := e.waha.sent[0]["text"].(string)
	for _, want := range []string{
		"*Rekap Leads — ",
		"17:00 WIB*",
		"• nomor1 (6281111111111): terkirim 0, gagal 0, balasan 4, STOP 1",
		"Tidak minat 1",
		"Auto kirim mati",
		"*Perlu di-follow up (2)*",
		"1. (tanpa nama) — 6282000000001\n   via nomor1 · ",
		"17:00 · Leads: \"berapa harganya? terima kasih\"",
		"2. (tanpa nama) — 6282000000002",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("teks tidak memuat %q:\n%s", want, text)
		}
	}

	// Sesi utama mati: cadangan yang mengirim, dan keduanya tercatat.
	now = now.Add(time.Hour)
	e.waha.down = map[string]bool{"nomor1": true}
	if !e.app.RecapTick(ctx) || e.waha.sent[1]["session"] != "nomor2" {
		t.Fatalf("cadangan tidak dipakai: %+v", e.waha.sent)
	}
	// Semua ditolak: dicoba lagi setelah 10 menit, paling banyak 3 kali.
	now = now.Add(time.Hour)
	e.waha.down, e.waha.refused = nil, map[string]bool{"nomor1": true, "nomor2": true}
	for i := 0; i < 60; i++ {
		e.app.RecapTick(ctx)
		now = now.Add(time.Minute)
	}
	hist, err := st.RecapHistory(ctx, "", today, 100, false)
	if err != nil {
		t.Fatal(err)
	}
	ok, fail := 0, 0
	for _, h := range hist {
		if h.OK {
			ok++
		} else {
			fail++
		}
	}
	// Berhasil: jam 17 dan 18. Gagal: nomor1 mati (1) + 3 percobaan x 2 nomor.
	if ok != 2 || fail != 7 {
		t.Fatalf("log: %d berhasil %d gagal: %+v", ok, fail, hist)
	}
	// Di luar jam aktif diam.
	now = time.Date(y, mo, dd, 20, 0, 0, 0, app.WIB)
	e.waha.refused = nil
	if e.app.RecapTick(ctx) || len(e.waha.sent) != 2 {
		t.Fatal("di luar jam aktif tidak boleh mengirim")
	}
	// Rekap tidak dihitung sebagai kiriman ke leads.
	if day, _ := st.StatsDay(ctx, today, store.StatsFilter{}); day.SentManual != 0 || day.SentAuto != 0 {
		t.Fatalf("statistik ikut terhitung: %+v", day)
	}

	// Tools MCP hanya baca.
	call := func(name string, args map[string]any) (string, bool) {
		_, res := e.callTool(t, "/mcp", "token-harian", name, args)
		return resultText(t, res)
	}
	out, isErr := call("recap", map[string]any{"phone": "081111111111"})
	if isErr || !strings.Contains(out, "6282000000001") || strings.Contains(out, "6282000000003") {
		t.Fatalf("recap: %v %s", isErr, out)
	}
	out, isErr = call("recap_history", map[string]any{"session": "nomor2", "isi": true})
	if isErr || !strings.Contains(out, "Rekap Leads") || !strings.Contains(out, "bukan anggota grup") {
		t.Fatalf("recap_history: %v %s", isErr, out)
	}
	if len(e.waha.sent) != 2 {
		t.Fatal("tools MCP tidak boleh mengirim")
	}
}

// Beberapa grup: keanggotaan tiap nomor bisa beda, dan coba ulang hanya untuk
// grup yang belum menerima.
func TestRecapBanyakGrup(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, app.WIB)
	e.app.SetClock(func() time.Time { return now })

	cfg, _ := e.app.RecapConfig(ctx)
	cfg.Enabled, cfg.Session, cfg.Backups = true, "nomor1", []store.Account{{Session: "nomor2"}}
	cfg.ChatIDs = []string{}
	if _, err := e.app.SetRecapConfig(ctx, cfg); err == nil {
		t.Fatal("tanpa grup tidak boleh dinyalakan")
	}
	cfg.ChatIDs = []string{"a@g.us", "6282000000001@c.us"}
	if _, err := e.app.SetRecapConfig(ctx, cfg); err == nil {
		t.Fatal("tujuan bukan grup harus ditolak")
	}
	cfg.ChatIDs = []string{"a@g.us", "b@g.us", "c@g.us", "a@g.us"}
	saved, err := e.app.SetRecapConfig(ctx, cfg)
	if err != nil || len(saved.ChatIDs) != 3 {
		t.Fatalf("%+v %v", saved, err)
	}
	// b hanya bisa dari nomor2; c menolak semua nomor.
	e.waha.refused = map[string]bool{"nomor1|b@g.us": true, "nomor1|c@g.us": true, "nomor2|c@g.us": true}
	sent := func() (out []string) {
		for _, m := range e.waha.sent {
			out = append(out, m["session"].(string)+">"+m["chatId"].(string))
		}
		return out
	}
	if !e.app.RecapTick(ctx) || !slices.Equal(sent(), []string{"nomor1>a@g.us", "nomor2>b@g.us"}) {
		t.Fatalf("kiriman pertama: %v", sent())
	}
	now = now.Add(10 * time.Minute)
	e.waha.refused = nil
	if !e.app.RecapTick(ctx) || !slices.Equal(sent()[2:], []string{"nomor1>c@g.us"}) {
		t.Fatalf("coba ulang hanya untuk grup c: %v", sent())
	}
	now = now.Add(10 * time.Minute)
	if e.app.RecapTick(ctx) {
		t.Fatal("jam ini sudah selesai")
	}

	// Daftar grup untuk dashboard.
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/recap/groups", nil)
	tok, _, _ := e.app.Store.CreateAdminSession(ctx, time.Hour)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct{ Groups []app.RecapGroup }
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out.Groups) != 2 || out.Groups[0].Name != "All Sodikin Nomor" || out.Groups[1].ID != "99@g.us" ||
		len(out.Groups[0].Sessions) != 1 || out.Groups[0].Sessions[0].Session != "nomor1" {
		t.Fatalf("daftar grup: %+v", out.Groups)
	}
}

func TestStopDetection(t *testing.T) {
	for body, want := range map[string]bool{"STOP": true, "Stop 🙏": true, "  stop ya kak": true, "STOP...\n🙏": true,
		"non stop": false, "stopwatch": false, "jangan stop dulu": false} {
		if store.IsOptOut(body) != want {
			t.Errorf("IsOptOut(%q) != %v", body, want)
		}
	}
}
