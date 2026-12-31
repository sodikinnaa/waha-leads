package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ErrSessionExpired dikirim ke frontend supaya kembali ke halaman login.
const ErrSessionExpired = "SESSION_EXPIRED"

// ErrUnreachablePrefix menandai error "server WAHA tidak bisa dihubungi".
const ErrUnreachablePrefix = "UNREACHABLE:"

// App menjembatani tampilan (React) dan API admin backend.
// Semua request lewat Go, jadi tidak ada urusan CORS dan token tidak
// tersimpan di JavaScript.
type App struct {
	ctx  context.Context
	http *http.Client

	mu      sync.Mutex
	baseURL string
	token   string
}

func NewApp() *App {
	return &App{http: &http.Client{Timeout: 30 * time.Second}}
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// ---- Pengaturan (alamat server dan username terakhir) ----

type Settings struct {
	BaseURL  string `json:"baseUrl"`
	Username string `json:"username"`
}

func settingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "waha-leads", "desktop.json"), nil
}

func (a *App) GetSettings() Settings {
	var s Settings
	if p, err := settingsPath(); err == nil {
		if b, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(b, &s)
		}
	}
	return s
}

func saveSettings(s Settings) {
	p, err := settingsPath()
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	b, _ := json.MarshalIndent(s, "", "  ")
	_ = os.WriteFile(p, b, 0o600)
}

// ---- Login ----

type LoginResult struct {
	ExpiresAt string `json:"expiresAt"`
}

func (a *App) Login(baseURL, username, password string) (*LoginResult, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("alamat server harus lengkap, misalnya https://leads.example.com")
	}
	if u.Scheme == "http" && !isLocal(u.Hostname()) {
		return nil, errors.New("pakai https supaya password tidak terkirim tanpa enkripsi")
	}
	var out struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := a.request(baseURL, "", http.MethodPost, "/api/admin/login",
		map[string]string{"username": username, "password": password}, &out); err != nil {
		if err.Error() == ErrSessionExpired {
			return nil, errors.New("username atau password salah")
		}
		return nil, err
	}
	a.mu.Lock()
	a.baseURL, a.token = baseURL, out.Token
	a.mu.Unlock()
	saveSettings(Settings{BaseURL: baseURL, Username: username})
	return &LoginResult{ExpiresAt: out.ExpiresAt}, nil
}

func (a *App) Logout() {
	_ = a.call(http.MethodPost, "/api/admin/logout", nil, nil)
	a.mu.Lock()
	a.token = ""
	a.mu.Unlock()
}

func isLocal(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// ---- Data ----

type Account struct {
	Server    string `json:"server"`
	Session   string `json:"session"`
	Status    string `json:"status"`
	Phone     string `json:"phone"`
	PushName  string `json:"push_name"`
	Error     string `json:"error"`
	Webhook   string `json:"webhook"`
	ChatStore string `json:"chat_store"`
}

type Lead struct {
	ID             int64  `json:"id"`
	Phone          string `json:"phone"`
	Name           string `json:"name"`
	Category       string `json:"category"`
	Address        string `json:"address"`
	Source         string `json:"source"`
	Status         string `json:"status"`
	Notes          string `json:"notes"`
	NextFollowup   string `json:"next_followup"`
	LastInboundAt  int64  `json:"last_inbound_at"`
	LastOutboundAt int64  `json:"last_outbound_at"`
	WAServer       string `json:"wa_server"`
	WASession      string `json:"wa_session"`
	Draft          string `json:"draft,omitempty"`
	AutoError      string `json:"auto_error,omitempty"`
	WACheck        string `json:"wa_check,omitempty"`
	WACheckedAt    int64  `json:"wa_checked_at,omitempty"`
}

type Attachment struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Mimetype string `json:"mimetype"`
	Size     int64  `json:"size"`
}

type Message struct {
	File    *Attachment `json:"file,omitempty"`
	Server  string      `json:"server"`
	Session string      `json:"session"`
	ChatID  string      `json:"chat_id"`
	FromMe  bool        `json:"from_me"`
	Body    string      `json:"body"`
	TS      int64       `json:"ts"`
}

type LeadDetail struct {
	Lead     Lead      `json:"lead"`
	Messages []Message `json:"messages"`
	// SyncError: alasan riwayat dari WAHA gagal ditarik ("" = berhasil).
	SyncError string `json:"sync_error"`
	// OptOut: permintaan berhenti dari kontak ini (nil = tidak ada).
	OptOut any `json:"opt_out"`
}

