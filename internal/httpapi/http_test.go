package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/config"
	"github.com/sodikinnaa/waha-leads/internal/mcptools"
	"github.com/sodikinnaa/waha-leads/internal/secret"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// fakeWAHA meniru endpoint WAHA yang dipakai.
type fakeWAHA struct {
	mu      sync.Mutex
	sent    []map[string]any
	created []map[string]any
	actions []string
	inbox   map[string]bool             // chatId yang pernah membalas
	history map[string][]map[string]any // riwayat chat tambahan (terbaru dulu)
	configs map[string]map[string]any   // config sesi (GET/PUT /api/sessions/{name})
	puts    int
	// Kiriman file (sendImage/sendFile); failMedia membuat WAHA menolak.
	media     []map[string]any
	failMedia bool
	// noweb: sendText dijawab seperti NOWEB asli ("key", bukan "id"), dan pesannya masuk riwayat.
	noweb bool
	// noQuote: kiriman yang mengutip ditolak sebelum dikirim.
	noQuote bool
	// Sesi yang dilaporkan mati, dan sesi yang pengirimannya ditolak WAHA.
	down    map[string]bool
	refused map[string]bool
	// dropReply: sendText diterima (tercatat di sent), tapi koneksi diputus
	// sebelum dijawab.
	dropReply bool
	// statuses: status sesi per nama ("MISSING" = tidak ada). Kalau terisi, QR
	// hanya ada di SCAN_QR_CODE, seperti WAHA asli.
	statuses  map[string]string
	needStore bool // chat ditolak sampai store NOWEB sesi itu aktif
	// overview: isi chats/overview, terbaru dulu (nil = daftar bawaan).
	overview []map[string]any
	lidAsks  map[string]int    // berapa kali tiap @lid ditanyakan
	lidPN    map[string]string // nomor tambahan di balik @lid
	// onCall dijalankan saat riwayat chat dibaca ("messages") dan saat pesan
	// dikirim ("sendText"), untuk meniru perubahan di tengah putaran.
	onCall func(what string)
}

func (f *fakeWAHA) called(what string) {
	f.mu.Lock()
	fn := f.onCall
	f.mu.Unlock()
	if fn != nil {
		fn(what)
	}
}

