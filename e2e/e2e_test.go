//go:build e2e

// Tes ujung ke ujung ke backend yang sedang jalan, dengan WAHA asli dan klien MCP asli.
//
//	E2E_BASE_URL=http://127.0.0.1:8080 E2E_ADMIN_PASS=... E2E_MCP_TOKEN=... \
//	E2E_MCP_ADMIN_TOKEN=... E2E_WAHA_URL=http://waha:3000 E2E_WAHA_KEY=... \
//	go test -tags e2e -v ./e2e
//
// E2E_WAHA_URL adalah alamat WAHA dilihat DARI BACKEND. Tes ini membuat server
// "e2e" dan sesi sess, lalu menghapusnya lagi di akhir. Tidak ada pesan yang
// terkirim ke WhatsApp.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

func env(t *testing.T, k string) string {
	t.Helper()
	v := os.Getenv(k)
	if v == "" {
		t.Skipf("%s belum diisi", k)
	}
	return v
}

type adminAPI struct {
	t     *testing.T
	base  string
	token string
}

func (a *adminAPI) do(method, path string, body, out any) int {
	a.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, a.base+path, rdr)
	req.Header.Set("Content-Type", "application/json")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			a.t.Fatalf("%s %s: respons bukan JSON: %s", method, path, raw)
		}
	}
	return resp.StatusCode
}

func mcpClient(t *testing.T, url, token string) *client.Client {
	t.Helper()
	c, err := client.NewStreamableHttpClient(url, transport.WithHTTPHeaders(map[string]string{"Authorization": "Bearer " + token}))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	req := mcp.InitializeRequest{}
	req.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	req.Params.ClientInfo = mcp.Implementation{Name: "waha-leads-e2e", Version: "1"}
	res, err := c.Initialize(ctx, req)
	if err != nil {
		t.Fatalf("initialize %s: %v", url, err)
	}
	t.Logf("tersambung ke %s (%s, protokol %s)", res.ServerInfo.Name, res.ServerInfo.Version, res.ProtocolVersion)
	t.Cleanup(func() { c.Close() })
	return c
}

func call(t *testing.T, c *client.Client, name string, args map[string]any) (string, bool, []mcp.ImageContent) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	res, err := c.CallTool(ctx, req)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var text strings.Builder
	var imgs []mcp.ImageContent
	for _, ct := range res.Content {
		switch v := ct.(type) {
		case mcp.TextContent:
			text.WriteString(v.Text)
		case mcp.ImageContent:
			imgs = append(imgs, v)
		}
	}
	return text.String(), res.IsError, imgs
}

func toolNames(t *testing.T, c *client.Client) []string {
	t.Helper()
	res, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
	}
	return names
}

