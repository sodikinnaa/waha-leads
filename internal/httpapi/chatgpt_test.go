package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/chatgpt"
	"github.com/sodikinnaa/waha-leads/internal/chatgpt/core"
	"github.com/sodikinnaa/waha-leads/internal/config"
)

const chatgptHost = "leads.example.com"

// setupChatGPT seperti setup, ditambah connector. PUBLIC_URL https, jadi request
// lewat hostRequest memakai Host publik seperti di belakang reverse proxy.
func setupChatGPT(t *testing.T) (*env, *chatgpt.Module) {
	t.Helper()
	e := setup(t)
	e.app.Cfg.PublicURL = "https://" + chatgptHost
	m := NewChatGPT(context.Background(), e.app)
	srv := httptest.NewServer(Handler(e.app, m))
	t.Cleanup(srv.Close)
	e.srv = srv
	return e, m
}

// send mengirim request dengan Host publik, tanpa mengikuti redirect.
func (e *env) send(t *testing.T, method, path, contentType, body string, head map[string]string) (*http.Response, string) {
	t.Helper()
	r, err := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Host = chatgptHost
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	for k, v := range head {
		r.Header.Set(k, v)
	}
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

const formType = "application/x-www-form-urlencoded"

var hiddenField = regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`)

// connectChatGPT menjalankan registrasi, login, dan penukaran kode.
func connectChatGPT(t *testing.T, e *env) (access string) {
	t.Helper()
	const callback = "https://chatgpt.com/connector/oauth/abc"
	verifier := strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(verifier))

	resp, body := e.send(t, "POST", core.PathRegister, "application/json", `{"client_name":"ChatGPT","redirect_uris":["`+callback+`"]}`, nil)
	var client struct {
		ID string `json:"client_id"`
	}
	if json.Unmarshal([]byte(body), &client); resp.StatusCode != 201 || client.ID == "" {
		t.Fatalf("register: %d %s", resp.StatusCode, body)
	}

	resp, body = e.send(t, "GET", core.PathAuthorize+"?"+url.Values{
		"response_type": {"code"}, "client_id": {client.ID}, "redirect_uri": {callback}, "state": {"s"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}.Encode(), "", "", nil)
	if resp.StatusCode != 200 || len(resp.Cookies()) != 1 {
		t.Fatalf("authorize: %d %s", resp.StatusCode, body)
	}
	form := url.Values{"username": {"admin"}, "password": {"rahasia-admin-123"}, "decision": {"approve"}}
	for _, m := range hiddenField.FindAllStringSubmatch(body, -1) {
		form.Set(m[1], html.UnescapeString(m[2]))
	}
	cookie := resp.Cookies()[0]
	resp, body = e.send(t, "POST", core.PathAuthorize, formType, form.Encode(), map[string]string{"Cookie": cookie.Name + "=" + cookie.Value})
	loc, err := resp.Location()
	if resp.StatusCode != 303 || err != nil {
		t.Fatalf("login: %d %s", resp.StatusCode, body)
	}

	resp, body = e.send(t, "POST", core.PathToken, formType, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {client.ID}, "redirect_uri": {callback},
		"code": {loc.Query().Get("code")}, "code_verifier": {verifier},
	}.Encode(), nil)
	var tok struct {
		Access string `json:"access_token"`
	}
	if json.Unmarshal([]byte(body), &tok); resp.StatusCode != 200 || tok.Access == "" {
		t.Fatalf("token: %d %s", resp.StatusCode, body)
	}
	return tok.Access
}

// rpc memanggil /mcp/chatgpt dengan Host publik dan mengembalikan "result".
func (e *env) rpc(t *testing.T, access, method, params string) (int, json.RawMessage) {
	t.Helper()
	resp, body := e.send(t, "POST", core.PathMCP, "application/json",
		`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`,
		map[string]string{"Authorization": "Bearer " + access, "Accept": "application/json, text/event-stream"})
	if i := strings.Index(body, "data: "); i >= 0 && !strings.HasPrefix(body, "{") {
		body = strings.SplitN(body[i+6:], "\n", 2)[0]
	}
	var out struct{ Result json.RawMessage }
	_ = json.Unmarshal([]byte(body), &out)
	return resp.StatusCode, out.Result
}

func TestChatGPTUjungKeUjung(t *testing.T) {
	e, _ := setupChatGPT(t)
	access := connectChatGPT(t, e)

	code, res := e.rpc(t, access, "initialize",
		`{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"tes","version":"1"}}`)
	if code != 200 || !strings.Contains(string(res), `"name":"waha-leads"`) {
		t.Fatalf("initialize: %d %s", code, res)
	}

	code, res = e.rpc(t, access, "tools/list", `{}`)
	var list struct{ Tools []struct{ Name string } }
	if err := json.Unmarshal(res, &list); code != 200 || err != nil {
		t.Fatalf("tools/list: %d %s", code, res)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	for _, want := range []string{"list_accounts", "read_chat", "send_message", "list_leads", "update_lead", "recap",
		"create_session", "get_session_qr", "start_session", "restart_session", "set_chat_store", "delete_session"} {
		if !slices.Contains(names, want) {
			t.Errorf("tool harian %s tidak ada", want)
		}
	}
	for _, admin := range []string{"get_qr", "set_webhook", "stop_session"} {
		if slices.Contains(names, admin) {
			t.Errorf("tool admin %s ikut terbuka", admin)
		}
	}

	code, res = e.rpc(t, access, "tools/call",
		`{"name":"send_message","arguments":{"session":"nomor1","to":"0822-2222-2222","text":"Halo kak"}}`)
	if code != 200 || !strings.Contains(string(res), "confirm_code") {
		t.Fatalf("send_message: %d %s", code, res)
	}
	e.waha.mu.Lock()
	sent := len(e.waha.sent)
	e.waha.mu.Unlock()
	if sent != 0 {
		t.Fatal("pesan terkirim tanpa confirm_code")
	}

	// Token tiap endpoint tidak saling berlaku, dan endpoint lama tetap jalan.
	for _, c := range []struct {
		path, token string
		want        int
	}{
		{"/mcp", "token-harian", 200},
		{"/mcp", access, 401},
		{"/mcp/admin", "token-admin", 200},
		{"/mcp/admin", access, 401},
		{"/mcp/k/token-harian", "", 200},
		{"/mcp/k/salah", "", 404},
		{"/mcp/admin/k/token-admin", "", 200},
		{core.PathMCP, "token-harian", 401},
		{core.PathMCP, "token-admin", 401},
	} {
		if got, _ := e.callTool(t, c.path, c.token, "list_accounts", nil); got != c.want {
			t.Errorf("%s: %d, mau %d", c.path, got, c.want)
		}
	}

	// Password admin diganti: sambungan putus.
	e.app.Cfg.AdminPasswordHash = "hash-lain"
	if code, _ := e.rpc(t, access, "tools/list", `{}`); code != 401 {
		t.Errorf("setelah ganti password: %d", code)
	}
}

func TestChatGPTMatiAtauTidakSiap(t *testing.T) {
	for _, c := range []struct {
		name, enabled, publicURL string
		status                   chatgpt.Status
		code                     int
	}{
		{"dimatikan", "false", "https://" + chatgptHost, chatgpt.StatusDisabled, 404},
		{"tanpa PUBLIC_URL", "", "", chatgpt.StatusUnavailable, 503},
		{"PUBLIC_URL http", "", "http://localhost:8080", chatgpt.StatusUnavailable, 503},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CHATGPT_ENABLED", c.enabled)
			e := setup(t)
			e.app.Cfg.PublicURL = c.publicURL
			m := NewChatGPT(context.Background(), e.app)
			if m.Status() != c.status {
				t.Fatalf("status = %s", m.Status())
			}
			srv := httptest.NewServer(Handler(e.app, m))
			defer srv.Close()
			e.srv = srv
			for _, p := range core.Paths() {
				resp, err := http.Post(srv.URL+p, "application/json", strings.NewReader("{}"))
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != c.code {
					t.Errorf("%s: %d, mau %d", p, resp.StatusCode, c.code)
				}
			}
			if code, _ := e.callTool(t, "/mcp", "token-harian", "list_accounts", nil); code != 200 {
				t.Errorf("/mcp: %d", code)
			}
		})
	}
}

func TestAdminUser(t *testing.T) {
	e := setup(t)
	ctx, u := context.Background(), adminUser{e.app.Cfg}
	for _, c := range [][2]string{{"", ""}, {"admin", ""}, {"", "rahasia-admin-123"}, {"admin", "salah"}, {"lain", "rahasia-admin-123"},
		{"admin", strings.Repeat("x", 200)}} {
		if _, err := u.Authenticate(ctx, c[0], c[1]); !errors.Is(err, core.ErrInvalidCredentials) {
			t.Errorf("%q: %v", c, err)
		}
	}
	got, err := u.Authenticate(ctx, "admin", "rahasia-admin-123")
	if err != nil || got.ID != "admin" {
		t.Fatalf("%+v %v", got, err)
	}
	if err := u.CheckUser(ctx, got.ID, got.Version); err != nil {
		t.Error(err)
	}
	for name, change := range map[string]func(*config.Config){
		"username": func(c *config.Config) { c.AdminUsername = "admin2" },
		"password": func(c *config.Config) { c.AdminPasswordHash += "x" },
	} {
		cfg := *e.app.Cfg
		change(&cfg)
		if err := (adminUser{&cfg}).CheckUser(ctx, got.ID, got.Version); !errors.Is(err, core.ErrUserInvalid) {
			t.Errorf("%s diganti: %v", name, err)
		}
	}
	if u.CheckUser(ctx, "lain", got.Version) == nil || u.CheckUser(ctx, got.ID, "") == nil {
		t.Error("ID atau versi lain diterima")
	}
}

func TestMenuChatGPT(t *testing.T) {
	e, _ := setupChatGPT(t)
	tok, _, err := e.app.Store.CreateAdminSession(context.Background(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	type info struct {
		Status, URL string
		Connections []struct {
			ID, Name   string
			CreatedAt  int64 `json:"created_at"`
			LastUsedAt int64 `json:"last_used_at"`
		}
	}
	get := func() (out info) {
		t.Helper()
		resp, body := e.send(t, "GET", "/api/chatgpt", "", "", map[string]string{"Authorization": "Bearer " + tok})
		if resp.StatusCode != 200 || json.Unmarshal([]byte(body), &out) != nil {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
		return out
	}
	if got := get(); got.Status != "ready" || got.URL != "https://"+chatgptHost+core.PathMCP || got.Connections == nil || len(got.Connections) != 0 {
		t.Fatalf("awal: %+v", got)
	}

	access := connectChatGPT(t, e)
	// Token connector dan tanpa token tidak bisa membuka menu admin.
	for _, bad := range []string{"", "Bearer " + access} {
		for _, c := range [][2]string{{"GET", "/api/chatgpt"}, {"DELETE", "/api/chatgpt/connections/x"}} {
			if resp, _ := e.send(t, c[0], c[1], "", "", map[string]string{"Authorization": bad}); resp.StatusCode != 401 {
				t.Errorf("%v: %d", c, resp.StatusCode)
			}
		}
	}
	if code, _ := e.rpc(t, access, "tools/list", `{}`); code != 200 {
		t.Fatalf("tools/list: %d", code)
	}
	got := get().Connections
	if len(got) != 1 || got[0].ID == "" || got[0].CreatedAt == 0 || got[0].LastUsedAt == 0 {
		t.Fatalf("sambungan: %+v", got)
	}

	resp, _ := e.send(t, "DELETE", "/api/chatgpt/connections/"+got[0].ID, "", "", map[string]string{"Authorization": "Bearer " + tok})
	if resp.StatusCode != 204 || len(get().Connections) != 0 {
		t.Errorf("putuskan: %d", resp.StatusCode)
	}
	if code, _ := e.rpc(t, access, "tools/list", `{}`); code != 401 {
		t.Errorf("setelah diputus: %d", code)
	}

	// Password diganti: sambungan yang sudah mati tidak ditampilkan.
	connectChatGPT(t, e)
	e.app.Cfg.AdminPasswordHash = "hash-lain"
	if n := len(get().Connections); n != 0 {
		t.Errorf("setelah ganti password: %d sambungan", n)
	}
}
