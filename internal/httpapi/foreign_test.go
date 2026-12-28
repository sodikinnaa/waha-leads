package httpapi

import (
	"context"
	"testing"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Leads luar negeri dari chat masuk tersimpan tanpa "+". Membalasnya tidak
// boleh menyasar nomor Indonesia yang mirip.
func TestBalasLeadsLuarNegeri(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.app.Store.RecordMessage(ctx, "false_819012345678@c.us_K1", "819012345678", store.Message{
		Server: "vps1", Session: "nomor1", ChatID: "819012345678@c.us", Body: "hello", TS: 100}); err != nil {
		t.Fatal(err)
	}
	// Tanpa session: nomor pemegang leads ikut ditemukan.
	p, err := e.app.PrepareSend(ctx, "", "", "819012345678", "hi")
	if err != nil {
		t.Fatal(err)
	}
	if p.To != "819012345678@c.us" || p.Session != "nomor1" {
		t.Fatalf("tujuan salah: %+v", p)
	}
	rep, err := e.app.CheckNumbers(ctx, "", "nomor1", []string{"819012345678"})
	if err != nil || rep.Results[0].Phone != "819012345678" {
		t.Fatalf("cek nomor leads: %+v %v", rep, err)
	}
}
