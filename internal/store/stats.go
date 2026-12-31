package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

// WIB: semua statistik harian dihitung dalam waktu Indonesia Barat, karena
// "hari ini" bagi pemilik adalah hari WIB, bukan UTC.
var WIB = time.FixedZone("WIB", 7*3600)

// wibOffset dipakai di SQL: unix + offset lalu strftime memberi tanggal WIB.
const wibOffset = 7 * 3600

// Jenis event yang dicatat permanen.
const (
	EventSend   = "kirim"  // satu percobaan kirim (berhasil atau gagal)
	EventStatus = "status" // status leads diubah orang (minat, deal, ...)
)

// Sumber event kirim.
const (
	SourceAuto   = "auto"
	SourceManual = "manual"
)

// Event: satu baris riwayat. Disimpan permanen supaya angka kemarin dan minggu
// lalu tidak hilang saat server restart.
type Event struct {
	TS      int64  `json:"-"`
	At      string `json:"at"`
	Kind    string `json:"kind"`
	Source  string `json:"source,omitempty"`
	OK      bool   `json:"ok"`
	LeadID  int64  `json:"lead_id,omitempty"`
	Name    string `json:"name,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Server  string `json:"server,omitempty"`
	Session string `json:"session,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// StatsFilter membatasi hitungan ke satu nomor WhatsApp. Session kosong
// berarti semua nomor.
type StatsFilter struct{ Server, Session string }

func (f StatsFilter) Active() bool { return f.Session != "" }

// cond membangun potongan SQL penyaring. Awalan p menyesuaikan nama kolom:
// "" untuk events/messages (server, session), "wa_" untuk leads.
func (f StatsFilter) cond(p string) (string, []any) {
	if f.Session == "" {
		return "", nil
	}
	if f.Server == "" {
		return " AND " + p + "session = ?", []any{f.Session}
	}
	return " AND " + p + "server = ? AND " + p + "session = ?", []any{f.Server, f.Session}
}

// Day mengembalikan tanggal WIB (YYYY-MM-DD) dari sebuah waktu.
func Day(t time.Time) string { return t.In(WIB).Format("2006-01-02") }

func parseDay(day string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", day, WIB)
	if err != nil {
		return t, fmt.Errorf("tanggal harus format YYYY-MM-DD: %w", err)
	}
	return t, nil
}

// dayRange: batas unix [awal, akhir) dari satu hari WIB.
func dayRange(day string) (int64, int64, error) {
	t, err := parseDay(day)
	if err != nil {
		return 0, 0, err
	}
	return t.Unix(), t.AddDate(0, 0, 1).Unix(), nil
}

// LogEvent mencatat satu kejadian. Kegagalan mencatat tidak boleh menggagalkan
// pengiriman, jadi pemanggil boleh mengabaikan error-nya.
func (s *Store) LogEvent(ctx context.Context, e Event, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO events
		(ts, day, kind, source, ok, lead_id, server, session, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		at.Unix(), Day(at), e.Kind, e.Source, e.OK,
		sql.NullInt64{Int64: e.LeadID, Valid: e.LeadID > 0},
		e.Server, e.Session, e.Detail)
	return err
}

// TodayStats: angka satu hari WIB.
type TodayStats struct {
	SentAuto   int `json:"sent_auto"`
	FailedAuto int `json:"failed_auto"`
	SentManual int `json:"sent_manual"`
	// Replies: jumlah pesan balasan. Repliers: jumlah leads yang membalas.
	// Keduanya beda: satu leads bisa mengirim beberapa pesan.
	Replies    int `json:"replies"`
	Repliers   int `json:"repliers"`
	NewLeads   int `json:"new_leads"`
	Minat      int `json:"minat"`
	Deal       int `json:"deal"`
	TidakMinat int `json:"tidak_minat"`
}

// StatsDay menghitung angka sebuah hari WIB: kirim & perubahan status dari
// tabel events, balasan dari tabel messages, leads baru dari tabel leads.
func (s *Store) StatsDay(ctx context.Context, day string, f StatsFilter) (TodayStats, error) {
	var t TodayStats
	from, to, err := dayRange(day)
	if err != nil {
		return t, err
	}
	cond, fargs := f.cond("")
	rows, err := s.db.QueryContext(ctx, `SELECT kind, source, ok, detail, COUNT(*)
		FROM events WHERE day = ?`+cond+` GROUP BY kind, source, ok, detail`,
		append([]any{day}, fargs...)...)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, source, detail string
		var ok bool
		var n int
		if err := rows.Scan(&kind, &source, &ok, &detail, &n); err != nil {
			return t, err
		}
		switch {
		case kind == EventSend && ok && source == SourceAuto:
			t.SentAuto += n
		case kind == EventSend && ok:
			t.SentManual += n
		case kind == EventSend && source == SourceAuto:
			t.FailedAuto += n
		case kind == EventStatus:
			// detail berisi "status_lama>status_baru"
			switch statusAfter(detail) {
			case "minat":
				t.Minat += n
			case "deal":
				t.Deal += n
			case "tidak_minat":
				t.TidakMinat += n
			}
		}
	}
	if err := rows.Err(); err != nil {
		return t, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*), COUNT(DISTINCT lead_id) FROM messages
			WHERE from_me = 0 AND ts >= ? AND ts < ?`+cond,
		append([]any{from, to}, fargs...)...).Scan(&t.Replies, &t.Repliers); err != nil {
		return t, err
	}
	lcond, largs := f.cond("wa_")
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM leads WHERE created_at >= ? AND created_at < ?`+lcond,
		append([]any{from, to}, largs...)...).Scan(&t.NewLeads)
	return t, err
}

