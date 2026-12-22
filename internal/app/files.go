package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/sodikinnaa/waha-leads/internal/store"
	"github.com/sodikinnaa/waha-leads/internal/waha"
)

// Kirim file. File yang belum dikonfirmasi ada di <data>/media/pending, yang
// sudah terkirim dipindah ke <data>/media supaya bisa dibuka lagi.

// MaxFileSize: batas satu file.
const MaxFileSize = 16 << 20

// Jenis file yang boleh dikirim, dikenali dari isinya, bukan dari namanya.
var fileTypes = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"application/pdf": ".pdf",
}

var (
	ErrFileTooBig = fmt.Errorf("file terlalu besar (maksimal %d MB)", MaxFileSize>>20)
	ErrFileType   = errors.New("format file tidak didukung; pakai JPG, PNG, atau PDF")
)

// pendingFile: lampiran pada pratinjau yang belum dikonfirmasi.
type pendingFile struct {
	ID, Name, Mimetype string
	Size               int64
}

type FileInfo struct {
	Name     string `json:"name"`
	Mimetype string `json:"mimetype"`
	Size     int64  `json:"size"`
}

func (a *App) mediaDir() string   { return filepath.Join(filepath.Dir(a.Cfg.DBPath), "media") }
func (a *App) pendingDir() string { return filepath.Join(a.mediaDir(), "pending") }

// cleanPending membuang unggahan yang tidak sempat dikonfirmasi sebelum
// restart (daftarnya hanya ada di memori).
func (a *App) cleanPending() { _ = os.RemoveAll(a.pendingDir()) }

func (a *App) dropPending(p pendingSend) {
	if p.File != nil {
		_ = os.Remove(filepath.Join(a.pendingDir(), p.File.ID))
	}
}

// cleanFilename: nama file tanpa folder dan karakter kontrol, dengan akhiran
// yang sesuai isinya.
func cleanFilename(name, mimetype string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, name))
	ext := filepath.Ext(name)
	base := strings.TrimLeft(strings.TrimSuffix(name, ext), ".")
	if base == "" {
		base = "file"
	}
	if r := []rune(base); len(r) > 100 {
		base = string(r[:100])
	}
	want := fileTypes[mimetype]
	if e := strings.ToLower(ext); e != want && !(want == ".jpg" && e == ".jpeg") {
		ext = want
	}
	return base + ext
}

// Attachment: keterangan lampiran kiriman ini, nil kalau teks biasa.
func (p *pendingSend) Attachment() *store.Attachment {
	if p == nil || p.File == nil {
		return nil
	}
	return &store.Attachment{ID: p.File.ID, Filename: p.File.Name, Mimetype: p.File.Mimetype, Size: p.File.Size}
}

// checkFile memeriksa ukuran dan jenis (dari isinya).
func checkFile(data []byte) (mimetype string, err error) {
	if len(data) == 0 {
		return "", errors.New("file kosong")
	}
	if len(data) > MaxFileSize {
		return "", ErrFileTooBig
	}
	mimetype = http.DetectContentType(data)
	if _, ok := fileTypes[mimetype]; !ok {
		return "", ErrFileType
	}
	return mimetype, nil
}

func newFileID() (string, error) {
	a, err := randomCode()
	if err != nil {
		return "", err
	}
	b, err := randomCode()
	return a + b, err
}

// PrepareFile menyimpan file sementara dan membuat pratinjau + kode
// konfirmasi. File BELUM dikirim; panggil ConfirmSend dengan kodenya.
func (a *App) PrepareFile(ctx context.Context, server, session, to, caption, filename string, data []byte) (*SendPreview, error) {
	mimetype, err := checkFile(data)
	if err != nil {
		return nil, err
	}
	f := &pendingFile{Name: cleanFilename(filename, mimetype), Mimetype: mimetype, Size: int64(len(data))}
	return a.preparePending(ctx, server, session, to, caption, f, func(path string) error {
		return os.WriteFile(path, data, 0o600)
	})
}

