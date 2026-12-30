package httpapi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

type deleteEnv struct {
	*env
	ids map[string]int64
}

// setupDeleteLeads: satu leads untuk tiap keadaan yang boleh dan tidak boleh
// dihapus. Semuanya berstatus belum_dichat kecuali "minat".
func setupDeleteLeads(t *testing.T) *deleteEnv {
	t.Helper()
	e, ctx := setup(t), context.Background()
	phones := map[string]string{
		"mati1": "628111110001", "mati2": "628111110002", "minat": "628111110003", "valid": "628111110004", "belum": "628111110005",
		"stop": "628111110006", "chat": "628111110007", "chatlepas": "628111110008", "keluar": "628111110009",
	}
	d := &deleteEnv{e, map[string]int64{}}
	st := e.app.Store
	for name, phone := range phones {
		if _, err := st.ImportLeads(ctx, []store.Lead{{Phone: phone, Name: name, Category: "Bimbel"}}); err != nil {
			t.Fatal(err)
		}
		l, err := st.GetLeadByPhone(ctx, phone)
		if err != nil {
			t.Fatal(err)
		}
		d.ids[name] = l.ID
		if state := map[string]string{"valid": "ok", "belum": ""}[name]; name != "belum" {
			if state == "" {
				state = "invalid"
			}
			if err := st.SetWACheck(ctx, phone, state, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
	}
	minat := "minat"
	if _, err := st.UpdateLead(ctx, d.ids["minat"], store.LeadUpdate{Status: &minat}); err != nil {
		t.Fatal(err)
	}
	if err := st.OptOut(ctx, phones["stop"], time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	// Riwayat yang tertaut ke leads, dan yang hanya cocok nomornya.
	for name, m := range map[string]store.Message{
		"chat":      {Server: "vps1", Session: "nomor1", ChatID: "9@lid", Body: "halo", TS: 5},
		"chatlepas": {Server: "vps1", Session: "nomor1", ChatID: phones["chatlepas"] + "@c.us", FromMe: true, Body: "halo", TS: 5},
	} {
		if _, err := st.RecordMessage(ctx, "pesan-"+name, phones[name], m); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.MarkAutoSent(ctx, d.ids["keluar"], "vps1", "nomor1", time.Now()); err != nil {
		t.Fatal(err)
	}
	// Pesan dan auto kirim mengubah status; kembalikan supaya filternya cocok dan
	// yang melindungi benar-benar riwayatnya.
	baru := "belum_dichat"
	for _, name := range []string{"chat", "chatlepas", "keluar"} {
		if _, err := st.UpdateLead(ctx, d.ids[name], store.LeadUpdate{Status: &baru}); err != nil {
			t.Fatal(err)
		}
		if err := st.SetWACheck(ctx, phones[name], "invalid", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func (d *deleteEnv) call(t *testing.T, args map[string]any) (app.LeadDeleteResult, string) {
	t.Helper()
	_, out := d.callTool(t, "/mcp/admin", "token-admin", "delete_leads", args)
	text, isErr := resultText(t, out)
	if isErr {
		return app.LeadDeleteResult{}, text
	}
	var r app.LeadDeleteResult
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		t.Fatalf("%v: %s", err, text)
	}
	return r, ""
}

func (d *deleteEnv) left(t *testing.T) []string {
	t.Helper()
	out := []string{}
	for name, id := range d.ids {
		if _, err := d.app.Store.GetLead(context.Background(), id); err == nil {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func (d *deleteEnv) want(names ...string) []int64 {
	var out []int64
	for _, n := range names {
		out = append(out, d.ids[n])
	}
	slices.Sort(out)
	return out
}

func with(args map[string]any, k string, v any) map[string]any {
	out := map[string]any{k: v}
	for key, x := range args {
		if key != k {
			out[key] = x
		}
	}
	return out
}

func TestDeleteLeadsFilter(t *testing.T) {
	d := setupDeleteLeads(t)
	ctx := context.Background()
	filter := map[string]any{"status": "belum_dichat", "wa_check": "invalid"}
	p, e := d.call(t, filter)
	if e != "" || p.Deleted || p.ConfirmCode == "" || p.Count != 2 || !slices.Equal(p.IDs, d.want("mati1", "mati2")) {
		t.Fatalf("pratinjau: %q %+v", e, p)
	}
	if p.Kept[store.KeepStop] != 1 || p.Kept[store.KeepChat] != 3 || p.Kept[store.KeepValid] != 0 || !strings.Contains(p.Note, "BELUM dihapus") {
		t.Fatalf("dilindungi: %+v", p)
	}
	if n := len(d.left(t)); n != 9 {
		t.Fatalf("pratinjau menghapus: sisa %d", n)
	}
	// Kode salah, atau untuk filter lain, ditolak dan hangus.
	if _, e := d.call(t, with(filter, "confirm_code", "salah")); !strings.Contains(e, "kode konfirmasi") {
		t.Fatalf("%q", e)
	}
	if _, e := d.call(t, map[string]any{"wa_check": "invalid", "confirm_code": p.ConfirmCode}); !strings.Contains(e, "kode konfirmasi") {
		t.Fatalf("%q", e)
	}
	if _, e := d.call(t, with(filter, "confirm_code", p.ConfirmCode)); !strings.Contains(e, "kode konfirmasi") {
		t.Fatalf("kode hangus: %q", e)
	}

	// Setelah pratinjau, satu nomor ternyata valid dan satu leads baru cocok:
	// keduanya tidak ikut.
	p, _ = d.call(t, filter)
	if err := d.app.Store.SetWACheck(ctx, "628111110002", "ok", time.Now()); err != nil {
		t.Fatal(err)
	}
	d.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "628111110010", Name: "baru"}})
	d.app.Store.SetWACheck(ctx, "628111110010", "invalid", time.Now())
	r, e := d.call(t, with(filter, "confirm_code", p.ConfirmCode))
	if e != "" || !r.Deleted || !slices.Equal(r.IDs, d.want("mati1")) || !slices.Equal(r.Skipped, d.want("mati2")) {
		t.Fatalf("hapus: %q %+v", e, r)
	}
	if _, err := d.app.Store.GetLeadByPhone(ctx, "628111110010"); err != nil {
		t.Fatal("leads yang tidak dipratinjau ikut terhapus")
	}
	if got := d.left(t); len(got) != 8 || slices.Contains(got, "mati1") {
		t.Fatalf("sisa: %v", got)
	}
	if _, e := d.call(t, with(filter, "confirm_code", p.ConfirmCode)); e == "" {
		t.Fatal("kode dipakai dua kali")
	}

	// STOP dan riwayat chat utuh.
	stops, err := d.app.Store.OptOuts(ctx)
	if err != nil || len(stops) != 1 {
		t.Fatalf("STOP: %v %v", stops, err)
	}
	if ms, err := d.app.Store.LeadMessages(ctx, d.ids["chat"], 10); err != nil || len(ms) != 1 {
		t.Fatalf("riwayat: %v %v", ms, err)
	}

	// Audit: jumlah dan ID, tersimpan sebagai tindakan tersendiri.
	log, err := d.app.Store.AuditLog(ctx, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, a := range log {
		if a.Action == "hapus_leads" {
			n++
			if a.Actor != "mcp-admin" || a.Target != "status=belum_dichat wa_check=invalid" || a.Detail != "1 leads: "+strings.Trim(strings.Join(strings.Fields(jsonText(r.IDs)), ""), "[]") {
				t.Errorf("audit: %+v", a)
			}
		}
	}
	if n != 1 {
		t.Errorf("audit hapus_leads: %d", n)
	}
}

func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestDeleteLeadsSatuan(t *testing.T) {
	d := setupDeleteLeads(t)
	var all []int64
	for _, id := range d.ids {
		all = append(all, id)
	}
	// Memilih ID langsung tidak menembus perlindungan.
	p, e := d.call(t, map[string]any{"lead_ids": all})
	if e != "" || !slices.Equal(p.IDs, d.want("mati1", "mati2", "minat")) || p.Kept[store.KeepValid] != 1 || p.Kept[store.KeepUnchecked] != 1 || p.Kept[store.KeepStop] != 1 || p.Kept[store.KeepChat] != 3 {
		t.Fatalf("%q %+v", e, p)
	}
	// Belum dicek hanya kalau diminta khusus.
	if p, _ := d.call(t, map[string]any{"wa_check": "none"}); !slices.Equal(p.IDs, d.want("belum")) {
		t.Fatalf("none: %+v", p)
	}
	one := map[string]any{"lead_ids": []int64{d.ids["mati1"]}}
	p, _ = d.call(t, one)
	if r, e := d.call(t, with(one, "confirm_code", p.ConfirmCode)); e != "" || r.Count != 1 || len(d.left(t)) != 8 {
		t.Fatalf("%q %+v", e, r)
	}
	if p, _ := d.call(t, map[string]any{"lead_ids": []int64{d.ids["valid"]}}); p.Count != 0 || p.ConfirmCode != "" {
		t.Fatalf("valid: %+v", p)
	}
	// Sasaran yang keliru ditolak, bukan melebar.
	for name, args := range map[string]map[string]any{
		"kosong":         {},
		"ID teks":        {"lead_ids": []any{"abc"}, "status": "belum_dichat"},
		"ID kosong":      {"lead_ids": []any{}, "status": "belum_dichat"},
		"ID nol":         {"lead_ids": []any{0}},
		"wa_check ok":    {"wa_check": "ok"},
		"wa_check salah": {"wa_check": "ngawur", "status": "belum_dichat"},
		"status salah":   {"status": "ngawur", "wa_check": "invalid"},
		"server saja":    {"server": "vps1", "status": "belum_dichat"},
	} {
		if p, e := d.call(t, args); e == "" {
			t.Errorf("%s diterima: %+v", name, p)
		}
	}
	// Token harian tidak punya tool ini.
	_, out := d.callTool(t, "/mcp", "token-harian", "delete_leads", one)
	if _, ok := out["error"]; !ok {
		t.Errorf("token harian: %v", out)
	}
}

func TestDeleteLeadsDashboard(t *testing.T) {
	d := setupDeleteLeads(t)
	call := adminLogin(t, d.env)
	var p, r app.LeadDeleteResult
	body := map[string]any{"status": "belum_dichat", "wa_check": "invalid"}
	if code := call("POST", "/api/leads/delete-filter", body, &p); code != 200 || p.Count != 2 || p.ConfirmCode == "" || len(d.left(t)) != 9 {
		t.Fatalf("%d %+v", code, p)
	}
	// Kode dari dashboard tidak berlaku di MCP.
	if _, e := d.call(t, with(body, "confirm_code", p.ConfirmCode)); e == "" {
		t.Fatal("kode dashboard dipakai lewat MCP")
	}
	call("POST", "/api/leads/delete-filter", body, &p)
	if code := call("POST", "/api/leads/delete-filter", with(body, "confirm_code", p.ConfirmCode), &r); code != 200 || !r.Deleted || r.Count != 2 || len(d.left(t)) != 7 {
		t.Fatalf("%d %+v", code, r)
	}
	if code := call("POST", "/api/leads/delete-filter", map[string]any{}, nil); code != 400 {
		t.Errorf("tanpa filter: %d", code)
	}
}
