package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Kontak yang minta berhenti dihubungi, per nomor telepon. Terpisah dari
// messages dan leads supaya tetap diingat setelah chat atau leads-nya dihapus.
//
// Semua nomor di opt_outs tidak dikirimi pesan otomatis apa pun. review = 1:
// kalimatnya belum tentu permintaan berhenti ("gak usah kirim brosur lagi, saya
// mau daftar"), jadi ditahan sampai orang memutuskan.
//
// opt_out_allows: nomor yang diizinkan lagi oleh orang. Pesan sampai waktu itu
// tidak dihitung lagi walau riwayatnya dibaca ulang; STOP yang baru tetap berlaku.
const optOutSchema = `
CREATE TABLE opt_outs (
	phone      TEXT PRIMARY KEY,
	stopped_at INTEGER NOT NULL,
	review     INTEGER NOT NULL DEFAULT 0,
	body       TEXT NOT NULL DEFAULT ''
);`

const optOutAllowSchema = `
CREATE TABLE IF NOT EXISTS opt_out_allows (
	phone      TEXT PRIMARY KEY,
	allowed_at INTEGER NOT NULL
);`

// notOptedOut: syarat SQL untuk tabel leads. notStopped: yang masih perlu
// dicek orang tetap ikut.
const (
	notOptedOut = `phone NOT IN (SELECT phone FROM opt_outs)`
	notStopped  = `phone NOT IN (SELECT phone FROM opt_outs WHERE review = 0)`
)

// optOutReason tampil sebagai alasan leads dilewati auto kirim.
const optOutReason = "Kontak ini pernah membalas STOP, jadi tidak dikirimi auto kirim."

// ---- Mengenali permintaannya ----

const (
	stopVerb   = `(?:menghubungi|hubungi|chat|ngechat|wa|kirim|kirimi|mengirim)`
	stopNot    = `(?:jangan|jgn|gausah|(?:nggak|ngga|gak|ga|tidak|tdk) (?:usah|perlu))`
	stopObject = `(?: (?:ke|saya|sy|aku|gw|gue|kami|nomor|nomer|no|ini|promo|promosi|iklan|pesan|chat|wa|broadcast|apa|apapun))*`
	stopPolite = `(?:ya|yah|kak|kakak|min|admin|mas|mbak|bu|ibu|pak|bapak|om|tante|bang|gan|sis|dong|deh|saja|aja|tolong|mohon|maaf|please|pls|terima|kasih|terimakasih|makasih|thanks|thx|ok|oke|sudah|udah|halo|hai|selamat|pagi|siang|sore|malam)`
	stopCore   = `(?:stop(?: stop)*|unsubscribe|(?:stop|berhenti) ` + stopVerb + stopObject + `(?: lagi)?|` +
		stopNot + ` (?:pernah |coba |terus )?` + stopVerb + stopObject + ` lagi|hapus (?:nomor|nomer|no|kontak) (?:saya|sy|aku|ini))`
)

// optOutRe dicocokkan ke seluruh pesan: kalimat yang masih punya isi lain tidak
// memblokir selamanya, tapi ditahan dulu lewat maybeOptOutRe.
var (
	optOutRe      = regexp.MustCompile(`^(?:` + stopPolite + ` )*` + stopCore + `(?: ` + stopCore + `)*(?: ` + stopPolite + `)*$`)
	maybeOptOutRe = regexp.MustCompile(`^stop\b|\bunsubscribe\b|\b(?:` + stopNot + `|berhenti|stop) (?:pernah |coba |terus |dulu )?` + stopVerb + `(?: \S+){0,3} lagi\b|` +
		`\bberhenti (?:menghubungi|mengirim|kirim|chat|wa)\b|\bhapus (?:nomor|nomer|no|kontak) (?:saya|sy|aku|ini)\b`)
)

// plainWords: huruf kecil, tanpa tanda baca dan emoji, satu spasi antar kata.
func plainWords(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

// IsOptOut: seluruh pesannya jelas minta tidak dihubungi lagi.
func IsOptOut(body string) bool { return optOutRe.MatchString(plainWords(body)) }

// MaybeOptOut: ada kata-kata minta berhenti, tapi maksudnya bisa lain.
func MaybeOptOut(body string) bool {
	w := plainWords(body)
	return !optOutRe.MatchString(w) && maybeOptOutRe.MatchString(w)
}

// ---- Mencatat ----

func clipBody(s string) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > 300 {
		return string(r[:300])
	}
	return strings.TrimSpace(s)
}

