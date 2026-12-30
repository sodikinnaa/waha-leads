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
	"os"
	"regexp"
	"strconv"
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
	return fmt.Sprintf("WAHA membalas %d: %s", e.Status, e.Body[:min(len(e.Body), 500)])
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

// QuoteRejected: WAHA menolak karena pesan yang dikutip, jadi pasti belum
// terkirim dan boleh dicoba lagi tanpa kutipan.
func QuoteRejected(err error) bool {
	var apiErr *APIError
	if MaybeSent(err) || !errors.As(err, &apiErr) {
		return false
	}
	// Error WAHA memuat ulang isi permintaan kita, termasuk reply_to dan teksnya.
	// Itu bukan alasannya; tanpa dibuang, error apa pun akan cocok.
	var body map[string]any
	if json.Unmarshal([]byte(apiErr.Body), &body) != nil {
		return false
	}
	delete(body, "request")
	why, _ := json.Marshal(body)
	return quoteErr.Match(why)
}

var quoteErr = regexp.MustCompile(`(?i)\breply_?to\b|message id (?:must )?be in format`)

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
		return &APIError{Status: resp.StatusCode, Body: string(raw[:min(len(raw), 64<<10)])}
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

// nowebFullSync: sesi baru menarik riwayat chat selengkap mungkin (lebih banyak
// makan disk). Bawaannya menyala; WAHA_NOWEB_FULL_SYNC=false mematikannya.
func nowebFullSync() bool {
	on, err := strconv.ParseBool(os.Getenv("WAHA_NOWEB_FULL_SYNC"))
	return err != nil || on
}

// POST /api/sessions — membuat dan langsung menyalakan sesi, dengan webhook
// ke sistem ini supaya chat masuk tercatat.
//
// Store NOWEB selalu diaktifkan, bawaannya dengan full sync: tanpa itu engine NOWEB tidak menyimpan chat,
// dan harus diputuskan sebelum QR di-scan. Engine lain mengabaikan blok ini.
func (c *Client) CreateSession(ctx context.Context, name, webhookURL string) (*Session, error) {
	config := map[string]any{"noweb": map[string]any{"store": map[string]any{"enabled": true, "fullSync": nowebFullSync()}}}
	if webhookURL != "" {
		config["webhooks"] = []webhook{{URL: webhookURL, Events: WebhookEvents}}
	}
	body := map[string]any{"name": name, "start": true, "config": config}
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

// DELETE /api/sessions/{name}: matikan, logout, dan hapus sesi.
func (c *Client) DeleteSession(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodDelete, "/api/sessions/"+url.PathEscape(name), nil, nil, nil)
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
	// Source: "app" (dikirim dari HP atau WhatsApp Web) atau "api". Hanya berarti
	// di webhook pesan keluar; di riwayat WAHA mengisinya "app" untuk semua pesan.
	Source string `json:"source"`
	// Media: jenis dan nama medianya; URL-nya kosong kalau belum diunduh.
	Media *MediaInfo `json:"media"`
	// ReplyTo: pesan yang dikutip pesan ini.
	ReplyTo *ReplyTo `json:"replyTo"`
	// Data: jenis lampiran dari pesan mentah; lihat Attachment.
	Data rawKind `json:"_data"`
}

// ReplyTo: kutipan. ID di NOWEB hanya bagian uniknya, tanpa chatId.
type ReplyTo struct {
	ID, Participant, Body string
	HasMedia              bool
}

// UnmarshalJSON tidak pernah gagal: bentuk kutipan yang tidak dikenal tidak
// boleh membuat pesannya ikut tidak terbaca.
func (r *ReplyTo) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	_ = json.Unmarshal(b, &m)
	for k, dst := range map[string]any{"id": &r.ID, "participant": &r.Participant, "body": &r.Body, "hasMedia": &r.HasMedia} {
		_ = json.Unmarshal(m[k], dst)
	}
	return nil
}

// MediaType: jenis media ("image/jpeg"), kosong kalau tidak ada atau tidak diketahui.
func (m Message) MediaType() string {
	if m.Media == nil {
		return ""
	}
	return m.Media.Mimetype
}

// MediaName: nama file asli dokumen, kosong kalau tidak ada.
func (m Message) MediaName() string {
	if m.Media == nil {
		return ""
	}
	return m.Media.Filename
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
	return c.ChatsOverviewPage(ctx, session, limit, 0)
}

// ChatsOverviewPage: seperti ChatsOverview, mulai dari urutan ke-offset.
func (c *Client) ChatsOverviewPage(ctx context.Context, session string, limit, offset int) ([]ChatOverview, error) {
	q := url.Values{"limit": {fmt.Sprint(limit)}}
	if offset > 0 {
		q.Set("offset", fmt.Sprint(offset))
	}
	var out []ChatOverview
	err := c.do(ctx, http.MethodGet, "/api/"+url.PathEscape(session)+"/chats/overview", q, nil, &out)
	return out, err
}

// GET /api/{session}/chats/{chatId}/messages?limit=N&downloadMedia=false
// Urutan dari WAHA: terbaru dulu.
func (c *Client) Messages(ctx context.Context, session, chatID string, limit int) ([]Message, error) {
	var out []Message
	err := c.messages(ctx, session, chatID, limit, &out)
	return out, err
}

// GET /api/{session}/chats/{chatId}/messages, seperti Messages, dengan data
// pengirim untuk chat grup.
func (c *Client) GroupMessages(ctx context.Context, session, chatID string, limit int) ([]GroupMessage, error) {
	var out []GroupMessage
	err := c.messages(ctx, session, chatID, limit, &out)
	return out, err
}

func (c *Client) messages(ctx context.Context, session, chatID string, limit int, out any) error {
	return c.do(ctx, http.MethodGet,
		"/api/"+url.PathEscape(session)+"/chats/"+url.PathEscape(chatID)+"/messages",
		url.Values{"limit": {fmt.Sprint(limit)}, "downloadMedia": {"false"}}, nil, out)
}

// POST /api/sendText
func (c *Client) SendText(ctx context.Context, session, chatID, text string) (*Message, error) {
	return c.SendReply(ctx, session, chatID, text, "")
}

// SendReply mengirim teks sebagai balasan yang mengutip pesan replyTo (ID dari
// WAHA; kosong = tanpa kutipan). Pesan yang tidak dikenal WAHA dikirim tanpa kutipan.
func (c *Client) SendReply(ctx context.Context, session, chatID, text, replyTo string) (*Message, error) {
	body := map[string]any{"session": session, "chatId": chatID, "text": text}
	if replyTo != "" {
		body["reply_to"] = replyTo
	}
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodPost, "/api/sendText", nil, body, &raw); err != nil {
		return &Message{}, err
	}
	m := parseSent(raw, chatID)
	if m.ID == "" {
		// Tanpa ID sama sekali masih berarti diterima; ID yang bentuknya tidak
		// dikenal berarti hasilnya tidak pasti (lihat MaybeSent).
		if err := json.Unmarshal(raw, &Message{}); len(raw) > 0 && err != nil {
			return &Message{}, fmt.Errorf("respons WAHA tidak terbaca: %w", err)
		}
	}
	m.Body, m.HasMedia = text, false
	return &m, nil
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
