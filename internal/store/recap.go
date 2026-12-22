package store

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"time"
)

// stopRe: balasan yang diawali "STOP" (boleh didahului emoji/tanda baca).
var stopRe = regexp.MustCompile(`(?i)^[^\pL\pN]*stop\b`)

// IsStop: kontak minta berhenti dihubungi.
func IsStop(body string) bool { return stopRe.MatchString(body) }

// OpenLead: leads yang masih terbuka beserta pesan terakhirnya.
type OpenLead struct {
	Lead
	LastBody   string
	LastFromMe bool
}

// OpenLeads: leads yang sudah membalas atau minat, ditambah yang follow up-nya
// sudah jatuh tempo (<= today). Yang deal, tidak minat, atau pernah membalas
// STOP tidak ikut. Urut dari yang paling lama tidak ada pesan.
func (s *Store) OpenLeads(ctx context.Context, today string) ([]OpenLead, error) {
	stopped, err := s.stoppedLeads(ctx)
	if err != nil {
		return nil, err
	}
	leads, err := s.queryLeads(ctx, `SELECT `+leadCols+` FROM leads
		WHERE status IN ('membalas','minat')
		   OR (next_followup != '' AND next_followup <= ? AND status NOT IN ('deal','tidak_minat'))
		ORDER BY MAX(last_inbound_at, last_outbound_at), id`, today)
	if err != nil {
		return nil, err
	}
	out := make([]OpenLead, 0, len(leads))
	for _, l := range leads {
		if stopped[l.ID] {
			continue
		}
		o := OpenLead{Lead: l}
		err := s.db.QueryRowContext(ctx, `SELECT body, from_me FROM messages WHERE lead_id = ?
			ORDER BY ts DESC, rowid DESC LIMIT 1`, l.ID).Scan(&o.LastBody, &o.LastFromMe)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

func (s *Store) stoppedLeads(ctx context.Context) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT lead_id, body FROM messages
		WHERE from_me = 0 AND lead_id IS NOT NULL AND body LIKE '%stop%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var body string
		if err := rows.Scan(&id, &body); err != nil {
			return nil, err
		}
		if IsStop(body) {
			out[id] = true
		}
	}
	return out, rows.Err()
}

// StopCounts: jumlah kontak yang membalas STOP per nomor pada satu hari WIB,
// dan total kontak uniknya (satu kontak bisa STOP ke dua nomor).
func (s *Store) StopCounts(ctx context.Context, day string) (map[Account]int, int, error) {
	from, to, err := dayRange(day)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT server, session, chat_id, body FROM messages
		WHERE from_me = 0 AND ts >= ? AND ts < ? AND body LIKE '%stop%'`, from, to)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out, seen, all := map[Account]int{}, map[string]bool{}, map[string]bool{}
	for rows.Next() {
		var a Account
		var chat, body string
		if err := rows.Scan(&a.Server, &a.Session, &chat, &body); err != nil {
			return nil, 0, err
		}
		k := a.Server + "|" + a.Session + "|" + chat
		if IsStop(body) && !seen[k] {
			seen[k], all[chat] = true, true
			out[a]++
		}
	}
	return out, len(all), rows.Err()
}

// RecapLog: satu percobaan kirim rekap ke grup.
type RecapLog struct {
	ID      int64  `json:"id"`
	TS      int64  `json:"-"`
	At      string `json:"at"`
	Slot    string `json:"slot"` // jam WIB yang direkap, "2006-01-02 15"
	Server  string `json:"server,omitempty"`
	Session string `json:"session,omitempty"`
	ChatID  string `json:"chat_id"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Text    string `json:"text,omitempty"`
}

func (s *Store) LogRecap(ctx context.Context, l RecapLog, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO recap_log (ts, slot, server, session, chat_id, ok, error, body)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, at.Unix(), l.Slot, l.Server, l.Session, l.ChatID, l.OK, l.Error, l.Text)
	return err
}

// RecapHistory: log terbaru dulu. Session kosong = semua nomor; day kosong =
// semua tanggal (WIB). withText=false membuang isi pesannya.
func (s *Store) RecapHistory(ctx context.Context, session, day string, limit int, withText bool) ([]RecapLog, error) {
	where, args := []string{"1=1"}, []any{}
	if session != "" {
		where = append(where, "session = ?")
		args = append(args, session)
	}
	if day != "" {
		where = append(where, "slot LIKE ?")
		args = append(args, day+" %")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, ts, slot, server, session, chat_id, ok, error, body FROM recap_log
		WHERE `+strings.Join(where, " AND ")+` ORDER BY id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecapLog{}
	for rows.Next() {
		var l RecapLog
		if err := rows.Scan(&l.ID, &l.TS, &l.Slot, &l.Server, &l.Session, &l.ChatID, &l.OK, &l.Error, &l.Text); err != nil {
			return nil, err
		}
		l.At = time.Unix(l.TS, 0).In(WIB).Format(time.RFC3339)
		if !withText {
			l.Text = ""
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
