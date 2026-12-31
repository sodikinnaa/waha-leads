package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

type monitorEnv struct{ *replyEnv }

// beat menjalankan semua proses latar sekali, seperti di server.
func (m *monitorEnv) beat() {
	ctx := context.Background()
	m.app.AutoReplyTick(ctx)
	m.app.FollowUpDraftTick(ctx)
	m.app.FollowUpSendTick(ctx)
	m.app.InsightTick(ctx)
	m.app.RecapTick(ctx)
}

// tool memanggil tool admin dan membaca structuredContent-nya. Tidak satu pun
// hasil boleh memuat rahasia.
func (m *monitorEnv) tool(t *testing.T, name string, args map[string]any, out any) string {
	t.Helper()
	_, r := m.callTool(t, "/mcp/admin", "token-admin", name, args)
	text, isErr := resultText(t, r)
	for _, secret := range []string{aiKey, "…" + aiKey[len(aiKey)-4:], "rahasia-webhook", "token-admin", "token-harian", "secret="} {
		if strings.Contains(text, secret) {
			t.Errorf("%s memuat rahasia %q: %s", name, secret, text)
		}
	}
	if isErr {
		return text
	}
	res := r["result"].(map[string]any)
	if res["structuredContent"] == nil {
		t.Fatalf("%s tanpa structuredContent: %s", name, text)
	}
	b, _ := json.Marshal(res["structuredContent"])
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatal(err)
		}
	}
	return ""
}

func (m *monitorEnv) system(t *testing.T) app.SystemStatus {
	t.Helper()
	var st app.SystemStatus
	if e := m.tool(t, "system_status", nil, &st); e != "" {
		t.Fatal(e)
	}
	return st
}

func wantState(t *testing.T, what string, h app.Health, state string) {
	t.Helper()
	if h.State != state || h.Healthy != (state == app.StateHealthy) || state != app.StateHealthy && state != app.StateRunning && len(h.Problems) == 0 && h.Enabled {
		t.Errorf("%s: %+v, harusnya %s", what, h, state)
	}
}

func TestMonitorKeadaan(t *testing.T) {
	m := &monitorEnv{setupReply(t, true)}

	// Belum ada proses yang berputar: menyala, tapi belum berjalan.
	st := m.system(t)
	wantState(t, "sebelum berputar", st.AutoReply.Health, app.StateEnabled)
	wantState(t, "follow up mati", st.FollowUp.Health, app.StateDisabled)

	// Berputar, tapi belum ada webhook: berjalan, belum terbukti.
	m.beat()
	st = m.system(t)
	wantState(t, "belum ada webhook", st.AutoReply.Numbers[0].Health, app.StateRunning)

	m.in(t, "A", "Halo")
	m.tick(30 * time.Second)
	m.wantSent(t, 1)
	m.beat()
	st = m.system(t)
	wantState(t, "nomor", st.AutoReply.Numbers[0].Health, app.StateHealthy)
	wantState(t, "auto balas", st.AutoReply.Health, app.StateHealthy)
	wantState(t, "AI", st.AI.Health, app.StateHealthy)
	if st.State != app.StateHealthy || len(st.Problems) > 0 || st.AI.Model != "model-a" || st.AutoReply.Numbers[0].Persona != "Ramah" ||
		st.AutoReply.LastAutoReply == "" || st.AutoReply.Numbers[0].LastCustomerMessage == "" || len(st.Workers) != 5 {
		t.Fatalf("sehat: %+v %+v", st, st.AutoReply)
	}

	// AI gagal.
	m.ai.mu.Lock()
	m.ai.status = 500
	m.ai.mu.Unlock()
	m.app.CheckAI(context.Background(), m.prov.ID)
	st = m.system(t)
	wantState(t, "AI gagal", st.AI.Health, app.StateError)
	wantState(t, "auto balas saat AI gagal", st.AutoReply.Health, app.StateError)
	if st.State != "degraded" || len(st.Problems) == 0 {
		t.Fatalf("AI gagal: %s %v", st.State, st.Problems)
	}
	m.ai.mu.Lock()
	m.ai.status = 0
	m.ai.mu.Unlock()
	m.app.CheckAI(context.Background(), m.prov.ID)

	// Dijeda.
	var p app.ReplyPauseResult
	if e := m.tool(t, "pause_auto_reply", map[string]any{"session": "nomor1", "minutes": 60}, &p); e != "" || !p.Paused || p.Until == "" || p.Contact != "" {
		t.Fatalf("jeda: %s %+v", e, p)
	}
	st = m.system(t)
	wantState(t, "dijeda", st.AutoReply.Health, app.StatePaused)
	m.tool(t, "pause_auto_reply", map[string]any{"session": "nomor1", "resume": true}, nil)

	// Prosesnya macet.
	m.now = m.now.Add(20 * time.Minute)
	wantState(t, "macet", m.system(t).AutoReply.Health, app.StateError)
	m.beat()

	// Di luar jam aktif bukan kerusakan.
	m.put(t, 200, map[string]any{"number": m.number(map[string]any{"start_hour": 1, "end_hour": 2})})
	st = m.system(t)
	wantState(t, "di luar jam", st.AutoReply.Numbers[0].Health, app.StateEnabled)
	if st.State != app.StateHealthy {
		t.Errorf("di luar jam: %s %v", st.State, st.Problems)
	}

	// Webhook dilepas: tidak ada yang bisa menerima pesan.
	if _, err := m.app.SetWebhook(context.Background(), "vps1", "nomor1", false); err != nil {
		t.Fatal(err)
	}
	st = m.system(t)
	wantState(t, "webhook lepas", st.AutoReply.Numbers[0].Health, app.StateError)
	if st.State != app.StateError {
		t.Errorf("webhook lepas: %s", st.State)
	}

	m.put(t, 200, map[string]any{"enabled": false})
	wantState(t, "dimatikan", m.system(t).AutoReply.Health, app.StateDisabled)
	if e := m.tool(t, "system_status", map[string]any{"session": "asing"}, nil); !strings.Contains(e, "tidak ada") {
		t.Errorf("sesi asing: %q", e)
	}
	m.wantSent(t, 1)
}

