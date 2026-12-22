package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

// File siap kirim: disimpan admin sekali dari dashboard, lalu dipakai
// berulang dari halaman Chat atau MCP.

const maxLabel = 60

func (a *App) libraryDir() string { return filepath.Join(a.mediaDir(), "library") }

// AddSavedFile menyimpan file baru dengan label yang unik.
func (a *App) AddSavedFile(ctx context.Context, label, filename string, data []byte) (*store.SavedFile, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return nil, errors.New("isi nama file supaya mudah dipilih")
	}
	if len([]rune(label)) > maxLabel {
		return nil, fmt.Errorf("nama terlalu panjang (maksimal %d huruf)", maxLabel)
	}
	mimetype, err := checkFile(data)
	if err != nil {
		return nil, err
	}
	id, err := newFileID()
	if err != nil {
		return nil, err
	}
	f := store.SavedFile{ID: id, Label: label, Filename: cleanFilename(filename, mimetype), Mimetype: mimetype,
		Size: int64(len(data)), CreatedAt: a.now().Unix()}
	if err := os.MkdirAll(a.libraryDir(), 0o700); err != nil {
		return nil, fmt.Errorf("gagal menyimpan file: %w", err)
	}
	path := filepath.Join(a.libraryDir(), id)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, fmt.Errorf("gagal menyimpan file: %w", err)
	}
	if err := a.Store.InsertSavedFile(ctx, f); err != nil {
		_ = os.Remove(path)
		if errors.Is(err, store.ErrExists) {
			return nil, fmt.Errorf("sudah ada file bernama %q", label)
		}
		return nil, err
	}
	return &f, nil
}

// DeleteSavedFile menghapus dari daftar siap kirim. Riwayat chat yang pernah
// mengirimnya tetap bisa membuka file-nya.
func (a *App) DeleteSavedFile(ctx context.Context, id string) error {
	f, err := a.Store.GetSavedFile(ctx, id)
	if err != nil {
		return err
	}
	if err := a.Store.DeleteSavedFile(ctx, f.ID); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(a.libraryDir(), f.ID))
	return nil
}

// PrepareSavedFile: pratinjau kirim file siap pakai (belum terkirim).
func (a *App) PrepareSavedFile(ctx context.Context, server, session, to, caption, id string) (*SendPreview, error) {
	sf, err := a.Store.GetSavedFile(ctx, strings.TrimSpace(id))
	if errors.Is(err, store.ErrNotFound) {
		return nil, errors.New("file tidak ditemukan; lihat daftar file siap kirim (list_files)")
	}
	if err != nil {
		return nil, err
	}
	src := filepath.Join(a.libraryDir(), sf.ID)
	f := &pendingFile{Name: sf.Filename, Mimetype: sf.Mimetype, Size: sf.Size}
	return a.preparePending(ctx, server, session, to, caption, f, func(path string) error {
		// Hardlink: brosur yang dikirim berkali-kali tidak memakan disk lagi.
		if os.Link(src, path) == nil {
			return nil
		}
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}
