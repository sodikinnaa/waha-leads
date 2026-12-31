package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

const (
	stopPhone = "6281111"
	stopChat  = "6281111@c.us"
)

func stopMsg(chatID, body string, ts int64) Message {
	return Message{Server: "vps1", Session: "nomor1", ChatID: chatID, Body: body, TS: ts}
}

func isOpen(t *testing.T, s *Store, phone string) bool {
	t.Helper()
	open, err := s.OpenLeads(context.Background(), "2099-01-01")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range open {
		if l.Phone == phone {
			return true
		}
	}
	return false
}

func TestStopTetapSetelahHapusChat(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	record(t, s, "a", stopPhone, stopMsg(stopChat, "STOP ya kak", 100))
	record(t, s, "b", "6282222", stopMsg("6282222@c.us", "boleh, berapa?", 100))
	if isOpen(t, s, stopPhone) || !isOpen(t, s, "6282222") {
		t.Fatal("sebelum hapus: hanya yang STOP yang tidak ikut")
	}
	if err := s.DeleteChat(ctx, "vps1", "nomor1", stopChat, stopPhone, time.Unix(200, 0)); err != nil {
		t.Fatal(err)
	}
	if isOpen(t, s, stopPhone) {
		t.Error("leads STOP muncul lagi setelah chatnya dihapus")
	}
	record(t, s, "c", stopPhone, stopMsg(stopChat, "halo", 300))
	if isOpen(t, s, stopPhone) {
		t.Error("leads STOP muncul lagi setelah pesan baru")
	}
}

func TestStopTetapSetelahHapusLeads(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	l := record(t, s, "a", stopPhone, stopMsg(stopChat, "🙏 Stop", 100))
	if n, err := s.DeleteLeads(ctx, []int64{l.ID}); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if _, err := s.ImportLeads(ctx, []Lead{{Phone: stopPhone, Draft: "Halo"}, {Phone: "6282222", Draft: "Halo"}}); err != nil {
		t.Fatal(err)
	}

	if n, _ := s.CountQueued(ctx); n != 1 {
		t.Errorf("antrian = %d, mau 1", n)
	}
	next, err := s.NextQueued(ctx, "vps1", "nomor1", nil)
	if err != nil || next.Phone != "6282222" {
		t.Errorf("berikutnya di antrian: %+v %v", next, err)
	}
	cands, err := s.QueueCandidates(ctx, DraftTarget{})
	if err != nil || len(cands) != 1 || cands[0].Phone != "6282222" {
		t.Errorf("calon antrian: %+v %v", cands, err)
	}

	// Alasannya terlihat, dan pesan auto kirim tidak bisa dipasang lewat jalan lain.
	l, err = s.GetLeadByPhone(ctx, stopPhone)
	if err != nil {
		t.Fatal(err)
	}
	if l.Draft != "" || l.AutoError == "" {
		t.Errorf("leads STOP yang diimpor lagi: %+v", l)
	}
	draft := "Halo lagi"
	if _, err := s.UpdateLead(ctx, l.ID, LeadUpdate{Draft: &draft}); err == nil {
		t.Error("draft untuk nomor STOP harus ditolak")
	}
	if n, _ := s.SetDrafts(ctx, map[int64]string{l.ID: draft}); n != 0 {
		t.Error("SetDrafts mengisi nomor STOP")
	}
	if r, _ := s.ImportLeads(ctx, []Lead{{Phone: stopPhone, Draft: draft}}); r.Updated != 0 {
		t.Error("impor kedua mengisi draft nomor STOP")
	}
	name := "Bu Sari"
	if l, err = s.UpdateLead(ctx, l.ID, LeadUpdate{Name: &name}); err != nil || l.AutoError == "" {
		t.Errorf("ubah nama: %+v %v", l, err)
	}
}

