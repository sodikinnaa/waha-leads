package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// Calon leads bisa disaring per status cek nomor WA, supaya pesan tidak
// diisikan ke nomor yang sudah ketahuan tidak terdaftar.
func TestQueueCandidatesFilterWACheck(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	if _, err := s.ImportLeads(ctx, []Lead{
		{Phone: "6281111", Name: "Valid", Category: "bimbel"},
		{Phone: "6282222", Name: "Mati", Category: "bimbel"},
		{Phone: "6283333", Name: "Belum dicek", Category: "laundry"},
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.SetWACheck(ctx, "6281111", "ok", now); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWACheck(ctx, "6282222", "invalid", now); err != nil {
		t.Fatal(err)
	}

	names := func(t DraftTarget) []string {
		leads, err := s.QueueCandidates(ctx, t)
		if err != nil {
			panic(err)
		}
		out := []string{}
		for _, l := range leads {
			out = append(out, l.Name)
		}
		return out
	}
	if got := names(DraftTarget{}); len(got) != 3 {
		t.Fatalf("tanpa filter harus 3, dapat %v", got)
	}
	if got := names(DraftTarget{WACheck: "ok"}); len(got) != 1 || got[0] != "Valid" {
		t.Fatalf("filter ok: %v", got)
	}
	if got := names(DraftTarget{WACheck: "invalid"}); len(got) != 1 || got[0] != "Mati" {
		t.Fatalf("filter invalid: %v", got)
	}
	if got := names(DraftTarget{WACheck: "none"}); len(got) != 1 || got[0] != "Belum dicek" {
		t.Fatalf("filter belum dicek: %v", got)
	}
	// Digabung dengan filter kategori.
	if got := names(DraftTarget{WACheck: "ok", Label: "bimbel"}); len(got) != 1 || got[0] != "Valid" {
		t.Fatalf("filter ok + kategori bimbel: %v", got)
	}
	if got := names(DraftTarget{WACheck: "ok", Label: "laundry"}); len(got) != 0 {
		t.Fatalf("filter ok + kategori laundry harus kosong, dapat %v", got)
	}
	if _, err := s.QueueCandidates(ctx, DraftTarget{WACheck: "ngawur"}); !errors.Is(err, ErrWACheck) {
		t.Fatalf("status tidak dikenal harus ditolak, dapat %v", err)
	}
}
