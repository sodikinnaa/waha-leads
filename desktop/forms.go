package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Formulir dan branding memakai satu jembatan umum: tipenya ada di tampilan
// (frontend/src/lib/forms.ts), jadi tidak perlu ditulis ulang di sini. Alamatnya
// dibatasi supaya jembatan ini tidak menjadi jalan lain ke seluruh API.
var formPath = regexp.MustCompile(`^(/brand\.json|/api/(branding|forms|form-responses|form-links|form-runs)(/[A-Za-z0-9_/-]+)?|/api/leads/[0-9]+/forms)(\?[^#]*)?$`)

func allowedPath(path string) error {
	if !formPath.MatchString(path) {
		return errors.New("alamat ini tidak bisa dipanggil dari tampilan")
	}
	return nil
}

// CallAPI memanggil API formulir atau branding. body dan balasannya teks JSON.
func (a *App) CallAPI(method, path, body string) (string, error) {
	if err := allowedPath(path); err != nil {
		return "", err
	}
	var in any
	if body != "" {
		in = json.RawMessage(body)
	}
	var out json.RawMessage
	err := a.call(method, path, in, &out)
	return string(out), err
}

// UploadAPI mengunggah satu file, mis. logo.
func (a *App) UploadAPI(path string, fields map[string]string, name string, data []byte) (string, error) {
	if err := allowedPath(path); err != nil {
		return "", err
	}
	var out json.RawMessage
	err := a.upload(path, fields, name, data, &out)
	return string(out), err
}

// DownloadAPI menyimpan ekspor atau file jawaban ke lokasi yang dipilih pengguna.
func (a *App) DownloadAPI(path, name string) error {
	if err := allowedPath(path); err != nil {
		return err
	}
	to, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: name, Title: "Simpan file"})
	if err != nil || to == "" {
		return err
	}
	raw, _, err := a.raw(http.MethodGet, path, "", nil)
	if err != nil {
		return err
	}
	return os.WriteFile(to, raw, 0o600)
}

// OpenURL membuka alamat web di browser.
func (a *App) OpenURL(link string) error {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("alamat tidak valid")
	}
	runtime.BrowserOpenURL(a.ctx, link)
	return nil
}