// STOP dari @lid yang nomornya baru diketahui saat chatnya dihapus.
func TestStopLidSaatHapusChat(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	record(t, s, "a", "", stopMsg("99@lid", "STOP", 100))
	if err := s.DeleteChat(ctx, "vps1", "nomor1", "99@lid", stopPhone, time.Unix(200, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportLeads(ctx, []Lead{{Phone: stopPhone, Draft: "Halo"}}); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.CountQueued(ctx); n != 0 {
		t.Error("nomor STOP masuk antrian")
	}
}

func TestBukanStop(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	m := stopMsg(stopChat, "STOP dulu promonya", 100)
	m.FromMe = true // pesan kita sendiri
	record(t, s, "a", stopPhone, m)
	l := record(t, s, "b", "6282222", stopMsg("6282222@c.us", "jangan stop dulu", 100))
	if !isOpen(t, s, "6282222") {
		t.Error("bukan STOP, harus tetap terbuka")
	}
	if _, err := s.DeleteLeads(ctx, []int64{l.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportLeads(ctx, []Lead{{Phone: "6282222", Draft: "Halo"}}); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.CountQueued(ctx); n != 1 {
		t.Errorf("antrian = %d, mau 1", n)
	}
}

// Database lama: STOP yang sudah tercatat ikut dipindahkan saat dibuka.
func TestMigrasiStop(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	s := open(t, path)
	l := record(t, s, "a", stopPhone, stopMsg("77@lid", "Stop", 100)) // nomor hanya diketahui dari leads
	record(t, s, "b", "6283333", stopMsg("6283333@c.us", "oke", 100))
	s.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE IF EXISTS opt_outs`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s = open(t, path)
	if _, err := s.DeleteLeads(ctx, []int64{l.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportLeads(ctx, []Lead{{Phone: stopPhone, Draft: "Halo"}}); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.CountQueued(ctx); n != 0 || !isOpen(t, s, "6283333") {
		t.Errorf("setelah migrasi: antrian %d", n)
	}
}

func TestIsOptOut(t *testing.T) {
	const no, maybe, yes = 0, 1, 2
	for body, want := range map[string]int{
		"STOP": yes, "stop ya kak": yes, "🙏 Stop!!": yes, "Tolong jangan chat saya lagi": yes, "jangan hubungi nomor ini lagi": yes, "ga usah wa lagi": yes,
		"berhenti kirim promo": yes, "hapus nomor saya": yes, "Unsubscribe": yes, "tidak perlu menghubungi saya lagi": yes,
		"stop, jangan hubungi saya lagi ya": yes, "Stop kirim pesan ke saya": yes, "gak usah kirim promo lagi kak, makasih": yes,

		"Gak usah kirim brosur lagi kak, saya mau daftar":                  maybe,
		"tidak perlu kirim foto lagi, sudah jelas. Saya transfer sekarang": maybe,
		"Jangan chat malam lagi ya kak, siang saja":                        maybe,
		"hapus nomor ini ya, ganti ke nomor istri saya":                    maybe,
		"ga usah wa ke nomor lama lagi, pakai nomor ini aja":               maybe,
		"Stop dulu di kelas 5 ya kak, lanjut bulan depan":                  maybe,
		"STOP saya terganggu":                                              maybe,
		"Jangan hubungi saya lagi, saya sudah daftar di tempat lain":       maybe,

		"jangan lupa chat lagi ya": no, "jangan kirim sekarang, nanti saja": no, "nanti chat lagi ya kak": no,
		"anak saya berhenti les": no, "hapus pesan tadi ya": no, "boleh kirim lagi brosurnya?": no, "bus stop dekat mana?": no,
		"jangan stop dulu": no, "stopwatch": no, "": no, "ok kak": no,
	} {
		got := no
		if IsOptOut(body) {
			got = yes
		} else if MaybeOptOut(body) {
			got = maybe
		}
		if got != want {
			t.Errorf("%q: %d, harusnya %d", body, got, want)
		}
	}
}

func optOutOf(t *testing.T, s *Store, phone string) *OptOutEntry {
	t.Helper()
	e, err := s.OptOutOf(context.Background(), phone)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Belum pasti: kiriman otomatis ditahan, tapi leads-nya tetap terlihat, dan
// orang yang memutuskan.
func TestMungkinStop(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	const body = "Gak usah kirim brosur lagi kak, saya mau daftar"
	record(t, s, "a", stopPhone, stopMsg(stopChat, body, 100))
	if e := optOutOf(t, s, stopPhone); e == nil || !e.Review || e.Body != body {
		t.Fatalf("harus menunggu diputuskan: %+v", e)
	}
	if out, _ := s.OptedOut(ctx, stopPhone); !out || !isOpen(t, s, stopPhone) {
		t.Fatal("kiriman otomatis harus tertahan dan leads-nya tetap di rekap")
	}
	// Diizinkan: riwayat yang dibaca ulang tidak menahannya lagi, STOP baru berlaku.
	if err := s.AllowContact(ctx, stopPhone, time.Unix(200, 0)); err != nil {
		t.Fatal(err)
	}
	record(t, s, "a", stopPhone, stopMsg(stopChat, body, 100))
	record(t, s, "lama", stopPhone, stopMsg(stopChat, "STOP", 150))
	if e := optOutOf(t, s, stopPhone); e != nil {
		t.Fatalf("sudah diizinkan: %+v", e)
	}
	record(t, s, "b", stopPhone, stopMsg(stopChat, body, 300))
	record(t, s, "c", stopPhone, stopMsg(stopChat, "STOP", 400))
	if e := optOutOf(t, s, stopPhone); e == nil || e.Review || e.Body != "STOP" || isOpen(t, s, stopPhone) {
		t.Fatalf("STOP baru harus pasti: %+v", e)
	}
	// Isi pesannya ikut terhapus bersama chatnya, permintaannya tidak.
	if err := s.DeleteChat(ctx, "vps1", "nomor1", stopChat, stopPhone, time.Unix(500, 0)); err != nil {
		t.Fatal(err)
	}
	if e := optOutOf(t, s, stopPhone); e == nil || e.Review || e.Body != "" {
		t.Fatalf("setelah hapus chat: %+v", e)
	}
	if err := s.AllowContact(ctx, "6289999", time.Unix(500, 0)); err != ErrNotFound {
		t.Fatalf("nomor tanpa STOP: %v", err)
	}

	record(t, s, "d", "6282222", stopMsg("6282222@c.us", "Stop dulu ya, lanjut bulan depan", 100))
	if err := s.ConfirmOptOut(ctx, "6282222"); err != nil {
		t.Fatal(err)
	}
	if e := optOutOf(t, s, "6282222"); e == nil || e.Review {
		t.Fatalf("setelah dipastikan: %+v", e)
	}
}

// Dibatalkan lewat leads yang diimpor lagi: alasan lewatnya ikut hilang.
func TestBatalkanStopHasilImpor(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	s.OptOut(ctx, stopPhone, 100)
	if _, err := s.ImportLeads(ctx, []Lead{{Phone: stopPhone, Draft: "Halo"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.AllowContact(ctx, stopPhone, time.Unix(200, 0)); err != nil {
		t.Fatal(err)
	}
	l, err := s.GetLeadByPhone(ctx, stopPhone)
	if err != nil || l.AutoError != "" {
		t.Fatalf("%+v %v", l, err)
	}
	draft := "Halo"
	if _, err := s.UpdateLead(ctx, l.ID, LeadUpdate{Draft: &draft}); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.CountQueued(ctx); n != 1 {
		t.Errorf("antrian = %d, mau 1", n)
	}
}

// Tabel dari versi yang memblokir semua pesan berawalan "stop".
func TestMigrasiStopDinilaiUlang(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s := open(t, path)
	record(t, s, "a", stopPhone, stopMsg(stopChat, "Stop dulu di kelas 5 ya kak, lanjut bulan depan", 100))
	record(t, s, "b", "6282222", stopMsg("6282222@c.us", "STOP", 100))
	record(t, s, "c", "6284444", stopMsg("6284444@c.us", "Jangan chat malam lagi ya kak", 100))
	if _, err := s.db.Exec(`DROP TABLE opt_outs; CREATE TABLE opt_outs (phone TEXT PRIMARY KEY, stopped_at INTEGER NOT NULL);
		INSERT INTO opt_outs VALUES ('6281111', 100), ('6282222', 100), ('6283333', 100)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	open(t, path).Close()
	s = open(t, path) // dibuka ulang: migrasi tidak boleh berjalan dua kali
	for phone, review := range map[string]bool{stopPhone: true, "6282222": false, "6283333": false} {
		if e := optOutOf(t, s, phone); e == nil || e.Review != review {
			t.Errorf("%s: %+v, review harusnya %v", phone, e, review)
		}
	}
	if e := optOutOf(t, s, "6284444"); e != nil {
		t.Errorf("yang tidak diblokir versi lama tidak ikut: %+v", e)
	}
}
