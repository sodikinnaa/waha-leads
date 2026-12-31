package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Intelijen leads: hasil analisis AI, memory per pelanggan, catatan pemakaian
// AI, dan audit log. Rancangannya di docs/ai-sales-engine.md.
const insightSchema = `
CREATE TABLE IF NOT EXISTS lead_insights (
	lead_id         INTEGER PRIMARY KEY REFERENCES leads(id) ON DELETE CASCADE,
	analyzed_ts     INTEGER NOT NULL DEFAULT 0,
	intent          TEXT NOT NULL DEFAULT '',
	confidence      REAL NOT NULL DEFAULT 0,
	evidence        TEXT NOT NULL DEFAULT '',
	stage           TEXT NOT NULL DEFAULT '',
	summary         TEXT NOT NULL DEFAULT '',
	facts           TEXT NOT NULL DEFAULT '[]',
	next_action     TEXT NOT NULL DEFAULT '',
	handover        INTEGER NOT NULL DEFAULT 0,
	handover_reason TEXT NOT NULL DEFAULT '',
	source          TEXT NOT NULL DEFAULT '',
	model           TEXT NOT NULL DEFAULT '',
	updated_at      INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS lead_intents (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	lead_id    INTEGER NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
	msg_ts     INTEGER NOT NULL,
	intent     TEXT NOT NULL,
	confidence REAL NOT NULL,
	evidence   TEXT NOT NULL DEFAULT '',
	source     TEXT NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS lead_intents_lead ON lead_intents(lead_id, id);

CREATE TABLE IF NOT EXISTS ai_usage (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	ts         INTEGER NOT NULL,
	purpose    TEXT NOT NULL,
	provider   TEXT NOT NULL,
	model      TEXT NOT NULL,
	lead_id    INTEGER REFERENCES leads(id) ON DELETE SET NULL,
	tokens_in  INTEGER NOT NULL DEFAULT 0,
	tokens_out INTEGER NOT NULL DEFAULT 0,
	cost_usd   REAL,
	latency_ms INTEGER NOT NULL DEFAULT 0,
	error      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS ai_usage_ts ON ai_usage(ts);

CREATE TABLE IF NOT EXISTS audit_log (
	id     INTEGER PRIMARY KEY AUTOINCREMENT,
	ts     INTEGER NOT NULL,
	actor  TEXT NOT NULL,
	action TEXT NOT NULL,
	target TEXT NOT NULL DEFAULT '',
	ok     INTEGER NOT NULL DEFAULT 1,
	detail TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS audit_log_ts ON audit_log(ts);
`