func (f *fakeWAHA) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "kunci-waha" {
			http.Error(w, "no key", 401)
			return
		}
		json.NewEncoder(w).Encode([]map[string]any{
			{"name": "nomor1", "status": "WORKING", "me": map[string]any{"id": "6281111111111@c.us", "pushName": "Contoh Usaha"}},
		})
	})
	// Daftar sesi di atas sengaja tanpa config, jadi sistem harus membaca per sesi.
	mux.HandleFunc("GET /api/sessions/{name}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		status := "WORKING"
		if f.down[r.PathValue("name")] {
			status = "FAILED"
		}
		if st := f.statuses[r.PathValue("name")]; st == "MISSING" {
			http.Error(w, `{"message":"Session not found"}`, 404)
			return
		} else if st != "" {
			status = st
		}
		json.NewEncoder(w).Encode(map[string]any{"name": r.PathValue("name"), "status": status, "config": f.configs[r.PathValue("name")]})
	})
	mux.HandleFunc("DELETE /api/sessions/{name}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.actions = append(f.actions, r.PathValue("name")+"/delete")
		f.mu.Unlock()
	})
	mux.HandleFunc("PUT /api/sessions/{name}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name   string         `json:"name"`
			Config map[string]any `json:"config"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		if f.configs == nil {
			f.configs = map[string]map[string]any{}
		}
		f.configs[r.PathValue("name")] = body.Config
		f.puts++
		f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"name": body.Name, "status": "STARTING"})
	})
	mux.HandleFunc("GET /api/contacts/check-exists", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("phone")
		json.NewEncoder(w).Encode(map[string]any{"numberExists": p != "6289999999999", "chatId": p + "@c.us"})
	})
	mux.HandleFunc("GET /api/{session}/chats/{chat}/messages", func(w http.ResponseWriter, r *http.Request) {
		f.called("messages")
		f.mu.Lock()
		replied := f.inbox[r.PathValue("chat")]
		f.mu.Unlock()
		msgs := []map[string]any{}
		msgs = append(msgs, f.history[r.PathValue("chat")]...)
		if replied {
			msgs = append(msgs, map[string]any{"id": "m1", "timestamp": time.Now().Unix(), "from": r.PathValue("chat"), "fromMe": false, "body": "halo"})
		}
		json.NewEncoder(w).Encode(msgs)
	})
	mux.HandleFunc("GET /api/{session}/chats/overview", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		noweb, _ := f.configs[r.PathValue("session")]["noweb"].(map[string]any)
		st, _ := noweb["store"].(map[string]any)
		blocked := f.needStore && st["enabled"] != true
		f.mu.Unlock()
		if blocked {
			http.Error(w, `{"message":"Enable NOWEB store \"config.noweb.store.enabled=True\""}`, 400)
			return
		}
		old := time.Now().Add(-30 * time.Hour).Unix()
		list := []map[string]any{
			{"id": "6282222222222@c.us", "name": "Bimbel A", "lastMessage": map[string]any{"timestamp": old, "fromMe": false, "body": "berapa harganya?"}},
			{"id": "6283333333333@c.us", "name": "Kursus B", "lastMessage": map[string]any{"timestamp": old, "fromMe": true, "body": "siap kak"}},
			{"id": "123@g.us", "name": "Grup", "lastMessage": map[string]any{"timestamp": old, "fromMe": false, "body": "x"}},
		}
		f.mu.Lock()
		if f.overview != nil {
			list = f.overview
		}
		f.mu.Unlock()
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		list = list[min(offset, len(list)):]
		json.NewEncoder(w).Encode(list[:min(limit, len(list))])
	})
	mux.HandleFunc("GET /api/{session}/lids/{lid}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		if f.lidAsks == nil {
			f.lidAsks = map[string]int{}
		}
		f.lidAsks[r.PathValue("lid")]++
		pn := f.lidPN[r.PathValue("lid")]
		f.mu.Unlock()
		if r.PathValue("lid") == "99887766@lid" {
			pn = "6282222222222@c.us"
		}
		json.NewEncoder(w).Encode(map[string]any{"lid": r.PathValue("lid"), "pn": pn})
	})
	mux.HandleFunc("POST /api/sendText", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		f.called("sendText")
		f.mu.Lock()
		name, _ := body["session"].(string)
		chat, _ := body["chatId"].(string)
		if f.refused[name] || f.refused[name+"|"+chat] {
			f.mu.Unlock()
			http.Error(w, `{"message":"bukan anggota grup"}`, 500)
			return
		}
		if f.noQuote && body["reply_to"] != nil {
			f.mu.Unlock()
			http.Error(w, `{"message":"Message id be in format false_11111111111@c.us_AAAA"}`, 500)
			return
		}
		f.sent = append(f.sent, body)
		drop, id := f.dropReply, fmt.Sprintf("sent-%d", len(f.sent))
		noweb := f.noweb
		if noweb {
			if f.history == nil {
				f.history = map[string][]map[string]any{}
			}
			f.history[chat] = append([]map[string]any{{"id": "true_" + chat + "_" + id, "timestamp": time.Now().Unix(), "to": chat, "fromMe": true, "body": body["text"]}}, f.history[chat]...)
		}
		f.mu.Unlock()
		if drop {
			panic(http.ErrAbortHandler)
		}
		if noweb {
			json.NewEncoder(w).Encode(map[string]any{"key": map[string]any{"id": id, "fromMe": true, "remoteJid": strings.Replace(chat, "@c.us", "@s.whatsapp.net", 1)},
				"message": map[string]any{"extendedTextMessage": map[string]any{"text": body["text"]}}, "messageTimestamp": fmt.Sprint(time.Now().Unix())})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"id": id, "fromMe": true})
	})
	media := func(kind string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.failMedia {
				http.Error(w, `{"message":"Session status is not as expected"}`, 422)
				return
			}
			body["kind"] = kind
			f.media = append(f.media, body)
			// Bentuk respons NOWEB: "key", bukan "id".
			id := fmt.Sprintf("FILE%d", len(f.media))
			chat, _ := body["chatId"].(string)
			if f.history == nil {
				f.history = map[string][]map[string]any{}
			}
			f.history[chat] = append([]map[string]any{{"id": "true_" + chat + "_" + id, "timestamp": time.Now().Unix(),
				"to": chat, "fromMe": true, "body": body["caption"], "hasMedia": true}}, f.history[chat]...)
			json.NewEncoder(w).Encode(map[string]any{"key": map[string]any{"id": id, "fromMe": true,
				"remoteJid": strings.Replace(chat, "@c.us", "@s.whatsapp.net", 1)}, "messageTimestamp": fmt.Sprint(time.Now().Unix())})
		}
	}
	mux.HandleFunc("POST /api/sendImage", media("image"))
	mux.HandleFunc("POST /api/sendFile", media("file"))
	mux.HandleFunc("POST /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.created = append(f.created, body)
		f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"name": body["name"], "status": "STARTING"})
	})
	mux.HandleFunc("GET /api/{session}/auth/qr", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		st := f.statuses[r.PathValue("session")]
		f.mu.Unlock()
		if st != "" && st != "SCAN_QR_CODE" {
			http.Error(w, `{"error":"Session status is not as expected"}`, 422)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"mimetype": "image/png", "data": "iVBORw0KGgo="})
	})
	mux.HandleFunc("POST /api/sessions/{name}/{action}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.actions = append(f.actions, r.PathValue("name")+"/"+r.PathValue("action"))
		f.mu.Unlock()
		w.WriteHeader(201)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// /api/{session}/groups: polanya bentrok dengan /api/sessions/{name}.
		if r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/groups") {
			json.NewEncoder(w).Encode(map[string]any{
				"120363415167558414@g.us": map[string]any{"subject": "All Sodikin Nomor"},
				"99@g.us":                 map[string]any{"subject": "Sales"},
			})
			return
		}
		// POST /api/{session}/chats/overview: juga bentrok dengan /api/sessions/...
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/chats/overview") {
			var body struct {
				Pagination struct{ Limit int }
				Filter     struct{ IDs []string }
			}
			json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			defer f.mu.Unlock()
			out := []map[string]any{}
			for _, c := range f.overview {
				if slices.Contains(body.Filter.IDs, c["id"].(string)) && len(out) < body.Pagination.Limit {
					out = append(out, c)
				}
			}
			json.NewEncoder(w).Encode(out)
			return
		}
		t.Errorf("endpoint WAHA tak terduga: %s %s", r.Method, r.URL.Path)
		http.Error(w, "x", 404)
	})
	return mux
}

type env struct {
	srv     *httptest.Server
	waha    *fakeWAHA
	app     *app.App
	wahaURL string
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

	cfg.DBPath = filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	box, err := secret.New("kunci-enkripsi-tes-minimal-32-karakter")
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.New(context.Background(), cfg, st, box)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Handler(a))
	t.Cleanup(srv.Close)
	return &env{srv: srv, waha: fw, app: a, wahaURL: ws.URL}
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

func TestHome(t *testing.T) {
	e := setup(t)
	get := func(path, accept string) (*http.Response, string) {
		req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	if resp, body := get("/", ""); resp.StatusCode != 200 || !strings.Contains(body, `"status":"ok"`) {
		t.Fatalf("GET / (JSON) harus 200 status ok, dapat %d %s", resp.StatusCode, body)
	}
	if resp, body := get("/", "text/html"); resp.StatusCode != 200 || !strings.Contains(body, "Backend berjalan") {
		t.Fatalf("GET / (HTML) harus 200, dapat %d", resp.StatusCode)
	}
	if resp, _ := get("/tidak-ada", ""); resp.StatusCode != 404 {
		t.Fatalf("path lain harus tetap 404, dapat %d", resp.StatusCode)
	}
}

func TestMCPInfo(t *testing.T) {
	e := setup(t)
	e.app.Cfg.PublicURL = "https://leads.example.com"

	for _, tok := range []string{"", "token-harian", "token-admin"} {
		req, _ := http.NewRequest("GET", e.srv.URL+"/api/mcp", nil)
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("token %q tidak boleh membaca /api/mcp, dapat %d", tok, resp.StatusCode)
		}
	}

	call := adminLogin(t, e)
	var out struct {
		Endpoints []struct{ Kind, URL, Token string }
	}
	if code := call("GET", "/api/mcp", nil, &out); code != 200 {
		t.Fatalf("admin harus bisa, dapat %d", code)
	}
	want := map[string][2]string{
		"daily": {"https://leads.example.com/mcp", "token-harian"},
		"admin": {"https://leads.example.com/mcp/admin", "token-admin"},
	}
	if len(out.Endpoints) != 2 {
		t.Fatalf("harus 2 endpoint, dapat %+v", out.Endpoints)
	}
	for _, ep := range out.Endpoints {
		if w := want[ep.Kind]; ep.URL != w[0] || ep.Token != w[1] {
			t.Fatalf("endpoint %s salah: %+v", ep.Kind, ep)
		}
	}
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
	// Pengirim dengan ID @lid diterjemahkan ke nomor lewat WAHA.
	hook("rahasia-webhook", map[string]any{"id": "a4", "timestamp": now + 1, "from": "99887766@lid", "fromMe": false, "body": "Saya dari HP lain"})
	// @lid yang nomornya belum diketahui tetap dicatat, tapi tidak jadi leads.
	hook("rahasia-webhook", map[string]any{"id": "a5", "timestamp": now, "from": "11112222@lid", "fromMe": false, "body": "Halo"})

	l, err := e.app.Store.GetLeadByPhone(context.Background(), "6282222222222")
	if err != nil || l.Status != "membalas" {
		t.Fatalf("status harus membalas: %+v %v", l, err)
	}
	msgs, _ := e.app.Store.LeadMessages(context.Background(), l.ID, 10)
	if len(msgs) != 3 || msgs[0].FromMe != true || msgs[2].Body != "Saya dari HP lain" {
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
	if d, a := count(false), count(true); d != 51 || a != 101 {
		t.Fatalf("jumlah tools harian=%d admin=%d, harusnya 51 dan 101", d, a)
	}
	if n := len(mcptools.NewChatGPTServer(e.app).ListTools()); n != 99 {
		t.Fatalf("jumlah tools ChatGPT=%d, harusnya 99", n)
	}
}

// Beberapa nomor WA: tiap leads mencatat nomor yang chat dengannya, bisa
// difilter dan diatur lewat API maupun MCP, dan send_message tanpa session
// memakai nomor pemegang leads.
func TestLeadNumber(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	csv := "nama,nomor\nBimbel A,6282222222222\nKursus B,6283333333333\nToko C,6284444444444\n"
	e.callTool(t, "/mcp", "token-harian", "import_leads", map[string]any{"csv": csv})

	hook := func(session string, payload map[string]any) {
		b, _ := json.Marshal(map[string]any{"event": "message.any", "session": session, "payload": payload})
		resp, err := http.Post(e.srv.URL+"/webhook/waha/vps1?secret=rahasia-webhook", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	now := time.Now().Unix()
	hook("nomor1", map[string]any{"id": "b1", "timestamp": now, "from": "6281000000001@c.us", "to": "6282222222222@c.us", "fromMe": true, "body": "Halo A"})
	hook("nomor2", map[string]any{"id": "b2", "timestamp": now, "from": "6283333333333@c.us", "fromMe": false, "body": "Halo dari B"})

	// MCP list_leads per nomor.
	_, out := e.callTool(t, "/mcp", "token-harian", "list_leads", map[string]any{"session": "nomor2"})
	text, isErr := resultText(t, out)
	var ll struct {
		Count int
		Leads []struct {
			Name      string `json:"nama"`
			WASession string `json:"pemegang"`
		}
		PerNumber []struct {
			WASession string `json:"wa_session"`
			Total     int
		} `json:"per_number"`
	}
	json.Unmarshal([]byte(text), &ll)
	if isErr || ll.Count != 1 || ll.Leads[0].Name != "Kursus B" || ll.Leads[0].WASession != "nomor2" {
		t.Fatalf("list_leads nomor2 salah: %s", text)
	}
	if len(ll.PerNumber) != 3 { // belum dipegang, nomor1, nomor2
		t.Fatalf("per_number harus 3 kelompok: %s", text)
	}

	// send_message tanpa session ke leads milik nomor2 -> dikirim dari nomor2.
	_, out = e.callTool(t, "/mcp", "token-harian", "send_message", map[string]any{"to": "6283333333333", "text": "Follow up kak"})
	text, isErr = resultText(t, out)
	if isErr || !strings.Contains(text, `"session": "nomor2"`) || !strings.Contains(text, "nomor yang memegang leads ini") {
		t.Fatalf("send_message harus otomatis pakai nomor2: %s", text)
	}
	// Leads tanpa pemegang tetap wajib sebut session.
	_, out = e.callTool(t, "/mcp", "token-harian", "send_message", map[string]any{"to": "6284444444444", "text": "Halo"})
	if text, isErr := resultText(t, out); !isErr || !strings.Contains(text, "sebutkan session") {
		t.Fatalf("tanpa pemegang harus minta session: %s", text)
	}

	// MCP update_lead: bagi Toko C ke nomor1, lalu kosongkan dengan "-".
	c, _ := e.app.Store.GetLeadByPhone(ctx, "6284444444444")
	_, out = e.callTool(t, "/mcp", "token-harian", "update_lead", map[string]any{"id": c.ID, "wa_session": "nomor1"})
	if text, isErr := resultText(t, out); isErr || !strings.Contains(text, `"wa_server": "vps1"`) {
		t.Fatalf("update_lead nomor: %s", text)
	}
	_, out = e.callTool(t, "/mcp", "token-harian", "update_lead", map[string]any{"id": c.ID, "wa_server": "tidak-ada", "wa_session": "nomor1"})
	if _, isErr := resultText(t, out); !isErr {
		t.Fatal("server tidak dikenal harus ditolak")
	}
	e.callTool(t, "/mcp", "token-harian", "update_lead", map[string]any{"id": c.ID, "wa_session": "-"})
	if c, _ = e.app.Store.GetLeadByPhone(ctx, "6284444444444"); c.WASession != "" {
		t.Fatalf("wa_session - harus mengosongkan: %+v", c)
	}

	// API admin: filter dan PATCH.
	call := adminLogin(t, e)
	var list []struct {
		Name      string
		WASession string `json:"wa_session"`
	}
	if code := call("GET", "/api/leads?session=nomor1", nil, &list); code != 200 || len(list) != 1 || list[0].Name != "Bimbel A" {
		t.Fatalf("GET /api/leads?session=nomor1: %d %+v", code, list)
	}
	call("GET", "/api/leads?session=-", nil, &list)
	if len(list) != 1 || list[0].Name != "Toko C" {
		t.Fatalf("GET /api/leads?session=- harus Toko C: %+v", list)
	}
	var upd struct {
		WAServer  string `json:"wa_server"`
		WASession string `json:"wa_session"`
	}
	if code := call("PATCH", "/api/leads/"+itoa(c.ID), map[string]string{"wa_server": "vps1", "wa_session": "nomor2"}, &upd); code != 200 || upd.WASession != "nomor2" {
		t.Fatalf("PATCH nomor: %d %+v", code, upd)
	}
	if code := call("PATCH", "/api/leads/"+itoa(c.ID), map[string]string{"wa_server": "x", "wa_session": "nomor2"}, nil); code != 400 {
		t.Fatalf("PATCH server tidak dikenal harus 400, dapat %d", code)
	}
}

func TestAdminAPI(t *testing.T) {
	e := setup(t)
	e.app.Cfg.PublicURL = "https://leads.example.com"
	e.app.Cfg.WebhookBaseURL = "https://leads.example.com"

	login, _ := json.Marshal(map[string]string{"username": "admin", "password": "rahasia-admin-123"})
	resp, err := http.Post(e.srv.URL+"/api/admin/login", "application/json", bytes.NewReader(login))
	if err != nil {
		t.Fatal(err)
	}
	var lo struct{ Token string }
	json.NewDecoder(resp.Body).Decode(&lo)
	resp.Body.Close()

	call := func(method, path string, body any, out any) int {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, e.srv.URL+path, rdr)
		req.Header.Set("Authorization", "Bearer "+lo.Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if out != nil {
			json.NewDecoder(resp.Body).Decode(out)
		}
		return resp.StatusCode
	}

	// Token MCP harian tidak boleh dipakai untuk API admin.
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/leads", nil)
	req.Header.Set("Authorization", "Bearer token-harian")
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != 401 {
		t.Fatalf("token MCP tidak boleh membuka API admin: %d", r.StatusCode)
	}

	var imp struct{ Inserted int }
	if code := call("POST", "/api/leads/import", map[string]string{"csv": "nama,nomor\nBimbel A,08222222222\nKursus B,08333333333\n"}, &imp); code != 200 || imp.Inserted != 2 {
		t.Fatalf("impor: %d %+v", code, imp)
	}
	var list []store.Lead
	call("GET", "/api/leads?q=Bimbel", nil, &list)
	if len(list) != 1 {
		t.Fatalf("cari leads: %+v", list)
	}
	id := list[0].ID
	today := time.Now().In(mcptools.Jakarta).Format("2006-01-02")
	var upd store.Lead
	if code := call("PATCH", "/api/leads/"+itoa(id), map[string]any{"status": "minat", "next_followup": today, "note": "minta demo"}, &upd); code != 200 || upd.Status != "minat" || !strings.Contains(upd.Notes, "minta demo") {
		t.Fatalf("update: %d %+v", code, upd)
	}
	if code := call("PATCH", "/api/leads/"+itoa(id), map[string]any{"status": "ngasal"}, nil); code != 400 {
		t.Fatalf("status ngasal harus 400, dapat %d", code)
	}
	if code := call("GET", "/api/leads/99999", nil, nil); code != 404 {
		t.Fatalf("leads tidak ada harus 404, dapat %d", code)
	}
	var counts map[string]int
	call("GET", "/api/leads/counts", nil, &counts)
	if counts["minat"] != 1 || counts["belum_dichat"] != 1 || counts["deal"] != 0 {
		t.Fatalf("hitungan status: %v", counts)
	}
	var fu struct{ Leads []store.Lead }
	call("GET", "/api/followups", nil, &fu)
	if len(fu.Leads) != 1 || fu.Leads[0].ID != id {
		t.Fatalf("follow up: %+v", fu)
	}

	if code := call("POST", "/api/sessions", map[string]string{"server": "vps1", "session": "Nomor 2!"}, nil); code != 400 {
		t.Fatalf("nama sesi aneh harus 400, dapat %d", code)
	}
	if code := call("POST", "/api/sessions", map[string]string{"server": "vps1", "session": "nomor2"}, nil); code != 200 {
		t.Fatalf("buat sesi: %d", code)
	}
	cfgJSON, _ := json.Marshal(e.waha.created[0])
	if !strings.Contains(string(cfgJSON), "leads.example.com/webhook/waha/vps1?secret=rahasia-webhook") {
		t.Fatalf("webhook tidak terpasang: %s", cfgJSON)
	}
	var qr struct{ Mimetype, Data string }
	if code := call("GET", "/api/sessions/vps1/nomor2/qr", nil, &qr); code != 200 || qr.Mimetype != "image/png" {
		t.Fatalf("qr: %d %+v", code, qr)
	}
	if code := call("POST", "/api/sessions/vps1/nomor2/restart", nil, nil); code != 204 || e.waha.actions[0] != "nomor2/restart" {
		t.Fatalf("restart: %d %v", code, e.waha.actions)
	}
	if code := call("POST", "/api/sessions/vps1/nomor2/hapus", nil, nil); code != 400 {
		t.Fatalf("aksi tak dikenal harus 400, dapat %d", code)
	}
	if code := call("POST", "/api/admin/logout", nil, nil); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if code := call("GET", "/api/leads", nil, nil); code != 401 {
		t.Fatalf("setelah logout harus 401, dapat %d", code)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func adminLogin(t *testing.T, e *env) func(method, path string, body any, out any) int {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"username": "admin", "password": "rahasia-admin-123"})
	resp, err := http.Post(e.srv.URL+"/api/admin/login", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var lo struct{ Token string }
	json.NewDecoder(resp.Body).Decode(&lo)
	resp.Body.Close()
	return func(method, path string, body any, out any) int {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			bb, _ := json.Marshal(body)
			rdr = bytes.NewReader(bb)
		}
		req, _ := http.NewRequest(method, e.srv.URL+path, rdr)
		req.Header.Set("Authorization", "Bearer "+lo.Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if out != nil {
			json.NewDecoder(resp.Body).Decode(out)
		}
		return resp.StatusCode
	}
}

func TestServersAPI(t *testing.T) {
	e := setup(t)
	call := adminLogin(t, e)

	// Server dari config.yaml masuk ke database sebagai isian awal.
	var list []app.ServerInfo
	call("GET", "/api/servers", nil, &list)
	if len(list) != 1 || list[0].Name != "vps1" || list[0].APIKeyHint != "…waha" {
		t.Fatalf("daftar server awal: %+v", list)
	}
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), "kunci-waha") {
		t.Fatal("API key utuh tidak boleh dikirim ke dashboard")
	}

	key := "kunci-waha"
	wrong := "kunci-salah"
	// API key salah: ditolak, dengan tanda unreachable.
	var res map[string]any
	if code := call("POST", "/api/servers", map[string]any{"name": "vps2", "url": e.wahaURL, "api_key": wrong}, &res); code != 422 || res["unreachable"] != true {
		t.Fatalf("key salah harus 422: %d %v", code, res)
	}
	// Alamat tidak bisa dihubungi tapi dipaksa simpan.
	if code := call("POST", "/api/servers", map[string]any{"name": "vps3", "url": "http://127.0.0.1:1", "api_key": key, "force": true}, nil); code != 200 {
		t.Fatalf("force simpan: %d", code)
	}
	// Nama dan alamat tidak valid.
	if code := call("POST", "/api/servers", map[string]any{"name": "VPS 2", "url": e.wahaURL}, nil); code != 400 {
		t.Fatalf("nama aneh harus 400: %d", code)
	}
	if code := call("POST", "/api/servers", map[string]any{"name": "vps4", "url": e.wahaURL + "/api"}, nil); code != 400 {
		t.Fatalf("alamat dengan path harus 400: %d", code)
	}
	// Tambah yang benar, lalu nama dobel ditolak.
	var ok struct {
		Server   app.ServerInfo
		Sessions int
	}
	if code := call("POST", "/api/servers", map[string]any{"name": "vps2", "url": e.wahaURL + "/", "api_key": key}, &ok); code != 200 || ok.Sessions != 1 {
		t.Fatalf("tambah server: %d %+v", code, ok)
	}
	if code := call("POST", "/api/servers", map[string]any{"name": "vps2", "url": e.wahaURL, "api_key": key}, nil); code != 400 {
		t.Fatalf("nama dobel harus 400: %d", code)
	}
	// Server baru langsung bisa dipakai tanpa restart.
	var accounts []app.Account
	call("GET", "/api/accounts", nil, &accounts)
	found := 0
	for _, acc := range accounts {
		if acc.Server == "vps2" && acc.Session == "nomor1" {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("server baru belum terbaca: %+v", accounts)
	}
	// Ubah alamat vps3 ke WAHA yang benar tanpa mengganti API key.
	if code := call("PUT", "/api/servers/vps3", map[string]any{"url": e.wahaURL}, &ok); code != 200 || ok.Sessions != 1 {
		t.Fatalf("ubah server tanpa ganti key: %d %+v", code, ok)
	}
	// Ganti API key ke yang salah: ditolak, data lama tetap.
	if code := call("PUT", "/api/servers/vps3", map[string]any{"url": e.wahaURL, "api_key": wrong}, nil); code != 422 {
		t.Fatalf("ganti key salah harus 422: %d", code)
	}
	// Hapus.
	if code := call("DELETE", "/api/servers/vps3", nil, nil); code != 204 {
		t.Fatalf("hapus: %d", code)
	}
	if code := call("DELETE", "/api/servers/vps3", nil, nil); code != 404 {
		t.Fatalf("hapus dua kali harus 404: %d", code)
	}
	call("GET", "/api/servers", nil, &list)
	if len(list) != 2 {
		t.Fatalf("sisa server: %+v", list)
	}
	// Dengan dua server, MCP minta nama server disebut.
	_, out := e.callTool(t, "/mcp", "token-harian", "list_chats", map[string]any{"session": "nomor1"})
	if text, isErr := resultText(t, out); !isErr || !strings.Contains(text, "sebutkan server") {
		t.Fatalf("harus minta nama server: %s", text)
	}
	// Semua server dihapus: pesan jelas.
	call("DELETE", "/api/servers/vps1", nil, nil)
	call("DELETE", "/api/servers/vps2", nil, nil)
	_, out = e.callTool(t, "/mcp", "token-harian", "list_chats", map[string]any{"session": "nomor1"})
	if text, _ := resultText(t, out); !strings.Contains(text, "belum ada server") {
		t.Fatalf("pesan tanpa server: %s", text)
	}
}

func TestEncryptionAtRest(t *testing.T) {
	e := setup(t)
	rows, err := e.app.Store.ListServers(context.Background())
	if err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	if strings.Contains(rows[0].APIKeyEnc, "kunci-waha") || rows[0].APIKeyEnc == "" {
		t.Fatalf("API key harus terenkripsi di database: %q", rows[0].APIKeyEnc)
	}
	other, _ := secret.New("kunci-lain-yang-juga-minimal-32-karakter")
	if _, err := other.Decrypt(rows[0].APIKeyEnc); err == nil {
		t.Fatal("kunci enkripsi lain tidak boleh bisa membuka")
	}
}

// Webhook per sesi: dipasang/dilepas dari sistem tanpa menyentuh webhook
// aplikasi lain dan field config lain, tanpa restart kalau sudah sesuai.
func TestWebhookPerSession(t *testing.T) {
	e := setup(t)
	e.app.Cfg.PublicURL = "https://leads.example.com"
	e.app.Cfg.WebhookBaseURL = "https://leads.example.com"
	foreign := map[string]any{"url": "https://aplikasi-lain.example/hook", "events": []any{"message"}}
	e.waha.configs = map[string]map[string]any{"nomor1": {"webhooks": []any{foreign}, "metadata": map[string]any{"pemilik": "lain"}}}
	call := adminLogin(t, e)

	state := func() string {
		t.Helper()
		var accs []struct{ Session, Webhook string }
		call("GET", "/api/accounts", nil, &accs)
		if len(accs) != 1 {
			t.Fatalf("akun: %+v", accs)
		}
		return accs[0].Webhook
	}
	if st := state(); st != "off" {
		t.Fatalf("awal harus off, dapat %s", st)
	}

	var out struct{ Webhook, Error string }
	if code := call("POST", "/api/sessions/vps1/nomor1/webhook", map[string]bool{"on": true}, &out); code != 200 || out.Webhook != "on" {
		t.Fatalf("pasang: %d %+v", code, out)
	}
	cfg := e.waha.configs["nomor1"]
	hooks, _ := cfg["webhooks"].([]any)
	if len(hooks) != 2 || hookURL(hooks[0]) != "https://aplikasi-lain.example/hook" {
		t.Fatalf("webhook lain harus tetap ada: %+v", hooks)
	}
	if u := hookURL(hooks[1]); u != "https://leads.example.com/webhook/waha/vps1?secret=rahasia-webhook" {
		t.Fatalf("URL webhook kita salah: %s", u)
	}
	if cfg["metadata"] == nil {
		t.Fatal("field config lain tidak boleh hilang")
	}
	if st := state(); st != "on" {
		t.Fatalf("setelah pasang harus on, dapat %s", st)
	}
	// Sudah terpasang: tidak ada PUT lagi (sesi tidak di-restart).
	call("POST", "/api/sessions/vps1/nomor1/webhook", map[string]bool{"on": true}, &out)
	if e.waha.puts != 1 {
		t.Fatalf("pasang ulang tidak boleh memperbarui config, puts=%d", e.waha.puts)
	}

	// MCP admin: tanpa confirm tidak mengubah apa pun.
	_, res := e.callTool(t, "/mcp/admin", "token-admin", "set_webhook", map[string]any{"session": "nomor1", "on": false, "confirm": false})
	if text, _ := resultText(t, res); !strings.Contains(text, "Belum dijalankan") || e.waha.puts != 1 {
		t.Fatalf("tanpa confirm harus menolak: %s", text)
	}
	_, res = e.callTool(t, "/mcp/admin", "token-admin", "set_webhook", map[string]any{"session": "nomor1", "on": false, "confirm": true})
	if text, isErr := resultText(t, res); isErr || !strings.Contains(text, "off") {
		t.Fatalf("lepas lewat MCP: %s", text)
	}
	hooks, _ = e.waha.configs["nomor1"]["webhooks"].([]any)
	if len(hooks) != 1 || hookURL(hooks[0]) != "https://aplikasi-lain.example/hook" {
		t.Fatalf("lepas hanya webhook kita: %+v", hooks)
	}
	// Token harian tidak punya set_webhook.
	_, res = e.callTool(t, "/mcp", "token-harian", "set_webhook", map[string]any{"session": "nomor1", "on": true, "confirm": true})
	if res["error"] == nil {
		t.Fatal("set_webhook tidak boleh ada di MCP harian")
	}

	// Webhook kita dengan rahasia lama terdeteksi outdated, lalu diperbaiki.
	e.waha.configs["nomor1"]["webhooks"] = []any{foreign, map[string]any{"url": "https://leads.example.com/webhook/waha/vps1?secret=lama", "events": []any{"message.any", "session.status"}}}
	if st := state(); st != "outdated" {
		t.Fatalf("rahasia lama harus outdated, dapat %s", st)
	}
	call("POST", "/api/sessions/vps1/nomor1/webhook", map[string]bool{"on": true}, &out)
	hooks, _ = e.waha.configs["nomor1"]["webhooks"].([]any)
	if len(hooks) != 2 || !strings.HasSuffix(hookURL(hooks[1]), "secret=rahasia-webhook") || state() != "on" {
		t.Fatalf("outdated harus diganti, bukan ditambah: %+v", hooks)
	}

	// Tanpa PUBLIC_URL alamat webhook tidak diketahui.
	e.app.Cfg.WebhookBaseURL = ""
	if code := call("POST", "/api/sessions/vps1/nomor1/webhook", map[string]bool{"on": true}, &out); code != 502 || !strings.Contains(out.Error, "PUBLIC_URL") {
		t.Fatalf("tanpa PUBLIC_URL harus gagal jelas: %d %+v", code, out)
	}
}

func hookURL(h any) string {
	m, _ := h.(map[string]any)
	u, _ := m["url"].(string)
	return u
}

// Kirim pesan dari dashboard: pratinjau dulu, kirim dengan kode, kode sekali
// pakai, nomor pengirim otomatis dari pemegang leads, jeda kontak dingin.
func TestDashboardSend(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6282222222222", Name: "Bimbel A"}, {Phone: "6283333333333", Name: "Kursus B"}})
	a, _ := e.app.Store.GetLeadByPhone(ctx, "6282222222222")
	e.app.Store.UpdateLead(ctx, a.ID, store.LeadUpdate{Account: &[2]string{"vps1", "nomor1"}})
	call := adminLogin(t, e)

	var prev struct {
		ConfirmCode string `json:"confirm_code"`
		Session     string
		To          string
		Cold        bool
		Error       string
	}
	if code := call("POST", "/api/messages/prepare", map[string]string{"to": "6282222222222", "text": "Halo kak"}, &prev); code != 200 {
		t.Fatalf("prepare: %d %s", code, prev.Error)
	}
	if prev.Session != "nomor1" || prev.To != "6282222222222@c.us" || !prev.Cold || prev.ConfirmCode == "" {
		t.Fatalf("pratinjau salah: %+v", prev)
	}
	if len(e.waha.sent) != 0 {
		t.Fatal("pratinjau tidak boleh mengirim")
	}

	var sent struct {
		Sent    bool
		Session string
		Error   string
	}
	if code := call("POST", "/api/messages/confirm", map[string]string{"confirm_code": prev.ConfirmCode}, &sent); code != 200 || !sent.Sent || sent.Session != "nomor1" {
		t.Fatalf("confirm: %d %+v", code, sent)
	}
	if len(e.waha.sent) != 1 || e.waha.sent[0]["text"] != "Halo kak" || e.waha.sent[0]["session"] != "nomor1" {
		t.Fatalf("pesan ke WAHA salah: %v", e.waha.sent)
	}
	// Pesan keluar langsung masuk riwayat chat, tanpa menunggu webhook,
	// dan tetap satu walau dibuka lewat panel leads (yang menyinkron WAHA).
	var det struct {
		Messages []store.Message `json:"messages"`
	}
	if code := call("GET", "/api/leads/"+strconv.FormatInt(a.ID, 10), nil, &det); code != 200 {
		t.Fatalf("detail leads: %d", code)
	}
	if len(det.Messages) != 1 || !det.Messages[0].FromMe || det.Messages[0].Body != "Halo kak" {
		t.Fatalf("riwayat chat keluar tidak tercatat: %+v", det.Messages)
	}
	if code := call("POST", "/api/messages/confirm", map[string]string{"confirm_code": prev.ConfirmCode}, &sent); code != 400 {
		t.Fatalf("kode kedua kali harus 400, dapat %d", code)
	}

	// Kontak dingin kedua dari nomor yang sama dalam jeda: ditolak saat pratinjau.
	prev.Error = ""
	if code := call("POST", "/api/messages/prepare", map[string]string{"to": "6283333333333", "text": "Halo", "session": "nomor1"}, &prev); code != 400 || !strings.Contains(prev.Error, "tunggu") {
		t.Fatalf("harus kena jeda: %d %s", code, prev.Error)
	}
	// Pesan kosong dan leads tanpa pemegang tanpa session ditolak dengan pesan jelas.
	prev.Error = ""
	call("POST", "/api/messages/prepare", map[string]string{"to": "6283333333333", "text": " "}, &prev)
	if !strings.Contains(prev.Error, "kosong") {
		t.Fatalf("pesan kosong: %s", prev.Error)
	}
	prev.Error = ""
	call("POST", "/api/messages/prepare", map[string]string{"to": "6283333333333", "text": "x"}, &prev)
	if !strings.Contains(prev.Error, "sebutkan session") {
		t.Fatalf("tanpa pemegang: %s", prev.Error)
	}
	// MCP send_message dengan lead_id: tujuan dan nomor pengirim dari leads.
	// (Bimbel A sudah membalas, jadi tidak kena jeda kontak dingin yang baru dipakai di atas.)
	e.waha.mu.Lock()
	e.waha.inbox["6282222222222@c.us"] = true
	e.waha.mu.Unlock()
	_, res := e.callTool(t, "/mcp", "token-harian", "send_message", map[string]any{"lead_id": a.ID, "text": "Follow up kak"})
	if text, isErr := resultText(t, res); isErr || !strings.Contains(text, `"to": "6282222222222@c.us"`) || !strings.Contains(text, `"session": "nomor1"`) {
		t.Fatalf("send_message lead_id: %s", text)
	}
	_, res = e.callTool(t, "/mcp", "token-harian", "send_message", map[string]any{"lead_id": 99999, "text": "x"})
	if text, isErr := resultText(t, res); !isErr || !strings.Contains(text, "tidak ditemukan") {
		t.Fatalf("lead_id tidak ada: %s", text)
	}

	// Tanpa login ditolak.
	resp, _ := http.Post(e.srv.URL+"/api/messages/prepare", "application/json", strings.NewReader(`{"to":"6282222222222","text":"x"}`))
	if resp.StatusCode != 401 {
		t.Fatalf("tanpa login harus 401, dapat %d", resp.StatusCode)
	}
	resp.Body.Close()
}

// Leads tanpa chat: messages harus [] (bukan null), daftar kosong juga [].
// null membuat panel detail dashboard crash ("reading 'length'").
func TestEmptyListsAreArrays(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6282222222222", Name: "Tanpa chat"}})
	l, _ := e.app.Store.GetLeadByPhone(ctx, "6282222222222")
	call := adminLogin(t, e)
	var raw map[string]json.RawMessage
	call("GET", fmt.Sprintf("/api/leads/%d", l.ID), nil, &raw)
	if string(raw["messages"]) != "[]" {
		t.Fatalf("messages harus [], dapat %s", raw["messages"])
	}
	var leads json.RawMessage
	call("GET", "/api/leads?q=tidak-ada-yang-cocok", nil, &leads)
	if string(leads) != "[]" {
		t.Fatalf("daftar leads kosong harus [], dapat %s", leads)
	}
}

// Template → pesan per calon leads → rotator auto kirim (giliran nomor, jeda,
// jam aktif, nomor tidak terdaftar dilewati) → cek nomor.
func TestTemplateAutoSendAndCheck(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.CheckGap = 0
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, app.WIB)
	e.app.SetClock(func() time.Time { return now })
	e.app.Store.ImportLeads(ctx, []store.Lead{
		{Phone: "6282222222222", Name: "Bimbel A"}, {Phone: "6283333333333"},
		{Phone: "6289999999999", Name: "Tidak Ada"}, {Phone: "6284444444444", Name: "Sudah"},
	})
	byPhone := func(p string) *store.Lead {
		l, err := e.app.Store.GetLeadByPhone(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	done := "sudah_dichat"
	e.app.Store.UpdateLead(ctx, byPhone("6284444444444").ID, store.LeadUpdate{Status: &done})
	call := adminLogin(t, e)

	var tpl store.Template
	if code := call("POST", "/api/templates", map[string]string{"name": "Sapaan", "body": "Halo Kak {nama}, kami dari Contoh Usaha."}, &tpl); code != 200 || tpl.ID == 0 {
		t.Fatalf("buat template: %d", code)
	}
	var res struct {
		Updated int
		Error   string
	}
	call("POST", "/api/leads/drafts", map[string]any{"template_id": tpl.ID}, &res)
	if res.Updated != 3 {
		t.Fatalf("draft harus untuk 3 calon leads, dapat %d (%s)", res.Updated, res.Error)
	}
	if d := byPhone("6282222222222").Draft; d != "Halo Kak Bimbel A, kami dari Contoh Usaha." {
		t.Fatalf("isian {nama}: %q", d)
	}
	if d := byPhone("6283333333333").Draft; d != "Halo Kak, kami dari Contoh Usaha." {
		t.Fatalf("nama kosong harus rapi: %q", d)
	}
	if byPhone("6284444444444").Draft != "" {
		t.Fatal("leads yang sudah dichat tidak boleh diberi draft")
	}
	if code := call("PATCH", fmt.Sprintf("/api/leads/%d", byPhone("6284444444444").ID), map[string]string{"draft": "x"}, &res); code != 400 {
		t.Fatalf("draft untuk leads non-calon harus 400, dapat %d", code)
	}

	// Validasi pengaturan.
	if code := call("PUT", "/api/autosend", map[string]any{"enabled": true, "numbers": []map[string]string{{"session": "nomor1"}}, "interval_minutes": 30, "start_hour": 8, "end_hour": 20}, &res); code != 400 {
		t.Fatalf("jeda < 60 harus ditolak, dapat %d", code)
	}
	if code := call("PUT", "/api/autosend", map[string]any{"enabled": true, "numbers": []map[string]string{}, "interval_minutes": 60, "start_hour": 8, "end_hour": 20}, &res); code != 400 {
		t.Fatalf("nyala tanpa nomor harus ditolak, dapat %d", code)
	}
	// Belum dinyalakan: tidak ada yang terkirim.
	if n := e.app.AutoSendTick(ctx); n != 0 {
		t.Fatalf("mati tapi mengirim %d", n)
	}
	var st app.AutoSendStatus
	if code := call("PUT", "/api/autosend", map[string]any{"enabled": true, "numbers": []map[string]string{{"session": "nomor1"}, {"session": "nomor2"}}, "interval_minutes": 60, "start_hour": 8, "end_hour": 20}, &st); code != 200 || !st.Active || st.Queued != 3 {
		t.Fatalf("nyalakan: %d %+v", code, st)
	}

	// Putaran 1: tiap nomor kirim satu.
	if n := e.app.AutoSendTick(ctx); n != 2 {
		t.Fatalf("putaran 1 harus kirim 2 (satu per nomor), dapat %d", n)
	}
	sessions := map[any]bool{}
	for _, m := range e.waha.sent {
		sessions[m["session"]] = true
	}
	if len(e.waha.sent) != 2 || !sessions["nomor1"] || !sessions["nomor2"] {
		t.Fatalf("harus bergiliran dari dua nomor: %v", e.waha.sent)
	}
	a := byPhone("6282222222222")
	if a.Status != "sudah_dichat" || a.Draft != "" || a.WASession == "" || !strings.Contains(a.Notes, "Auto kirim") {
		t.Fatalf("leads terkirim harus tercatat: %+v", a)
	}
	// Masih dalam jeda: tidak kirim.
	now = now.Add(30 * time.Minute)
	if n := e.app.AutoSendTick(ctx); n != 0 {
		t.Fatalf("dalam jeda tidak boleh kirim, dapat %d", n)
	}
	// Lewat jeda: sisa antrian nomornya tidak terdaftar → ditandai, dilewati.
	now = now.Add(31 * time.Minute)
	if n := e.app.AutoSendTick(ctx); n != 0 || len(e.waha.sent) != 2 {
		t.Fatalf("nomor tidak terdaftar tidak boleh dikirimi: %d %d", n, len(e.waha.sent))
	}
	if c := byPhone("6289999999999"); c.WACheck != "invalid" || c.AutoError == "" {
		t.Fatalf("nomor tidak terdaftar harus ditandai: %+v", c)
	}
	// Di luar jam aktif: tidak kirim walau ada antrian.
	e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6285555555555", Name: "Baru"}})
	call("POST", "/api/leads/drafts", map[string]any{"text": "Halo {nama}", "only_empty": true}, &res)
	now = time.Date(2026, 12, 18, 21, 0, 0, 0, app.WIB)
	if n := e.app.AutoSendTick(ctx); n != 0 {
		t.Fatalf("di luar jam aktif tidak boleh kirim, dapat %d", n)
	}
	call("GET", "/api/autosend", nil, &st)
	if st.Active || st.Queued != 1 || len(st.Events) < 3 || len(st.Number) != 2 {
		t.Fatalf("status: %+v", st)
	}

	// MCP: automation hanya-baca. Tool pengubah tidak ada, termasuk di admin.
	for _, tool := range []string{"set_autosend", "set_lead_draft"} {
		for _, ep := range [][2]string{{"/mcp", "token-harian"}, {"/mcp/admin", "token-admin"}} {
			if _, r := e.callTool(t, ep[0], ep[1], tool, map[string]any{"confirm": true}); r["error"] == nil {
				t.Fatalf("%s tidak boleh ada di %s", tool, ep[0])
			}
		}
	}
	_, r := e.callTool(t, "/mcp", "token-harian", "autosend_status", map[string]any{})
	if text, isErr := resultText(t, r); isErr || !strings.Contains(text, `"enabled": true`) || !strings.Contains(text, `"queued": 1`) {
		t.Fatalf("autosend_status: %s", text)
	}
	call("PUT", "/api/autosend", map[string]any{"enabled": false, "numbers": []map[string]string{{"session": "nomor1"}, {"session": "nomor2"}}, "interval_minutes": 60, "start_hour": 8, "end_hour": 20}, &st)
	if cfg, _ := e.app.AutoSend(ctx); cfg.Enabled || len(cfg.Numbers) != 2 {
		t.Fatalf("matikan dari dashboard, nomor tetap: %+v", cfg)
	}

	// Cek nomor lewat MCP (token harian) dan API.
	_, r = e.callTool(t, "/mcp", "token-harian", "check_numbers", map[string]any{"phones": []string{"0855-5555-5555", "6289999999999", "abc"}})
	text, isErr := resultText(t, r)
	if isErr || !strings.Contains(text, `"ok": 1`) || !strings.Contains(text, `"invalid": 2`) || !strings.Contains(text, `"format"`) {
		t.Fatalf("check_numbers: %s", text)
	}
	if byPhone("6285555555555").WACheck != "ok" {
		t.Fatal("hasil cek harus tersimpan di leads")
	}
	var rep app.CheckReport
	if code := call("POST", "/api/numbers/check", map[string]any{}, &rep); code != 200 || len(rep.Results) != 1 || rep.Remaining != 0 {
		t.Fatalf("cek leads yang belum dicek: %d %+v", code, rep)
	}
	var cleared store.Lead
	call("PATCH", fmt.Sprintf("/api/leads/%d", byPhone("6285555555555").ID), map[string]string{"draft": ""}, &cleared)
	if cleared.Draft != "" {
		t.Fatalf("kosongkan draft dari dashboard: %+v", cleared)
	}
}

// Filter status nomor WA di daftar leads (API dan MCP list_leads).
func TestLeadsWACheckFilter(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6282222222222", Name: "Valid"}, {Phone: "6289999999999", Name: "Invalid"}, {Phone: "6283333333333", Name: "Belum"}})
	now := time.Now()
	e.app.Store.SetWACheck(ctx, "6282222222222", "ok", now)
	e.app.Store.SetWACheck(ctx, "6289999999999", "invalid", now)
	call := adminLogin(t, e)
	for want, name := range map[string]string{"ok": "Valid", "invalid": "Invalid", "none": "Belum"} {
		var got []store.Lead
		call("GET", "/api/leads?wa_check="+want, nil, &got)
		if len(got) != 1 || got[0].Name != name {
			t.Fatalf("wa_check=%s: %+v", want, got)
		}
	}
	var all []store.Lead
	if call("GET", "/api/leads", nil, &all); len(all) != 3 {
		t.Fatalf("tanpa filter harus 3, dapat %d", len(all))
	}
	_, res := e.callTool(t, "/mcp", "token-harian", "list_leads", map[string]any{"wa_check": "invalid"})
	if text, isErr := resultText(t, res); isErr || !strings.Contains(text, `"count":1`) || !strings.Contains(text, `"wa_check":"invalid"`) {
		t.Fatalf("MCP list_leads wa_check: %s", text)
	}
}

// Label + pesan auto kirim satu baris dengan nomornya: dari CSV (kolom pesan /
// template), diisi untuk nomor lama yang masih kosong, difilter, dan lewat MCP.
func TestLabelAndDraftFromCSV(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.SaveTemplate(ctx, store.Template{Name: "Sapaan Laundry", Body: "Halo Kak {nama}, laundry-nya sudah pakai aplikasi?"})
	e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6284444444444", Name: "Lama"}})
	call := adminLogin(t, e)

	csv := "nama,nomor,label,pesan,template\n" +
		"Bimbel A,0822-2222-2222,Bimbel,Halo Kak {nama} dari {kategori},\n" +
		"Laundry B,6283333333333,laundry,,sapaan laundry\n" +
		"Toko C,6285555555555,,,Tidak Ada\n" +
		"Lama,6284444444444,Bimbel,Pesan untuk lama,\n"
	var res struct {
		Inserted, Duplicates, Updated int
		Invalid                       []string
	}
	if code := call("POST", "/api/leads/import", map[string]string{"csv": csv}, &res); code != 200 {
		t.Fatalf("impor: %d", code)
	}
	if res.Inserted != 3 || res.Duplicates != 1 || res.Updated != 1 || len(res.Invalid) != 1 || !strings.Contains(res.Invalid[0], "Tidak Ada") {
		t.Fatalf("hasil impor: %+v", res)
	}
	get := func(p string) *store.Lead {
		l, err := e.app.Store.GetLeadByPhone(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	if l := get("6282222222222"); l.Category != "Bimbel" || l.Draft != "Halo Kak Bimbel A dari Bimbel" {
		t.Fatalf("kolom pesan: %+v", l)
	}
	if l := get("6283333333333"); l.Draft != "Halo Kak Laundry B, laundry-nya sudah pakai aplikasi?" {
		t.Fatalf("kolom template: %q", l.Draft)
	}
	if l := get("6284444444444"); l.Category != "Bimbel" || l.Draft != "Pesan untuk lama" || l.Name != "Lama" {
		t.Fatalf("nomor lama harus diisi yang kosong saja: %+v", l)
	}
	// Impor ulang tidak menimpa label/pesan yang sudah ada.
	call("POST", "/api/leads/import", map[string]string{"csv": "nomor,label,pesan\n6282222222222,Kursus,Lain\n"}, &res)
	if l := get("6282222222222"); l.Category != "Bimbel" || l.Draft != "Halo Kak Bimbel A dari Bimbel" || res.Updated != 0 {
		t.Fatalf("impor ulang tidak boleh menimpa: %+v %+v", l, res)
	}

	// Filter label (tanpa beda huruf besar/kecil) dan daftar label.
	var list []store.Lead
	call("GET", "/api/leads?label=bimbel", nil, &list)
	if len(list) != 2 {
		t.Fatalf("label bimbel harus 2, dapat %d", len(list))
	}
	call("GET", "/api/leads?label=-", nil, &list)
	if len(list) != 1 || list[0].Phone != "6285555555555" {
		t.Fatalf("belum berlabel: %+v", list)
	}
	var labels []store.LabelCount
	call("GET", "/api/leads/labels", nil, &labels)
	if len(labels) != 3 || labels[0].Label != "Bimbel" || labels[0].Total != 2 {
		t.Fatalf("labels: %+v", labels)
	}

	// Ubah label & pesan lewat API dan MCP.
	c := get("6285555555555")
	var l store.Lead
	call("PATCH", fmt.Sprintf("/api/leads/%d", c.ID), map[string]string{"label": "Toko"}, &l)
	if l.Category != "Toko" {
		t.Fatalf("PATCH label: %+v", l)
	}
	_, r := e.callTool(t, "/mcp", "token-harian", "update_lead", map[string]any{"id": c.ID, "label": "Laundry", "draft": "Halo {nama}"})
	if text, isErr := resultText(t, r); isErr || !strings.Contains(text, `"category": "Laundry"`) {
		t.Fatalf("MCP update_lead label: %s", text)
	}
	if get("6285555555555").Draft != "" {
		t.Fatal("MCP update_lead tidak boleh memasang pesan auto kirim")
	}
	_, r = e.callTool(t, "/mcp", "token-harian", "list_leads", map[string]any{"label": "laundry"})
	if text, _ := resultText(t, r); !strings.Contains(text, `"count":2`) || !strings.Contains(text, `"per_label"`) {
		t.Fatalf("MCP list_leads label: %s", text)
	}
	// Isi pesan massal per label (dashboard).
	var dr struct{ Updated int }
	call("POST", "/api/leads/drafts", map[string]any{"text": "Promo bimbel {nama}", "label": "bimbel"}, &dr)
	if dr.Updated != 2 {
		t.Fatalf("drafts per label: %+v", dr)
	}
	// MCP list_leads ada_pesan.
	_, r = e.callTool(t, "/mcp", "token-harian", "list_leads", map[string]any{"ada_pesan": true})
	if text, _ := resultText(t, r); !strings.Contains(text, `"total":3`) {
		t.Fatalf("ada_pesan=true: %s", text)
	}
	_, r = e.callTool(t, "/mcp", "token-harian", "list_leads", map[string]any{"ada_pesan": false})
	if text, _ := resultText(t, r); !strings.Contains(text, `"total":1`) {
		t.Fatalf("ada_pesan=false: %s", text)
	}
	if get("6283333333333").Draft == "Promo bimbel Laundry B" {
		t.Fatal("leads label lain tidak boleh berubah")
	}
	// MCP import_leads dengan kolom yang sama.
	_, r = e.callTool(t, "/mcp", "token-harian", "import_leads", map[string]any{"csv": "nama,nomor,label,template\nKursus D,6286666666666,Kursus,Sapaan Laundry\n"})
	if text, _ := resultText(t, r); !strings.Contains(text, `"inserted": 1`) || get("6286666666666").Draft != "" || get("6286666666666").Category != "Kursus" {
		t.Fatalf("MCP import_leads: label masuk, pesan tidak dipasang: %s", text)
	}
}

// list_leads MCP: default ringkas (hasil kecil untuk ratusan leads), halaman
// dengan offset/next_offset, total dari database, detail=true lengkap.
func TestListLeadsCompactPaging(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var many []store.Lead
	for i := 0; i < 250; i++ {
		many = append(many, store.Lead{Phone: fmt.Sprintf("62812%08d", i), Name: fmt.Sprintf("Bimbel Contoh Nomor %d", i),
			Category: "Bimbel", Address: "Jl. Panjang Sekali Nomor 123, Kecamatan Contoh, Kota Contoh, Provinsi Contoh"})
	}
	e.app.Store.ImportLeads(ctx, many)
	type page struct {
		Total, Count, Offset int
		NextOffset           *int `json:"next_offset"`
		Leads                []map[string]any
	}
	call := func(args map[string]any) (page, int) {
		_, r := e.callTool(t, "/mcp", "token-harian", "list_leads", args)
		text, isErr := resultText(t, r)
		if isErr {
			t.Fatalf("list_leads: %s", text)
		}
		var p page
		json.Unmarshal([]byte(text), &p)
		return p, len(text)
	}
	p, size := call(map[string]any{"limit": 500})
	if p.Total != 250 || p.Count != 250 || p.NextOffset != nil {
		t.Fatalf("semua: %+v", p)
	}
	if _, ok := p.Leads[0]["address"]; ok || p.Leads[0]["label"] != "Bimbel" || p.Leads[0]["nomor"] == nil || p.Leads[0]["wa_check"] != "belum" {
		t.Fatalf("baris ringkas salah: %v", p.Leads[0])
	}
	if size > 40000 {
		t.Fatalf("hasil ringkas 250 leads terlalu besar: %d karakter", size)
	}
	p, _ = call(map[string]any{})
	if p.Count != 100 || p.NextOffset == nil || *p.NextOffset != 100 {
		t.Fatalf("default 100 + next_offset: %+v", p)
	}
	seen := map[any]bool{}
	for off := 0; ; {
		p, _ = call(map[string]any{"limit": 100, "offset": off})
		for _, l := range p.Leads {
			seen[l["id"]] = true
		}
		if p.NextOffset == nil {
			break
		}
		off = *p.NextOffset
	}
	if len(seen) != 250 {
		t.Fatalf("halaman harus mencakup semua leads tanpa dobel, dapat %d", len(seen))
	}
	p, _ = call(map[string]any{"detail": true, "limit": 500})
	if p.Count != 100 || p.Leads[0]["address"] == nil {
		t.Fatalf("detail: maks 100 dan lengkap: count=%d", p.Count)
	}
}

func TestRenderTemplateTool(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6282222222222", Name: "Bimbel A", Category: "Bimbel"}})
	l, _ := e.app.Store.GetLeadByPhone(ctx, "6282222222222")
	e.app.Store.SaveTemplate(ctx, store.Template{Name: "Sapaan", Body: "Halo Kak {nama} ({kategori})"})
	_, r := e.callTool(t, "/mcp", "token-harian", "render_template", map[string]any{"lead_id": l.ID, "template_name": "sapaan"})
	if text, isErr := resultText(t, r); isErr || !strings.Contains(text, `"text": "Halo Kak Bimbel A (Bimbel)"`) || !strings.Contains(text, `"bisa_auto_kirim": true`) {
		t.Fatalf("render_template: %s", text)
	}
	if got, _ := e.app.Store.GetLead(ctx, l.ID); got.Draft != "" {
		t.Fatal("render_template tidak boleh menyimpan")
	}
	_, r = e.callTool(t, "/mcp", "token-harian", "render_template", map[string]any{"lead_id": l.ID, "template_name": "tidak ada"})
	if text, isErr := resultText(t, r); !isErr || !strings.Contains(text, "tidak ditemukan") {
		t.Fatalf("template tidak ada: %s", text)
	}
}

// URL connector claude.ai: token di path. Harian tidak bisa membuka admin,
// token salah 404, hasil sama dengan header Bearer.
func TestMCPConnectorURL(t *testing.T) {
	e := setup(t)
	post := func(path string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("POST", e.srv.URL+path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	count := func(body string) int { return strings.Count(body, `"inputSchema"`) }
	if code, body := post("/mcp/k/token-harian"); code != 200 || count(body) != 51 {
		t.Fatalf("harian lewat URL: %d, %d tools", code, count(body))
	}
	if code, body := post("/mcp/admin/k/token-admin"); code != 200 || count(body) != 101 {
		t.Fatalf("admin lewat URL: %d, %d tools", code, count(body))
	}
	for _, p := range []string{"/mcp/admin/k/token-harian", "/mcp/k/salah", "/mcp/admin/k/", "/mcp/k/"} {
		if code, _ := post(p); code != 404 {
			t.Fatalf("%s harus 404, dapat %d", p, code)
		}
	}
	call := adminLogin(t, e)
	var info struct {
		Endpoints []struct {
			Kind         string
			ConnectorURL string `json:"connector_url"`
		}
	}
	call("GET", "/api/mcp", nil, &info)
	if len(info.Endpoints) != 2 || !strings.HasSuffix(info.Endpoints[1].ConnectorURL, "/mcp/admin/k/token-admin") {
		t.Fatalf("connector_url: %+v", info)
	}
}

// Ringkasan monitoring: auto kirim yang berhasil dan yang dilewati tercatat
// permanen, balasan dihitung dari pesan masuk, dan angkanya muncul di /api/stats.
func TestStatsEndpoint(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.CheckGap = 0
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, app.WIB)
	e.app.SetClock(func() time.Time { return now })
	day := now.Format("2006-01-02")

	// Tanpa token: tertutup.
	resp, err := http.Get(e.srv.URL + "/api/stats")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("/api/stats tanpa token harus 401, dapat %d", resp.StatusCode)
	}

	// Nomor mati lebih dulu di antrian supaya satu putaran menguji keduanya:
	// yang mati dilewati (tercatat gagal), lalu yang valid terkirim.
	e.app.Store.ImportLeads(ctx, []store.Lead{
		{Phone: "6289999999999", Name: "Nomor Mati"},
		{Phone: "6282222222222", Name: "Bimbel A"},
	})
	call := adminLogin(t, e)
	var res struct {
		Updated int
		Error   string
	}
	if code := call("POST", "/api/leads/drafts", map[string]any{"text": "Halo Kak {nama}."}, &res); code != 200 || res.Updated != 2 {
		t.Fatalf("pasang pesan: %d %+v", code, res)
	}
	var autoSt app.AutoSendStatus
	if code := call("PUT", "/api/autosend", map[string]any{"enabled": true,
		"numbers": []map[string]string{{"session": "nomor1"}}, "interval_minutes": 60,
		"start_hour": 8, "end_hour": 20}, &autoSt); code != 200 {
		t.Fatalf("nyalakan auto kirim: %d", code)
	}
	// Satu putaran: nomor mati dilewati (tercatat gagal), yang valid terkirim.
	if n := e.app.AutoSendTick(ctx); n != 1 {
		t.Fatalf("putaran harus mengirim 1, dapat %d", n)
	}
	// Balasan masuk pada hari yang sama.
	if _, err := e.app.Store.RecordMessage(ctx, "in-1", "6282222222222", store.Message{
		Server: "vps1", Session: "nomor1", ChatID: "6282222222222@c.us",
		Body: "berapa harganya?", TS: now.Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatal(err)
	}

	var s app.Stats
	if code := call("GET", "/api/stats?day="+day+"&days=7", nil, &s); code != 200 {
		t.Fatalf("GET /api/stats: %d", code)
	}
	if s.Day != day || len(s.Series) != 7 {
		t.Fatalf("hari=%s titik tren=%d, harusnya %s dan 7", s.Day, len(s.Series), day)
	}
	if s.Today.SentAuto != 1 {
		t.Fatalf("terkirim auto harus 1, dapat %d", s.Today.SentAuto)
	}
	if s.Today.FailedAuto < 1 {
		t.Fatalf("nomor yang tidak terdaftar harus tercatat gagal, dapat %d", s.Today.FailedAuto)
	}
	if s.Today.Replies != 1 || s.Today.Repliers != 1 {
		t.Fatalf("balasan: %d pesan dari %d leads, harusnya 1 dari 1", s.Today.Replies, s.Today.Repliers)
	}
	if s.Totals.Sent != 1 || s.Totals.Repliers != 1 {
		t.Fatalf("jumlah rentang: %+v", s.Totals)
	}
	if len(s.Numbers) != 1 || s.Numbers[0].Session != "nomor1" || s.Numbers[0].Sent != 1 {
		t.Fatalf("per nomor: %+v", s.Numbers)
	}
	if s.Numbers[0].Replies != 1 || s.Numbers[0].Repliers != 1 {
		t.Fatalf("balasan per nomor: %+v", s.Numbers[0])
	}
	if s.Numbers[0].LastError == "" {
		t.Fatal("nomor1 harus membawa alasan gagal terakhir")
	}
	if len(s.Failures) == 0 || s.Failures[0].Phone != "6289999999999" {
		t.Fatalf("kegagalan terakhir harus menyebut nomornya: %+v", s.Failures)
	}
	// Corong kumulatif: dua leads, satu sudah dichat, satu membalas.
	if s.Funnel.Total != 2 || s.Funnel.Membalas != 1 {
		t.Fatalf("corong: %+v", s.Funnel)
	}
	if s.Capacity != 12 {
		t.Fatalf("kapasitas 1 nomor x 12 jam / 60 menit harus 12, dapat %d", s.Capacity)
	}
	// Tren: titik terakhir adalah hari ini dan memuat kiriman tadi.
	if lastPoint := s.Series[len(s.Series)-1]; lastPoint.Day != day || lastPoint.Sent != 1 || lastPoint.Replies != 1 {
		t.Fatalf("titik tren terakhir: %+v", lastPoint)
	}

	// Disaring ke nomor yang memang bekerja: angkanya tetap.
	var satu app.Stats
	if code := call("GET", "/api/stats?day="+day+"&session=nomor1", nil, &satu); code != 200 {
		t.Fatalf("GET /api/stats disaring: %d", code)
	}
	if satu.Session != "nomor1" || satu.Today.SentAuto != 1 || satu.Today.Replies != 1 {
		t.Fatalf("disaring ke nomor1: %+v", satu.Today)
	}
	// Disaring ke nomor lain: nol, dan tabel per nomor tetap utuh karena
	// memang dipakai untuk membandingkan antar nomor.
	var lain app.Stats
	if code := call("GET", "/api/stats?day="+day+"&session=nomor-lain", nil, &lain); code != 200 {
		t.Fatalf("GET /api/stats nomor lain: %d", code)
	}
	if lain.Today.SentAuto != 0 || lain.Today.Replies != 0 || lain.Totals.Sent != 0 {
		t.Fatalf("nomor lain harus kosong: today=%+v totals=%+v", lain.Today, lain.Totals)
	}
	if len(lain.Numbers) != 1 {
		t.Fatalf("tabel per nomor tidak boleh ikut disaring: %+v", lain.Numbers)
	}
	if lain.Funnel.Total != 0 {
		t.Fatalf("corong harus ikut disaring ke nomor itu, dapat total %d", lain.Funnel.Total)
	}
}

// Daftar calon leads bisa ditinjau lebih dulu, disaring per kategori dan
// status cek nomor WA, lalu pesan hanya diisi ke yang dipilih.
func TestCandidatesDanIsiPesanTerpilih(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.ImportLeads(ctx, []store.Lead{
		{Phone: "6282222222222", Name: "Bimbel A", Category: "bimbel"},
		{Phone: "6283333333333", Name: "Bimbel B", Category: "bimbel"},
		{Phone: "6284444444444", Name: "Laundry C", Category: "laundry"},
	})
	now := time.Now()
	for _, p := range []string{"6282222222222", "6283333333333"} {
		if err := e.app.Store.SetWACheck(ctx, p, "ok", now); err != nil {
			t.Fatal(err)
		}
	}
	call := adminLogin(t, e)

	var all []store.Lead
	if code := call("GET", "/api/leads/candidates", nil, &all); code != 200 || len(all) != 3 {
		t.Fatalf("semua calon: %d, %d leads", code, len(all))
	}
	var bimbelOK []store.Lead
	if code := call("GET", "/api/leads/candidates?label=bimbel&wa_check=ok", nil, &bimbelOK); code != 200 || len(bimbelOK) != 2 {
		t.Fatalf("kategori bimbel + WA valid: %d, %d leads", code, len(bimbelOK))
	}
	var belumDicek []store.Lead
	if code := call("GET", "/api/leads/candidates?wa_check=none", nil, &belumDicek); code != 200 || len(belumDicek) != 1 {
		t.Fatalf("belum dicek: %d, %d leads", code, len(belumDicek))
	}
	if belumDicek[0].Name != "Laundry C" {
		t.Fatalf("yang belum dicek harusnya Laundry C, dapat %s", belumDicek[0].Name)
	}
	var bad map[string]string
	if code := call("GET", "/api/leads/candidates?wa_check=ngawur", nil, &bad); code != 400 {
		t.Fatalf("status cek nomor ngawur harus 400, dapat %d", code)
	}

	// Isi pesan hanya ke satu yang dipilih, walau filternya cocok untuk dua.
	var res struct{ Updated int }
	if code := call("POST", "/api/leads/drafts", map[string]any{
		"text": "Halo {nama}.", "label": "bimbel", "wa_check": "ok", "lead_ids": []int64{bimbelOK[0].ID},
	}, &res); code != 200 || res.Updated != 1 {
		t.Fatalf("isi pesan terpilih: %d, updated %d", code, res.Updated)
	}
	lead, err := e.app.Store.GetLead(ctx, bimbelOK[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if lead.Draft != "" {
		t.Fatalf("leads yang tidak dipilih tidak boleh ikut terisi, dapat %q", lead.Draft)
	}
	// Tanpa lead_ids: semua yang cocok filter terisi (yang satu tadi dilewati
	// karena only_empty).
	if code := call("POST", "/api/leads/drafts", map[string]any{
		"text": "Halo {nama}.", "label": "bimbel", "wa_check": "ok", "only_empty": true,
	}, &res); code != 200 || res.Updated != 1 {
		t.Fatalf("isi pesan sisanya: %d, updated %d", code, res.Updated)
	}
}

// Rentang jeda auto kirim: maks harus >= min dan tidak boleh kebablasan.
func TestAutoSendRentangJeda(t *testing.T) {
	e := setup(t)
	call := adminLogin(t, e)
	base := map[string]any{
		"enabled": false, "numbers": []map[string]string{{"session": "nomor1"}},
		"start_hour": 8, "end_hour": 20,
	}
	with := func(min, max int) map[string]any {
		m := map[string]any{"interval_minutes": min, "interval_max_minutes": max}
		for k, v := range base {
			m[k] = v
		}
		return m
	}
	var st app.AutoSendStatus
	if code := call("PUT", "/api/autosend", with(60, 90), &st); code != 200 {
		t.Fatalf("rentang 60-90 harus diterima, dapat %d", code)
	}
	if st.Config.IntervalMaxMinutes != 90 {
		t.Fatalf("jeda maks tersimpan: %d", st.Config.IntervalMaxMinutes)
	}
	// Jeda tetap (maks 0) tetap boleh.
	if code := call("PUT", "/api/autosend", with(60, 0), &st); code != 200 {
		t.Fatalf("jeda tetap harus diterima, dapat %d", code)
	}
	var errRes map[string]string
	if code := call("PUT", "/api/autosend", with(90, 60), &errRes); code != 400 {
		t.Fatalf("maks lebih kecil dari min harus 400, dapat %d", code)
	}
	if code := call("PUT", "/api/autosend", with(60, 2000), &errRes); code != 400 {
		t.Fatalf("maks 2000 menit harus 400, dapat %d", code)
	}
}

// Tabel leads bisa disaring ke yang belum punya pesan auto kirim, supaya
// kelihatan mana yang masih perlu dipasangi template.
func TestLeadsFilterPunyaPesan(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.ImportLeads(ctx, []store.Lead{
		{Phone: "6282222222222", Name: "Sudah", Draft: "Halo Kak."},
		{Phone: "6283333333333", Name: "Belum A"},
		{Phone: "6284444444444", Name: "Belum B"},
	})
	call := adminLogin(t, e)

	names := func(query string) []string {
		var out []store.Lead
		if code := call("GET", "/api/leads"+query, nil, &out); code != 200 {
			t.Fatalf("GET /api/leads%s: %d", query, code)
		}
		n := []string{}
		for _, l := range out {
			n = append(n, l.Name)
		}
		return n
	}
	if got := names(""); len(got) != 3 {
		t.Fatalf("tanpa filter harus 3, dapat %v", got)
	}
	if got := names("?has_draft=false"); len(got) != 2 {
		t.Fatalf("belum punya pesan harus 2, dapat %v", got)
	}
	if got := names("?has_draft=true"); len(got) != 1 || got[0] != "Sudah" {
		t.Fatalf("sudah punya pesan: %v", got)
	}
	// Digabung dengan filter lain, dan nilai ngawur diabaikan (bukan error).
	if got := names("?has_draft=false&status=belum_dichat"); len(got) != 2 {
		t.Fatalf("belum punya pesan + belum dichat: %v", got)
	}
	if got := names("?has_draft=ngawur"); len(got) != 3 {
		t.Fatalf("nilai ngawur harus diabaikan, dapat %v", got)
	}
}

// Bulk assign: banyak leads dipindah ke satu nomor sekaligus. Leads yang sudah
// ada percakapannya tidak ikut, karena nomor pemegangnya catatan siapa yang
// benar-benar mengirim.
func TestAssignLeadsMassal(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.ImportLeads(ctx, []store.Lead{
		{Phone: "6282222222222", Name: "Baru A"},
		{Phone: "6283333333333", Name: "Baru B"},
		{Phone: "6284444444444", Name: "Sudah ngobrol"},
	})
	// Satu leads sudah punya percakapan lewat nomor2.
	if _, err := e.app.Store.RecordMessage(ctx, "in-1", "6284444444444", store.Message{
		Server: "vps1", Session: "nomor2", ChatID: "6284444444444@c.us", TS: time.Now().Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	all, _ := e.app.Store.ListLeads(ctx, store.LeadFilter{}, 100)
	ids := []int64{}
	for _, l := range all {
		ids = append(ids, l.ID)
	}
	call := adminLogin(t, e)

	var res struct{ Updated int }
	if code := call("POST", "/api/leads/assign", map[string]any{
		"lead_ids": ids, "session": "nomor1",
	}, &res); code != 200 || res.Updated != 2 {
		t.Fatalf("pindah ke nomor1: %d, updated %d (harus 2)", code, res.Updated)
	}
	byName := func(name string) store.Lead {
		for _, l := range all {
			if l.Name == name {
				got, err := e.app.Store.GetLead(ctx, l.ID)
				if err != nil {
					t.Fatal(err)
				}
				return *got
			}
		}
		t.Fatalf("leads %s tidak ada", name)
		return store.Lead{}
	}
	if got := byName("Baru A"); got.WASession != "nomor1" || got.WAServer != "vps1" {
		t.Fatalf("Baru A: %s/%s", got.WAServer, got.WASession)
	}
	if got := byName("Sudah ngobrol"); got.WASession != "nomor2" {
		t.Fatalf("leads yang sudah ngobrol tidak boleh dipindah, jadi %s", got.WASession)
	}

	// Server & sesi kosong = lepaskan.
	if code := call("POST", "/api/leads/assign", map[string]any{"lead_ids": ids}, &res); code != 200 || res.Updated != 2 {
		t.Fatalf("lepaskan: %d, updated %d", code, res.Updated)
	}
	if got := byName("Baru A"); got.WASession != "" || got.WAServer != "" {
		t.Fatalf("Baru A harus lepas, dapat %s/%s", got.WAServer, got.WASession)
	}
	// Sesi yang tidak ada ditolak.
	var errRes map[string]string
	if code := call("POST", "/api/leads/assign", map[string]any{
		"lead_ids": ids, "server": "tidak-ada", "session": "nomor1",
	}, &errRes); code == 200 {
		t.Fatal("server yang tidak ada harus ditolak")
	}
}

// Pengaturan per nomor: tiap nomor boleh punya jeda dan jam sendiri, yang
// tidak diisi ikut pengaturan umum, dan aturan validasinya sama.
func TestAutoSendPengaturanPerNomor(t *testing.T) {
	e := setup(t)
	call := adminLogin(t, e)
	jam := func(h int) *int { return &h }
	put := func(nums []app.AutoSendNumber, out any) int {
		return call("PUT", "/api/autosend", map[string]any{
			"enabled": false, "numbers": nums,
			"interval_minutes": 60, "interval_max_minutes": 90, "start_hour": 8, "end_hour": 20,
		}, out)
	}
	var st app.AutoSendStatus
	code := put([]app.AutoSendNumber{
		{Account: store.Account{Session: "nomor1"}},
		{Account: store.Account{Session: "nomor2"}, IntervalMinutes: 120, IntervalMaxMinutes: 180, StartHour: jam(10), EndHour: jam(22)},
	}, &st)
	if code != 200 || len(st.Number) != 2 {
		t.Fatalf("simpan: %d, %d nomor", code, len(st.Number))
	}
	ikut, sendiri := st.Number[0].Plan, st.Number[1].Plan
	if ikut.IntervalMinutes != 60 || ikut.StartHour != 8 || ikut.EndHour != 20 || ikut.Custom {
		t.Fatalf("nomor1 harus ikut umum: %+v", ikut)
	}
	if sendiri.IntervalMinutes != 120 || sendiri.IntervalMaxMinutes != 180 || sendiri.StartHour != 10 || !sendiri.Custom {
		t.Fatalf("nomor2 harus pakai pengaturannya sendiri: %+v", sendiri)
	}

	// Validasi berlaku per nomor, bukan cuma untuk pengaturan umum.
	var errRes map[string]string
	if code := put([]app.AutoSendNumber{{Account: store.Account{Session: "nomor1"}, IntervalMinutes: 30}}, &errRes); code != 400 {
		t.Fatalf("jeda 30 menit per nomor harus 400, dapat %d", code)
	}
	if code := put([]app.AutoSendNumber{
		{Account: store.Account{Session: "nomor1"}, IntervalMinutes: 180, IntervalMaxMinutes: 120},
	}, &errRes); code != 400 {
		t.Fatalf("maks lebih kecil dari min per nomor harus 400, dapat %d", code)
	}
	if code := put([]app.AutoSendNumber{
		{Account: store.Account{Session: "nomor1"}, StartHour: jam(22), EndHour: jam(9)},
	}, &errRes); code != 400 {
		t.Fatalf("jam aktif terbalik per nomor harus 400, dapat %d", code)
	}
	// Hanya jam mulai yang diisi: selesainya diambil dari pengaturan umum.
	if code := put([]app.AutoSendNumber{{Account: store.Account{Session: "nomor1"}, StartHour: jam(6)}}, &st); code != 200 {
		t.Fatalf("jam mulai saja harus diterima, dapat %d", code)
	}
	if p := st.Number[0].Plan; p.StartHour != 6 || p.EndHour != 20 {
		t.Fatalf("jam mulai sendiri, selesai ikut umum: %+v", p)
	}
}

func TestPanelLeadsMenyinkronChatKeluar(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6282222222222", Name: "Bimbel A"}})
	a, _ := e.app.Store.GetLeadByPhone(ctx, "6282222222222")
	e.app.Store.UpdateLead(ctx, a.ID, store.LeadUpdate{Account: &[2]string{"vps1", "nomor1"}})
	now := time.Now().Unix()
	e.waha.history = map[string][]map[string]any{"6282222222222@c.us": {
		{"id": "true_6282222222222@c.us_B", "timestamp": now - 60, "from": "x@c.us", "to": "6282222222222@c.us", "fromMe": true, "body": "pesan kedua kita"},
		{"id": "true_6282222222222@c.us_A", "timestamp": now - 120, "from": "x@c.us", "to": "6282222222222@c.us", "fromMe": true, "body": "pesan pertama kita"},
	}}
	call := adminLogin(t, e)
	for i := 0; i < 2; i++ { // dua kali: tidak boleh dobel
		var det struct {
			Messages []store.Message `json:"messages"`
		}
		if code := call("GET", "/api/leads/"+strconv.FormatInt(a.ID, 10), nil, &det); code != 200 {
			t.Fatalf("detail: %d", code)
		}
		if len(det.Messages) != 2 || !det.Messages[0].FromMe || det.Messages[0].Body != "pesan pertama kita" || det.Messages[1].Body != "pesan kedua kita" {
			t.Fatalf("putaran %d: riwayat salah: %+v", i, det.Messages)
		}
	}
}

// Halaman Chat: hanya nomor yang webhook sistem ini terpasang. Grup tidak
// ditampilkan, kontak yang ada di leads ditandai, isi chat urut lama ke baru.
func TestInbox(t *testing.T) {
	e := setup(t)
	e.app.Cfg.PublicURL = "https://leads.example.com"
	e.app.Cfg.WebhookBaseURL = "https://leads.example.com"
	ctx := context.Background()
	call := adminLogin(t, e)

	var accs []app.Account
	call("GET", "/api/inbox/accounts", nil, &accs)
	if len(accs) != 0 {
		t.Fatalf("webhook belum dipasang, inbox harus kosong: %+v", accs)
	}
	if code := call("GET", "/api/inbox/chats?server=vps1&session=nomor1", nil, nil); code != 403 {
		t.Fatalf("nomor tanpa webhook harus 403, dapat %d", code)
	}
	if code := call("GET", "/api/inbox/messages?server=vps1&session=nomor1&chat=6282222222222", nil, nil); code != 403 {
		t.Fatalf("isi chat nomor tanpa webhook harus 403, dapat %d", code)
	}

	if code := call("POST", "/api/sessions/vps1/nomor1/webhook", map[string]bool{"on": true}, nil); code != 200 {
		t.Fatalf("pasang webhook: %d", code)
	}
	call("GET", "/api/inbox/accounts", nil, &accs)
	if len(accs) != 1 || accs[0].Session != "nomor1" {
		t.Fatalf("setelah webhook dipasang: %+v", accs)
	}

	if _, err := e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6282222222222", Name: "Bimbel A", Category: "Bimbel"}}); err != nil {
		t.Fatal(err)
	}
	var list struct {
		Chats    []app.InboxChat
		Warnings []string
	}
	if code := call("GET", "/api/inbox/chats", nil, &list); code != 200 {
		t.Fatalf("chats: %d", code)
	}
	if len(list.Chats) != 2 {
		t.Fatalf("grup tidak boleh tampil, harus 2 chat: %+v", list.Chats)
	}
	var a, b app.InboxChat
	for _, c := range list.Chats {
		switch c.ChatID {
		case "6282222222222@c.us":
			a = c
		case "6283333333333@c.us":
			b = c
		}
	}
	if a.LeadID == 0 || a.LeadLabel != "Bimbel" || a.Phone != "6282222222222" || a.LastFromMe || a.LastBody != "berapa harganya?" {
		t.Fatalf("chat leads: %+v", a)
	}
	if b.LeadID != 0 || !b.LastFromMe || b.Session != "nomor1" {
		t.Fatalf("chat bukan leads: %+v", b)
	}

	now := time.Now().Unix()
	e.waha.mu.Lock()
	e.waha.history = map[string][]map[string]any{"6283333333333@c.us": {
		{"id": "b2", "timestamp": now, "fromMe": true, "body": "siap kak"},
		{"id": "b1", "timestamp": now - 60, "fromMe": false, "body": "halo"},
	}}
	e.waha.mu.Unlock()
	var room struct {
		Messages []app.InboxMessage
		Lead     *store.Lead
	}
	if code := call("GET", "/api/inbox/messages?server=vps1&session=nomor1&chat=6283333333333%40c.us", nil, &room); code != 200 {
		t.Fatalf("messages: %d", code)
	}
	if len(room.Messages) != 2 || room.Messages[0].ID != "b1" || !room.Messages[1].FromMe || room.Lead != nil {
		t.Fatalf("isi chat harus urut lama ke baru, tanpa leads: %+v", room)
	}
	// @lid: nomor ditanyakan ke WAHA lalu dicocokkan ke leads.
	room.Lead = nil
	if code := call("GET", "/api/inbox/messages?server=vps1&session=nomor1&chat=99887766%40lid", nil, &room); code != 200 || room.Lead == nil || room.Lead.Name != "Bimbel A" {
		t.Fatalf("chat @lid harus ketemu leads-nya: %d %+v", code, room.Lead)
	}
	// Balasan yang hanya tercatat webhook lewat ID @lid tetap muncul di chat nomornya,
	// sekali saja, dan pesan leads dari nomor kita yang lain tidak ikut.
	for _, m := range []struct{ id, session, body string }{
		{"false_99887766@lid_LID1", "nomor1", "manual semua"},
		{"false_99887766@lid_b9", "nomor1", "sudah ada di WAHA"},
		{"false_99887766@lid_LID2", "nomor2", "nomor lain"},
	} {
		if _, err := e.app.Store.RecordMessage(ctx, m.id, "6282222222222", store.Message{
			Server: "vps1", Session: m.session, ChatID: "99887766@lid", Body: m.body, TS: now - 30}); err != nil {
			t.Fatal(err)
		}
	}
	e.waha.mu.Lock()
	e.waha.history["6282222222222@c.us"] = []map[string]any{
		{"id": "false_6282222222222@c.us_b9", "timestamp": now - 30, "fromMe": false, "body": "sudah ada di WAHA"},
		{"id": "true_6282222222222@c.us_a1", "timestamp": now - 90, "fromMe": true, "body": "halo kak"},
	}
	e.waha.mu.Unlock()
	if code := call("GET", "/api/inbox/messages?server=vps1&session=nomor1&chat=6282222222222%40c.us", nil, &room); code != 200 {
		t.Fatalf("messages leads: %d", code)
	}
	var bodies []string
	for _, m := range room.Messages {
		bodies = append(bodies, m.Body)
	}
	if got := strings.Join(bodies, "|"); got != "halo kak|sudah ada di WAHA|manual semua" {
		t.Fatalf("gabungan pesan @lid: %q", got)
	}
	if got, want := e.app.ChatLink(room.Lead.ID), fmt.Sprintf("https://leads.example.com/dashboard/#chat/%d", room.Lead.ID); got != want {
		t.Fatalf("link chat: %q", got)
	}
	if code := call("GET", "/api/inbox/messages?server=vps1&session=nomor1&chat=123%40newsletter", nil, nil); code != 400 {
		t.Fatalf("saluran harus ditolak, dapat %d", code)
	}

	if code := call("POST", "/api/sessions/vps1/nomor1/webhook", map[string]bool{"on": false}, nil); code != 200 {
		t.Fatalf("lepas webhook: %d", code)
	}
	if code := call("GET", "/api/inbox/chats?session=nomor1", nil, nil); code != 403 {
		t.Fatalf("setelah webhook dilepas harus 403, dapat %d", code)
	}
}

// Nomor lama tanpa store NOWEB: Chat menandainya, dan store bisa dinyalakan
// tanpa mengubah config lain.
func TestNyalakanPenyimpananChat(t *testing.T) {
	e := setup(t)
	e.app.Cfg.PublicURL = "https://leads.example.com"
	e.app.Cfg.WebhookBaseURL = "https://leads.example.com"
	e.waha.needStore = true
	e.waha.configs = map[string]map[string]any{"nomor1": {
		"metadata": map[string]any{"pemilik": "lain"}, "noweb": map[string]any{"markOnline": true},
	}}
	call := adminLogin(t, e)
	call("POST", "/api/sessions/vps1/nomor1/webhook", map[string]bool{"on": true}, nil)

	type inbox struct {
		Chats     []app.InboxChat
		Warnings  []string
		NeedStore []app.Account `json:"need_store"`
	}
	var got inbox
	call("GET", "/api/inbox/chats", nil, &got)
	if len(got.Warnings) != 1 || len(got.NeedStore) != 1 || got.NeedStore[0].Session != "nomor1" || got.NeedStore[0].Server != "vps1" {
		t.Fatalf("sebelum: %+v", got)
	}

	storeState := func() string {
		var accs []app.Account
		call("GET", "/api/accounts", nil, &accs)
		if len(accs) != 1 {
			t.Fatalf("akun: %+v", accs)
		}
		return accs[0].ChatStore
	}
	if st := storeState(); st != "off" {
		t.Errorf("status store sebelum = %q", st)
	}
	for range 2 { // yang kedua tidak me-restart sesi lagi
		if code := call("POST", "/api/sessions/vps1/nomor1/store", nil, nil); code != 204 {
			t.Fatalf("nyalakan: %d", code)
		}
	}
	if e.waha.puts != 2 { // webhook + store
		t.Errorf("puts = %d", e.waha.puts)
	}
	if st := storeState(); st != "on" {
		t.Errorf("status store sesudah = %q", st)
	}
	// Store aktif tanpa full sync: ditandai, dan full sync bisa dinyalakan.
	e.waha.configs["nomor1"]["noweb"].(map[string]any)["store"] = map[string]any{"enabled": true, "fullSync": false, "lain": "x"}
	if st := storeState(); st != "no_full_sync" {
		t.Errorf("tanpa full sync = %q", st)
	}
	call("POST", "/api/sessions/vps1/nomor1/store", nil, nil)
	if st := storeState(); st != "on" || e.waha.puts != 3 {
		t.Errorf("full sync dinyalakan = %q, puts %d", st, e.waha.puts)
	}
	cfg := e.waha.configs["nomor1"]
	hooks, _ := cfg["webhooks"].([]any)
	noweb, _ := cfg["noweb"].(map[string]any)
	if len(hooks) != 1 || cfg["metadata"] == nil || noweb["markOnline"] != true ||
		noweb["store"].(map[string]any)["lain"] != "x" {
		t.Errorf("config lain berubah: %+v", cfg)
	}
	got = inbox{}
	call("GET", "/api/inbox/chats", nil, &got)
	if len(got.Chats) != 2 || len(got.Warnings) != 0 || len(got.NeedStore) != 0 {
		t.Errorf("sesudah: %+v", got)
	}
}
