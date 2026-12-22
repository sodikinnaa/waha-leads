package app

// File yang dikirim sebagai teks base64 lewat upload_file di MCP.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

// maxPixels membatasi memori saat gambar dibuka untuk diperiksa.
const maxPixels = 50_000_000

var errBroken = errors.New("isi base64 rusak atau terpotong; kirim ulang utuh")

// decodeBase64 menerima base64 polos atau data URI, boleh berbaris-baris
// seperti keluaran perintah base64, dengan atau tanpa tanda "=".
func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "data:"); ok {
		head, body, found := strings.Cut(rest, ",")
		if !found || !strings.HasSuffix(head, ";base64") {
			return nil, errors.New("data URI harus berbentuk data:...;base64,...")
		}
		s = body
	}
	s = strings.TrimRight(strings.Join(strings.Fields(s), ""), "=")
	if len(s) > base64.RawStdEncoding.EncodedLen(MaxFileSize) {
		return nil, ErrFileTooBig
	}
	data, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil {
		return nil, errBroken
	}
	return data, nil
}

// checkIntact: jenis file dikenali dari awalnya saja, jadi base64 yang
// terpotong perlu diperiksa sampai akhir supaya leads tidak menerima file rusak.
func checkIntact(data []byte) error {
	mimetype, err := checkFile(data)
	if err != nil {
		return err
	}
	if mimetype == "application/pdf" {
		if !bytes.Contains(data[max(0, len(data)-2048):], []byte("%%EOF")) {
			return errBroken
		}
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return errBroken
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return errors.New("ukuran gambar terlalu besar (maksimal 50 megapiksel)")
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return errBroken
	}
	return nil
}

// AddSavedFileBase64 menyimpan file base64 sebagai file siap kirim.
// filename boleh kosong.
func (a *App) AddSavedFileBase64(ctx context.Context, label, encoded, filename string) (*store.SavedFile, error) {
	data, err := decodeBase64(encoded)
	if err != nil {
		return nil, err
	}
	if err := checkIntact(data); err != nil {
		return nil, err
	}
	if filename = strings.TrimSpace(filename); filename == "" {
		filename = label + ".file" // ekstensinya dibetulkan sesuai isi
	}
	return a.AddSavedFile(ctx, label, filename, data)
}
