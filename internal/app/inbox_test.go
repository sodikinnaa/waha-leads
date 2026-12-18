package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestInboxWarning(t *testing.T) {
	noweb := errors.New(`WAHA membalas 400: {"message":"Enable NOWEB store \"config.noweb.store.enabled=True\" and \"config.noweb.store.full_sync=True\" when starting a new session."}`)
	if got := inboxWarning("nomor4", noweb); got != "nomor4: penyimpanan chat (NOWEB store) belum aktif di sesi WAHA ini, jadi daftar chat tidak bisa dibaca" {
		t.Fatalf("noweb: %q", got)
	}
	if got := inboxWarning("n", fmt.Errorf("baca: %w", context.DeadlineExceeded)); !strings.Contains(got, "terlalu lama") {
		t.Fatalf("timeout: %q", got)
	}
	long := inboxWarning("n", errors.New(strings.Repeat("x", 500)))
	if len([]rune(long)) > 170 || !strings.HasSuffix(long, "…") {
		t.Fatalf("pesan panjang harus dipotong: %d", len([]rune(long)))
	}
}
