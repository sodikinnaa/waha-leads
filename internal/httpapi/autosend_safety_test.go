package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// autoSendEnv: auto kirim menyala dari satu nomor, dengan dua leads di antrian.
func autoSendEnv(t *testing.T) (*env, *time.Time) {
	t.Helper()
	e := setup(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, app.WIB)
	e.app.SetClock(func() time.Time { return now })
	if _, err := e.app.Store.ImportLeads(ctx, []store.Lead{
		{Phone: "6282222222222", Draft: "Halo A"}, {Phone: "6283333333333", Draft: "Halo B"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.SetAutoSend(ctx, app.AutoSendConfig{Enabled: true, IntervalMinutes: 60, StartHour: 8, EndHour: 20,
		Numbers: []app.AutoSendNumber{{Account: store.Account{Session: "nomor1"}}}}); err != nil {
		t.Fatal(err)
	}
	return e, &now
}

// sentTo: tujuan semua teks yang diterima WAHA, urut waktu.
func (f *fakeWAHA) sentTo() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for _, m := range f.sent {
		out = append(out, m["chatId"].(string))
	}
	return out
}

func (f *fakeWAHA) setDropReply(on bool) {
	f.mu.Lock()
	f.dropReply = on
	f.mu.Unlock()
}

// WAHA menerima pesan tapi jawabannya tidak sampai: jangan dikirim ulang.
func TestAutoSendTidakPastiTidakDobel(t *testing.T) {
	e, now := autoSendEnv(t)
	ctx := context.Background()
	e.waha.setDropReply(true)
	for range 5 {
		e.app.AutoSendTick(ctx)
		*now = now.Add(time.Minute)
	}
	if len(e.waha.sentTo()) != 1 {
		t.Fatalf("harus sekali kirim lalu menunggu jeda, dapat %d", len(e.waha.sentTo()))
	}
	l, err := e.app.Store.GetLeadByPhone(ctx, "6282222222222")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.AutoError, "tidak pasti") || l.Draft == "" || l.WASession != "nomor1" {
		t.Fatalf("leads harus ditahan dengan alasan dan nomor pengirimnya: %+v", l)
	}

	// Lewat jeda: lanjut ke leads berikutnya, bukan mengulang yang ditahan.
	e.waha.setDropReply(false)
	*now = now.Add(time.Hour)
	if n := e.app.AutoSendTick(ctx); n != 1 || e.waha.sentTo()[1] != "6283333333333@c.us" {
		t.Fatalf("harus lanjut ke leads berikutnya: %d %v", n, e.waha.sentTo())
	}

	// Pemilik sudah mengecek dan menyimpan ulang pesannya: masuk antrian lagi.
	if _, err := e.app.Store.UpdateLead(ctx, l.ID, store.LeadUpdate{Draft: &l.Draft}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Hour)
	if n := e.app.AutoSendTick(ctx); n != 1 {
		t.Fatalf("pesan yang disimpan ulang harus terkirim, dapat %d", n)
	}
}

// WAHA menolak dengan jelas: pesan pasti belum terkirim, jadi dicoba lagi.
func TestAutoSendDitolakDicobaLagi(t *testing.T) {
	e, now := autoSendEnv(t)
	ctx := context.Background()
	e.waha.refused = map[string]bool{"nomor1": true}
	if n := e.app.AutoSendTick(ctx); n != 0 {
		t.Fatalf("ditolak tapi dihitung terkirim: %d", n)
	}
	e.waha.refused = nil
	*now = now.Add(time.Minute)
	if n := e.app.AutoSendTick(ctx); n != 1 || e.waha.sentTo()[0] != "6282222222222@c.us" {
		t.Fatalf("leads yang sama harus dicoba lagi: %d %v", n, e.waha.sentTo())
	}
}

// Kontak yang pernah membalas di WhatsApp tetap memakai jatah jeda auto kirim.
func TestAutoSendJedaUntukKontakPernahMembalas(t *testing.T) {
	e, now := autoSendEnv(t)
	ctx := context.Background()
	e.waha.inbox["6282222222222@c.us"] = true
	e.waha.inbox["6283333333333@c.us"] = true
	for range 5 {
		e.app.AutoSendTick(ctx)
		*now = now.Add(time.Minute)
	}
	if len(e.waha.sentTo()) != 1 {
		t.Fatalf("satu pesan per jeda, dapat %d dalam 5 menit", len(e.waha.sentTo()))
	}
	*now = now.Add(time.Hour)
	if n := e.app.AutoSendTick(ctx); n != 1 {
		t.Fatalf("setelah jeda harus kirim lagi, dapat %d", n)
	}
}
