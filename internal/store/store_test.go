package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func msg(server, session string, fromMe bool, ts int64) Message {
	return Message{Server: server, Session: session, ChatID: "x@c.us", FromMe: fromMe, Body: "hai", TS: ts}
}

func TestLeadAccountFollowsLatestMessage(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	if _, err := s.ImportLeads(ctx, []Lead{{Phone: "6281111", Name: "A"}, {Phone: "6282222", Name: "B"}}); err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetLeadByPhone(ctx, "6281111")
	if a.WAServer != "" || a.WASession != "" {
		t.Fatalf("leads baru belum punya nomor, dapat %s/%s", a.WAServer, a.WASession)
	}

	if _, err := s.RecordMessage(ctx, "m1", "6281111", msg("vps1", "nomor1", true, 100)); err != nil {
		t.Fatal(err)
	}
	a, _ = s.GetLeadByPhone(ctx, "6281111")
	if a.WAServer != "vps1" || a.WASession != "nomor1" || a.Status != "sudah_dichat" {
		t.Fatalf("setelah kirim: %+v", a)
	}

	// Balasan masuk lewat nomor lain yang lebih baru: nomor ikut pindah.
	s.RecordMessage(ctx, "m2", "6281111", msg("vps2", "nomor2", false, 200))
	a, _ = s.GetLeadByPhone(ctx, "6281111")
	if a.WAServer != "vps2" || a.WASession != "nomor2" || a.Status != "membalas" {
		t.Fatalf("setelah balasan: %+v", a)
	}

	// Webhook terlambat untuk pesan lama tidak boleh menimpa nomor terbaru.
	s.RecordMessage(ctx, "m0", "6281111", msg("vps1", "nomor1", true, 50))
	a, _ = s.GetLeadByPhone(ctx, "6281111")
	if a.WASession != "nomor2" {
		t.Fatalf("pesan lama menimpa nomor: %+v", a)
	}

	// Nomor asing yang chat duluan jadi leads baru, langsung tercatat nomornya.
	n, err := s.RecordMessage(ctx, "m3", "6289999", msg("vps1", "nomor1", false, 300))
	if err != nil || n == nil || n.WASession != "nomor1" {
		t.Fatalf("leads masuk: %+v %v", n, err)
	}

	// Filter per nomor.
	got, _ := s.ListLeads(ctx, LeadFilter{Account: Account{Session: "nomor1"}}, 50)
	if len(got) != 1 || got[0].Phone != "6289999" {
		t.Fatalf("filter nomor1: %+v", got)
	}
	got, _ = s.ListLeads(ctx, LeadFilter{Account: Account{Server: "vps2", Session: "nomor2"}}, 50)
	if len(got) != 1 || got[0].Phone != "6281111" {
		t.Fatalf("filter vps2/nomor2: %+v", got)
	}
	got, _ = s.ListLeads(ctx, LeadFilter{Account: Account{Session: "-"}}, 50)
	if len(got) != 1 || got[0].Phone != "6282222" {
		t.Fatalf("filter belum dipegang: %+v", got)
	}

	// Atur manual lalu kosongkan.
	b, _ := s.GetLeadByPhone(ctx, "6282222")
	b, err = s.UpdateLead(ctx, b.ID, LeadUpdate{Account: &[2]string{"vps1", "nomor1"}})
	if err != nil || b.WASession != "nomor1" {
		t.Fatalf("atur manual: %+v %v", b, err)
	}
	if _, err := s.UpdateLead(ctx, b.ID, LeadUpdate{Account: &[2]string{"vps1", ""}}); err == nil {
		t.Fatal("server tanpa sesi harus ditolak")
	}
	b, _ = s.UpdateLead(ctx, b.ID, LeadUpdate{Account: &[2]string{"", ""}})
	if b.WAServer != "" || b.WASession != "" {
		t.Fatalf("kosongkan: %+v", b)
	}

	// Follow up per nomor.
	day := "2026-12-17"
	s.UpdateLead(ctx, a.ID, LeadUpdate{NextFollowup: &day})
	fu, _ := s.ListFollowups(ctx, day, Account{Session: "nomor2"}, 50)
	if len(fu) != 1 || fu[0].ID != a.ID {
		t.Fatalf("follow up nomor2: %+v", fu)
	}
	fu, _ = s.ListFollowups(ctx, day, Account{Session: "nomor1"}, 50)
	if len(fu) != 0 {
		t.Fatalf("follow up nomor1 harus kosong: %+v", fu)
	}
}

// Database dari versi sebelumnya (tanpa kolom nomor WA) dimigrasi dan
// nomornya diisi dari pesan terakhir.
func TestMigrateOldDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
CREATE TABLE leads (
	id INTEGER PRIMARY KEY AUTOINCREMENT, phone TEXT NOT NULL UNIQUE, name TEXT NOT NULL DEFAULT '',
	category TEXT NOT NULL DEFAULT '', address TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'belum_dichat', notes TEXT NOT NULL DEFAULT '', next_followup TEXT NOT NULL DEFAULT '',
	last_inbound_at INTEGER NOT NULL DEFAULT 0, last_outbound_at INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE TABLE messages (id TEXT PRIMARY KEY, lead_id INTEGER REFERENCES leads(id), server TEXT NOT NULL,
	session TEXT NOT NULL, chat_id TEXT NOT NULL, from_me INTEGER NOT NULL, body TEXT NOT NULL DEFAULT '', ts INTEGER NOT NULL);
INSERT INTO leads (id, phone, created_at, updated_at) VALUES (1, '6281111', 1, 1), (2, '6282222', 1, 1);
INSERT INTO messages VALUES ('a', 1, 'vps1', 'nomor1', 'x', 1, 'lama', 10), ('b', 1, 'vps2', 'nomor2', 'x', 0, 'baru', 20);`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	s := open(t, path)
	l1, err := s.GetLead(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if l1.WAServer != "vps2" || l1.WASession != "nomor2" {
		t.Fatalf("migrasi harus pakai pesan terakhir, dapat %s/%s", l1.WAServer, l1.WASession)
	}
	l2, _ := s.GetLead(context.Background(), 2)
	if l2.WASession != "" {
		t.Fatalf("leads tanpa pesan harus kosong, dapat %q", l2.WASession)
	}
	s.Close()
	open(t, path) // dibuka ulang: migrasi tidak boleh gagal kedua kalinya
}