// recordOptOut mencatat permintaan berhenti yang jelas. Waktu STOP pertama
// dipertahankan; yang tadinya menunggu dicek jadi pasti.
func recordOptOut(ctx context.Context, q execer, phone, body string, ts int64) error {
	_, err := q.ExecContext(ctx, `INSERT INTO opt_outs (phone, stopped_at, body) SELECT ?, ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM opt_out_allows WHERE phone = ? AND allowed_at >= ?)
		ON CONFLICT(phone) DO UPDATE SET stopped_at = excluded.stopped_at, body = excluded.body, review = 0 WHERE review = 1`,
		phone, ts, clipBody(body), phone, ts)
	return err
}

// holdOptOut menahan kiriman otomatis sampai orang mengecek pesannya.
func holdOptOut(ctx context.Context, q execer, phone, body string, ts int64) error {
	_, err := q.ExecContext(ctx, `INSERT INTO opt_outs (phone, stopped_at, body, review) SELECT ?, ?, ?, 1
		WHERE NOT EXISTS (SELECT 1 FROM opt_out_allows WHERE phone = ? AND allowed_at >= ?)
		ON CONFLICT(phone) DO NOTHING`, phone, ts, clipBody(body), phone, ts)
	return err
}

func optedOut(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, phone string) (bool, error) {
	var yes bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM opt_outs WHERE phone = ?)`, phone).Scan(&yes)
	return yes, err
}

// OptOut mencatat permintaan berhenti untuk satu nomor, sampai diizinkan lagi
// oleh orang.
func (s *Store) OptOut(ctx context.Context, phone string, ts int64) error {
	return recordOptOut(ctx, s.db, phone, "", ts)
}

// OptedOut: nomor ini tidak boleh dikirimi pesan otomatis.
func (s *Store) OptedOut(ctx context.Context, phone string) (bool, error) {
	return optedOut(ctx, s.db, phone)
}

// OptOutAllowed: orang sudah mengizinkan nomor ini lagi setelah pesan di waktu ts.
func (s *Store) OptOutAllowed(ctx context.Context, phone string, ts int64) (bool, error) {
	var yes bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM opt_out_allows WHERE phone = ? AND allowed_at >= ?)`, phone, ts).Scan(&yes)
	return yes, err
}

// ---- Dilihat dan diputuskan orang ----

type OptOutEntry struct {
	Phone  string `json:"phone"`
	LeadID int64  `json:"lead_id,omitempty"`
	Name   string `json:"name"`
	At     int64  `json:"at"`
	// Body: pesannya; kosong kalau tidak tercatat atau chatnya sudah dihapus.
	Body string `json:"body"`
	// Review: belum pasti, menunggu diputuskan orang.
	Review bool `json:"review"`
}

const optOutCols = `SELECT o.phone, COALESCE(l.id, 0), COALESCE(l.name, ''), o.stopped_at, o.body, o.review FROM opt_outs o LEFT JOIN leads l ON l.phone = o.phone `

