package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/store"
	"github.com/sodikinnaa/waha-leads/internal/waha"
)

// ServerInfo ditampilkan di dashboard. API key tidak pernah dikirim balik,
// hanya 4 karakter terakhirnya.
type ServerInfo struct {
	Name       string `json:"name"`
	URL        string `json:"url"`
	APIKeyHint string `json:"api_key_hint"`
	HasAPIKey  bool   `json:"has_api_key"`
	CreatedAt  int64  `json:"created_at"`
	Webhook    bool   `json:"webhook"`
}

func (a *App) ListServers(ctx context.Context) ([]ServerInfo, error) {
	rows, err := a.Store.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ServerInfo, 0, len(rows))
	for _, r := range rows {
		key, err := a.Box.Decrypt(r.APIKeyEnc)
		if err != nil {
			return nil, err
		}
		hint := ""
		if len(key) >= 8 {
			hint = "…" + key[len(key)-4:]
		} else if key != "" {
			hint = "…"
		}
		out = append(out, ServerInfo{Name: r.Name, URL: r.URL, APIKeyHint: hint, HasAPIKey: key != "",
			CreatedAt: r.CreatedAt, Webhook: a.Cfg.WebhookBaseURL != ""})
	}
	return out, nil
}

// ServerInput dari dashboard. APIKey nil saat ubah = API key lama dipakai.
type ServerInput struct {
	Name   string  `json:"name"`
	URL    string  `json:"url"`
	APIKey *string `json:"api_key"`
	// Force: simpan walau WAHA belum bisa dihubungi.
	Force bool `json:"force"`
}

// ErrUnreachable: server tidak bisa dihubungi saat dites.
type ErrUnreachable struct{ Err error }

func (e *ErrUnreachable) Error() string { return "server WAHA tidak bisa dihubungi: " + e.Err.Error() }
func (e *ErrUnreachable) Unwrap() error { return e.Err }

func validName(s string) bool {
	if len(s) == 0 || len(s) > 30 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

func cleanURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("alamat harus lengkap dengan http:// atau https://, misalnya http://waha:3000")
	}
	if u.RawQuery != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("isi alamat dasar WAHA saja, tanpa /api atau path lain")
	}
	return raw, nil
}

// testServer mencoba GET /api/sessions dan mengembalikan jumlah sesi.
func testServer(ctx context.Context, rawURL, key string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sess, err := waha.New(rawURL, key).ListSessions(ctx)
	if err != nil {
		var apiErr *waha.APIError
		if errors.As(err, &apiErr) && apiErr.Status == 401 {
			return 0, errors.New("API key ditolak WAHA (401)")
		}
		return 0, err
	}
	return len(sess), nil
}

// AddServer menyimpan server baru setelah koneksinya dites.
func (a *App) AddServer(ctx context.Context, in ServerInput) (*ServerInfo, int, error) {
	if !validName(in.Name) {
		return nil, 0, errors.New("nama server hanya huruf kecil, angka, dan tanda -, maksimal 30 karakter")
	}
	u, err := cleanURL(in.URL)
	if err != nil {
		return nil, 0, err
	}
	key := ""
	if in.APIKey != nil {
		key = strings.TrimSpace(*in.APIKey)
	}
	n, terr := testServer(ctx, u, key)
	if terr != nil && !in.Force {
		return nil, 0, &ErrUnreachable{terr}
	}
	enc, err := a.Box.Encrypt(key)
	if err != nil {
		return nil, 0, err
	}
	if err := a.Store.InsertServer(ctx, store.ServerRow{Name: in.Name, URL: u, APIKeyEnc: enc}); err != nil {
		if errors.Is(err, store.ErrExists) {
			return nil, 0, fmt.Errorf("server bernama %q sudah ada", in.Name)
		}
		return nil, 0, err
	}
	if err := a.ReloadServers(ctx); err != nil {
		return nil, 0, err
	}
	return a.serverInfo(ctx, in.Name), n, nil
}

// UpdateServer mengubah alamat dan/atau API key. Nama tidak bisa diubah
// karena dipakai di alamat webhook yang sudah terpasang di WAHA.
func (a *App) UpdateServer(ctx context.Context, name string, in ServerInput) (*ServerInfo, int, error) {
	u, err := cleanURL(in.URL)
	if err != nil {
		return nil, 0, err
	}
	key := ""
	if in.APIKey != nil {
		key = strings.TrimSpace(*in.APIKey)
	} else {
		_, c, err := a.Client(name)
		if err != nil {
			return nil, 0, err
		}
		key = c.APIKey
	}
	n, terr := testServer(ctx, u, key)
	if terr != nil && !in.Force {
		return nil, 0, &ErrUnreachable{terr}
	}
	var encPtr *string
	if in.APIKey != nil {
		enc, err := a.Box.Encrypt(key)
		if err != nil {
			return nil, 0, err
		}
		encPtr = &enc
	}
	if err := a.Store.UpdateServer(ctx, name, u, encPtr); err != nil {
		return nil, 0, err
	}
	if err := a.ReloadServers(ctx); err != nil {
		return nil, 0, err
	}
	return a.serverInfo(ctx, name), n, nil
}

// DeleteServer menghapus server dari sistem ini saja. Sesi di WAHA-nya tidak
// diubah, dan leads serta riwayat chat tetap tersimpan.
func (a *App) DeleteServer(ctx context.Context, name string) error {
	if err := a.Store.DeleteServer(ctx, name); err != nil {
		return err
	}
	return a.ReloadServers(ctx)
}

func (a *App) serverInfo(ctx context.Context, name string) *ServerInfo {
	list, err := a.ListServers(ctx)
	if err != nil {
		return nil
	}
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}