func TestEndToEnd(t *testing.T) {
	base := strings.TrimRight(env(t, "E2E_BASE_URL"), "/")
	admin := &adminAPI{t: t, base: base}
	user := os.Getenv("E2E_ADMIN_USER")
	if user == "" {
		user = "admin"
	}
	wahaURL, wahaKey := env(t, "E2E_WAHA_URL"), env(t, "E2E_WAHA_KEY")

	// ---- Login admin ----
	if code := admin.do("POST", "/api/admin/login", map[string]string{"username": user, "password": "salah-banget"}, nil); code != 401 {
		t.Fatalf("password salah harus 401, dapat %d", code)
	}
	var lo struct{ Token string }
	if code := admin.do("POST", "/api/admin/login", map[string]string{"username": user, "password": env(t, "E2E_ADMIN_PASS")}, &lo); code != 200 {
		t.Fatalf("login admin: %d", code)
	}
	admin.token = lo.Token
	t.Log("login admin: OK")

	// ---- Server WAHA lewat API admin (sama dengan aplikasi desktop) ----
	admin.do("DELETE", "/api/servers/e2e", nil, nil) // sisa tes sebelumnya
	var res map[string]any
	if code := admin.do("POST", "/api/servers", map[string]any{"name": "e2e", "url": wahaURL, "api_key": "kunci-salah-e2e"}, &res); code != 422 {
		t.Fatalf("API key salah ke WAHA asli harus 422, dapat %d %v", code, res)
	}
	t.Logf("API key salah ditolak WAHA asli: %v", res["error"])
	var saved struct {
		Server   struct{ Name, URL string }
		Sessions int
	}
	if code := admin.do("POST", "/api/servers", map[string]any{"name": "e2e", "url": wahaURL, "api_key": wahaKey}, &saved); code != 200 {
		t.Fatalf("tambah server ke WAHA asli: %d", code)
	}
	t.Logf("server e2e tersimpan, WAHA asli punya %d sesi", saved.Sessions)
	defer func() {
		if code := admin.do("DELETE", "/api/servers/e2e", nil, nil); code != 204 {
			t.Errorf("hapus server e2e: %d", code)
		}
	}()

	// ---- MCP harian ----
	daily := mcpClient(t, base+"/mcp", env(t, "E2E_MCP_TOKEN"))
	names := toolNames(t, daily)
	if len(names) != 10 {
		t.Fatalf("MCP harian harus 10 tools, dapat %d: %v", len(names), names)
	}
	t.Logf("MCP harian: %d tools", len(names))
	text, isErr, _ := call(t, daily, "list_accounts", nil)
	if isErr || !strings.HasPrefix(strings.TrimSpace(text), "[") {
		t.Fatalf("list_accounts harus berupa daftar: %s", text)
	}

	// ---- MCP admin: buat sesi di WAHA asli ----
	adm := mcpClient(t, base+"/mcp/admin", env(t, "E2E_MCP_ADMIN_TOKEN"))
	if n := len(toolNames(t, adm)); n != 14 {
		t.Fatalf("MCP admin harus 14 tools, dapat %d", n)
	}
	// Nama unik: logout di WAHA tidak menghapus sesi, jadi sisa tes lama bisa bentrok.
	sess := fmt.Sprintf("e2e%d", time.Now().Unix()%1000000)
	defer deleteWAHASession(t, sess, wahaKey)
	text, isErr, imgs := call(t, adm, "create_session", map[string]any{"server": "e2e", "session": sess})
	if isErr {
		t.Fatalf("create_session ke WAHA asli: %s", text)
	}
	t.Logf("create_session: %s (gambar QR: %d)", text, len(imgs))
	defer func() {
		text, isErr, _ := call(t, adm, "stop_session", map[string]any{"server": "e2e", "session": sess, "logout": true, "confirm": true})
		t.Logf("bersih-bersih logout %s: %s (error=%v)", sess, text, isErr)
	}()

	// Sesi baru terlihat di list_accounts dengan status dari WAHA asli.
	var status string
	for i := 0; i < 10; i++ {
		text, _, _ = call(t, daily, "list_accounts", nil)
		var accs []struct{ Server, Session, Status string }
		json.Unmarshal([]byte(text), &accs)
		for _, a := range accs {
			if a.Server == "e2e" && a.Session == sess {
				status = a.Status
			}
		}
		if status == "SCAN_QR_CODE" || status == "WORKING" {
			break
		}
		time.Sleep(3 * time.Second)
	}
	t.Logf("status sesi %s di WAHA asli: %s", sess, status)
	if status == "" {
		t.Fatalf("sesi %s tidak muncul di list_accounts", sess)
	}

	// QR (hanya ada kalau WAHA berhasil terhubung ke server WhatsApp).
	text, isErr, imgs = call(t, adm, "get_qr", map[string]any{"server": "e2e", "session": sess})
	if len(imgs) == 1 {
		if imgs[0].MIMEType != "image/png" || len(imgs[0].Data) < 100 {
			t.Fatalf("QR tidak valid: %s %d", imgs[0].MIMEType, len(imgs[0].Data))
		}
		t.Logf("get_qr: QR PNG asli dari WAHA (%d byte base64)", len(imgs[0].Data))
	} else {
		t.Logf("get_qr tanpa gambar (status %s): %s", status, text)
	}

	// Webhook terpasang di sesi WAHA (dicek lewat WAHA langsung kalau alamatnya bisa dijangkau dari sini).
	if direct := os.Getenv("E2E_WAHA_DIRECT_URL"); direct != "" {
		req, _ := http.NewRequest("GET", strings.TrimRight(direct, "/")+"/api/sessions/"+sess, nil)
		req.Header.Set("X-Api-Key", wahaKey)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var info struct {
			Config struct {
				Webhooks []struct {
					URL    string
					Events []string
				}
			}
		}
		json.NewDecoder(resp.Body).Decode(&info)
		resp.Body.Close()
		if len(info.Config.Webhooks) != 1 || !strings.Contains(info.Config.Webhooks[0].URL, "/webhook/waha/e2e?secret=") {
			t.Fatalf("webhook tidak terpasang di WAHA asli: %+v", info.Config.Webhooks)
		}
		t.Logf("webhook di WAHA asli: events %v", info.Config.Webhooks[0].Events)
	}

	// stop_session tanpa confirm tidak menjalankan apa-apa.
	text, _, _ = call(t, adm, "stop_session", map[string]any{"server": "e2e", "session": sess, "confirm": false})
	if !strings.Contains(text, "Belum dijalankan") {
		t.Fatalf("stop tanpa confirm harus ditahan: %s", text)
	}
	text, isErr, _ = call(t, adm, "restart_session", map[string]any{"server": "e2e", "session": sess})
	if isErr {
		t.Fatalf("restart_session ke WAHA asli: %s", text)
	}
	t.Log("restart_session: OK")

	// Kalau sesi belum login, perintah chat harus gagal dengan pesan yang jelas, bukan crash.
	if status != "WORKING" {
		text, isErr, _ = call(t, daily, "list_chats", map[string]any{"server": "e2e", "session": sess})
		if !isErr {
			t.Fatalf("list_chats di sesi belum login harus error: %s", text)
		}
		t.Logf("list_chats di sesi belum login: %s", firstLine(text))
		text, isErr, _ = call(t, daily, "send_message", map[string]any{"server": "e2e", "session": sess, "to": "081234567890", "text": "tes"})
		if !isErr {
			t.Fatalf("send_message di sesi belum login harus error: %s", text)
		}
		t.Logf("send_message di sesi belum login: %s", firstLine(text))
	}

	// ---- Leads lewat MCP ----
	phone := fmt.Sprintf("0899%08d", time.Now().Unix()%100000000)
	text, isErr, _ = call(t, daily, "import_leads", map[string]any{"csv": "nama,nomor\nE2E Bimbel Tes," + phone + "\n", "source": "e2e"})
	if isErr || !strings.Contains(text, `"inserted": 1`) {
		t.Fatalf("import_leads: %s", text)
	}
	text, _, _ = call(t, daily, "get_lead", map[string]any{"phone": phone})
	var got struct{ Lead struct{ ID int64 } }
	json.Unmarshal([]byte(text), &got)
	today := time.Now().In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02")
	text, isErr, _ = call(t, daily, "update_lead", map[string]any{"id": got.Lead.ID, "status": "minat", "next_followup": today, "note": "tes e2e"})
	if isErr {
		t.Fatalf("update_lead: %s", text)
	}
	text, _, _ = call(t, daily, "list_followups", nil)
	if !strings.Contains(text, "E2E Bimbel Tes") {
		t.Fatalf("list_followups tidak memuat leads tes: %s", text)
	}
	// Tandai selesai supaya tidak muncul di follow up asli.
	call(t, daily, "update_lead", map[string]any{"id": got.Lead.ID, "status": "tidak_minat", "next_followup": "", "note": "data tes e2e, abaikan"})
	t.Log("leads lewat MCP: impor, update, follow up OK")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

// deleteWAHASession menghapus sesi tes langsung di WAHA, kalau alamatnya diketahui.
func deleteWAHASession(t *testing.T, name, key string) {
	direct := strings.TrimRight(os.Getenv("E2E_WAHA_DIRECT_URL"), "/")
	if direct == "" {
		t.Logf("E2E_WAHA_DIRECT_URL kosong: sesi %s masih ada di WAHA, hapus manual kalau perlu", name)
		return
	}
	req, _ := http.NewRequest(http.MethodDelete, direct+"/api/sessions/"+name, nil)
	req.Header.Set("X-Api-Key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Logf("hapus sesi %s di WAHA: %v", name, err)
		return
	}
	resp.Body.Close()
	t.Logf("sesi %s dihapus dari WAHA (%d)", name, resp.StatusCode)
}
