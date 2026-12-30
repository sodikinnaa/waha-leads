package store

import (
	"context"
	"database/sql"
	"time"
)

// Chat yang dihapus dari dashboard. WAHA (NOWEB) tidak bisa menghapus chat, jadi
// yang disimpan adalah waktunya: pesan sampai waktu itu tidak ditampilkan dan
// tidak dicatat lagi. chat berisi chatId dan, kalau diketahui, nomor kontaknya,
// karena chat yang sama bisa muncul sebagai @lid atau @c.us.
const deletedChatSchema = `
CREATE TABLE IF NOT EXISTS deleted_chats (
	server     TEXT NOT NULL,
	session    TEXT NOT NULL,
	chat       TEXT NOT NULL,
	deleted_at INTEGER NOT NULL,
	PRIMARY KEY (server, session, chat)
);`

// DeleteChat menghapus pesan tercatat satu chat di satu nomor WA dan menandai
// chatnya terhapus. phone boleh kosong. Leads-nya tetap ada.
func (s *Store) DeleteChat(ctx context.Context, server, session, chatID, phone string, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, key := range []string{chatID, phone} {
		if key == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO deleted_chats (server, session, chat, deleted_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (server, session, chat) DO UPDATE SET deleted_at = excluded.deleted_at`, server, session, key, at.Unix()); err != nil {
			return err
		}
	}
	// STOP yang dicatat saat nomornya belum diketahui (@lid) ikut hilang kalau
	// tidak dipindahkan dulu.
	if phone != "" {
		if err := keepStop(ctx, tx, server, session, chatID, phone); err != nil {
			return err
		}
	}
	// Permintaan berhentinya diingat, isi pesannya tidak.
	if _, err := tx.ExecContext(ctx, `UPDATE opt_outs SET body = '' WHERE phone = ?`, phone); err != nil {
		return err
	}
	// Auto balas menyimpan potongan pesan dan balasannya.
	if _, err := tx.ExecContext(ctx, `DELETE FROM auto_replies WHERE server = ? AND session = ? AND status != 'sending' AND first_ts <= ? AND (chat_id = ? OR (? != '' AND contact = ?))`,
		server, session, at.Unix(), chatID, phone, phone); err != nil {
		return err
	}
	for _, t := range []string{"auto_reply_skips", "auto_reply_trace"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+t+` WHERE server = ? AND session = ? AND contact IN (?, ?)`, server, session, chatID, phone); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM messages WHERE server = ? AND session = ? AND ts <= ?
		AND (chat_id = ? OR (? != '' AND (chat_id IN (? || '@c.us', ? || '@s.whatsapp.net') OR lead_id = (SELECT id FROM leads WHERE phone = ?))))`,
		server, session, at.Unix(), chatID, phone, phone, phone, phone); err != nil {
		return err
	}
	return tx.Commit()
}

// keepStop mencatat STOP di chat chatID sebagai milik phone.
func keepStop(ctx context.Context, tx *sql.Tx, server, session, chatID, phone string) error {
	rows, err := tx.QueryContext(ctx, `SELECT body, ts FROM messages
		WHERE server = ? AND session = ? AND chat_id = ? AND from_me = 0 ORDER BY ts`, server, session, chatID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var maybe int64
	for rows.Next() {
		var body string
		var ts int64
		if err := rows.Scan(&body, &ts); err != nil {
			return err
		}
		if IsOptOut(body) {
			rows.Close() // satu koneksi: tutup sebelum menulis
			return recordOptOut(ctx, tx, phone, "", ts)
		}
		if maybe == 0 && MaybeOptOut(body) {
			maybe = ts
		}
	}
	if err := rows.Err(); err != nil || maybe == 0 {
		return err
	}
	rows.Close()
	return holdOptOut(ctx, tx, phone, "", maybe)
}

// ChatDeletedAt: waktu Unix terakhir chat itu dihapus, 0 = tidak pernah.
func (s *Store) ChatDeletedAt(ctx context.Context, server, session, chatID, phone string) (int64, error) {
	var at sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT MAX(deleted_at) FROM deleted_chats
		WHERE server = ? AND session = ? AND chat IN (?, ?) AND chat != ''`, server, session, chatID, phone).Scan(&at)
	return at.Int64, err
}

// DeleteLeads menghapus leads beserta pesan tercatatnya. Statistik kirim tetap
// ada tanpa nama leads, dan kontak yang pernah STOP tetap diingat (optout.go).
// ID yang tidak ada dilewati; hasilnya jumlah yang dihapus.
func (s *Store) DeleteLeads(ctx context.Context, ids []int64) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n, err := deleteLeads(ctx, tx, ids)
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

func deleteLeads(ctx context.Context, tx *sql.Tx, ids []int64) (int, error) {
	n := 0
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM messages WHERE lead_id = ?`, id); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE opt_outs SET body = '' WHERE phone = (SELECT phone FROM leads WHERE id = ?)`, id); err != nil {
			return 0, err
		}
		for _, t := range []string{"auto_reply_skips", "auto_reply_trace"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+t+` WHERE contact = (SELECT phone FROM leads WHERE id = ?)`, id); err != nil {
				return 0, err
			}
		}
		r, err := tx.ExecContext(ctx, `DELETE FROM leads WHERE id = ?`, id)
		if err != nil {
			return 0, err
		}
		c, err := r.RowsAffected()
		if err != nil {
			return 0, err
		}
		n += int(c)
	}
	return n, nil
}