// preparePending menaruh file di folder pending lewat put, lalu membuat
// pratinjaunya. File dibuang lagi kalau pratinjau gagal.
func (a *App) preparePending(ctx context.Context, server, session, to, caption string, f *pendingFile, put func(path string) error) (*SendPreview, error) {
	id, err := newFileID()
	if err != nil {
		return nil, err
	}
	f.ID = id
	if err := os.MkdirAll(a.pendingDir(), 0o700); err != nil {
		return nil, fmt.Errorf("gagal menyimpan file: %w", err)
	}
	path := filepath.Join(a.pendingDir(), f.ID)
	if err := put(path); err != nil {
		return nil, fmt.Errorf("gagal menyimpan file: %w", err)
	}
	prev, err := a.prepare(ctx, server, session, to, strings.TrimSpace(caption), f)
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return prev, nil
}

// CancelSend membatalkan pratinjau. Kode yang tidak dikenal diabaikan.
func (a *App) CancelSend(code string) {
	a.mu.Lock()
	p, ok := a.pending[code]
	delete(a.pending, code)
	a.mu.Unlock()
	if ok {
		a.dropPending(p)
	}
}

// sendPendingFile mengirim lampiran lewat WAHA: gambar sebagai foto, lainnya
// sebagai dokumen.
func (a *App) sendPendingFile(ctx context.Context, c *waha.Client, p pendingSend) (*waha.Message, error) {
	data, err := os.ReadFile(filepath.Join(a.pendingDir(), p.File.ID))
	if err != nil {
		return nil, errors.New("file pratinjau sudah tidak ada; lampirkan ulang")
	}
	f := waha.File{Mimetype: p.File.Mimetype, Filename: p.File.Name, Data: data}
	// Browser yang ditutup di tengah unggah tidak boleh memutus kiriman:
	// hasilnya jadi tidak jelas dan file bisa terkirim tanpa tercatat.
	ctx = context.WithoutCancel(ctx)
	if strings.HasPrefix(f.Mimetype, "image/") {
		return c.SendImage(ctx, p.Session, p.ChatID, p.Text, f)
	}
	return c.SendFile(ctx, p.Session, p.ChatID, p.Text, f)
}

// sendFileError menjelaskan kenapa file gagal terkirim. Kalau hasilnya tidak
// pasti (waktu habis), pengirim diminta mengecek dulu supaya tidak dobel.
func sendFileError(err error) error {
	var apiErr *waha.APIError
	var netErr net.Error
	switch {
	case errors.As(err, &netErr) && netErr.Timeout():
		return errors.New("WAHA terlalu lama menjawab, file mungkin sudah terkirim. Cek dulu chatnya sebelum mengirim ulang")
	case errors.As(err, &apiErr) && apiErr.Status == http.StatusRequestEntityTooLarge:
		return errors.New("WAHA menolak: file terlalu besar")
	case errors.As(err, &apiErr) && apiErr.Status == http.StatusUnprocessableEntity:
		return fmt.Errorf("nomor pengirim tidak tersambung atau menolak file: %w", err)
	}
	return fmt.Errorf("file gagal dikirim: %w", err)
}

// keepFile memindahkan file terkirim ke penyimpanan tetap dan mencatatnya.
func (a *App) keepFile(ctx context.Context, p pendingSend, msg *waha.Message) error {
	if err := os.Rename(filepath.Join(a.pendingDir(), p.File.ID), filepath.Join(a.mediaDir(), p.File.ID)); err != nil {
		return err
	}
	return a.Store.InsertAttachment(ctx, store.Attachment{
		ID: p.File.ID, Server: p.Server, Session: p.Session, ChatID: p.ChatID, MsgKey: waha.MessageKey(msg.ID),
		Filename: p.File.Name, Mimetype: p.File.Mimetype, Size: p.File.Size, CreatedAt: a.now().Unix(),
	})
}

// OpenAttachment membuka file yang pernah dikirim atau file siap kirim.
func (a *App) OpenAttachment(ctx context.Context, id string) (*store.Attachment, *os.File, error) {
	att, err := a.Store.GetAttachment(ctx, id)
	var path string
	switch {
	case err == nil:
		// att.ID berasal dari database (hex buatan kita), bukan dari URL.
		path = filepath.Join(a.mediaDir(), att.ID)
	case errors.Is(err, store.ErrNotFound):
		sf, serr := a.Store.GetSavedFile(ctx, id)
		if serr != nil {
			return nil, nil, serr
		}
		att = &store.Attachment{ID: sf.ID, Filename: sf.Filename, Mimetype: sf.Mimetype, Size: sf.Size}
		path = filepath.Join(a.libraryDir(), sf.ID)
	default:
		return nil, nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, store.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	return att, f, nil
}
