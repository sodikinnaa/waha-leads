package app

// Unduh file dari link untuk upload_file di MCP. Link datang dari luar (bisa
// saja disisipkan lewat isi chat), jadi server hanya mau menghubungi alamat
// publik lewat HTTPS, supaya tidak bisa dipakai mengintip jaringan internal.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

var errBlockedAddr = errors.New("link menuju alamat internal ditolak")

// Rentang yang lolos IsGlobalUnicast tapi bukan internet publik, atau bisa
// membungkus alamat IPv4 internal.
var blockedPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "2001::/32", "2002::/16"} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// safeFetcher memeriksa alamat IP saat menyambung (sesudah DNS), jadi nama
// domain yang menunjuk ke alamat internal ikut ditolak, juga setelah redirect.
func safeFetcher() *http.Client {
	d := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || ap.Port() != 443 || !publicIP(ap.Addr()) {
				return errBlockedAddr
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: time.Minute,
		// Tanpa proxy: yang diperiksa harus alamat tujuan yang sebenarnya.
		Transport: &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second,
			ForceAttemptHTTP2: true, DisableKeepAlives: true},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Scheme != "https" {
				return errors.New("redirect ditolak")
			}
			return nil
		},
	}
}

// driveDirect mengubah link berbagi Google Drive menjadi link unduh langsung.
func driveDirect(u *url.URL) *url.URL {
	if u.Hostname() != "drive.google.com" {
		return u
	}
	id := ""
	if rest, ok := strings.CutPrefix(u.Path, "/file/d/"); ok {
		id, _, _ = strings.Cut(rest, "/")
	} else if u.Path == "/open" {
		id = u.Query().Get("id")
	}
	if id == "" {
		return u
	}
	q := url.Values{"export": {"download"}, "id": {id}}
	// Link lama yang dibagikan memakai resourcekey tetap membutuhkannya.
	if k := u.Query().Get("resourcekey"); k != "" {
		q.Set("resourcekey", k)
	}
	return &url.URL{Scheme: "https", Host: u.Host, Path: "/uc", RawQuery: q.Encode()}
}

// AddSavedFileFromURL mengunduh file dari link https lalu menyimpannya
// sebagai file siap kirim. filename boleh kosong.
func (a *App) AddSavedFileFromURL(ctx context.Context, label, rawURL, filename string) (*store.SavedFile, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, errors.New("link harus diawali https://")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, driveDirect(u).String(), nil)
	if err != nil {
		return nil, errors.New("link tidak valid")
	}
	resp, err := a.Fetcher.Do(req)
	if errors.Is(err, errBlockedAddr) {
		return nil, errBlockedAddr
	}
	if err != nil {
		return nil, errors.New("link tidak bisa diunduh")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("link tidak bisa diunduh (HTTP %d)", resp.StatusCode)
	}
	if resp.ContentLength > MaxFileSize {
		return nil, ErrFileTooBig
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxFileSize+1))
	if err != nil {
		return nil, errors.New("unduhan terputus, coba lagi")
	}
	if strings.HasPrefix(http.DetectContentType(data), "text/html") {
		return nil, errors.New("link itu membuka halaman web, bukan file; pakai link unduh langsung " +
			"(Google Drive: setel akses ke \"siapa saja yang memiliki link\")")
	}
	return a.AddSavedFile(ctx, label, downloadName(filename, label, resp), data)
}

// downloadName: pilihan pemanggil, lalu nama dari server, lalu dari link.
// Ekstensinya dibetulkan AddSavedFile sesuai isi file.
func downloadName(filename, label string, resp *http.Response) string {
	if filename = strings.TrimSpace(filename); filename != "" {
		return filename
	}
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		return params["filename"]
	}
	if base := path.Base(resp.Request.URL.Path); path.Ext(base) != "" {
		return base
	}
	return label + ".file"
}
