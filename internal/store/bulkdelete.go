package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Hapus leads menurut filter (tool MCP delete_leads dan dashboard). Yang
// dilindungi tidak pernah ikut terhapus, apa pun filternya.

// Alasan sebuah leads dilindungi dari hapus menurut filter.
const (
	KeepValid     = "nomor_valid"
	KeepStop      = "stop"
	KeepChat      = "ada_percakapan"
	KeepUnchecked = "nomor_belum_dicek"
)

// MaxLeadDelete: paling banyak leads per sekali hapus.
const MaxLeadDelete = 1000

// LeadDelete: sasaran hapus. IDs dan Filter digabung dengan DAN.
type LeadDelete struct {
	IDs    []int64
	Filter LeadFilter
}

// LeadDeletePlan: yang akan dihapus dan yang dilindungi.
type LeadDeletePlan struct {
	Matched int            // cocok dengan sasaran, termasuk yang dilindungi
	Total   int            // boleh dihapus; bisa lebih banyak dari Leads
	Leads   []Lead         // paling banyak MaxLeadDelete, urut ID
	Kept    map[string]int // alasan → jumlah
}

// keepReason: alasan leads dilindungi, "" = boleh dihapus. Nomor yang belum
// dicek hanya boleh kalau diminta khusus (wa_check none).
func (t LeadDelete) keepReason() string {
	unchecked := `WHEN wa_check != 'invalid' THEN '` + KeepUnchecked + `'`
	if t.Filter.WACheck == "none" {
		unchecked = ""
	}
	return `CASE
		WHEN wa_check = 'ok' THEN '` + KeepValid + `'
		WHEN NOT (` + notOptedOut + `) THEN '` + KeepStop + `'
		WHEN last_inbound_at > 0 OR last_outbound_at > 0
			OR id IN (SELECT lead_id FROM messages WHERE lead_id IS NOT NULL)
			OR phone || '@c.us' IN (SELECT chat_id FROM messages)
			OR phone || '@s.whatsapp.net' IN (SELECT chat_id FROM messages)
			OR id IN (SELECT lead_id FROM auto_replies WHERE lead_id IS NOT NULL)
			OR phone IN (SELECT contact FROM auto_replies) THEN '` + KeepChat + `'
		` + unchecked + ` ELSE '' END`
}

func (t LeadDelete) where() (string, []any) {
	where, args := t.Filter.where()
	if len(t.IDs) > 0 {
		where = append(where, "id IN ("+strings.TrimSuffix(strings.Repeat("?,", len(t.IDs)), ",")+")")
		for _, id := range t.IDs {
			args = append(args, id)
		}
	}
	return strings.Join(where, " AND "), args
}

// PlanLeadDelete membaca sasaran tanpa menghapus apa pun.
func (s *Store) PlanLeadDelete(ctx context.Context, t LeadDelete) (*LeadDeletePlan, error) {
	where, args := t.where()
	out := &LeadDeletePlan{Kept: map[string]int{}}
	rows, err := s.db.QueryContext(ctx, `SELECT `+t.keepReason()+` AS keep, COUNT(*) FROM leads WHERE `+where+` GROUP BY keep`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var why string
		var n int
		if err := rows.Scan(&why, &n); err != nil {
			return nil, err
		}
		out.Matched += n
		if why == "" {
			out.Total = n
		} else {
			out.Kept[why] = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // satu koneksi: tutup sebelum query berikutnya
	out.Leads, err = s.queryLeads(ctx, `SELECT `+leadCols+` FROM leads WHERE `+where+` AND `+t.keepReason()+` = '' ORDER BY id LIMIT ?`,
		append(args, MaxLeadDelete)...)
	return out, err
}

// DeletePlannedLeads menghapus leads di t.IDs yang masih memenuhi sasaran dan
// tidak dilindungi, dan mencatatnya di audit log dalam transaksi yang sama.
// describe menyusun rincian audit dari ID yang benar-benar dihapus.
func (s *Store) DeletePlannedLeads(ctx context.Context, t LeadDelete, e AuditEntry, describe func(ids []int64) string, at time.Time) ([]int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	where, args := t.where()
	ids, err := queryIDs(ctx, tx, `SELECT id FROM leads WHERE `+where+` AND `+t.keepReason()+` = '' ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	if _, err := deleteLeads(ctx, tx, ids); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log (ts, actor, action, target, ok, detail) VALUES (?, ?, ?, ?, 1, ?)`,
		at.Unix(), e.Actor, e.Action, e.Target, describe(ids)); err != nil {
		return nil, err
	}
	return ids, tx.Commit()
}

func queryIDs(ctx context.Context, tx *sql.Tx, q string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
