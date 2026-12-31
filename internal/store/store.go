// Package store menyimpan leads, riwayat pesan, dan sesi login admin di SQLite.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/sodikinnaa/waha-leads/internal/waha"
)

// Status leads yang dikenal.
var Statuses = []string{"belum_dichat", "sudah_dichat", "membalas", "minat", "tidak_minat", "deal"}

func ValidStatus(s string) bool {
	for _, v := range Statuses {
		if v == s {
			return true
		}
	}
	return false
}

var ErrNotFound = errors.New("tidak ditemukan")

type Store struct{ db *sql.DB }

// DB memberi akses ke koneksi untuk modul yang menyimpan tabelnya sendiri di
// database yang sama. Koneksinya hanya satu: tutup rows dan transaksi sebelum
// memanggil method Store lain. Jangan ditutup oleh peminjam.
func (s *Store) DB() *sql.DB { return s.db }

const schema = `
CREATE TABLE IF NOT EXISTS leads (
	id               INTEGER PRIMARY KEY AUTOINCREMENT,
	phone            TEXT NOT NULL UNIQUE,
	name             TEXT NOT NULL DEFAULT '',
	category         TEXT NOT NULL DEFAULT '',
	address          TEXT NOT NULL DEFAULT '',
	source           TEXT NOT NULL DEFAULT '',
	status           TEXT NOT NULL DEFAULT 'belum_dichat',
	notes            TEXT NOT NULL DEFAULT '',
	next_followup    TEXT NOT NULL DEFAULT '',
	last_inbound_at  INTEGER NOT NULL DEFAULT 0,
	last_outbound_at INTEGER NOT NULL DEFAULT 0,
	created_at       INTEGER NOT NULL,
	updated_at       INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS leads_followup ON leads(next_followup);
CREATE INDEX IF NOT EXISTS leads_status ON leads(status);

CREATE TABLE IF NOT EXISTS messages (
	id       TEXT PRIMARY KEY,
	lead_id  INTEGER REFERENCES leads(id),
	server   TEXT NOT NULL,
	session  TEXT NOT NULL,
	chat_id  TEXT NOT NULL,
	from_me  INTEGER NOT NULL,
	body     TEXT NOT NULL DEFAULT '',
	ts       INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS messages_lead ON messages(lead_id, ts);

-- File yang kita kirim; isinya di disk (<data>/media/<id>).
CREATE TABLE IF NOT EXISTS attachments (
	id         TEXT PRIMARY KEY,
	server     TEXT NOT NULL,
	session    TEXT NOT NULL,
	chat_id    TEXT NOT NULL,
	msg_key    TEXT NOT NULL DEFAULT '',
	filename   TEXT NOT NULL,
	mimetype   TEXT NOT NULL,
	size       INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS attachments_msg ON attachments(server, session, msg_key);

-- File siap kirim; isinya di <data>/media/library/<id>.
CREATE TABLE IF NOT EXISTS saved_files (
	id         TEXT PRIMARY KEY,
	label      TEXT NOT NULL UNIQUE COLLATE NOCASE,
	filename   TEXT NOT NULL,
	mimetype   TEXT NOT NULL,
	size       INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sends (
	server  TEXT NOT NULL,
	session TEXT NOT NULL,
	chat_id TEXT NOT NULL,
	cold    INTEGER NOT NULL,
	ts      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sends_cold ON sends(server, session, cold, ts);

CREATE TABLE IF NOT EXISTS servers (
	name        TEXT PRIMARY KEY,
	url         TEXT NOT NULL,
	api_key_enc TEXT NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS templates (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL UNIQUE,
	body       TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS admin_sessions (
	token_hash TEXT PRIMARY KEY,
	expires_at INTEGER NOT NULL
);

-- Riwayat permanen untuk statistik: tiap percobaan kirim (berhasil/gagal beserta
-- alasannya) dan tiap perubahan status oleh orang. day = tanggal WIB, supaya
-- hitungan harian tidak perlu konversi zona waktu di SQL.
CREATE TABLE IF NOT EXISTS events (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	ts      INTEGER NOT NULL,
	day     TEXT NOT NULL,
	kind    TEXT NOT NULL,
	source  TEXT NOT NULL DEFAULT '',
	ok      INTEGER NOT NULL DEFAULT 1,
	lead_id INTEGER REFERENCES leads(id) ON DELETE SET NULL,
	server  TEXT NOT NULL DEFAULT '',
	session TEXT NOT NULL DEFAULT '',
	detail  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS events_day ON events(kind, day);
CREATE INDEX IF NOT EXISTS events_ts ON events(ts);

-- Log tiap percobaan kirim rekap leads ke grup internal.
CREATE TABLE IF NOT EXISTS recap_log (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	ts      INTEGER NOT NULL,
	slot    TEXT NOT NULL,
	server  TEXT NOT NULL DEFAULT '',
	session TEXT NOT NULL DEFAULT '',
	chat_id TEXT NOT NULL,
	ok      INTEGER NOT NULL,
	error   TEXT NOT NULL DEFAULT '',
	body    TEXT NOT NULL DEFAULT ''
);
`

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema + quickReplySchema + deletedChatSchema + followUpSchema + insightSchema + autoReplySchema + monitorSchema + sourceSchema + traceSchema + formSchema); err != nil {
		return nil, fmt.Errorf("migrasi database: %w", err)
	}
	if err := migrateLeadAccount(db); err != nil {
		return nil, fmt.Errorf("migrasi kolom nomor WA: %w", err)
	}
	if err := migrateMessageKey(db); err != nil {
		return nil, fmt.Errorf("migrasi kunci pesan: %w", err)
	}
	if err := migrateOptOuts(db); err != nil {
		return nil, fmt.Errorf("migrasi kontak STOP: %w", err)
	}
	if err := migrateAIPrice(db); err != nil {
		return nil, fmt.Errorf("migrasi harga AI: %w", err)
	}
	if err := migrateFollowUps(db); err != nil {
		return nil, fmt.Errorf("migrasi draft follow up: %w", err)
	}
	if err := migrateSources(db, time.Now()); err != nil {
		return nil, fmt.Errorf("migrasi asal pesan: %w", err)
	}
	if err := migrateQuote(db); err != nil {
		return nil, fmt.Errorf("migrasi kutipan balasan: %w", err)
	}
	if err := migrateMedia(db); err != nil {
		return nil, fmt.Errorf("migrasi lampiran pesan: %w", err)
	}
	if err := migrateTrace(db); err != nil {
		return nil, fmt.Errorf("migrasi jejak auto balas: %w", err)
	}
	if err := dropLocalCopies(db); err != nil {
		return nil, fmt.Errorf("rapikan pesan dobel: %w", err)
	}
	return &Store{db: db}, nil
}