type LeadPatch struct {
	Status       *string `json:"status,omitempty"`
	NextFollowup *string `json:"next_followup,omitempty"`
	Note         *string `json:"note,omitempty"`
	Name         *string `json:"name,omitempty"`
	WAServer     *string `json:"wa_server,omitempty"`
	WASession    *string `json:"wa_session,omitempty"`
	Draft        *string `json:"draft,omitempty"`
	Label        *string `json:"label,omitempty"`
}

type ImportResult struct {
	Inserted   int      `json:"inserted"`
	Duplicates int      `json:"duplicates"`
	Updated    int      `json:"updated"`
	Invalid    []string `json:"invalid"`
	FileName   string   `json:"fileName"`
}

type QR struct {
	Mimetype string `json:"mimetype"`
	Data     string `json:"data"`
}

func (a *App) Accounts() ([]Account, error) {
	var out []Account
	return out, a.call(http.MethodGet, "/api/accounts", nil, &out)
}

func (a *App) Leads(status, q, server, session, waCheck, label, hasDraft string) ([]Lead, error) {
	v := url.Values{}
	for k, val := range map[string]string{"status": status, "q": q, "server": server, "session": session,
		"wa_check": waCheck, "label": label, "has_draft": hasDraft} {
		if val != "" {
			v.Set(k, val)
		}
	}
	var out []Lead
	return out, a.call(http.MethodGet, "/api/leads?"+v.Encode(), nil, &out)
}

func (a *App) Labels() (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/leads/labels", nil, &out)
}

func (a *App) Counts() (map[string]int, error) {
	out := map[string]int{}
	return out, a.call(http.MethodGet, "/api/leads/counts", nil, &out)
}

func (a *App) Lead(id int64) (*LeadDetail, error) {
	var out LeadDetail
	return &out, a.call(http.MethodGet, fmt.Sprintf("/api/leads/%d", id), nil, &out)
}

func (a *App) UpdateLead(id int64, p LeadPatch) (*Lead, error) {
	var out Lead
	return &out, a.call(http.MethodPatch, fmt.Sprintf("/api/leads/%d", id), p, &out)
}

func (a *App) Followups(server, session string) ([]Lead, error) {
	v := url.Values{}
	if server != "" {
		v.Set("server", server)
	}
	if session != "" {
		v.Set("session", session)
	}
	var out struct {
		Leads []Lead `json:"leads"`
	}
	return out.Leads, a.call(http.MethodGet, "/api/followups?"+v.Encode(), nil, &out)
}

