package store

import (
	"context"
	"database/sql"
	"errors"
)

// Attachment adalah file yang kita kirim. Isinya disimpan di disk dengan nama
// ID; tabel ini hanya menyimpan keterangannya.
type Attachment struct {
	ID        string `json:"id"`
	Server    string `json:"-"`
	Session   string `json:"-"`
	ChatID    string `json:"-"`
	MsgKey    string `json:"-"`
	Filename  string `json:"name"`
	Mimetype  string `json:"mimetype"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"-"`
}

func (s *Store) InsertAttachment(ctx context.Context, a Attachment) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO attachments
		(id, server, session, chat_id, msg_key, filename, mimetype, size, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Server, a.Session, a.ChatID, a.MsgKey, a.Filename, a.Mimetype, a.Size, a.CreatedAt)
	return err
}

func (s *Store) GetAttachment(ctx context.Context, id string) (*Attachment, error) {
	var a Attachment
	err := s.db.QueryRowContext(ctx, `SELECT id, server, session, chat_id, msg_key, filename, mimetype, size, created_at
		FROM attachments WHERE id = ?`, id).
		Scan(&a.ID, &a.Server, &a.Session, &a.ChatID, &a.MsgKey, &a.Filename, &a.Mimetype, &a.Size, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// AttachmentsByKey: lampiran milik pesan-pesan satu nomor, per kunci pesan.
func (s *Store) AttachmentsByKey(ctx context.Context, server, session string, keys []string) (map[string]*Attachment, error) {
	out := map[string]*Attachment{}
	for _, k := range keys {
		if k == "" {
			continue
		}
		var a Attachment
		err := s.db.QueryRowContext(ctx, `SELECT id, filename, mimetype, size FROM attachments
			WHERE server = ? AND session = ? AND msg_key = ?`, server, session, k).
			Scan(&a.ID, &a.Filename, &a.Mimetype, &a.Size)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return nil, err
		default:
			out[k] = &a
		}
	}
	return out, nil
}

// SavedFile: file siap kirim yang disimpan admin (brosur, price list, ...).
// Isinya di <data>/media/library/<id> dan tidak pernah diubah.
type SavedFile struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Filename  string `json:"name"`
	Mimetype  string `json:"mimetype"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"created_at"`
}

const savedCols = `id, label, filename, mimetype, size, created_at`

func scanSaved(r interface{ Scan(...any) error }) (*SavedFile, error) {
	var f SavedFile
	err := r.Scan(&f.ID, &f.Label, &f.Filename, &f.Mimetype, &f.Size, &f.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// InsertSavedFile mengembalikan ErrExists kalau labelnya sudah dipakai.
func (s *Store) InsertSavedFile(ctx context.Context, f SavedFile) error {
	res, err := s.db.ExecContext(ctx, `INSERT INTO saved_files (`+savedCols+`)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(label) DO NOTHING`,
		f.ID, f.Label, f.Filename, f.Mimetype, f.Size, f.CreatedAt)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrExists
	}
	return nil
}

func (s *Store) GetSavedFile(ctx context.Context, id string) (*SavedFile, error) {
	return scanSaved(s.db.QueryRowContext(ctx, `SELECT `+savedCols+` FROM saved_files WHERE id = ?`, id))
}

func (s *Store) ListSavedFiles(ctx context.Context) ([]SavedFile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+savedCols+` FROM saved_files ORDER BY label COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SavedFile{}
	for rows.Next() {
		f, err := scanSaved(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSavedFile(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM saved_files WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