func TestMonitorWebhook(t *testing.T) {
	m := &monitorEnv{setupReply(t, false)}
	get := func() app.WebhookStatus {
		t.Helper()
		var out struct{ Sessions []app.WebhookStatus }
		if e := m.tool(t, "webhook_status", map[string]any{"session": "nomor1"}, &out); e != "" || len(out.Sessions) != 1 {
			t.Fatalf("%s %+v", e, out)
		}
		return out.Sessions[0]
	}
	w := get()
	wantState(t, "belum pernah", w.Health, app.StateRunning)
	if w.LastReceived != "" || w.EventsToday != 0 {
		t.Fatalf("%+v", w)
	}
	m.out(t, "KITA", "Halo dari CS")
	if w = get(); w.LastReceived == "" || w.LastCustomerMessage != "" || w.EventsToday != 1 {
		t.Fatalf("pesan kita: %+v", w)
	}
	m.now = m.now.Add(time.Minute)
	m.in(t, "A", "isi pesan pelanggan")
	w = get()
	wantState(t, "sehat", w.Health, app.StateHealthy)
	if w.LastCustomerMessage == "" || w.EventsToday != 2 {
		t.Fatalf("%+v", w)
	}
	// Webhook yang gagal diproses tercatat beserta alasannya, lalu pulih.
	m.now = m.now.Add(time.Minute)
	resp, err := http.Post(m.srv.URL+"/webhook/waha/vps1?secret=rahasia-webhook", "application/json", strings.NewReader(`{"event":"message","session":"nomor1","payload":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	w = get()
	wantState(t, "gagal", w.Health, app.StateError)
	if w.LastError == "" || w.LastErrorAt == "" {
		t.Fatalf("%+v", w)
	}
	m.now = m.now.Add(time.Minute)
	m.in(t, "B", "lagi")
	wantState(t, "pulih", get().Health, app.StateHealthy)
	m.now = m.now.Add(24 * time.Hour)
	if n := get().EventsToday; n != 0 {
		t.Errorf("hari baru: %d", n)
	}
}

func TestMonitorLeadsDanAntrean(t *testing.T) {
	m := &monitorEnv{setupReply(t, false)}
	m.beat()
	lead := func() app.LeadAIStatus {
		t.Helper()
		var out app.LeadAIStatus
		if e := m.tool(t, "get_lead_ai_status", map[string]any{"lead_id": m.lead.ID}, &out); e != "" {
			t.Fatal(e)
		}
		return out
	}
	queue := func() (q app.QueueStatus) {
		t.Helper()
		if e := m.tool(t, "queue_status", map[string]any{"session": "nomor1"}, &q); e != "" {
			t.Fatal(e)
		}
		return q
	}
	l := lead()
	if !l.AutoReply.WouldReply || !l.CanContact || l.AutoReply.Persona != "Ramah" || l.AutoReply.Model != "model-a" || l.FollowUp.Eligible || l.Insight != nil {
		t.Fatalf("awal: %+v %+v %+v", l, l.AutoReply, l.FollowUp)
	}
	m.in(t, "A", "Halo")
	if q := queue(); q.AutoReply.Pending != 1 || !q.AutoReply.Processed || q.AutoReply.OldestPending == "" {
		t.Fatalf("menunggu: %+v", q.AutoReply)
	}
	m.tick(30 * time.Second)
	if q := queue(); q.AutoReply.WaitingReview != 1 || q.AutoReply.Pending != 0 {
		t.Fatalf("ditinjau: %+v", q.AutoReply)
	}

	// CS membalas sendiri: dijeda, dan pesan berikutnya dilewati dengan alasannya.
	m.now = m.now.Add(time.Minute)
	m.out(t, "CS", "Saya bantu ya Bu")
	m.now = m.now.Add(time.Minute)
	m.in(t, "B", "Terima kasih")
	l = lead()
	if l.AutoReply.WouldReply || !l.AutoReply.Paused || l.AutoReply.PausedUntil == "" || l.AutoReply.LastSkip == nil || l.AutoReply.LastSkip.Reason != store.ReplyBlocks["dijeda"] || l.AutoReply.Last == nil {
		t.Fatalf("dijeda: %+v", l.AutoReply)
	}
	if q := queue(); len(q.Skipped) != 1 || q.Skipped[0].Count != 1 || q.AutoReply.Discarded != 1 {
		t.Fatalf("dilewati: %+v", q)
	}

	// Minta berhenti: tidak ada kiriman apa pun, termasuk contoh dari AI.
	m.now = m.now.Add(time.Minute)
	m.in(t, "C", "STOP")
	l = lead()
	if l.CanContact || l.OptedOutAt == "" || l.AutoReply.WouldReply || l.FollowUp.Eligible {
		t.Fatalf("STOP: %+v", l)
	}
	asked := m.asked()
	var ft app.FollowUpTest
	if e := m.tool(t, "test_followup", map[string]any{"lead_id": m.lead.ID}, &ft); e != "" || ft.Message != "" || m.asked() != asked {
		t.Fatalf("coba ke yang STOP: %s %+v", e, ft)
	}
	if e := m.tool(t, "test_followup", nil, &ft); e != "" || ft.Message == "" || m.asked() != asked+1 {
		t.Fatalf("coba: %s %+v", e, ft)
	}

	var u app.AIUsageStats
	if e := m.tool(t, "ai_usage_stats", map[string]any{"purpose": "auto_balas"}, &u); e != "" || u.Total.Calls != 1 || u.Total.TokensIn != 1000 || len(u.Rows) != 1 || len(u.Daily) != 1 || len(u.Sessions) != 1 || u.LastOK == "" {
		t.Fatalf("pemakaian: %s %+v", e, u)
	}

	// Data ikut hilang saat leads dihapus.
	if _, err := m.app.Store.DeleteLeads(context.Background(), []int64{m.lead.ID}); err != nil {
		t.Fatal(err)
	}
	if k, err := m.app.Store.LastSkip(context.Background(), "vps1", "nomor1", m.lead.Phone); err != nil || k != nil {
		t.Errorf("jejak tertinggal: %+v %v", k, err)
	}
	for _, args := range []map[string]any{{}, {"lead_id": 0}, {"phone": "628999999999"}} {
		if e := m.tool(t, "get_lead_ai_status", args, nil); e == "" {
			t.Errorf("%v harus ditolak", args)
		}
	}

	if e := m.tool(t, "ai_usage_stats", map[string]any{"days": 0}, nil); e == "" {
		t.Error("days 0 harus ditolak")
	}
	m.wantSent(t, 0)
}

func TestMCPAturFollowUp(t *testing.T) {
	m := &monitorEnv{setupReply(t, false)}
	cfg := func() app.FollowUpConfig {
		t.Helper()
		c, err := m.app.FollowUp(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	call := func(name string, args map[string]any) (p app.ReplyPreview) {
		t.Helper()
		if e := m.tool(t, name, args, &p); e != "" {
			t.Fatalf("%s %v: %s", name, args, e)
		}
		return p
	}
	// Mode draft: langsung berlaku.
	if p := call("configure_followup", map[string]any{"days": []int{1, 3}, "daily_limit": 5, "scope": "minat"}); !p.Applied {
		t.Fatalf("%+v", p)
	}
	if c := cfg(); len(c.Days) != 2 || c.DailyLimit != 5 || c.Scope != "minat" || c.StartHour != 8 {
		t.Fatalf("%+v", c)
	}
	if p := call("toggle_followup", map[string]any{"enabled": true}); !p.Applied || !cfg().Enabled {
		t.Fatalf("%+v", p)
	}
	// Otomatis: simulasi dan pratinjau tidak mengubah apa pun.
	auto := map[string]any{"mode": "otomatis"}
	if p := call("configure_followup", map[string]any{"mode": "otomatis", "dry_run": true}); !p.DryRun || !p.NeedsConfirm || p.ConfirmCode != "" || p.Before == nil || p.After == nil || cfg().Auto {
		t.Fatalf("simulasi: %+v", p)
	}
	p := call("configure_followup", auto)
	if p.Applied || p.ConfirmCode == "" || !strings.Contains(strings.Join(p.Effects, " "), "TANPA ditinjau") || cfg().Auto {
		t.Fatalf("pratinjau: %+v", p)
	}
	// Kodenya tidak berlaku untuk perubahan lain, termasuk milik auto balas.
	if e := m.tool(t, "configure_auto_reply", map[string]any{"session": "nomor1", "mode": "otomatis", "confirm_code": p.ConfirmCode}, nil); e == "" {
		t.Fatal("kode fitur lain harus ditolak")
	}
	p = call("configure_followup", auto)
	auto["confirm_code"] = p.ConfirmCode
	if p = call("configure_followup", auto); !p.Applied || !cfg().Auto {
		t.Fatalf("terapkan: %+v", p)
	}
	if e := m.tool(t, "configure_followup", auto, nil); e == "" {
		t.Fatal("kode sekali pakai")
	}
	// Sudah otomatis: memperluas juga butuh persetujuan, mematikan tidak.
	if p = call("configure_followup", map[string]any{"scope": "semua"}); p.Applied || cfg().Scope != "minat" {
		t.Fatalf("memperluas: %+v", p)
	}
	if p = call("toggle_followup", map[string]any{"enabled": false}); !p.Applied || cfg().Enabled {
		t.Fatalf("matikan: %+v", p)
	}
	if p = call("toggle_followup", map[string]any{"enabled": true}); p.Applied || p.ConfirmCode == "" || cfg().Enabled {
		t.Fatalf("nyalakan: %+v", p)
	}
	if p = call("toggle_auto_reply", map[string]any{"enabled": false, "dry_run": true}); !p.DryRun || p.NeedsConfirm || !m.state(t).Config.Enabled {
		t.Fatalf("simulasi auto balas: %+v", p)
	}
	for _, args := range []map[string]any{{}, {"days": []int{3, 1}}, {"days": "2,4"}, {"days": []any{"2"}}, {"mode": "cepat"}, {"scope": "x"}, {"persona": "tidak ada"}, {"start_hour": 20, "end_hour": 8}, {"daily_limit": 0}, {"mode": "draft", "dry_run": "ya"}} {
		if e := m.tool(t, "configure_followup", args, nil); e == "" {
			t.Errorf("%v harus ditolak", args)
		}
	}
	_, r := m.callTool(t, "/mcp/admin", "token-admin", "audit_log", nil)
	text, _ := resultText(t, r)
	for _, want := range []string{`"configure_followup"`, `"toggle_followup"`, "simulasi", "pratinjau", "dikonfirmasi", "diterapkan"} {
		if !strings.Contains(text, want) {
			t.Errorf("audit log tidak memuat %s", want)
		}
	}
	for _, name := range []string{"configure_followup", "toggle_followup", "test_followup"} {
		if _, r := m.callTool(t, "/mcp", "token-harian", name, map[string]any{"enabled": false}); r["error"] == nil {
			t.Errorf("%s tidak boleh ada di token harian", name)
		}
	}
	for _, name := range []string{"system_status", "webhook_status", "queue_status", "ai_usage_stats"} {
		_, r := m.callTool(t, "/mcp", "token-harian", name, nil)
		if text, isErr := resultText(t, r); isErr {
			t.Errorf("%s: %s", name, text)
		}
	}
	m.wantSent(t, 0)
}

// Menyalakan fitur bisa melepas draft yang sudah disetujui, juga di mode draft.
func TestMCPFollowUpDraftTertahan(t *testing.T) {
	m := &monitorEnv{setupReply(t, false)}
	ctx := context.Background()
	if _, err := m.app.Store.InsertFollowUp(ctx, store.FollowUp{LeadID: m.lead.ID, Anchor: m.lead.LastOutboundAt, Step: 1, Body: "Halo", Status: store.FollowReview}, m.now); err != nil {
		t.Fatal(err)
	}
	if err := m.app.ApproveFollowUp(ctx, 1, ""); err != nil {
		t.Fatal(err)
	}
	var p app.ReplyPreview
	if e := m.tool(t, "toggle_followup", map[string]any{"enabled": true}, &p); e != "" || p.Applied || !strings.Contains(strings.Join(p.Effects, " "), "1 draft yang sudah disetujui") {
		t.Fatalf("%s %+v", e, p)
	}
}
