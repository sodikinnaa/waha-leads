package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/config"
	"github.com/sodikinnaa/waha-leads/internal/mcptools"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// fakeWAHA meniru endpoint WAHA yang dipakai.
type fakeWAHA struct {
	mu    sync.Mutex
	sent  []map[string]any
	inbox map[string]bool // chatId yang pernah membalas
}

func (f *fakeWAHA) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "kunci-waha" {
			http.Error(w, "no key", 401)
			return
		}
		json.NewEncoder(w).Encode([]map[string]any{
			{"name": "nomor1", "status": "WORKING", "me": map[string]any{"id": "6281111111111@c.us", "pushName": "Siap Digital"}},
		})
	})
	mux.HandleFunc("GET /api/contacts/check-exists", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("phone")
		json.NewEncoder(w).Encode(map[string]any{"numberExists": p != "6289999999999", "chatId": p + "@c.us"})
	})
	mux.HandleFunc("GET /api/{session}/chats/{chat}/messages", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		replied := f.inbox[r.PathValue("chat")]
		f.mu.Unlock()
		msgs := []map[string]any{}
		if replied {
			msgs = append(msgs, map[string]any{"id": "m1", "timestamp": time.Now().Unix(), "from": r.PathValue("chat"), "fromMe": false, "body": "halo"})
		}
		json.NewEncoder(w).Encode(msgs)
	})
	mux.HandleFunc("GET /api/{session}/chats/overview", func(w http.ResponseWriter, r *http.Request) {
		old := time.Now().Add(-30 * time.Hour).Unix()
		json.NewEncoder(w).Encode([]map[string]any{
			{"id": "6282222222222@c.us", "name": "Bimbel A", "lastMessage": map[string]any{"timestamp": old, "fromMe": false, "body": "berapa harganya?"}},
			{"id": "6283333333333@c.us", "name": "Kursus B", "lastMessage": map[string]any{"timestamp": old, "fromMe": true, "body": "siap kak"}},
			{"id": "123@g.us", "name": "Grup", "lastMessage": map[string]any{"timestamp": old, "fromMe": false, "body": "x"}},
		})
	})
	mux.HandleFunc("POST /api/sendText", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.sent = append(f.sent, body)
		f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"id": "sent-1", "fromMe": true})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("endpoint WAHA tak terduga: %s %s", r.Method, r.URL.Path)
		http.Error(w, "x", 404)
	})
	return mux
}

type env struct {
	srv  *httptest.Server
	waha *fakeWAHA
	app  *app.App
}

func setup(t *testing.T) *env {
	t.Helper()
	fw := &fakeWAHA{inbox: map[string]bool{}}
	ws := httptest.NewServer(fw.handler(t))
	t.Cleanup(ws.Close)

	hash, _ := bcrypt.GenerateFromPassword([]byte("rahasia-admin-123"), bcrypt.MinCost)
	cfg := &config.Config{
		Servers:           []config.Server{{Name: "vps1", URL: ws.URL, APIKey: "kunci-waha"}},
		MCPToken:          "token-harian",
		MCPAdminToken:     "token-admin",
		AdminUsername:     "admin",
		AdminPasswordHash: string(hash),
		WebhookSecret:     "rahasia-webhook",
	}
	cfg.ColdSendInterval.Duration = time.Hour
	cfg.UnrepliedAfter.Duration = 24 * time.Hour
	cfg.AdminSessionTTL.Duration = time.Hour

	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a := app.New(cfg, st)
	srv := httptest.NewServer(Handler(a))
	t.Cleanup(srv.Close)
	return &env{srv: srv, waha: fw, app: a}
}

// callTool memanggil tool MCP lewat HTTP (JSON-RPC, stateless).
func (e *env) callTool(t *testing.T, path, token, name string, args map[string]any) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	req, _ := http.NewRequest("POST", e.srv.URL+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return resp.StatusCode, nil
	}
	s := string(raw)
	if i := strings.Index(s, "data: "); i >= 0 { // respons SSE
		s = strings.TrimSpace(strings.SplitN(s[i+6:], "\n", 2)[0])
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("respons MCP tak terbaca: %s", raw)
	}
	return resp.StatusCode, out
}

func resultText(t *testing.T, out map[string]any) (string, bool) {
	t.Helper()
	res, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("tidak ada result: %v", out)
	}
	content := res["content"].([]any)
	text := content[0].(map[string]any)["text"].(string)
	isErr, _ := res["isError"].(bool)
	return text, isErr
}

