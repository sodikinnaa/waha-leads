package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ---- Template pesan ----

type Template struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Body string `json:"body"`
}

func (s *Store) ListTemplates(ctx context.Context) ([]Template, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, body FROM templates ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Template{}
	for rows.Next() {
		var t Template
		if err := rows.Scan(&t.ID, &t.Name, &t.Body); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTemplate(ctx context.Context, id int64) (*Template, error) {
	var t Template
	err := s.db.QueryRowContext(ctx, `SELECT id, name, body FROM templates WHERE id = ?`, id).Scan(&t.ID, &t.Name, &t.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &t, err
}

// SaveTemplate membuat (ID 0) atau mengubah template.
func (s *Store) SaveTemplate(ctx context.Context, t Template) (*Template, error) {
	t.Name, t.Body = strings.TrimSpace(t.Name), strings.TrimSpace(t.Body)
	if t.Name == "" || t.Body == "" {
		return nil, errors.New("nama dan isi template wajib diisi")
	}
	if len(t.Body) > 4000 {
		return nil, errors.New("isi template terlalu panjang (maks 4000 karakter)")
	}
	now := time.Now().Unix()
	var err error
	if t.ID == 0 {
		var r sql.Result
		r, err = s.db.ExecContext(ctx, `INSERT INTO templates (name, body, created_at, updated_at) VALUES (?, ?, ?, ?)`, t.Name, t.Body, now, now)
		if err == nil {
			t.ID, _ = r.LastInsertId()
		}
	} else {
		var r sql.Result
		r, err = s.db.ExecContext(ctx, `UPDATE templates SET name=?, body=?, updated_at=? WHERE id=?`, t.Name, t.Body, now, t.ID)
		if err == nil {
			if n, _ := r.RowsAffected(); n == 0 {
				return nil, ErrNotFound
			}
		}
	}
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return nil, errors.New("nama template sudah dipakai")
	}
	return &t, err
}

func (s *Store) DeleteTemplate(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM templates WHERE id = ?`, id)
	return err
}

// ---- Antrian auto kirim ----

// Calon leads yang belum pernah dikirimi/membalas: hanya ini yang boleh punya
// draft dan diambil auto kirim.
const queueable = `status = 'belum_dichat' AND last_outbound_at = 0 AND last_inbound_at = 0`

// Antrian auto kirim: calon leads dengan draft, belum ditandai gagal, dan
// nomornya tidak diketahui tidak terdaftar di WhatsApp.
const queued = queueable + ` AND draft != '' AND auto_error = '' AND wa_check != 'invalid'`

func (l *Lead) Queueable() bool {
	return l.Status == "belum_dichat" && l.LastOutboundAt == 0 && l.LastInboundAt == 0
}

// DraftTarget memilih leads yang diisi draft: IDs, atau (kalau kosong) semua
// calon leads yang cocok dengan filter nomor. OnlyEmpty = jangan timpa draft
// yang sudah ada.
type DraftTarget struct {
	IDs       []int64
	Account   Account
	OnlyEmpty bool
	// Label: hanya leads berlabel ini ("-" = belum berlabel).
	Label string
	// WACheck: hanya leads dengan status cek nomor ini.
	// "ok" terdaftar, "invalid" tidak terdaftar, "none" belum dicek.
	WACheck string
}

// ErrWACheck: nilai status cek nomor tidak dikenal.
var ErrWACheck = errors.New("status cek nomor harus ok, invalid, atau none")

// waCheckCond menerjemahkan WACheck jadi potongan SQL.
func (t DraftTarget) waCheckCond() (string, []any, error) {
	switch c := strings.TrimSpace(t.WACheck); c {
	case "":
		return "", nil, nil
	case "none":
		return "wa_check = ''", nil, nil
	case "ok", "invalid":
		return "wa_check = ?", []any{c}, nil
	default:
		return "", nil, ErrWACheck
	}
}

// QueueCandidates: leads yang akan diisi draft (dengan data untuk isian template).
func (s *Store) QueueCandidates(ctx context.Context, t DraftTarget) ([]Lead, error) {
	where, args := t.Account.where([]string{queueable}, nil)
	cond, cargs, err := t.waCheckCond()
	if err != nil {
		return nil, err
	}
	if cond != "" {
		where = append(where, cond)
		args = append(args, cargs...)
	}
	switch l := strings.TrimSpace(t.Label); l {
	case "":
	case "-":
		where = append(where, "category = ''")
	default:
		where = append(where, "category = ? COLLATE NOCASE")
		args = append(args, l)
	}
	if t.OnlyEmpty {
		where = append(where, "draft = ''")
	}
	if len(t.IDs) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(t.IDs)), ",")
		where = append(where, "id IN ("+ph+")")
		for _, id := range t.IDs {
			args = append(args, id)
		}
	}
	return s.queryLeads(ctx, `SELECT `+leadCols+` FROM leads WHERE `+strings.Join(where, " AND ")+` ORDER BY id LIMIT 5000`, args...)
}

// SetDrafts menyimpan draft per leads (id → teks) dalam satu transaksi.
// Leads yang sudah bukan calon leads dilewati.
func (s *Store) SetDrafts(ctx context.Context, drafts map[int64]string) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n, now := 0, time.Now().Unix()
	for id, d := range drafts {
		r, err := tx.ExecContext(ctx, `UPDATE leads SET draft=?, auto_error='', updated_at=? WHERE id=? AND `+queueable, d, now, id)
		if err != nil {
			return 0, err
		}
		c, _ := r.RowsAffected()
		n += int(c)
	}
	return n, tx.Commit()
}

// NextQueued: leads antrian berikutnya untuk satu nomor: yang belum dipegang
// nomor mana pun, atau sudah dipegang nomor ini. skip = sudah dicoba di putaran ini.
func (s *Store) NextQueued(ctx context.Context, server, session string, skip []int64) (*Lead, error) {
	q := `SELECT ` + leadCols + ` FROM leads WHERE ` + queued + `
		AND (wa_session = '' OR (wa_server = ? AND wa_session = ?))`
	args := []any{server, session}
	for _, id := range skip {
		q += ` AND id != ?`
		args = append(args, id)
	}
	return scanLead(s.db.QueryRowContext(ctx, q+` ORDER BY id LIMIT 1`, args...))
}

// CountQueued: jumlah leads di antrian auto kirim.
func (s *Store) CountQueued(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM leads WHERE `+queued).Scan(&n)
	return n, err
}

// SetAutoError menandai leads supaya dilewati auto kirim (mis. nomor tidak ada di WA).
func (s *Store) SetAutoError(ctx context.Context, id int64, msg string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE leads SET auto_error=?, updated_at=? WHERE id=?`, msg, time.Now().Unix(), id)
	return err
}

// MarkAutoSent: leads terkirim lewat auto kirim. Status jadi sudah_dichat,
// dipegang nomor pengirim, draft dikosongkan, dan dicatat di catatan.
func (s *Store) MarkAutoSent(ctx context.Context, id int64, server, session string, at time.Time) error {
	line := Day(at) + ": Auto kirim dari " + session + "."
	_, err := s.db.ExecContext(ctx, `UPDATE leads SET
		status = CASE WHEN status = 'belum_dichat' THEN 'sudah_dichat' ELSE status END,
		wa_server = ?, wa_session = ?, draft = '',
		last_outbound_at = MAX(last_outbound_at, ?),
		notes = CASE WHEN notes = '' THEN ? ELSE notes || char(10) || ? END,
		updated_at = ? WHERE id = ?`, server, session, at.Unix(), line, line, at.Unix(), id)
	return err
}

// ---- Pengaturan (key → JSON) ----

func (s *Store) GetSetting(ctx context.Context, key string, v any) (bool, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

func (s *Store) SetSetting(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, string(b))
	return err
}

// ---- Cek nomor WhatsApp ----

// SetWACheck menyimpan hasil cek nomor ("ok" / "invalid") ke leads bernomor
// itu. Hasil "ok" juga menghapus tanda auto kirim "tidak terdaftar" yang lama
// supaya leads kembali mengantre; tanda dengan alasan lain dibiarkan.
func (s *Store) SetWACheck(ctx context.Context, phone, state string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE leads SET wa_check=?, wa_checked_at=?,
		auto_error = CASE WHEN ? = 'ok' AND auto_error LIKE '%tidak terdaftar di WhatsApp%' THEN '' ELSE auto_error END
		WHERE phone=?`, state, at.Unix(), state, phone)
	return err
}