// migrateMessageKey menambah kolom msg_key (bagian unik ID pesan WAHA) dan
// mengisinya untuk pesan lama, supaya pesan yang sama dikenali walau ID-nya
// ditulis dengan chatId berbeda (@lid atau @c.us).
func migrateMessageKey(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var have int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('messages') WHERE name = 'msg_key'`).Scan(&have); err != nil {
		return err
	}
	if have == 0 {
		if _, err := tx.Exec(`ALTER TABLE messages ADD COLUMN msg_key TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT id, server, session FROM messages`)
		if err != nil {
			return err
		}
		keys := map[string]string{}
		for rows.Next() {
			var id, server, session string
			if err := rows.Scan(&id, &server, &session); err != nil {
				rows.Close()
				return err
			}
			keys[id] = messageKey(id, server, session)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for id, key := range keys {
			if _, err := tx.Exec(`UPDATE messages SET msg_key = ? WHERE id = ?`, key, id); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(`
CREATE INDEX IF NOT EXISTS messages_key ON messages(server, session, msg_key);
CREATE INDEX IF NOT EXISTS messages_orphan ON messages(chat_id) WHERE lead_id IS NULL;`); err != nil {
		return err
	}
	return tx.Commit()
}

// LocalID: awalan ID buatan sendiri, untuk kiriman yang ID WAHA-nya tidak
// terbaca. LocalWindow: selisih detik terjauh dengan catatan aslinya.
const (
	LocalID     = "lokal-"
	LocalWindow = 600
)

// dropLocalCopies membuang catatan ber-ID buatan sendiri yang pesan aslinya
// juga tercatat (dari webhook atau riwayat WAHA), satu untuk satu. Yang tidak
// punya pasangan dibiarkan.
func dropLocalCopies(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Sekali saja: diulang, kiriman kembar yang sungguhan bisa ikut terbuang.
	r, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('pesan_dobel_dirapikan', '1') ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil
	}
	rows, err := tx.Query(`SELECT id, msg_key, message_source FROM messages WHERE from_me = 1 AND msg_key LIKE 'lokal-%' AND trim(body) != '' ORDER BY ts, id`)
	if err != nil {
		return err
	}
	var list [][3]string
	for rows.Next() {
		var r [3]string
		if err := rows.Scan(&r[0], &r[1], &r[2]); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	used := map[string]bool{}
	for _, r := range list {
		twins, err := tx.Query(`SELECT m.id, m.msg_key FROM messages m JOIN messages o ON o.id = ? WHERE m.server = o.server AND m.session = o.session AND m.from_me = 1
			AND m.msg_key NOT LIKE 'lokal-%' AND trim(m.body) = trim(o.body) AND abs(m.ts - o.ts) <= ? AND (m.lead_id = o.lead_id OR m.chat_id = o.chat_id)
			ORDER BY abs(m.ts - o.ts), m.id`, r[0], LocalWindow)
		if err != nil {
			return err
		}
		var id, key string
		for twins.Next() {
			var i, k string
			if err := twins.Scan(&i, &k); err != nil {
				twins.Close()
				return err
			}
			if id == "" && !used[i] {
				id, key = i, k
			}
		}
		twins.Close()
		if err := twins.Err(); err != nil {
			return err
		}
		if id == "" {
			continue
		}
		used[id] = true
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`UPDATE messages SET message_source = ? WHERE id = ? AND message_source IN ('', 'unknown') AND ? != ''`, []any{r[2], id, r[2]}},
			{`UPDATE attachments SET msg_key = ? WHERE msg_key = ?`, []any{key, r[1]}},
			{`DELETE FROM messages WHERE id = ?`, []any{r[0]}},
		} {
			if _, err := tx.Exec(q.sql, q.args...); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// migrateMedia menambah jenis lampiran dan kutipan. Pesan lama dilengkapi saat
// riwayatnya dibaca ulang dari WAHA.
func migrateMedia(db *sql.DB) error {
	for _, col := range []string{"media", "quote"} {
		var have int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('messages') WHERE name = ?`, col).Scan(&have); err != nil {
			return err
		}
		if have == 0 {
			if _, err := db.Exec(`ALTER TABLE messages ADD COLUMN ` + col + ` TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
	}
	return nil
}

// IncomingText: pesan pelanggan untuk dibaca orang, beserta jenis lampirannya.
func IncomingText(body, media string) string {
	body = strings.TrimSpace(body)
	note := "(lampiran)"
	if media != "" && media != waha.AttachOther {
		note = "(lampiran: " + media + ")"
	}
	switch {
	case body == "":
		return note
	case media != "":
		return body + "\n" + note
	}
	return body
}

// messageKey: bagian unik dari messages.id ("server|session|idWAHA").
func messageKey(id, server, session string) string {
	return waha.MessageKey(strings.TrimPrefix(id, server+"|"+session+"|"))
}

// migrateLeadAccount menambah kolom wa_server/wa_session (nomor WhatsApp yang
// memegang leads) ke database lama, lalu mengisinya dari pesan terakhir.
func migrateLeadAccount(db *sql.DB) error {
	have := map[string]bool{}
	rows, err := db.Query(`PRAGMA table_info(leads)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var (
			cid, notnull, pk int
			name, typ        string
			def              sql.NullString
		)
		if err := rows.Scan(&cid, &name, &typ, &notnull, &def, &pk); err != nil {
			rows.Close()
			return err
		}
		have[name] = true
	}
	rows.Close()
	cols := []struct{ name, def string }{
		{"wa_server", "TEXT NOT NULL DEFAULT ''"}, {"wa_session", "TEXT NOT NULL DEFAULT ''"},
		{"draft", "TEXT NOT NULL DEFAULT ''"}, {"auto_error", "TEXT NOT NULL DEFAULT ''"},
		{"wa_check", "TEXT NOT NULL DEFAULT ''"}, {"wa_checked_at", "INTEGER NOT NULL DEFAULT 0"},
	}
	for _, c := range cols {
		if !have[c.name] {
			if _, err := db.Exec(`ALTER TABLE leads ADD COLUMN ` + c.name + ` ` + c.def); err != nil {
				return err
			}
		}
	}
	_, err = db.Exec(`
CREATE INDEX IF NOT EXISTS leads_account ON leads(wa_server, wa_session);
UPDATE leads SET
	wa_server  = (SELECT m.server  FROM messages m WHERE m.lead_id = leads.id ORDER BY m.ts DESC LIMIT 1),
	wa_session = (SELECT m.session FROM messages m WHERE m.lead_id = leads.id ORDER BY m.ts DESC LIMIT 1)
WHERE wa_session = '' AND EXISTS (SELECT 1 FROM messages m WHERE m.lead_id = leads.id);`)
	return err
}

