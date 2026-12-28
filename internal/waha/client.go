// Package waha adalah klien HTTP tipis untuk WAHA (WhatsApp HTTP API).
//
// Semua endpoint yang dipakai ada di file ini. Kalau versi WAHA kamu
// berbeda, cukup sesuaikan path atau field di sini.
package waha

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

func New(baseURL, apiKey string) *Client {
	return &Client{BaseURL: baseURL, APIKey: apiKey, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// APIError adalah respons non-2xx dari WAHA.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("WAHA membalas %d: %s", e.Status, e.Body)
}

// MaybeSent: err dari pengiriman tidak memastikan pesannya gagal; WAHA mungkin
// sudah mengirimnya (waktu habis, koneksi putus, atau responsnya tidak
// terbaca). Pesan seperti ini tidak boleh dikirim ulang otomatis.
func MaybeSent(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		// 502/504 datang dari proxy di depan WAHA, bukan jawaban WAHA sendiri.
		return apiErr.Status == http.StatusBadGateway || apiErr.Status == http.StatusGatewayTimeout
	}
	// Gagal menyambung: permintaan belum pernah sampai ke WAHA.
	var opErr *net.OpError
	return !(errors.As(err, &opErr) && opErr.Op == "dial")
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.APIKey != "" {
		req.Header.Set("X-Api-Key", c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("tidak bisa menghubungi WAHA: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := string(raw)
		if len(msg) > 500 {
			msg = msg[:500]
		}
		return &APIError{Status: resp.StatusCode, Body: msg}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("respons WAHA tidak terbaca: %w", err)
	}
	return nil
}

// ---- Sesi ----

type Me struct {
	ID       string `json:"id"`
	PushName string `json:"pushName"`
}

type Session struct {
	Name   string `json:"name"`
	Status string `json:"status"` // STARTING, SCAN_QR_CODE, WORKING, FAILED, STOPPED
	Me     *Me    `json:"me"`
	// Config mentah: nil kalau WAHA tidak menyertakannya, "null" kalau sesi
	// tanpa konfigurasi. Disimpan mentah supaya field lain tidak hilang saat
	// konfigurasi diperbarui.
	Config json.RawMessage `json:"config"`
}

// GET /api/sessions?all=true
func (c *Client) ListSessions(ctx context.Context) ([]Session, error) {
	var out []Session
	err := c.do(ctx, http.MethodGet, "/api/sessions", url.Values{"all": {"true"}}, nil, &out)
	return out, err
}

type webhook struct {
	URL    string   `json:"url"`
	Events []string `json:"events"`
}

// POST /api/sessions — membuat dan langsung menyalakan sesi, dengan webhook
// ke sistem ini supaya chat masuk tercatat.
func (c *Client) CreateSession(ctx context.Context, name, webhookURL string) (*Session, error) {
	body := map[string]any{"name": name, "start": true}
	if webhookURL != "" {
		body["config"] = map[string]any{
			"webhooks": []webhook{{URL: webhookURL, Events: WebhookEvents}},
		}
	}
	var out Session
	err := c.do(ctx, http.MethodPost, "/api/sessions", nil, body, &out)
	return &out, err
}

// GET /api/sessions/{name}: detail satu sesi, termasuk config.
func (c *Client) GetSession(ctx context.Context, name string) (*Session, error) {
	var out Session
	err := c.do(ctx, http.MethodGet, "/api/sessions/"+url.PathEscape(name), nil, nil, &out)
	return &out, err
}

// PUT /api/sessions/{name} dengan config lengkap (menggantikan config lama).
// WAHA me-restart sesi yang sedang jalan supaya config baru berlaku.
func (c *Client) UpdateSessionConfig(ctx context.Context, name string, config map[string]any) error {
	return c.do(ctx, http.MethodPut, "/api/sessions/"+url.PathEscape(name), nil,
		map[string]any{"name": name, "config": config}, nil)
}

// WebhookEvents yang dibutuhkan sistem ini.
var WebhookEvents = []string{"message.any", "session.status"}

// POST /api/sessions/{name}/{restart|stop|logout}
func (c *Client) SessionAction(ctx context.Context, name, action string) error {
	switch action {
	case "restart", "stop", "logout", "start":
	default:
		return fmt.Errorf("aksi sesi tidak dikenal: %s", action)
	}
	return c.do(ctx, http.MethodPost, "/api/sessions/"+url.PathEscape(name)+"/"+action, nil, nil, nil)
}

type QR struct {
	Mimetype string `json:"mimetype"`
	Data     string `json:"data"` // base64
}

// GET /api/{session}/auth/qr?format=image dengan Accept: application/json
func (c *Client) QR(ctx context.Context, session string) (*QR, error) {
	var out QR
	err := c.do(ctx, http.MethodGet, "/api/"+url.PathEscape(session)+"/auth/qr", url.Values{"format": {"image"}}, nil, &out)
	return &out, err
}

// ---- Chat ----

type Message struct {
	ID        string `json:"id"`
	Timestamp int64  `json:"timestamp"`
	From      string `json:"from"`
	To        string `json:"to"`
	FromMe    bool   `json:"fromMe"`
	Body      string `json:"body"`
	HasMedia  bool   `json:"hasMedia"`
}

// ChatID mengembalikan chat lawan bicara dari sebuah pesan.
func (m Message) ChatID() string {
	if m.FromMe {
		return m.To
	}
	return m.From
}

type ChatOverview struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	LastMessage *Message `json:"lastMessage"`
}

// GET /api/{session}/chats/overview?limit=N
func (c *Client) ChatsOverview(ctx context.Context, session string, limit int) ([]ChatOverview, error) {
	var out []ChatOverview
	err := c.do(ctx, http.MethodGet, "/api/"+url.PathEscape(session)+"/chats/overview",
		url.Values{"limit": {fmt.Sprint(limit)}}, nil, &out)
	return out, err
}

// GET /api/{session}/chats/{chatId}/messages?limit=N&downloadMedia=false
// Urutan dari WAHA: terbaru dulu.
func (c *Client) Messages(ctx context.Context, session, chatID string, limit int) ([]Message, error) {
	var out []Message
	err := c.do(ctx, http.MethodGet,
		"/api/"+url.PathEscape(session)+"/chats/"+url.PathEscape(chatID)+"/messages",
		url.Values{"limit": {fmt.Sprint(limit)}, "downloadMedia": {"false"}}, nil, &out)
	return out, err
}

// POST /api/sendText
func (c *Client) SendText(ctx context.Context, session, chatID, text string) (*Message, error) {
	var out Message
	err := c.do(ctx, http.MethodPost, "/api/sendText", nil,
		map[string]any{"session": session, "chatId": chatID, "text": text}, &out)
	return &out, err
}

type NumberExists struct {
	NumberExists bool   `json:"numberExists"`
	ChatID       string `json:"chatId"`
}

// GET /api/contacts/check-exists?phone=...&session=...
func (c *Client) CheckExists(ctx context.Context, session, phone string) (*NumberExists, error) {
	var out NumberExists
	err := c.do(ctx, http.MethodGet, "/api/contacts/check-exists",
		url.Values{"phone": {phone}, "session": {session}}, nil, &out)
	return &out, err
}

// PNByLID menerjemahkan ID tersembunyi WhatsApp ("...@lid") ke chatId nomor
// ("628...@c.us"). Hasil kosong berarti WAHA belum tahu nomornya.
// GET /api/{session}/lids/{lid}
func (c *Client) PNByLID(ctx context.Context, session, lid string) (string, error) {
	var out struct {
		LID string `json:"lid"`
		PN  string `json:"pn"`
	}
	err := c.do(ctx, http.MethodGet, "/api/"+url.PathEscape(session)+"/lids/"+url.PathEscape(lid), nil, nil, &out)
	return out.PN, err
}

// ---- Webhook ----

// Event adalah body webhook dari WAHA.
type Event struct {
	Event   string          `json:"event"`
	Session string          `json:"session"`
	Payload json.RawMessage `json:"payload"`
}