func TestAuth(t *testing.T) {
	e := setup(t)
	if code, _ := e.callTool(t, "/mcp", "salah", "list_accounts", nil); code != 401 {
		t.Fatalf("token salah harus 401, dapat %d", code)
	}
	if code, _ := e.callTool(t, "/mcp/admin", "token-harian", "list_accounts", nil); code != 401 {
		t.Fatalf("token harian tidak boleh membuka admin, dapat %d", code)
	}
	_, out := e.callTool(t, "/mcp", "token-harian", "create_session", map[string]any{"session": "x"})
	if out["error"] == nil {
		t.Fatal("create_session tidak boleh ada di MCP harian")
	}
	if code, _ := e.callTool(t, "/mcp/admin", "token-admin", "list_accounts", nil); code != 200 {
		t.Fatalf("token admin harus bisa, dapat %d", code)
	}
}

func TestAdminLogin(t *testing.T) {
	e := setup(t)
	post := func(u, p string) (int, map[string]any) {
		b, _ := json.Marshal(map[string]string{"username": u, "password": p})
		resp, err := http.Post(e.srv.URL+"/api/admin/login", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	if code, _ := post("admin", "salah"); code != 401 {
		t.Fatalf("password salah harus 401, dapat %d", code)
	}
	code, out := post("admin", "rahasia-admin-123")
	if code != 200 {
		t.Fatalf("login gagal: %d", code)
	}
	tok := out["token"].(string)
	// Token login bisa membuka MCP admin dan API admin.
	if code, _ := e.callTool(t, "/mcp/admin", tok, "list_accounts", nil); code != 200 {
		t.Fatalf("token login harus bisa membuka MCP admin, dapat %d", code)
	}
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/accounts", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("/api/accounts: %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestSendFlowWithColdInterval(t *testing.T) {
	e := setup(t)
	// Langkah 1: pratinjau, belum terkirim.
	_, out := e.callTool(t, "/mcp", "token-harian", "send_message",
		map[string]any{"session": "nomor1", "to": "0822-2222-2222", "text": "Halo kak"})
	text, isErr := resultText(t, out)
	if isErr {
		t.Fatalf("prepare gagal: %s", text)
	}
	if len(e.waha.sent) != 0 {
		t.Fatal("langkah 1 tidak boleh mengirim")
	}
	var prev struct {
		Preview struct {
			ConfirmCode string `json:"confirm_code"`
			To          string
			Cold        bool
		}
	}
	json.Unmarshal([]byte(text), &prev)
	if prev.Preview.To != "6282222222222@c.us" || !prev.Preview.Cold {
		t.Fatalf("pratinjau salah: %s", text)
	}
	// Langkah 2: kirim.
	_, out = e.callTool(t, "/mcp", "token-harian", "send_message", map[string]any{"confirm_code": prev.Preview.ConfirmCode})
	if text, isErr := resultText(t, out); isErr {
		t.Fatalf("confirm gagal: %s", text)
	}
	if len(e.waha.sent) != 1 || e.waha.sent[0]["chatId"] != "6282222222222@c.us" {
		t.Fatalf("pesan tidak terkirim dengan benar: %v", e.waha.sent)
	}
	// Kode yang sama tidak bisa dipakai dua kali.
	_, out = e.callTool(t, "/mcp", "token-harian", "send_message", map[string]any{"confirm_code": prev.Preview.ConfirmCode})
	if _, isErr := resultText(t, out); !isErr {
		t.Fatal("kode konfirmasi harus sekali pakai")
	}
	// Kontak dingin kedua dalam satu jam ditolak.
	_, out = e.callTool(t, "/mcp", "token-harian", "send_message",
		map[string]any{"session": "nomor1", "to": "6284444444444", "text": "Halo"})
	if text, isErr := resultText(t, out); !isErr || !strings.Contains(text, "tunggu") {
		t.Fatalf("harus kena jeda: %s", text)
	}
	// Kontak yang sudah pernah membalas tidak kena jeda.
	e.waha.inbox["6285555555555@c.us"] = true
	_, out = e.callTool(t, "/mcp", "token-harian", "send_message",
		map[string]any{"session": "nomor1", "to": "6285555555555", "text": "Follow up kak"})
	if text, isErr := resultText(t, out); isErr {
		t.Fatalf("kontak hangat tidak boleh kena jeda: %s", text)
	}
	// Nomor yang tidak terdaftar ditolak.
	_, out = e.callTool(t, "/mcp", "token-harian", "send_message",
		map[string]any{"session": "nomor1", "to": "6289999999999", "text": "x"})
	if text, isErr := resultText(t, out); !isErr || !strings.Contains(text, "tidak terdaftar") {
		t.Fatalf("nomor tidak terdaftar harus ditolak: %s", text)
	}
}

func TestFindUnreplied(t *testing.T) {
	e := setup(t)
	_, out := e.callTool(t, "/mcp", "token-harian", "find_unreplied", nil)
	text, isErr := resultText(t, out)
	if isErr {
		t.Fatal(text)
	}
	if !strings.Contains(text, "Bimbel A") || strings.Contains(text, "Kursus B") || strings.Contains(text, "Grup") {
		t.Fatalf("hasil find_unreplied salah: %s", text)
	}
}

func TestImportWebhookFollowup(t *testing.T) {
	e := setup(t)
	csv := "nama,nomor,kategori,alamat\nBimbel A,0822-2222-2222,bimbel,Rajabasa\nKursus B,+62 833 3333 3333,kursus,Kedaton\nDobel,082222222222,,\nRusak,123,,\n"
	_, out := e.callTool(t, "/mcp", "token-harian", "import_leads", map[string]any{"csv": csv, "source": "google_maps"})
	text, _ := resultText(t, out)
	var imp struct {
		Inserted, Duplicates int
		Invalid              []string
	}
	json.Unmarshal([]byte(text), &imp)
	if imp.Inserted != 2 || imp.Duplicates != 1 || len(imp.Invalid) != 1 {
		t.Fatalf("hasil impor salah: %s", text)
	}

	hook := func(secret string, payload map[string]any) int {
		b, _ := json.Marshal(map[string]any{"event": "message.any", "session": "nomor1", "payload": payload})
		resp, err := http.Post(e.srv.URL+"/webhook/waha/vps1?secret="+secret, "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := hook("salah", map[string]any{}); code != 403 {
		t.Fatalf("secret salah harus 403, dapat %d", code)
	}
	now := time.Now().Unix()
	hook("rahasia-webhook", map[string]any{"id": "a1", "timestamp": now - 60, "from": "6281111111111@c.us", "to": "6282222222222@c.us", "fromMe": true, "body": "Halo kak"})
	hook("rahasia-webhook", map[string]any{"id": "a2", "timestamp": now, "from": "6282222222222@c.us", "fromMe": false, "body": "Boleh, berapa harganya?"})
	hook("rahasia-webhook", map[string]any{"id": "a2", "timestamp": now, "from": "6282222222222@c.us", "fromMe": false, "body": "Boleh, berapa harganya?"}) // duplikat
	hook("rahasia-webhook", map[string]any{"id": "a3", "timestamp": now, "from": "6287777777777@c.us", "fromMe": false, "body": "Info dong"})

	l, err := e.app.Store.GetLeadByPhone(context.Background(), "6282222222222")
	if err != nil || l.Status != "membalas" {
		t.Fatalf("status harus membalas: %+v %v", l, err)
	}
	msgs, _ := e.app.Store.LeadMessages(context.Background(), l.ID, 10)
	if len(msgs) != 2 || msgs[0].FromMe != true {
		t.Fatalf("riwayat pesan salah: %+v", msgs)
	}
	baru, err := e.app.Store.GetLeadByPhone(context.Background(), "6287777777777")
	if err != nil || baru.Source != "whatsapp_masuk" {
		t.Fatalf("nomor baru harus jadi leads: %+v %v", baru, err)
	}

	// update_lead lalu list_followups
	today := time.Now().Add(7 * time.Hour).UTC().Format("2006-01-02")
	_, out = e.callTool(t, "/mcp", "token-harian", "update_lead",
		map[string]any{"id": l.ID, "status": "minat", "next_followup": today, "note": "minta harga paket sistem absensi"})
	if text, isErr := resultText(t, out); isErr {
		t.Fatal(text)
	}
	_, out = e.callTool(t, "/mcp", "token-harian", "list_followups", nil)
	text, _ = resultText(t, out)
	if !strings.Contains(text, "Bimbel A") || !strings.Contains(text, "minat") {
		t.Fatalf("follow up hari ini salah: %s", text)
	}
	_, out = e.callTool(t, "/mcp", "token-harian", "update_lead", map[string]any{"id": l.ID, "status": "ngasal"})
	if _, isErr := resultText(t, out); !isErr {
		t.Fatal("status tidak dikenal harus ditolak")
	}
	_, out = e.callTool(t, "/mcp", "token-harian", "get_lead", map[string]any{"search": "Bimbel"})
	if text, _ := resultText(t, out); !strings.Contains(text, "berapa harganya") {
		t.Fatalf("get_lead harus menampilkan riwayat chat: %s", text)
	}
}

func TestToolCount(t *testing.T) {
	e := setup(t)
	count := func(admin bool) int {
		return len(mcptools.NewServer(e.app, admin).ListTools())
	}
	if d, a := count(false), count(true); d != 10 || a != 14 {
		t.Fatalf("jumlah tools harian=%d admin=%d, harusnya 10 dan 14", d, a)
	}
}