func (s *Store) Close() error { return s.db.Close() }

// ---- Leads ----

type Lead struct {
	ID             int64  `json:"id"`
	Phone          string `json:"phone"`
	Name           string `json:"name"`
	Category       string `json:"category,omitempty"`
	Address        string `json:"address,omitempty"`
	Source         string `json:"source,omitempty"`
	Status         string `json:"status"`
	Notes          string `json:"notes,omitempty"`
	NextFollowup   string `json:"next_followup,omitempty"`
	LastInboundAt  int64  `json:"last_inbound_at,omitempty"`
	LastOutboundAt int64  `json:"last_outbound_at,omitempty"`
	// Nomor WhatsApp (server + sesi WAHA) yang memegang leads ini: otomatis
	// nomor yang terakhir chat dengannya, atau diatur manual. Kosong = belum ada.
	WAServer  string `json:"wa_server"`
	WASession string `json:"wa_session"`
	// Draft: pesan pertama yang akan dikirim auto kirim (hanya calon leads
	// yang belum pernah dikirimi). AutoError: alasan auto kirim melewatinya.
	Draft     string `json:"draft,omitempty"`
	AutoError string `json:"auto_error,omitempty"`
	// WACheck: hasil cek nomor di WhatsApp: "" belum dicek, "ok" terdaftar,
	// "invalid" tidak terdaftar.
	WACheck     string `json:"wa_check,omitempty"`
	WACheckedAt int64  `json:"wa_checked_at,omitempty"`
	// TemplateName: hanya saat impor CSV (kolom template); diubah jadi Draft.
	TemplateName string `json:"-"`
}

