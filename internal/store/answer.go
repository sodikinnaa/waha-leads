package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/waha"
)

// Balas sekarang: orang meminta AI menjawab pesan yang belum dijawab, juga yang
// tidak pernah masuk antrean.

// Unanswered: pesan pelanggan setelah pesan kita yang terakhir, lama ke baru,
// dan alasan pesan itu tidak boleh dijawab sekarang.
type Unanswered struct {
	Messages []Incoming
	// Stop: "" = boleh, "kosong" = tidak ada yang belum dijawab, "proses" = sedang
	// dikerjakan, "tinjau" = drafnya menunggu ditinjau, "terkirim", "pasti" = hasil
	// kirim terakhirnya tidak pasti.
	Stop string
	// ID dan Rev balasan yang gagal untuk pesan yang sama, 0 = belum ada.
	ID, Rev int64
}

func (s *Store) Unanswered(ctx context.Context, server, session string, l *Lead) (*Unanswered, error) {
	return unanswered(ctx, s.db, server, session, l)
}

func unanswered(ctx context.Context, q querier, server, session string, l *Lead) (*Unanswered, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, chat_id, body, ts, media FROM messages WHERE lead_id = @lead AND server = @server AND session = @session AND from_me = 0
		AND ts >= COALESCE((SELECT MAX(ts) FROM messages WHERE lead_id = @lead AND server = @server AND session = @session AND from_me = 1), 0) ORDER BY ts DESC, rowid DESC LIMIT 30`,
		sql.Named("lead", l.ID), sql.Named("server", server), sql.Named("session", session))
	if err != nil {
		return nil, err
	}
	out := &Unanswered{}
	for rows.Next() {
		m := Incoming{Server: server, Session: session, Contact: l.Phone, LeadID: l.ID}
		var id, media string
		if err := rows.Scan(&id, &m.ChatID, &m.Body, &m.TS, &media); err != nil {
			rows.Close()
			return nil, err
		}
		m.WahaID = strings.TrimPrefix(id, server+"|"+session+"|")
		m.Body = IncomingText(m.Body, media)
		out.Messages = append([]Incoming{m}, out.Messages...)
	}
	rows.Close() // satu koneksi: tutup sebelum bertanya lagi
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out.Messages) == 0 {
		out.Stop = "kosong"
		return out, nil
	}
	first, last := out.Messages[0].TS, out.Messages[len(out.Messages)-1].TS
	var busy, review, sent, unsure bool
	err = q.QueryRowContext(ctx, `SELECT COALESCE(MAX(status IN ('waiting','writing','ready','approved','sending')), 0), COALESCE(MAX(status = 'review'), 0),
		COALESCE(MAX(status = 'sent' AND last_ts >= @last), 0), COALESCE(MAX(status = 'uncertain' AND last_ts >= @first), 0)
		FROM auto_replies WHERE server = @server AND session = @session AND contact = @contact`,
		sql.Named("server", server), sql.Named("session", session), sql.Named("contact", l.Phone), sql.Named("first", first), sql.Named("last", last)).Scan(&busy, &review, &sent, &unsure)
	switch {
	case err != nil:
		return nil, err
	case unsure:
		out.Stop = "pasti"
	case busy:
		out.Stop = "proses"
	case review:
		out.Stop = "tinjau"
	case sent:
		out.Stop = "terkirim"
	}
	if out.Stop != "" {
		return out, nil
	}
	err = q.QueryRowContext(ctx, `SELECT id, rev FROM auto_replies WHERE server = ? AND session = ? AND contact = ? AND status IN ('handover','discarded')
		AND (last_ts >= ? OR first_key = ?) ORDER BY id DESC LIMIT 1`, server, session, l.Phone, last, waha.MessageKey(out.Messages[len(out.Messages)-1].WahaID)).Scan(&out.ID, &out.Rev)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return out, err
}

// AnswerNow mengantrekan teks yang sudah disetujui sebagai jawaban semua pesan
// di want. Keadaannya dicek ulang dan ditulis dalam satu transaksi: kalau ada
// pesan baru, sudah dijawab, atau sedang dikerjakan, hasilnya false.
func (s *Store) AnswerNow(ctx context.Context, l *Lead, want *Unanswered, j *Reply, now time.Time) (int64, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	last := want.Messages[len(want.Messages)-1]
	cur, err := unanswered(ctx, tx, last.Server, last.Session, l)
	if err != nil {
		return 0, false, err
	}
	if cur.Stop != "" || cur.ID != want.ID || cur.Rev != want.Rev || len(cur.Messages) != len(want.Messages) || cur.Messages[len(cur.Messages)-1].WahaID != last.WahaID {
		return 0, false, nil
	}
	if why, err := blockOf(ctx, tx, last.Server, last.Session, l.Phone, last.ChatID, l.ID, now); err != nil || why != "" {
		return 0, false, err
	}
	bodies := []string{}
	for _, m := range want.Messages {
		bodies = append(bodies, m.Body)
		// Webhook yang datang belakangan untuk pesan ini tidak dijawab lagi.
		if _, err := tx.ExecContext(ctx, `INSERT INTO auto_reply_seen (server, session, msg_key, ts) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			m.Server, m.Session, waha.MessageKey(m.WahaID), now.Unix()); err != nil {
			return 0, false, err
		}
	}
	args := []any{sql.Named("server", last.Server), sql.Named("session", last.Session), sql.Named("chat", last.ChatID), sql.Named("contact", l.Phone), sql.Named("lead", l.ID),
		sql.Named("key", waha.MessageKey(last.WahaID)), sql.Named("first", want.Messages[0].TS), sql.Named("last", last.TS), sql.Named("n", len(want.Messages)),
		sql.Named("incoming", strings.Join(bodies, "\n")), sql.Named("quote", last.WahaID), sql.Named("body", j.Body), sql.Named("persona", j.Persona),
		sql.Named("provider", j.Provider), sql.Named("model", j.Model), sql.Named("now", now.Unix()), sql.Named("id", want.ID), sql.Named("rev", want.Rev)}
	q := `INSERT INTO auto_replies (server, session, chat_id, contact, lead_id, first_key, first_ts, last_ts, messages, incoming, due_at, deadline, status, manual, body, persona, provider, model, quote_id, created_at, updated_at)
		VALUES (@server, @session, @chat, @contact, @lead, @key, @first, @last, @n, substr(@incoming, 1, 2000), @now, @now, 'approved', 1, @body, @persona, @provider, @model, @quote, @now, @now)
		ON CONFLICT DO NOTHING RETURNING id`
	if want.ID > 0 {
		q = `UPDATE auto_replies SET status = 'approved', manual = 1, handled = 0, rev = rev + 1, reason = '', error = '', body = @body, persona = @persona, provider = @provider, model = @model,
			chat_id = @chat, first_ts = @first, last_ts = @last, messages = @n, incoming = substr(@incoming, 1, 2000), quote_id = @quote, updated_at = @now
			WHERE id = @id AND rev = @rev AND status IN ('handover','discarded') RETURNING id`
	}
	var id int64
	err = tx.QueryRowContext(ctx, q, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	// Permintaan CS yang lebih lama ikut terjawab. Kalau kirimnya gagal, baris ini
	// sendiri yang tampil di daftar CS.
	if _, err := tx.ExecContext(ctx, `UPDATE auto_replies SET handled = 1 WHERE status = 'handover' AND handled = 0 AND server = ? AND session = ? AND contact = ? AND id != ?`,
		last.Server, last.Session, l.Phone, id); err != nil {
		return 0, false, err
	}
	return id, true, tx.Commit()
}