// ImportCSVFile membuka dialog pilih file, lalu mengimpor isinya.
// Hasil nil berarti pengguna membatalkan.
func (a *App) ImportCSVFile(source string) (*ImportResult, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Pilih file CSV leads",
		Filters: []runtime.FileFilter{{DisplayName: "CSV (*.csv)", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out ImportResult
	if err := a.call(http.MethodPost, "/api/leads/import", map[string]string{"csv": string(b), "source": source}, &out); err != nil {
		return nil, err
	}
	out.FileName = filepath.Base(path)
	return &out, nil
}

func (a *App) CreateSession(server, session string) error {
	return a.call(http.MethodPost, "/api/sessions", map[string]string{"server": server, "session": session}, nil)
}

func (a *App) QR(server, session string) (*QR, error) {
	var out QR
	return &out, a.call(http.MethodGet, "/api/sessions/"+url.PathEscape(server)+"/"+url.PathEscape(session)+"/qr", nil, &out)
}

func (a *App) SetWebhook(server, session string, on bool) (map[string]string, error) {
	out := map[string]string{}
	return out, a.call(http.MethodPost, "/api/sessions/"+url.PathEscape(server)+"/"+url.PathEscape(session)+"/webhook", map[string]bool{"on": on}, &out)
}

func (a *App) EnableChatStore(server, session string) error {
	return a.call(http.MethodPost, "/api/sessions/"+url.PathEscape(server)+"/"+url.PathEscape(session)+"/store", nil, nil)
}

func (a *App) SessionAction(server, session, action string) error {
	return a.call(http.MethodPost, "/api/sessions/"+url.PathEscape(server)+"/"+url.PathEscape(session)+"/"+url.PathEscape(action), nil, nil)
}

// ---- Server WAHA ----

type ServerInfo struct {
	Name       string `json:"name"`
	URL        string `json:"url"`
	APIKeyHint string `json:"api_key_hint"`
	HasAPIKey  bool   `json:"has_api_key"`
	CreatedAt  int64  `json:"created_at"`
	Webhook    bool   `json:"webhook"`
}

// ServerInput: APIKey nil saat ubah = API key lama dipakai.
type ServerInput struct {
	Name   string  `json:"name"`
	URL    string  `json:"url"`
	APIKey *string `json:"api_key"`
	Force  bool    `json:"force"`
}

type ServerSaved struct {
	Server   ServerInfo `json:"server"`
	Sessions int        `json:"sessions"`
}

func (a *App) Servers() ([]ServerInfo, error) {
	var out []ServerInfo
	return out, a.call(http.MethodGet, "/api/servers", nil, &out)
}

func (a *App) AddServer(in ServerInput) (*ServerSaved, error) {
	var out ServerSaved
	return &out, a.call(http.MethodPost, "/api/servers", in, &out)
}

func (a *App) UpdateServer(name string, in ServerInput) (*ServerSaved, error) {
	var out ServerSaved
	return &out, a.call(http.MethodPut, "/api/servers/"+url.PathEscape(name), in, &out)
}

func (a *App) DeleteServer(name string) error {
	return a.call(http.MethodDelete, "/api/servers/"+url.PathEscape(name), nil, nil)
}

// ---- Kirim pesan ----

type SendPreview struct {
	ConfirmCode string `json:"confirm_code"`
	Server      string `json:"server"`
	Session     string `json:"session"`
	To          string `json:"to"`
	Text        string `json:"text"`
	Cold        bool   `json:"cold"`
	ExpiresAt   string `json:"expires_at"`
	Note        string `json:"note"`
	// File: terisi kalau yang akan dikirim lampiran (Text = caption).
	File *Attachment `json:"file,omitempty"`
}

type SendResult struct {
	Sent    bool        `json:"sent"`
	Server  string      `json:"server"`
	Session string      `json:"session"`
	To      string      `json:"to"`
	Warning string      `json:"warning,omitempty"`
	File    *Attachment `json:"file,omitempty"`
}

func (a *App) PrepareMessage(to, text, server, session string) (*SendPreview, error) {
	var out SendPreview
	return &out, a.call(http.MethodPost, "/api/messages/prepare",
		map[string]string{"to": to, "text": text, "server": server, "session": session}, &out)
}

func (a *App) ConfirmMessage(code string) (*SendResult, error) {
	var out SendResult
	// Kirim file bisa lama (unggah ke WhatsApp), jadi batas waktunya longgar.
	b, _ := json.Marshal(map[string]string{"confirm_code": code})
	raw, _, err := a.raw(http.MethodPost, "/api/messages/confirm", "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return &out, json.Unmarshal(raw, &out)
}

// ---- Template, auto kirim, cek nomor ----
// Bentuk data mengikuti API server apa adanya (tipe di frontend/src/lib/api.ts).

func (a *App) Templates() (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/templates", nil, &out)
}

func (a *App) SaveTemplate(t map[string]any) (any, error) {
	var out any
	if id, _ := t["id"].(float64); id > 0 {
		return out, a.call(http.MethodPut, "/api/templates/"+strconv.FormatInt(int64(id), 10), t, &out)
	}
	return out, a.call(http.MethodPost, "/api/templates", t, &out)
}

func (a *App) DeleteTemplate(id int64) error {
	return a.call(http.MethodDelete, "/api/templates/"+strconv.FormatInt(id, 10), nil, nil)
}

func (a *App) ApplyDrafts(input map[string]any) (any, error) {
	var out any
	return out, a.call(http.MethodPost, "/api/leads/drafts", input, &out)
}

// DeleteLeads: hapus leads beserta riwayat chat tercatatnya.
func (a *App) DeleteLeads(ids []int64) (any, error) {
	var out any
	return out, a.call(http.MethodPost, "/api/leads/delete", map[string]any{"lead_ids": ids}, &out)
}

// DeleteLeadsByFilter: hapus leads menurut filter; code kosong = pratinjau.
func (a *App) DeleteLeadsByFilter(filter map[string]any, code string) (any, error) {
	body := map[string]any{"confirm_code": code}
	for k, v := range filter {
		if k != "confirm_code" {
			body[k] = v
		}
	}
	var out any
	return out, a.call(http.MethodPost, "/api/leads/delete-filter", body, &out)
}

// DeleteChat: hapus chat dari dashboard (WhatsApp di HP tidak berubah).
func (a *App) DeleteChat(server, session, chat string) error {
	return a.call(http.MethodDelete, "/api/inbox/chats?server="+url.QueryEscape(server)+"&session="+url.QueryEscape(session)+
		"&chat="+url.QueryEscape(chat), nil, nil)
}

// AssignLeads: pindahkan banyak leads ke satu nomor WA sekaligus.
func (a *App) AssignLeads(input map[string]any) (any, error) {
	var out any
	return out, a.call(http.MethodPost, "/api/leads/assign", input, &out)
}

// Candidates: calon leads yang cocok dengan filter, untuk ditinjau & dipilih.
func (a *App) Candidates(filter map[string]any) (any, error) {
	q := url.Values{}
	for _, k := range []string{"server", "session", "label", "wa_check"} {
		if v, ok := filter[k].(string); ok && v != "" {
			q.Set(k, v)
		}
	}
	if v, ok := filter["only_empty"].(bool); ok && v {
		q.Set("only_empty", "true")
	}
	var out any
	return out, a.call(http.MethodGet, "/api/leads/candidates?"+q.Encode(), nil, &out)
}

func (a *App) AutoSendStatus() (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/autosend", nil, &out)
}

// Stats: ringkasan monitoring. day kosong = hari ini (WIB),
// session kosong = semua nomor WA.
func (a *App) Stats(day string, days int, server, session string) (any, error) {
	q := url.Values{}
	if day != "" {
		q.Set("day", day)
	}
	if days > 0 {
		q.Set("days", strconv.Itoa(days))
	}
	if server != "" {
		q.Set("server", server)
	}
	if session != "" {
		q.Set("session", session)
	}
	path := "/api/stats"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var out any
	return out, a.call(http.MethodGet, path, nil, &out)
}

func (a *App) SetAutoSend(cfg map[string]any) (any, error) {
	var out any
	return out, a.call(http.MethodPut, "/api/autosend", cfg, &out)
}

// RecapStatus, SetRecap, RecapGroups, RecapPreview: rekap leads ke grup internal.
func (a *App) RecapStatus() (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/recap", nil, &out)
}

func (a *App) SetRecap(cfg map[string]any) (any, error) {
	var out any
	return out, a.call(http.MethodPut, "/api/recap", cfg, &out)
}

func (a *App) RecapGroups() (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/recap/groups", nil, &out)
}

func (a *App) RecapPreview() (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/recap/preview", nil, &out)
}

func (a *App) CheckNumbers(input map[string]any) (any, error) {
	var out any
	return out, a.call(http.MethodPost, "/api/numbers/check", input, &out)
}

// ---- Akses MCP ----

type McpEndpoint struct {
	Kind         string `json:"kind"`
	URL          string `json:"url"`
	Token        string `json:"token"`
	ConnectorURL string `json:"connector_url,omitempty"`
}

type McpInfo struct {
	Endpoints []McpEndpoint `json:"endpoints"`
}

// ---- Halaman Chat ----

func (a *App) InboxAccounts() ([]Account, error) {
	var out []Account
	return out, a.call(http.MethodGet, "/api/inbox/accounts", nil, &out)
}

func (a *App) InboxChats(server, session string) (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/inbox/chats?server="+url.QueryEscape(server)+"&session="+url.QueryEscape(session), nil, &out)
}

func (a *App) InboxGroups(server, session string) (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/inbox/groups?server="+url.QueryEscape(server)+"&session="+url.QueryEscape(session), nil, &out)
}

func (a *App) InboxMessages(server, session, chat string) (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/inbox/messages?server="+url.QueryEscape(server)+"&session="+url.QueryEscape(session)+
		"&chat="+url.QueryEscape(chat)+"&limit=100", nil, &out)
}

func (a *App) McpInfo() (*McpInfo, error) {
	var out McpInfo
	return &out, a.call(http.MethodGet, "/api/mcp", nil, &out)
}

// ---- ChatGPT ----

func (a *App) ChatGPTInfo() (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/chatgpt", nil, &out)
}

func (a *App) DisconnectChatGPT(id string) error {
	return a.call(http.MethodDelete, "/api/chatgpt/connections/"+url.PathEscape(id), nil, nil)
}

// ---- HTTP ----

func (a *App) call(method, path string, body, out any) error {
	a.mu.Lock()
	base, tok := a.baseURL, a.token
	a.mu.Unlock()
	if tok == "" {
		return errors.New(ErrSessionExpired)
	}
	return a.request(base, tok, method, path, body, out)
}

func (a *App) request(base, tok, method, path string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, base+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return fmt.Errorf("server tidak bisa dihubungi: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New(ErrSessionExpired)
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error       string `json:"error"`
			Unreachable bool   `json:"unreachable"`
			// Auto balas: perubahan yang mengaktifkan pengiriman otomatis.
			ConfirmRequired bool     `json:"confirm_required"`
			Effects         []string `json:"effects"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			if e.ConfirmRequired {
				return errors.New("CONFIRM_AUTO:" + strings.Join(e.Effects, "\n"))
			}
			if e.Unreachable {
				// Ditandai supaya tampilan bisa menawarkan "simpan tanpa tes".
				return errors.New(ErrUnreachablePrefix + e.Error)
			}
			return errors.New(e.Error)
		}
		return fmt.Errorf("server membalas %d", resp.StatusCode)
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}
