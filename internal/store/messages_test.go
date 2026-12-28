package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func chat(id string, fromMe bool, ts int64) Message {
	return Message{Server: "vps1", Session: "nomor1", ChatID: id, FromMe: fromMe, Body: "hai", TS: ts}
}

func record(t *testing.T, s *Store, id, phone string, m Message) *Lead {
	t.Helper()
	l, err := s.RecordMessage(context.Background(), id, phone, m)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// Membaca ulang riwayat tidak boleh membatalkan status yang diatur orang.
func TestPesanLamaTidakMengubahStatus(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	l := record(t, s, "false_6281111@c.us_K1", "6281111", chat("6281111@c.us", false, 100))
	st := "sudah_dichat"
	if _, err := s.UpdateLead(ctx, l.ID, LeadUpdate{Status: &st}); err != nil {
		t.Fatal(err)
	}
	if l = record(t, s, "false_6281111@c.us_K1", "6281111", chat("6281111@c.us", false, 100)); l.Status != st {
		t.Fatalf("pesan lama mengubah status jadi %s", l.Status)
	}
	if l = record(t, s, "false_6281111@c.us_K2", "6281111", chat("6281111@c.us", false, 200)); l.Status != "membalas" {
		t.Fatalf("balasan baru harus tetap mengubah status: %s", l.Status)
	}
}

// Pesan yang sama bisa datang dengan chatId @lid dan @c.us.
func TestPesanLidTidakDobel(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	l := record(t, s, "false_99@lid_K1", "6281111", chat("99@lid", false, 100))
	record(t, s, "false_6281111@c.us_K1", "6281111", chat("6281111@c.us", false, 100))
	if m, err := s.LeadMessages(ctx, l.ID, 10); err != nil || len(m) != 1 {
		t.Fatalf("harus satu pesan: %+v %v", m, err)
	}

	// Nomor di balik @lid baru dikenal belakangan: disambungkan, bukan disalin.
	if got := record(t, s, "false_77@lid_K2", "", chat("77@lid", false, 200)); got != nil {
		t.Fatalf("nomor belum dikenal tidak boleh jadi leads: %+v", got)
	}
	n := record(t, s, "false_6282222@c.us_K2", "6282222", chat("6282222@c.us", false, 200))
	if n == nil || n.Status != "membalas" || n.LastInboundAt != 200 {
		t.Fatalf("leads harus dibuat dari pesan itu: %+v", n)
	}
	// Datang lagi tanpa nomor: tetap satu baris.
	record(t, s, "false_77@lid_K2", "", chat("77@lid", false, 200))
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&total); err != nil || total != 2 {
		t.Fatalf("harus dua baris pesan, dapat %d (%v)", total, err)
	}
}

// Nomor yang sudah pernah dichat lalu diimpor: riwayatnya ikut, dan tidak
// masuk antrian pesan pertama.
func TestImporMenyambungkanPesanLama(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	record(t, s, "true_6281111@c.us_K1", "6281111", chat("6281111@c.us", true, 100))
	if _, err := s.ImportLeads(ctx, []Lead{{Phone: "6281111", Draft: "Halo"}, {Phone: "6282222", Draft: "Halo"}}); err != nil {
		t.Fatal(err)
	}
	l, _ := s.GetLeadByPhone(ctx, "6281111")
	if l.Status != "sudah_dichat" || l.LastOutboundAt != 100 || l.WASession != "nomor1" || l.Draft != "" {
		t.Fatalf("leads yang sudah pernah dichat: %+v", l)
	}
	if m, _ := s.LeadMessages(ctx, l.ID, 10); len(m) != 1 {
		t.Fatalf("riwayat harus ikut, dapat %d pesan", len(m))
	}
	if n, _ := s.CountQueued(ctx); n != 1 {
		t.Fatalf("hanya leads baru yang mengantre, dapat %d", n)
	}
}

func TestCekUlangMengembalikanKeAntrian(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	s.ImportLeads(ctx, []Lead{{Phone: "6281111", Draft: "Halo"}})
	check := func(note string, want int) {
		t.Helper()
		s.SetWACheck(ctx, "6281111", "invalid", time.Now())
		s.SetAutoError(ctx, 1, note)
		if err := s.SetWACheck(ctx, "6281111", "ok", time.Now()); err != nil {
			t.Fatal(err)
		}
		if n, _ := s.CountQueued(ctx); n != want {
			t.Fatalf("%q: antrian %d, harus %d", note, n, want)
		}
	}
	check("nomor 6281111 tidak terdaftar di WhatsApp", 1)
	check("Hasil kirim tidak pasti, pesan mungkin sudah sampai.", 0) // alasan lain tetap ditahan
}

// Tanggal catatan memakai hari WIB walau server berjalan dalam UTC.
func TestTanggalCatatanWIB(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	s.ImportLeads(ctx, []Lead{{Phone: "6281111"}})
	at := time.Date(2026, 12, 18, 5, 30, 0, 0, WIB).UTC()
	if err := s.MarkAutoSent(ctx, 1, "vps1", "nomor1", at); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.GetLead(ctx, 1); !strings.HasPrefix(l.Notes, "2026-12-18: ") {
		t.Fatalf("catatan: %q", l.Notes)
	}
}

// Pesan dari database lama mendapat msg_key, jadi tetap dikenali.
func TestMigrasiKunciPesan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s := open(t, path)
	l := record(t, s, "false_99@lid_K1", "6281111", chat("99@lid", false, 100))
	s.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP INDEX messages_key; ALTER TABLE messages DROP COLUMN msg_key`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s = open(t, path)
	record(t, s, "false_6281111@c.us_K1", "6281111", chat("6281111@c.us", false, 100))
	if m, _ := s.LeadMessages(context.Background(), l.ID, 10); len(m) != 1 {
		t.Fatalf("pesan lama harus dikenali, dapat %d", len(m))
	}
}