const leadCols = `id, phone, name, category, address, source, status, notes, next_followup, last_inbound_at, last_outbound_at, wa_server, wa_session, draft, auto_error, wa_check, wa_checked_at`

func scanLead(r interface{ Scan(...any) error }) (*Lead, error) {
	var l Lead
	err := r.Scan(&l.ID, &l.Phone, &l.Name, &l.Category, &l.Address, &l.Source, &l.Status,
		&l.Notes, &l.NextFollowup, &l.LastInboundAt, &l.LastOutboundAt, &l.WAServer, &l.WASession, &l.Draft, &l.AutoError, &l.WACheck, &l.WACheckedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &l, err
}

type ImportResult struct {
	Inserted   int `json:"inserted"`
	Duplicates int `json:"duplicates"`
	// Updated: nomor yang sudah ada dan diisi label/pesan yang tadinya kosong.
	Updated int `json:"updated"`
}

// ImportLeads memasukkan leads baru. Nomor yang sudah ada tidak ditimpa, tapi
// label (kategori) yang kosong diisi, dan pesan auto kirim diisi kalau masih
// kosong dan leads itu masih calon leads.
func (s *Store) ImportLeads(ctx context.Context, leads []Lead) (ImportResult, error) {
	var res ImportResult
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	for _, l := range leads {
		// Kontak STOP tetap boleh diimpor, tapi tanpa pesan auto kirim.
		stopped, err := optedOut(ctx, tx, l.Phone)
		if err != nil {
			return res, err
		}
		reason := ""
		if stopped {
			l.Draft, reason = "", optOutReason
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO leads (phone, name, category, address, source, status, draft, auto_error, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 'belum_dichat', ?, ?, ?, ?) ON CONFLICT(phone) DO NOTHING`,
			l.Phone, l.Name, l.Category, l.Address, l.Source, l.Draft, reason, now, now)
		if err != nil {
			return res, err
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.Inserted++
			if id, err := r.LastInsertId(); err != nil {
				return res, err
			} else if err := adoptMessages(ctx, tx, id, l.Phone); err != nil {
				return res, err
			}
			continue
		}
		res.Duplicates++
		if l.Category == "" && l.Draft == "" {
			continue
		}
		r, err = tx.ExecContext(ctx, `UPDATE leads SET
			category = CASE WHEN category = '' THEN ? ELSE category END,
			draft = CASE WHEN draft = '' AND `+queueable+` THEN ? ELSE draft END,
			updated_at = ?
			WHERE phone = ? AND ((category = '' AND ? != '') OR (draft = '' AND ? != '' AND `+queueable+`))`,
			l.Category, l.Draft, now, l.Phone, l.Category, l.Draft)
		if err != nil {
			return res, err
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.Updated++
		}
	}
	return res, tx.Commit()
}

// adoptMessages menyambungkan pesan yang tercatat sebelum nomornya jadi leads.
// Leads itu berarti sudah pernah dichat, jadi tidak masuk antrian auto kirim.
func adoptMessages(ctx context.Context, tx *sql.Tx, leadID int64, phone string) error {
	r, err := tx.ExecContext(ctx, `UPDATE messages SET lead_id = ? WHERE lead_id IS NULL AND chat_id IN (?, ?)`,
		leadID, phone+"@c.us", phone+"@s.whatsapp.net")
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE leads SET draft = '',
		status = CASE WHEN EXISTS (SELECT 1 FROM messages WHERE lead_id = leads.id AND from_me = 0) THEN 'membalas' ELSE 'sudah_dichat' END,
		last_inbound_at  = COALESCE((SELECT MAX(ts) FROM messages WHERE lead_id = leads.id AND from_me = 0), 0),
		last_outbound_at = COALESCE((SELECT MAX(ts) FROM messages WHERE lead_id = leads.id AND from_me = 1), 0),
		wa_server  = (SELECT server  FROM messages WHERE lead_id = leads.id ORDER BY ts DESC, rowid DESC LIMIT 1),
		wa_session = (SELECT session FROM messages WHERE lead_id = leads.id ORDER BY ts DESC, rowid DESC LIMIT 1)
		WHERE id = ?`, leadID)
	return err
}

func (s *Store) GetLead(ctx context.Context, id int64) (*Lead, error) {
	return scanLead(s.db.QueryRowContext(ctx, `SELECT `+leadCols+` FROM leads WHERE id = ?`, id))
}

func (s *Store) GetLeadByPhone(ctx context.Context, phone string) (*Lead, error) {
	return scanLead(s.db.QueryRowContext(ctx, `SELECT `+leadCols+` FROM leads WHERE phone = ?`, phone))
}

// LeadUpdate: field nil = tidak diubah.
type LeadUpdate struct {
	Status       *string
	Notes        *string
	AppendNote   *string
	NextFollowup *string
	Name         *string
	// Category: label leads (orang tua, siswa, ...).
	Category *string
	// Account mengganti nomor WA yang memegang leads; [2]string{"",""} mengosongkan.
	Account *[2]string
	// Draft mengganti pesan auto kirim (kosong = hapus dari antrian).
	Draft *string
}

func (s *Store) UpdateLead(ctx context.Context, id int64, u LeadUpdate) (*Lead, error) {
	l, err := s.GetLead(ctx, id)
	if err != nil {
		return nil, err
	}
	before := l.Status
	if u.Status != nil {
		if !ValidStatus(*u.Status) {
			return nil, fmt.Errorf("status %q tidak dikenal; pilihan: %s", *u.Status, strings.Join(Statuses, ", "))
		}
		l.Status = *u.Status
	}
	if u.Notes != nil {
		l.Notes = *u.Notes
	}
	if u.AppendNote != nil && *u.AppendNote != "" {
		line := Day(time.Now()) + ": " + *u.AppendNote
		if l.Notes == "" {
			l.Notes = line
		} else {
			l.Notes += "\n" + line
		}
	}
	if u.NextFollowup != nil {
		if *u.NextFollowup != "" {
			if _, err := time.Parse("2006-01-02", *u.NextFollowup); err != nil {
				return nil, fmt.Errorf("tanggal follow up harus format YYYY-MM-DD")
			}
		}
		l.NextFollowup = *u.NextFollowup
	}
	if u.Name != nil {
		l.Name = *u.Name
	}
	if u.Category != nil {
		l.Category = strings.TrimSpace(*u.Category)
	}
	if u.Account != nil {
		l.WAServer, l.WASession = strings.TrimSpace(u.Account[0]), strings.TrimSpace(u.Account[1])
		if (l.WAServer == "") != (l.WASession == "") {
			return nil, errors.New("server dan sesi nomor WA harus diisi bersamaan (atau dikosongkan bersamaan)")
		}
	}
	if u.Draft != nil {
		d := strings.TrimSpace(*u.Draft)
		if d != "" && !l.Queueable() {
			return nil, errors.New("pesan auto kirim hanya untuk calon leads (status belum_dichat) yang belum pernah dikirimi")
		}
		stopped, err := optedOut(ctx, s.db, l.Phone)
		if err != nil {
			return nil, err
		}
		if stopped && d != "" {
			return nil, errors.New("kontak ini pernah membalas STOP, jadi pesan auto kirim tidak bisa dipasang")
		}
		l.Draft, l.AutoError = d, ""
		if stopped {
			l.AutoError = optOutReason
		}
	}
	now := time.Now()
	_, err = s.db.ExecContext(ctx, `UPDATE leads SET status=?, notes=?, next_followup=?, name=?, category=?, wa_server=?, wa_session=?, draft=?, auto_error=?, updated_at=? WHERE id=?`,
		l.Status, l.Notes, l.NextFollowup, l.Name, l.Category, l.WAServer, l.WASession, l.Draft, l.AutoError, now.Unix(), id)
	if err == nil && l.Status != before {
		// Dicatat untuk statistik harian; gagal mencatat tidak membatalkan perubahan.
		_ = s.LogEvent(ctx, Event{Kind: EventStatus, OK: true, LeadID: id,
			Server: l.WAServer, Session: l.WASession, Detail: before + ">" + l.Status}, now)
	}
	return l, err
}

// Account memilih nomor WA untuk filter. Session "-" = leads yang belum
// dipegang nomor mana pun. Server kosong = sesi itu di server mana saja.
type Account struct{ Server, Session string }

func (a Account) where(where []string, args []any) ([]string, []any) {
	switch {
	case a.Session == "-":
		where = append(where, "wa_session = ''")
	case a.Session != "":
		where = append(where, "wa_session = ?")
		args = append(args, a.Session)
		if a.Server != "" {
			where = append(where, "wa_server = ?")
			args = append(args, a.Server)
		}
	}
	return where, args
}

// ListFollowups: leads dengan jadwal follow up <= tanggal (YYYY-MM-DD),
// kecuali yang sudah deal atau tidak minat.
func (s *Store) ListFollowups(ctx context.Context, until string, acc Account, limit int) ([]Lead, error) {
	where, args := acc.where([]string{"next_followup != ''", "next_followup <= ?", "status NOT IN ('deal','tidak_minat')"}, []any{until})
	args = append(args, limit)
	return s.queryLeads(ctx, `SELECT `+leadCols+` FROM leads WHERE `+strings.Join(where, " AND ")+
		` ORDER BY next_followup, id LIMIT ?`, args...)
}

// ListLeads dengan filter status, kata kunci nama/nomor, dan nomor WA.
// LeadFilter: kosong = tidak difilter.
type LeadFilter struct {
	Status  string
	Q       string // potongan nama/nomor
	Account Account
	// WACheck: "ok" terdaftar di WA, "invalid" tidak terdaftar, "none" belum dicek.
	WACheck string
	// Label (kategori), tanpa beda huruf besar/kecil. "-" = belum berlabel.
	Label string
	// HasDraft: true = sudah dipasangi pesan auto kirim, false = belum.
	HasDraft *bool
}

func (f LeadFilter) where() ([]string, []any) {
	where, args := []string{"1=1"}, []any{}
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	switch f.WACheck {
	case "ok", "invalid":
		where = append(where, "wa_check = ?")
		args = append(args, f.WACheck)
	case "none":
		where = append(where, "wa_check = ''")
	}
	switch l := strings.TrimSpace(f.Label); l {
	case "":
	case "-":
		where = append(where, "category = ''")
	default:
		where = append(where, "category = ? COLLATE NOCASE")
		args = append(args, l)
	}
	if f.HasDraft != nil {
		if *f.HasDraft {
			where = append(where, "draft != ''")
		} else {
			where = append(where, "draft = ''")
		}
	}
	if f.Q != "" {
		where = append(where, "(name LIKE ? OR phone LIKE ?)")
		args = append(args, "%"+f.Q+"%", "%"+f.Q+"%")
	}
	return f.Account.where(where, args)
}

// CountLeads: jumlah leads yang cocok dengan filter.
func (s *Store) CountLeads(ctx context.Context, f LeadFilter) (int, error) {
	where, args := f.where()
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM leads WHERE `+strings.Join(where, " AND "), args...).Scan(&n)
	return n, err
}

func (s *Store) ListLeads(ctx context.Context, f LeadFilter, limit int) ([]Lead, error) {
	return s.ListLeadsPage(ctx, f, limit, 0)
}

// ListLeadsPage: seperti ListLeads, mulai dari baris ke-offset.
func (s *Store) ListLeadsPage(ctx context.Context, f LeadFilter, limit, offset int) ([]Lead, error) {
	where, args := f.where()
	args = append(args, limit, offset)
	return s.queryLeads(ctx, `SELECT `+leadCols+` FROM leads WHERE `+strings.Join(where, " AND ")+
		` ORDER BY updated_at DESC, id DESC LIMIT ? OFFSET ?`, args...)
}

// CountByStatus: jumlah leads per status (semua status selalu ada, minimal 0).
func (s *Store) CountByStatus(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	for _, st := range Statuses {
		out[st] = 0
	}
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM leads GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

// AccountCount: jumlah leads yang dipegang satu nomor WA (server/sesi kosong = belum dipegang).
type AccountCount struct {
	Server  string `json:"wa_server"`
	Session string `json:"wa_session"`
	Total   int    `json:"total"`
	Replied int    `json:"membalas"`
}

func (s *Store) CountByAccount(ctx context.Context) ([]AccountCount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT wa_server, wa_session, COUNT(*), SUM(status = 'membalas')
		FROM leads GROUP BY wa_server, wa_session ORDER BY wa_server, wa_session`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AccountCount{}
	for rows.Next() {
		var c AccountCount
		if err := rows.Scan(&c.Server, &c.Session, &c.Total, &c.Replied); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) queryLeads(ctx context.Context, q string, args ...any) ([]Lead, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Lead{}
	for rows.Next() {
		l, err := scanLead(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// ---- Pesan ----

// setAccount: nomor WA leads ikut pesan ini, kecuali pesannya lebih lama dari
// pesan terakhir yang sudah tercatat (webhook bisa datang tidak berurutan).
// Argumen: ts, server, ts, session. SQLite memakai nilai baris lama di SET.
const setAccount = `wa_server = CASE WHEN ? >= MAX(last_inbound_at, last_outbound_at) THEN ? ELSE wa_server END,
	wa_session = CASE WHEN ? >= MAX(last_inbound_at, last_outbound_at) THEN ? ELSE wa_session END`

type Message struct {
	Server  string `json:"server"`
	Session string `json:"session"`
	ChatID  string `json:"chat_id"`
	FromMe  bool   `json:"from_me"`
	Body    string `json:"body"`
	TS      int64  `json:"ts"`
	// File: lampiran yang kita kirim lewat sistem ini.
	File *Attachment `json:"file,omitempty"`
	// Key: bagian unik ID pesan WAHA, untuk membuang pesan dobel.
	Key string `json:"-"`
	// Source: asal pesan keluar (lihat SourceManualCS dst.). Saat mencatat, ini
	// petunjuk dari pemanggil; catatan kiriman sendiri tetap menang.
	Source string `json:"message_source,omitempty"`
	// Media: jenis lampirannya (waha.Attach*), kosong = tidak ada atau tidak tercatat.
	// Quote: potongan pesan yang dikutip.
	Media string `json:"media,omitempty"`
	Quote string `json:"quote,omitempty"`
}

// RecordMessage menyimpan pesan dari webhook dan memperbarui leads yang
// nomornya cocok. Nomor baru yang mengirim pesan dibuat sebagai leads baru.
// Mengembalikan leads terkait (nil kalau nomor tidak terbaca, misalnya grup).
// Pesan yang sudah tercatat di leads-nya tidak mengubah apa pun, supaya
// membaca ulang riwayat tidak menimpa status yang diatur orang.
func (s *Store) RecordMessage(ctx context.Context, wahaID, phone string, m Message) (*Lead, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	key := waha.MessageKey(wahaID)
	var known, upgraded bool
	var oldID string
	var oldLead sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT id, lead_id FROM messages
		WHERE server = ? AND session = ? AND msg_key = ? AND from_me = ?
		ORDER BY lead_id IS NULL LIMIT 1`, m.Server, m.Session, key, m.FromMe).Scan(&oldID, &oldLead)
	if err == nil {
		known = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	m.Key = key
	if !m.FromMe {
		m.Source = ""
	} else if m.Source, err = classify(ctx, tx, phone, m); err != nil {
		return nil, err
	}
	if known && m.Source != "" && m.Source != SourceUnknown {
		// Tadinya tercatat dari riwayat, yang tidak menyebut pengirimnya.
		if r, err := tx.ExecContext(ctx, `UPDATE messages SET message_source = ? WHERE id = ? AND message_source IN ('', 'unknown')`, m.Source, oldID); err != nil {
			return nil, err
		} else if n, _ := r.RowsAffected(); n > 0 {
			upgraded = true
		}
	}

	if known && (m.Media != "" || m.Quote != "") {
		// Dicatat versi lama, tanpa jenis lampiran dan kutipan.
		if r, err := tx.ExecContext(ctx, `UPDATE messages SET media = CASE WHEN media = '' THEN ? ELSE media END, quote = CASE WHEN quote = '' THEN ? ELSE quote END
			WHERE id = ? AND ((media = '' AND ? != '') OR (quote = '' AND ? != ''))`, m.Media, m.Quote, oldID, m.Media, m.Quote); err != nil {
			return nil, err
		} else if n, _ := r.RowsAffected(); n > 0 {
			upgraded = true
		}
	}

	var leadID sql.NullInt64
	if phone != "" {
		switch {
		case m.FromMe:
		case IsOptOut(m.Body):
			if err := recordOptOut(ctx, tx, phone, m.Body, m.TS); err != nil {
				return nil, err
			}
		case MaybeOptOut(m.Body) && (!known || !oldLead.Valid): // riwayat yang dibaca ulang tidak menahan lagi
			if err := holdOptOut(ctx, tx, phone, m.Body, m.TS); err != nil {
				return nil, err
			}
		}
		var id int64
		var status string
		err := tx.QueryRowContext(ctx, `SELECT id, status FROM leads WHERE phone = ?`, phone).Scan(&id, &status)
		now := time.Now().Unix()
		switch {
		case errors.Is(err, sql.ErrNoRows) && !m.FromMe:
			r, err := tx.ExecContext(ctx, `INSERT INTO leads (phone, source, status, created_at, updated_at)
				VALUES (?, 'whatsapp_masuk', 'membalas', ?, ?)`, phone, now, now)
			if err != nil {
				return nil, err
			}
			id, _ = r.LastInsertId()
			leadID = sql.NullInt64{Int64: id, Valid: true}
		case errors.Is(err, sql.ErrNoRows):
			// pesan keluar ke nomor yang bukan leads: tidak dicatat sebagai leads
		case err != nil:
			return nil, err
		default:
			leadID = sql.NullInt64{Int64: id, Valid: true}
		}
		if known && leadID.Valid && oldLead == leadID {
			if upgraded {
				if err := tx.Commit(); err != nil {
					return nil, err
				}
			}
			tx.Rollback() // hanya ada satu koneksi database
			return s.GetLead(ctx, leadID.Int64)
		}
		if leadID.Valid {
			if m.FromMe {
				_, err = tx.ExecContext(ctx, `UPDATE leads SET `+setAccount+`, last_outbound_at = MAX(last_outbound_at, ?),
					status = CASE WHEN status = 'belum_dichat' THEN 'sudah_dichat' ELSE status END,
					updated_at = ? WHERE id = ?`, m.TS, m.Server, m.TS, m.Session, m.TS, now, leadID.Int64)
			} else {
				_, err = tx.ExecContext(ctx, `UPDATE leads SET `+setAccount+`, last_inbound_at = MAX(last_inbound_at, ?),
					status = CASE WHEN status IN ('belum_dichat','sudah_dichat') THEN 'membalas' ELSE status END,
					updated_at = ? WHERE id = ?`, m.TS, m.Server, m.TS, m.Session, m.TS, now, leadID.Int64)
			}
			if err != nil {
				return nil, err
			}
		}
	}

	switch {
	case known && !oldLead.Valid:
		// Tercatat sebelum nomornya dikenal: sambungkan, jangan disimpan dua kali.
		_, err = tx.ExecContext(ctx, `UPDATE messages SET lead_id = ? WHERE id = ?`, leadID, oldID)
	case known && !leadID.Valid:
		// Nomornya kali ini tidak terbaca, tapi pesannya sudah ada di leads-nya.
	default:
		_, err = tx.ExecContext(ctx, `INSERT INTO messages (id, lead_id, server, session, chat_id, from_me, body, ts, msg_key, message_source, media, quote)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`,
			m.Server+"|"+m.Session+"|"+wahaID, leadID, m.Server, m.Session, m.ChatID, m.FromMe, m.Body, m.TS, key, m.Source, m.Media, m.Quote)
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if !leadID.Valid {
		return nil, nil
	}
	return s.GetLead(ctx, leadID.Int64)
}

// LeadMessages: pesan terakhir sebuah leads, urut lama ke baru.
func (s *Store) LeadMessages(ctx context.Context, leadID int64, limit int) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, server, session, chat_id, from_me, body, ts, message_source, media, quote FROM
		(SELECT * FROM messages WHERE lead_id = ? ORDER BY ts DESC LIMIT ?) ORDER BY ts`, leadID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	var keys []string
	for rows.Next() {
		var (
			m  Message
			id string
		)
		if err := rows.Scan(&id, &m.Server, &m.Session, &m.ChatID, &m.FromMe, &m.Body, &m.TS, &m.Source, &m.Media, &m.Quote); err != nil {
			return nil, err
		}
		// id = "server|session|idWAHA"
		m.Key = waha.MessageKey(strings.TrimPrefix(id, m.Server+"|"+m.Session+"|"))
		out = append(out, m)
		keys = append(keys, m.Key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // hanya ada satu koneksi database
	for i, m := range out {
		if !m.FromMe {
			continue
		}
		att, err := s.AttachmentsByKey(ctx, m.Server, m.Session, []string{keys[i]})
		if err != nil {
			return nil, err
		}
		out[i].File = att[keys[i]]
	}
	return out, nil
}

// ---- Jeda kirim ----

func (s *Store) RecordSend(ctx context.Context, server, session, chatID string, cold bool, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sends (server, session, chat_id, cold, ts) VALUES (?, ?, ?, ?, ?)`,
		server, session, chatID, cold, at.Unix())
	return err
}

// LastColdSend: waktu terakhir satu nomor memakai jatah jeda, yaitu kirim ke
// kontak dingin atau kiriman auto kirim.
func (s *Store) LastColdSend(ctx context.Context, server, session string) (time.Time, error) {
	var ts sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT MAX(ts) FROM sends WHERE server=? AND session=? AND cold=1`,
		server, session).Scan(&ts)
	if err != nil || !ts.Valid {
		return time.Time{}, err
	}
	return time.Unix(ts.Int64, 0), nil
}

// ---- Server WAHA ----

// ServerRow adalah baris tabel servers. APIKeyEnc sudah terenkripsi.
type ServerRow struct {
	Name      string
	URL       string
	APIKeyEnc string
	CreatedAt int64
}

var ErrExists = errors.New("sudah ada")

func (s *Store) ListServers(ctx context.Context) ([]ServerRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, url, api_key_enc, created_at FROM servers ORDER BY created_at, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ServerRow{}
	for rows.Next() {
		var r ServerRow
		if err := rows.Scan(&r.Name, &r.URL, &r.APIKeyEnc, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) InsertServer(ctx context.Context, r ServerRow) error {
	now := time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `INSERT INTO servers (name, url, api_key_enc, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT(name) DO NOTHING`, r.Name, r.URL, r.APIKeyEnc, now, now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrExists
	}
	return nil
}

// UpdateServer mengganti alamat dan/atau API key. apiKeyEnc nil = API key tidak diubah.
func (s *Store) UpdateServer(ctx context.Context, name, url string, apiKeyEnc *string) error {
	var res sql.Result
	var err error
	if apiKeyEnc == nil {
		res, err = s.db.ExecContext(ctx, `UPDATE servers SET url=?, updated_at=? WHERE name=?`, url, time.Now().Unix(), name)
	} else {
		res, err = s.db.ExecContext(ctx, `UPDATE servers SET url=?, api_key_enc=?, updated_at=? WHERE name=?`,
			url, *apiKeyEnc, time.Now().Unix(), name)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteServer(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM servers WHERE name=?`, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- Login admin ----

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (s *Store) CreateAdminSession(ctx context.Context, ttl time.Duration) (string, time.Time, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, err
	}
	tok := hex.EncodeToString(b)
	exp := time.Now().Add(ttl)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM admin_sessions WHERE expires_at < ?`, time.Now().Unix())
	_, err := s.db.ExecContext(ctx, `INSERT INTO admin_sessions (token_hash, expires_at) VALUES (?, ?)`,
		hashToken(tok), exp.Unix())
	return tok, exp, err
}

func (s *Store) ValidAdminSession(ctx context.Context, tok string) bool {
	if tok == "" {
		return false
	}
	var exp int64
	err := s.db.QueryRowContext(ctx, `SELECT expires_at FROM admin_sessions WHERE token_hash = ?`, hashToken(tok)).Scan(&exp)
	return err == nil && exp > time.Now().Unix()
}

func (s *Store) DeleteAdminSession(ctx context.Context, tok string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM admin_sessions WHERE token_hash = ?`, hashToken(tok))
	return err
}

// LabelCount: jumlah leads per label; label "" = belum berlabel.
type LabelCount struct {
	Label string `json:"label"`
	Total int    `json:"total"`
}

// CountByLabel: semua label yang dipakai, terbanyak dulu.
func (s *Store) CountByLabel(ctx context.Context) ([]LabelCount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT category, COUNT(*) FROM leads GROUP BY category COLLATE NOCASE ORDER BY COUNT(*) DESC, category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LabelCount{}
	for rows.Next() {
		var c LabelCount
		if err := rows.Scan(&c.Label, &c.Total); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