// OptOuts: yang perlu diputuskan dulu, lalu yang terbaru.
func (s *Store) OptOuts(ctx context.Context) ([]OptOutEntry, error) {
	rows, err := s.db.QueryContext(ctx, optOutCols+`ORDER BY o.review DESC, o.stopped_at DESC, o.phone LIMIT 2000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OptOutEntry{}
	for rows.Next() {
		var e OptOutEntry
		if err := rows.Scan(&e.Phone, &e.LeadID, &e.Name, &e.At, &e.Body, &e.Review); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// OptOutOf: nil = tidak ada permintaan berhenti dari nomor ini.
func (s *Store) OptOutOf(ctx context.Context, phone string) (*OptOutEntry, error) {
	var e OptOutEntry
	err := s.db.QueryRowContext(ctx, optOutCols+`WHERE o.phone = ?`, phone).Scan(&e.Phone, &e.LeadID, &e.Name, &e.At, &e.Body, &e.Review)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &e, err
}

// AllowContact membatalkan STOP: nomornya boleh dihubungi lagi, dan pesan
// sebelum saat ini tidak dihitung lagi sebagai permintaan berhenti.
func (s *Store) AllowContact(ctx context.Context, phone string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `DELETE FROM opt_outs WHERE phone = ?`, phone)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO opt_out_allows (phone, allowed_at) VALUES (?, ?) ON CONFLICT(phone) DO UPDATE SET allowed_at = excluded.allowed_at`, []any{phone, now.Unix()}},
		{`UPDATE leads SET auto_error = '' WHERE phone = ? AND auto_error = ?`, []any{phone, optOutReason}},
		// Penilaian lama ("minta berhenti") membuat skornya selalu 0.
		{`UPDATE lead_insights SET intent = '' WHERE intent = 'opt_out' AND lead_id = (SELECT id FROM leads WHERE phone = ?)`, []any{phone}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ConfirmOptOut memastikan permintaan yang tadinya menunggu dicek.
func (s *Store) ConfirmOptOut(ctx context.Context, phone string) error {
	ok, err := s.changed(ctx, `UPDATE opt_outs SET review = 0 WHERE phone = ?`, phone)
	if err == nil && !ok {
		err = ErrNotFound
	}
	return err
}

// ---- Migrasi ----

// migrateOptOuts membuat tabelnya dan mengisinya dari permintaan yang sudah
// tercatat, atau menambah kolom ke tabel lama. Versi lama memblokir semua pesan
// berawalan "stop"; yang ternyata belum pasti ditandai untuk dicek orang.
func migrateOptOuts(db *sql.DB) error {
	ctx := context.Background()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(optOutAllowSchema); err != nil {
		return err
	}
	var have, review int
	if err := tx.QueryRow(`SELECT (SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'opt_outs'),
		(SELECT COUNT(*) FROM pragma_table_info('opt_outs') WHERE name = 'review')`).Scan(&have, &review); err != nil {
		return err
	}
	switch {
	case review > 0:
		return tx.Commit()
	case have > 0:
		if _, err := tx.Exec(`ALTER TABLE opt_outs ADD COLUMN review INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
		if _, err := tx.Exec(`ALTER TABLE opt_outs ADD COLUMN body TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	default:
		if _, err := tx.Exec(optOutSchema); err != nil {
			return err
		}
	}
	// Tabel lama: hanya nomor yang sudah diblokir yang dinilai ulang.
	rows, err := tx.Query(`SELECT COALESCE(l.phone, ''), m.chat_id, m.body, m.ts FROM messages m
		LEFT JOIN leads l ON l.id = m.lead_id
		WHERE m.from_me = 0 AND (? OR m.body LIKE '%stop%') ORDER BY m.ts`, have > 0)
	if err != nil {
		return err
	}
	type request struct {
		body string
		ts   int64
	}
	clear, maybe := map[string]request{}, map[string]request{}
	for rows.Next() {
		var phone, chat string
		var r request
		if err := rows.Scan(&phone, &chat, &r.body, &r.ts); err != nil {
			rows.Close()
			return err
		}
		if phone == "" { // belum tersambung ke leads: nomornya dari chatId, kecuali @lid
			if n, server, ok := strings.Cut(chat, "@"); ok && (server == "c.us" || server == "s.whatsapp.net") {
				phone = n
			}
		}
		if phone == "" {
			continue
		}
		into := clear
		if !IsOptOut(r.body) {
			if into = maybe; !MaybeOptOut(r.body) {
				continue
			}
		}
		if _, ok := into[phone]; !ok {
			into[phone] = r
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if have > 0 {
		for _, list := range []map[string]request{clear, maybe} {
			for phone := range list {
				if old, err := optedOut(ctx, tx, phone); err != nil {
					return err
				} else if !old {
					delete(list, phone)
				}
			}
		}
	}
	for phone, r := range clear {
		if err := recordOptOut(ctx, tx, phone, r.body, r.ts); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE opt_outs SET body = ? WHERE phone = ? AND body = ''`, clipBody(r.body), phone); err != nil {
			return err
		}
	}
	for phone, r := range maybe {
		if _, ok := clear[phone]; ok {
			continue
		}
		if err := holdOptOut(ctx, tx, phone, r.body, r.ts); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE opt_outs SET review = 1, body = ? WHERE phone = ? AND body = ''`, clipBody(r.body), phone); err != nil {
			return err
		}
	}
	return tx.Commit()
}