func statusAfter(detail string) string {
	if i := strings.Index(detail, ">"); i >= 0 {
		return detail[i+1:]
	}
	return detail
}

// DayPoint: satu titik di grafik tren.
type DayPoint struct {
	Day      string `json:"day"`
	Sent     int    `json:"sent"`
	Failed   int    `json:"failed"`
	Replies  int    `json:"replies"`
	Repliers int    `json:"repliers"`
}

// StatsSeries mengembalikan deret harian sepanjang days hari sampai hari ini
// (WIB), termasuk hari-hari kosong supaya grafiknya tidak bolong.
func (s *Store) StatsSeries(ctx context.Context, today string, days int, f StatsFilter) ([]DayPoint, error) {
	if days < 1 {
		days = 1
	}
	end, err := parseDay(today)
	if err != nil {
		return nil, err
	}
	start := end.AddDate(0, 0, -(days - 1))
	out := make([]DayPoint, 0, days)
	idx := make(map[string]int, days)
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		idx[Day(d)] = len(out)
		out = append(out, DayPoint{Day: Day(d)})
	}
	from, to := start.Unix(), end.AddDate(0, 0, 1).Unix()
	cond, fargs := f.cond("")

	rows, err := s.db.QueryContext(ctx, `SELECT day, ok, COUNT(*) FROM events
		WHERE kind = ? AND ts >= ? AND ts < ?`+cond+` GROUP BY day, ok`,
		append([]any{EventSend, from, to}, fargs...)...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var day string
		var ok bool
		var n int
		if err := rows.Scan(&day, &ok, &n); err != nil {
			rows.Close()
			return nil, err
		}
		if i, found := idx[day]; found {
			if ok {
				out[i].Sent += n
			} else {
				out[i].Failed += n
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT strftime('%Y-%m-%d', ts + ?, 'unixepoch') AS d,
			COUNT(*), COUNT(DISTINCT lead_id)
		FROM messages WHERE from_me = 0 AND ts >= ? AND ts < ?`+cond+` GROUP BY d`,
		append([]any{wibOffset, from, to}, fargs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		var n, uniq int
		if err := rows.Scan(&day, &n, &uniq); err != nil {
			return nil, err
		}
		if i, found := idx[day]; found {
			out[i].Replies += n
			out[i].Repliers += uniq
		}
	}
	return out, rows.Err()
}

// RangeTotals: jumlah sepanjang rentang tren. Repliers dihitung unik sepanjang
// seluruh rentang, jadi sengaja tidak diambil dari menjumlahkan angka harian:
// satu leads yang membalas di dua hari hanya dihitung sekali di sini.
type RangeTotals struct {
	Sent     int `json:"sent"`
	Failed   int `json:"failed"`
	Replies  int `json:"replies"`
	Repliers int `json:"repliers"`
}

// StatsTotals menjumlahkan days hari terakhir sampai today (WIB).
func (s *Store) StatsTotals(ctx context.Context, today string, days int, f StatsFilter) (RangeTotals, error) {
	var t RangeTotals
	if days < 1 {
		days = 1
	}
	end, err := parseDay(today)
	if err != nil {
		return t, err
	}
	from := end.AddDate(0, 0, -(days - 1)).Unix()
	to := end.AddDate(0, 0, 1).Unix()
	cond, fargs := f.cond("")

	if err := s.db.QueryRowContext(ctx, `SELECT
			COALESCE(SUM(CASE WHEN ok THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ok THEN 0 ELSE 1 END), 0)
		FROM events WHERE kind = ? AND ts >= ? AND ts < ?`+cond,
		append([]any{EventSend, from, to}, fargs...)...).Scan(&t.Sent, &t.Failed); err != nil {
		return t, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(DISTINCT lead_id)
		FROM messages WHERE from_me = 0 AND ts >= ? AND ts < ?`+cond,
		append([]any{from, to}, fargs...)...).Scan(&t.Replies, &t.Repliers)
	return t, err
}

// NumberDay: hasil satu nomor WhatsApp pada satu hari.
type NumberDay struct {
	Server    string `json:"server"`
	Session   string `json:"session"`
	Sent      int    `json:"sent"`
	Failed    int    `json:"failed"`
	Replies   int    `json:"replies"`
	Repliers  int    `json:"repliers"`
	LastSent  string `json:"last_sent,omitempty"`
	LastError string `json:"last_error,omitempty"`
}

// StatsNumbers: hasil per nomor pada satu hari WIB. Tidak disaring: tabel ini
// justru dipakai untuk membandingkan antar nomor. Nomor yang hanya menerima
// balasan (tanpa mengirim apa pun hari itu) tetap muncul.
func (s *Store) StatsNumbers(ctx context.Context, day string) ([]NumberDay, error) {
	from, to, err := dayRange(day)
	if err != nil {
		return nil, err
	}
	byKey := map[string]*NumberDay{}
	at := func(server, session string) *NumberDay {
		k := server + "|" + session
		if n, ok := byKey[k]; ok {
			return n
		}
		n := &NumberDay{Server: server, Session: session}
		byKey[k] = n
		return n
	}

	rows, err := s.db.QueryContext(ctx, `SELECT server, session,
			SUM(CASE WHEN ok THEN 1 ELSE 0 END),
			SUM(CASE WHEN ok THEN 0 ELSE 1 END),
			MAX(CASE WHEN ok THEN ts ELSE 0 END)
		FROM events WHERE kind = ? AND day = ? AND session <> ''
		GROUP BY server, session`, EventSend, day)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var server, session string
		var sent, failed int
		var last int64
		if err := rows.Scan(&server, &session, &sent, &failed, &last); err != nil {
			rows.Close()
			return nil, err
		}
		n := at(server, session)
		n.Sent, n.Failed = sent, failed
		if last > 0 {
			n.LastSent = time.Unix(last, 0).In(WIB).Format(time.RFC3339)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT server, session, COUNT(*), COUNT(DISTINCT lead_id)
		FROM messages WHERE from_me = 0 AND ts >= ? AND ts < ? AND session <> ''
		GROUP BY server, session`, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var server, session string
		var replies, repliers int
		if err := rows.Scan(&server, &session, &replies, &repliers); err != nil {
			rows.Close()
			return nil, err
		}
		n := at(server, session)
		n.Replies, n.Repliers = replies, repliers
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]NumberDay, 0, len(byKey))
	for _, n := range byKey {
		out = append(out, *n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Server != out[j].Server {
			return out[i].Server < out[j].Server
		}
		return out[i].Session < out[j].Session
	})
	for i := range out {
		var detail string
		err := s.db.QueryRowContext(ctx, `SELECT detail FROM events
			WHERE kind = ? AND day = ? AND ok = 0 AND server = ? AND session = ?
			ORDER BY ts DESC LIMIT 1`, EventSend, day, out[i].Server, out[i].Session).Scan(&detail)
		if err == nil {
			out[i].LastError = detail
		} else if err != sql.ErrNoRows {
			return nil, err
		}
	}
	return out, nil
}

// StatsFunnel: jumlah leads per status, boleh disaring per nomor pemegangnya.
func (s *Store) StatsFunnel(ctx context.Context, f StatsFilter) (map[string]int, error) {
	out := map[string]int{}
	for _, st := range Statuses {
		out[st] = 0
	}
	cond, args := f.cond("wa_")
	rows, err := s.db.QueryContext(ctx,
		`SELECT status, COUNT(*) FROM leads WHERE 1 = 1`+cond+` GROUP BY status`, args...)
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

// RecentFailures: kegagalan kirim terakhir beserta alasannya, lintas hari,
// lengkap dengan nama & nomor leads supaya bisa langsung ditindaklanjuti.
func (s *Store) RecentFailures(ctx context.Context, limit int, f StatsFilter) ([]Event, error) {
	if limit < 1 || limit > 200 {
		limit = 20
	}
	cond, fargs := f.cond("e.")
	args := append([]any{EventSend}, fargs...)
	rows, err := s.db.QueryContext(ctx, `SELECT e.ts, e.source, e.server, e.session, e.detail,
			COALESCE(e.lead_id, 0), COALESCE(l.name, ''), COALESCE(l.phone, '')
		FROM events e LEFT JOIN leads l ON l.id = e.lead_id
		WHERE e.kind = ? AND e.ok = 0`+cond+` ORDER BY e.ts DESC LIMIT ?`,
		append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		e := Event{Kind: EventSend}
		if err := rows.Scan(&e.TS, &e.Source, &e.Server, &e.Session, &e.Detail,
			&e.LeadID, &e.Name, &e.Phone); err != nil {
			return nil, err
		}
		e.At = time.Unix(e.TS, 0).In(WIB).Format(time.RFC3339)
		out = append(out, e)
	}
	return out, rows.Err()
}

// PurgeEvents menghapus riwayat yang lebih tua dari keep hari, supaya database
// tidak tumbuh tanpa batas. Mengembalikan jumlah baris yang dihapus.
func (s *Store) PurgeEvents(ctx context.Context, now time.Time, keep int) (int64, error) {
	if keep < 1 {
		return 0, nil
	}
	cut := now.In(WIB).AddDate(0, 0, -keep).Unix()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM recap_log WHERE ts < ?`, cut); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM events WHERE ts < ?`, cut)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
