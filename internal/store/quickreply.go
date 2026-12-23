package store

// Balasan cepat: potongan teks yang dipanggil dengan "/shortcut" di kolom chat.
// Terpisah dari template pesan (yang dipakai auto kirim).

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const quickReplySchema = `
CREATE TABLE IF NOT EXISTS quick_replies (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	shortcut   TEXT NOT NULL UNIQUE,
	body       TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);`

var shortcutRe = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

type QuickReply struct {
	ID       int64  `json:"id"`
	Shortcut string `json:"shortcut"`
	Body     string `json:"body"`
}

func (s *Store) ListQuickReplies(ctx context.Context) ([]QuickReply, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, shortcut, body FROM quick_replies ORDER BY shortcut`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QuickReply{}
	for rows.Next() {
		var q QuickReply
		if err := rows.Scan(&q.ID, &q.Shortcut, &q.Body); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// SaveQuickReply membuat (ID 0) atau mengubah balasan cepat.
func (s *Store) SaveQuickReply(ctx context.Context, q QuickReply) (*QuickReply, error) {
	q.Shortcut, q.Body = strings.TrimSpace(q.Shortcut), strings.TrimSpace(q.Body)
	if !shortcutRe.MatchString(q.Shortcut) {
		return nil, errors.New("shortcut hanya boleh huruf kecil, angka, dan tanda - (tanpa spasi, maks 32 karakter)")
	}
	if q.Body == "" {
		return nil, errors.New("isi balasan cepat wajib diisi")
	}
	if utf8.RuneCountInString(q.Body) > 4000 {
		return nil, errors.New("isi balasan cepat terlalu panjang (maks 4000 karakter)")
	}
	now := time.Now().Unix()
	var (
		r   sql.Result
		err error
	)
	if q.ID == 0 {
		r, err = s.db.ExecContext(ctx, `INSERT INTO quick_replies (shortcut, body, created_at, updated_at) VALUES (?, ?, ?, ?)`, q.Shortcut, q.Body, now, now)
		if err == nil {
			q.ID, _ = r.LastInsertId()
		}
	} else {
		r, err = s.db.ExecContext(ctx, `UPDATE quick_replies SET shortcut=?, body=?, updated_at=? WHERE id=?`, q.Shortcut, q.Body, now, q.ID)
		if err == nil {
			if n, _ := r.RowsAffected(); n == 0 {
				return nil, ErrNotFound
			}
		}
	}
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return nil, errors.New("shortcut sudah dipakai")
	}
	if err != nil {
		return nil, err
	}
	return &q, nil
}

func (s *Store) DeleteQuickReply(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM quick_replies WHERE id = ?`, id)
	return err
}