// migrateAIPrice menambah harga token ke penyedia AI. NULL = belum diisi.
func migrateAIPrice(db *sql.DB) error {
	for _, col := range []string{"price_in", "price_out"} {
		var have int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('ai_providers') WHERE name = ?`, col).Scan(&have); err != nil {
			return err
		}
		if have == 0 {
			if _, err := db.Exec(`ALTER TABLE ai_providers ADD COLUMN ` + col + ` REAL`); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---- Analisis ----

// Fact: satu hal yang diingat tentang pelanggan.
type Fact struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type Insight struct {
	LeadID         int64   `json:"lead_id"`
	AnalyzedTS     int64   `json:"analyzed_ts"`
	Intent         string  `json:"intent"`
	Confidence     float64 `json:"confidence"`
	Evidence       string  `json:"evidence"`
	Stage          string  `json:"stage"`
	Summary        string  `json:"summary"`
	Facts          []Fact  `json:"facts"`
	NextAction     string  `json:"next_action"`
	Handover       bool    `json:"handover"`
	HandoverReason string  `json:"handover_reason,omitempty"`
	Source         string  `json:"source"` // "ai", "aturan"
	Model          string  `json:"model,omitempty"`
	UpdatedAt      int64   `json:"updated_at"`
}

const insightCols = `i.lead_id, i.analyzed_ts, i.intent, i.confidence, i.evidence, i.stage, i.summary, i.facts, i.next_action, i.handover, i.handover_reason, i.source, i.model, i.updated_at`

func scanInsight(r interface{ Scan(...any) error }, more ...any) (*Insight, error) {
	var i Insight
	var facts string
	err := r.Scan(append([]any{&i.LeadID, &i.AnalyzedTS, &i.Intent, &i.Confidence, &i.Evidence, &i.Stage, &i.Summary, &facts, &i.NextAction,
		&i.Handover, &i.HandoverReason, &i.Source, &i.Model, &i.UpdatedAt}, more...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	i.Facts = []Fact{}
	return &i, json.Unmarshal([]byte(facts), &i.Facts)
}

// GetInsight: ErrNotFound kalau leads belum pernah dianalisis.
func (s *Store) GetInsight(ctx context.Context, leadID int64) (*Insight, error) {
	return scanInsight(s.db.QueryRowContext(ctx, `SELECT `+insightCols+` FROM lead_insights i WHERE i.lead_id = ?`, leadID))
}

// SaveInsight menyimpan hasil analisis dan riwayat intent-nya. Hasil untuk pesan
// yang lebih lama dari yang sudah dianalisis diabaikan (false).
func (s *Store) SaveInsight(ctx context.Context, i Insight, at time.Time) (bool, error) {
	if i.Facts == nil {
		i.Facts = []Fact{}
	}
	facts, err := json.Marshal(i.Facts)
	if err != nil {
		return false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `INSERT INTO lead_insights (lead_id, analyzed_ts, intent, confidence, evidence, stage, summary, facts, next_action, handover, handover_reason, source, model, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(lead_id) DO UPDATE SET analyzed_ts=excluded.analyzed_ts, intent=excluded.intent, confidence=excluded.confidence, evidence=excluded.evidence,
			stage=excluded.stage, summary=excluded.summary, facts=excluded.facts, next_action=excluded.next_action, handover=excluded.handover,
			handover_reason=excluded.handover_reason, source=excluded.source, model=excluded.model, updated_at=excluded.updated_at
		WHERE lead_insights.analyzed_ts <= excluded.analyzed_ts`,
		i.LeadID, i.AnalyzedTS, i.Intent, i.Confidence, i.Evidence, i.Stage, i.Summary, string(facts), i.NextAction, i.Handover, i.HandoverReason, i.Source, i.Model, at.Unix())
	if err != nil {
		return false, err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO lead_intents (lead_id, msg_ts, intent, confidence, evidence, source, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		i.LeadID, i.AnalyzedTS, i.Intent, i.Confidence, i.Evidence, i.Source, at.Unix()); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// SaveMemory mengganti ringkasan dan fakta (diedit orang); hasil analisis lain tetap.
func (s *Store) SaveMemory(ctx context.Context, leadID int64, summary string, facts []Fact, at time.Time) error {
	if facts == nil {
		facts = []Fact{}
	}
	b, err := json.Marshal(facts)
	if err != nil {
		return err
	}
	if _, err := s.GetLead(ctx, leadID); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO lead_insights (lead_id, summary, facts, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(lead_id) DO UPDATE SET summary=excluded.summary, facts=excluded.facts, updated_at=excluded.updated_at`, leadID, summary, string(b), at.Unix())
	return err
}

// CloseHandover menandai leads sudah ditangani orang.
func (s *Store) CloseHandover(ctx context.Context, leadID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE lead_insights SET handover = 0 WHERE lead_id = ?`, leadID)
	return err
}

type IntentEvent struct {
	MsgTS      int64   `json:"msg_ts"`
	Intent     string  `json:"intent"`
	Confidence float64 `json:"confidence"`
	Evidence   string  `json:"evidence"`
	Source     string  `json:"source"`
}

// IntentHistory: riwayat intent satu leads, terbaru dulu.
func (s *Store) IntentHistory(ctx context.Context, leadID int64, limit int) ([]IntentEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT msg_ts, intent, confidence, evidence, source FROM lead_intents WHERE lead_id = ? ORDER BY id DESC LIMIT ?`, leadID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IntentEvent{}
	for rows.Next() {
		var e IntentEvent
		if err := rows.Scan(&e.MsgTS, &e.Intent, &e.Confidence, &e.Evidence, &e.Source); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Signals: data mentah untuk menghitung skor satu leads.
type Signals struct {
	Lead    Lead
	Insight *Insight // nil = belum dianalisis
	Inbound int      // jumlah pesan dari kontak
	OptOut  bool
	// Unanswered: follow up terkirim sejak kontak terakhir membalas.
	Unanswered int
}

const signalCols = `(SELECT COUNT(*) FROM messages m WHERE m.lead_id = leads.id AND m.from_me = 0),
	EXISTS (SELECT 1 FROM opt_outs o WHERE o.phone = leads.phone AND o.review = 0), ` + followStep

// LeadSignals: sinyal satu leads.
func (s *Store) LeadSignals(ctx context.Context, id int64) (*Signals, error) {
	l, err := s.GetLead(ctx, id)
	if err != nil {
		return nil, err
	}
	g := &Signals{Lead: *l}
	if err := s.db.QueryRowContext(ctx, `SELECT `+signalCols+` FROM leads WHERE id = ?`, id).Scan(&g.Inbound, &g.OptOut, &g.Unanswered); err != nil {
		return nil, err
	}
	g.Insight, err = s.GetInsight(ctx, id)
	if errors.Is(err, ErrNotFound) {
		g.Insight, err = nil, nil
	}
	return g, err
}

// AnalyzedSignals: sinyal semua leads yang sudah dianalisis.
func (s *Store) AnalyzedSignals(ctx context.Context) ([]Signals, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+insightCols+`, `+signalCols+` FROM lead_insights i JOIN leads ON leads.id = i.lead_id WHERE i.intent != '' OR i.handover = 1`)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*Signals{}
	for rows.Next() {
		g := &Signals{}
		if g.Insight, err = scanInsight(rows, &g.Inbound, &g.OptOut, &g.Unanswered); err != nil {
			rows.Close()
			return nil, err
		}
		byID[g.Insight.LeadID] = g
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	leads, err := s.queryLeads(ctx, `SELECT `+leadCols+` FROM leads WHERE id IN (SELECT lead_id FROM lead_insights WHERE intent != '' OR handover = 1)`)
	if err != nil {
		return nil, err
	}
	out := make([]Signals, 0, len(leads))
	for _, l := range leads {
		if g := byID[l.ID]; g != nil {
			g.Lead = l
			out = append(out, *g)
		}
	}
	return out, nil
}

// DueAnalysis: leads dengan pesan masuk yang belum dianalisis, terbaru dulu.
// Pesan yang baru saja masuk ditunggu dulu sampai before supaya beberapa pesan
// beruntun dinilai sekaligus. Kontak STOP tidak dianalisis lagi.
func (s *Store) DueAnalysis(ctx context.Context, inbound bool, since, before time.Time, skip []int64) (*Lead, error) {
	q := `SELECT ` + leadCols + ` FROM leads WHERE last_inbound_at >= ? AND last_inbound_at <= ? AND ` + notOptedOut + `
		AND last_inbound_at > COALESCE((SELECT analyzed_ts FROM lead_insights i WHERE i.lead_id = leads.id), 0)`
	args := []any{since.Unix(), before.Unix()}
	if !inbound {
		q += ` AND (source != 'whatsapp_masuk' OR status = 'minat')`
	}
	for _, id := range skip {
		q += ` AND id != ?`
		args = append(args, id)
	}
	return scanLead(s.db.QueryRowContext(ctx, q+` ORDER BY last_inbound_at DESC, id LIMIT 1`, args...))
}

// ---- Pemakaian AI ----

type AIUsage struct {
	Purpose, Provider, Model string
	LeadID                   int64
	TokensIn, TokensOut      int
	Cost                     *float64
	Latency                  time.Duration
	Error                    string
}

func (s *Store) LogAIUsage(ctx context.Context, u AIUsage, at time.Time) error {
	var lead any
	if u.LeadID > 0 {
		lead = u.LeadID
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO ai_usage (ts, purpose, provider, model, lead_id, tokens_in, tokens_out, cost_usd, latency_ms, error)
		VALUES (?, ?, ?, ?, (SELECT id FROM leads WHERE id = ?), ?, ?, ?, ?, ?)`,
		at.Unix(), u.Purpose, u.Provider, u.Model, lead, u.TokensIn, u.TokensOut, u.Cost, u.Latency.Milliseconds(), u.Error)
	return err
}

// CountAIUsage: jumlah permintaan untuk satu tujuan sejak waktu itu.
func (s *Store) CountAIUsage(ctx context.Context, purpose string, since time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_usage WHERE purpose = ? AND ts >= ?`, purpose, since.Unix()).Scan(&n)
	return n, err
}

type UsageRow struct {
	Purpose   string  `json:"purpose"`
	Provider  string  `json:"provider"`
	Model     string  `json:"model"`
	Calls     int     `json:"calls"`
	Errors    int     `json:"errors"`
	TokensIn  int     `json:"tokens_in"`
	TokensOut int     `json:"tokens_out"`
	CostUSD   float64 `json:"cost_usd"`
	// Unpriced: permintaan berhasil yang biayanya tidak diketahui.
	Unpriced  int   `json:"unpriced"`
	LatencyMS int64 `json:"latency_ms"` // rata-rata yang berhasil
}

// AIUsageSummary: pemakaian sejak waktu itu per tujuan, penyedia, dan model.
func (s *Store) AIUsageSummary(ctx context.Context, since time.Time) ([]UsageRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT purpose, provider, model, COUNT(*), SUM(error != ''), SUM(tokens_in), SUM(tokens_out),
		COALESCE(SUM(cost_usd), 0), SUM(error = '' AND cost_usd IS NULL), CAST(COALESCE(AVG(CASE WHEN error = '' THEN latency_ms END), 0) AS INTEGER)
		FROM ai_usage WHERE ts >= ? GROUP BY purpose, provider, model ORDER BY 8 DESC, 4 DESC`, since.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UsageRow{}
	for rows.Next() {
		var u UsageRow
		if err := rows.Scan(&u.Purpose, &u.Provider, &u.Model, &u.Calls, &u.Errors, &u.TokensIn, &u.TokensOut, &u.CostUSD, &u.Unpriced, &u.LatencyMS); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ---- Audit log ----

type AuditEntry struct {
	ID     int64  `json:"id"`
	TS     int64  `json:"ts"`
	Actor  string `json:"actor"` // dashboard, mcp, mcp-admin, chatgpt, sistem
	Action string `json:"action"`
	Target string `json:"target,omitempty"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// Audit mencatat satu tindakan. Jangan masukkan rahasia atau isi pesan.
func (s *Store) Audit(ctx context.Context, e AuditEntry, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_log (ts, actor, action, target, ok, detail) VALUES (?, ?, ?, ?, ?, ?)`,
		at.Unix(), e.Actor, e.Action, e.Target, e.OK, e.Detail)
	return err
}

// AuditLog: terbaru dulu. before > 0 = halaman berikutnya (id lebih kecil).
func (s *Store) AuditLog(ctx context.Context, before int64, limit int) ([]AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, ts, actor, action, target, ok, detail FROM audit_log WHERE ? = 0 OR id < ? ORDER BY id DESC LIMIT ?`, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.TS, &e.Actor, &e.Action, &e.Target, &e.OK, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// PurgeInsightLogs membuang catatan pemakaian AI dan audit yang lebih tua dari
// itu.
func (s *Store) PurgeInsightLogs(ctx context.Context, before time.Time) error {
	for _, t := range []string{"ai_usage", "audit_log"} {
		if _, err := s.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE ts < ?`, t), before.Unix()); err != nil {
			return err
		}
	}
	return nil
}

// CleanFacts merapikan dan membatasi daftar fakta.
func CleanFacts(in []Fact) []Fact {
	out := []Fact{}
	for _, f := range in {
		f.Kind, f.Text = strings.TrimSpace(f.Kind), strings.Join(strings.Fields(f.Text), " ")
		if r := []rune(f.Text); len(r) > 200 {
			f.Text = string(r[:200])
		}
		if f.Kind == "" || len(f.Kind) > 30 {
			f.Kind = "lain"
		}
		if f.Text != "" && len(out) < 15 {
			out = append(out, f)
		}
	}
	return out
}