// LeadsToCheck: leads untuk dicek nomornya. IDs kosong = leads yang belum
// pernah dicek (opsional per status/nomor), paling lama dulu.
func (s *Store) LeadsToCheck(ctx context.Context, ids []int64, status string, acc Account, limit int) ([]Lead, error) {
	var where []string
	var args []any
	if len(ids) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		where = append(where, "id IN ("+ph+")")
		for _, id := range ids {
			args = append(args, id)
		}
	} else {
		where = append(where, "wa_check = ''")
		if status != "" {
			where = append(where, "status = ?")
			args = append(args, status)
		}
		where, args = acc.where(where, args)
	}
	args = append(args, limit)
	return s.queryLeads(ctx, `SELECT `+leadCols+` FROM leads WHERE `+strings.Join(where, " AND ")+` ORDER BY id LIMIT ?`, args...)
}

// CountUnchecked: jumlah leads yang nomornya belum pernah dicek.
func (s *Store) CountUnchecked(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM leads WHERE wa_check = ''`).Scan(&n)
	return n, err
}

// AssignAccount memindahkan banyak leads ke satu nomor WA sekaligus; acc
// kosong melepaskan kepemilikannya supaya rotator bebas memilih nomor.
//
// Hanya leads yang belum pernah berkirim pesan yang dipindah. Untuk leads yang
// sudah ada percakapannya, nomor pemegang adalah catatan siapa yang benar-benar
// mengirim, bukan pilihan: menimpanya akan membuat riwayat pesan dan kolom
// nomor saling bertentangan. Mengembalikan jumlah yang benar-benar berubah.
func (s *Store) AssignAccount(ctx context.Context, ids []int64, acc Account) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if (acc.Server == "") != (acc.Session == "") {
		return 0, errors.New("server dan sesi nomor WA harus diisi bersamaan (atau dikosongkan bersamaan)")
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := []any{acc.Server, acc.Session, time.Now().Unix()}
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE leads SET wa_server = ?, wa_session = ?, updated_at = ?
		WHERE id IN (`+ph+`) AND last_inbound_at = 0 AND last_outbound_at = 0`, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
