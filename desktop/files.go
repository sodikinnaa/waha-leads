package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Kirim dan unduh file. Terpisah dari call() karena badannya bukan JSON dan
// bisa berukuran besar.

const maxDownload = 20 << 20

func (a *App) raw(method, path, contentType string, body io.Reader) ([]byte, string, error) {
	a.mu.Lock()
	base, tok := a.baseURL, a.token
	a.mu.Unlock()
	if tok == "" {
		return nil, "", errors.New(ErrSessionExpired)
	}
	req, err := http.NewRequest(method, base+path, body)
	if err != nil {
		return nil, "", err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	client := *a.http
	client.Timeout = 3 * time.Minute
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("server tidak bisa dihubungi: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, "", errors.New(ErrSessionExpired)
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			return nil, "", errors.New(e.Error)
		}
		return nil, "", fmt.Errorf("server membalas %d", resp.StatusCode)
	}
	return raw, resp.Header.Get("Content-Type"), nil
}

// upload mengirim form multipart berisi satu file, lalu membaca balasan JSON.
func (a *App) upload(path string, fields map[string]string, name string, data []byte, out any) error {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			return err
		}
	}
	if name != "" {
		part, err := mw.CreateFormFile("file", name)
		if err != nil {
			return err
		}
		if _, err := part.Write(data); err != nil {
			return err
		}
	}
	if err := mw.Close(); err != nil {
		return err
	}
	raw, _, err := a.raw(http.MethodPost, path, mw.FormDataContentType(), &body)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// PrepareFile mengunggah file untuk pratinjau; belum terkirim.
func (a *App) PrepareFile(to, caption, server, session, name string, data []byte) (*SendPreview, error) {
	var out SendPreview
	return &out, a.upload("/api/files/prepare",
		map[string]string{"to": to, "caption": caption, "server": server, "session": session}, name, data, &out)
}

// PrepareSavedFile: sama, memakai file yang sudah tersimpan di server.
func (a *App) PrepareSavedFile(to, caption, server, session, id string) (*SendPreview, error) {
	var out SendPreview
	return &out, a.upload("/api/files/prepare",
		map[string]string{"to": to, "caption": caption, "server": server, "session": session, "library_id": id}, "", nil, &out)
}

type SavedFile struct {
	Attachment
	Label string `json:"label"`
}

func (a *App) SavedFiles() ([]SavedFile, error) {
	var out []SavedFile
	return out, a.call(http.MethodGet, "/api/library", nil, &out)
}

func (a *App) AddSavedFile(label, name string, data []byte) (*SavedFile, error) {
	var out SavedFile
	return &out, a.upload("/api/library", map[string]string{"label": label}, name, data, &out)
}

func (a *App) DeleteSavedFile(id string) error {
	return a.call(http.MethodDelete, "/api/library/"+url.PathEscape(id), nil, nil)
}

func (a *App) CancelMessage(code string) error {
	return a.call(http.MethodPost, "/api/messages/cancel", map[string]string{"confirm_code": code}, nil)
}

type FileData struct {
	Mimetype string `json:"mimetype"`
	Data     []byte `json:"data"` // base64 di JSON
}

// FileData mengambil isi file terkirim, untuk ditampilkan di layar.
func (a *App) FileData(id string) (*FileData, error) {
	raw, ct, err := a.raw(http.MethodGet, "/api/files/"+url.PathEscape(id), "", nil)
	if err != nil {
		return nil, err
	}
	return &FileData{Mimetype: ct, Data: raw}, nil
}

// SaveFile mengunduh file terkirim ke lokasi yang dipilih pengguna.
func (a *App) SaveFile(id, name string) error {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: name, Title: "Simpan file"})
	if err != nil || path == "" {
		return err
	}
	f, err := a.FileData(id)
	if err != nil {
		return err
	}
	return os.WriteFile(path, f.Data, 0o600)
}
