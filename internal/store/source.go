package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Asal pesan keluar (messages.message_source). Hanya tulisan orang yang membuat
// auto balas diam. Pesan masuk isinya kosong.
const (
	SourceManualCS = "manual_cs"         // ditulis orang di dashboard atau MCP
	SourceTemplate = "outbound_template" // isi template atau pesan yang disiapkan untuk leads itu
	SourceAutoSend = "auto_send"
	SourceFollowUp = "auto_followup"
	SourceAIReply  = "ai_auto_reply"
	SourceExternal = "external_manual" // ditulis orang di HP atau WhatsApp Web
	SourceUnknown  = "unknown"
)

const humanSources = `('` + SourceManualCS + `','` + SourceExternal + `')`

// WhatsApp menyembunyikan nomor kontak di balik "...@lid". Pasangannya disimpan
// supaya kontak yang sama tetap dikenali setelah server dinyalakan ulang.
const sourceSchema = `
CREATE TABLE IF NOT EXISTS wa_lids (
	server  TEXT NOT NULL,
	session TEXT NOT NULL,
	lid     TEXT NOT NULL,
	phone   TEXT NOT NULL,
	PRIMARY KEY (server, session, lid)
);
`

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// migrateSources menambah asal pesan. Pesan keluar lama yang masih bisa
// memengaruhi auto balas (jeda paling lama 30 hari) diberi asal menurut
// buktinya; tanpa bukti jadi unknown.
func migrateSources(db *sql.DB, now time.Time) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	add := func(table, col, def string) (bool, error) {
		var have int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, col).Scan(&have); err != nil || have > 0 {
			return false, err
		}
		_, err := tx.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + col + ` ` + def)
		return true, err
	}
	// Kiriman lama tanpa keterangan: auto kirim, kecuali isinya sama dengan draft follow up.
	added, err := add("machine_sends", "source", "TEXT NOT NULL DEFAULT ''")
	if err != nil {
		return err
	}
	if added {
		if _, err := tx.Exec(`UPDATE machine_sends SET source = CASE WHEN EXISTS (SELECT 1 FROM followups f WHERE trim(f.body) = trim(machine_sends.body)
			AND f.status IN ('sent','uncertain','sending')) THEN 'auto_followup' ELSE 'auto_send' END`); err != nil {
			return err
		}
	}
	if _, err := add("machine_sends", "contact", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	added, err = add("messages", "message_source", "TEXT NOT NULL DEFAULT ''")
	if err != nil {
		return err
	}
	if !added {
		return tx.Commit()
	}
	if _, err := tx.Exec(`UPDATE messages SET message_source = 'unknown' WHERE from_me = 1`); err != nil {
		return err
	}
	ctx := context.Background()
	rows, err := tx.QueryContext(ctx, `SELECT m.id, m.server, m.session, m.chat_id, m.body, m.ts, m.msg_key, COALESCE(m.lead_id, 0), COALESCE(l.phone, '') FROM messages m
		LEFT JOIN leads l ON l.id = m.lead_id WHERE m.from_me = 1 AND m.ts > ?`, now.AddDate(0, 0, -31).Unix())
	if err != nil {
		return err
	}
	type row struct {
		id, phone string
		lead      int64
		m         Message
	}
	var list []row
	for rows.Next() {
		r := row{m: Message{FromMe: true}}
		if err := rows.Scan(&r.id, &r.m.Server, &r.m.Session, &r.m.ChatID, &r.m.Body, &r.m.TS, &r.m.Key, &r.lead, &r.phone); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range list {
		// Riwayat kirim mencatat siapa yang mengirim, tapi bukan isinya.
		var source, detail string
		err := tx.QueryRowContext(ctx, `SELECT source, detail FROM events WHERE kind = 'send' AND ok = 1 AND lead_id = ? AND server = ? AND session = ? AND ts BETWEEN ? AND ?
			ORDER BY abs(ts - ?) LIMIT 1`, r.lead, r.m.Server, r.m.Session, r.m.TS-30, r.m.TS+30, r.m.TS).Scan(&source, &detail)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		switch {
		case source == SourceManual:
			r.m.Source = SourceManualCS
		case source == SourceAuto && strings.HasPrefix(detail, "auto balas"):
			r.m.Source = SourceAIReply
		case source == SourceAuto && strings.HasPrefix(detail, "follow up"):
			r.m.Source = SourceFollowUp
		case source == SourceAuto:
			r.m.Source = SourceAutoSend
		}
		src, err := classify(ctx, tx, r.phone, r.m)
		if err != nil {
			return err
		}
		// Kiriman manual yang isinya template tetap template.
		if src == SourceManualCS {
			if ok, err := isTemplate(ctx, tx, r.phone, r.m.Body); err != nil {
				return err
			} else if ok {
				src = SourceTemplate
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE messages SET message_source = ? WHERE id = ?`, src, r.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// classify menentukan asal satu pesan keluar. Catatan kiriman kita sendiri
// menang atas petunjuk pemanggil (m.Source), karena WAHA melaporkan pesan yang
// tidak dikenalnya sebagai tulisan orang. phone kosong = nomornya belum diketahui.
func classify(ctx context.Context, q querier, phone string, m Message) (string, error) {
	if phone == "" {
		if n, host, ok := strings.Cut(m.ChatID, "@"); ok && (host == "c.us" || host == "s.whatsapp.net") {
			phone = n
		}
	}
	var src string
	// ID dulu. Kalau belum tercatat, isi yang sama ke kontak yang sama dalam 10 menit.
	err := q.QueryRowContext(ctx, `SELECT src FROM (
		SELECT 'ai_auto_reply' AS src, 0 AS n, 0 AS d FROM auto_replies r WHERE r.server = @server AND r.session = @session AND r.sent_key != '' AND r.sent_key = @key
		UNION ALL SELECT x.source, 0, 0 FROM machine_sends x WHERE x.server = @server AND x.session = @session AND x.msg_key != '' AND x.msg_key = @key
		UNION ALL SELECT 'ai_auto_reply', 1, abs(r.sent_at - @ts) FROM auto_replies r WHERE r.server = @server AND r.session = @session AND r.sent_at > 0
			AND r.sent_at BETWEEN @ts - 600 AND @ts + 600 AND trim(@body) != '' AND trim(r.body) = trim(@body) AND (@phone = '' OR r.contact = @phone OR r.contact LIKE '%@%')
		UNION ALL SELECT x.source, 1, abs(x.sent_at - @ts) FROM machine_sends x WHERE x.server = @server AND x.session = @session
			AND x.sent_at BETWEEN @ts - 600 AND @ts + 600 AND trim(@body) != '' AND trim(x.body) = trim(@body) AND (@phone = '' OR x.contact = '' OR x.contact = @phone)
		) ORDER BY n, d LIMIT 1`,
		sql.Named("server", m.Server), sql.Named("session", m.Session), sql.Named("key", m.Key), sql.Named("ts", m.TS), sql.Named("body", m.Body), sql.Named("phone", phone)).Scan(&src)
	if err == nil {
		return src, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if m.Source != "" && m.Source != SourceUnknown {
		return m.Source, nil
	}
	if ok, err := isTemplate(ctx, q, phone, m.Body); err != nil {
		return "", err
	} else if ok {
		return SourceTemplate, nil
	}
	return SourceUnknown, nil
}

var (
	multiSpace = regexp.MustCompile(`[ \t]{2,}`)
	spaceComma = regexp.MustCompile(` +([,.!?])`)
	fieldRe    = regexp.MustCompile(`\{(?:nama|kategori|alamat|nomor)\}`)
)

// RenderTemplate mengisi {nama}, {kategori}, {alamat}, {nomor} dari data leads.
// Isian kosong dihapus beserta spasi berlebihnya ("Halo Kak {nama}," → "Halo Kak,").
func RenderTemplate(body string, l *Lead) string {
	r := strings.NewReplacer("{nama}", l.Name, "{kategori}", l.Category, "{alamat}", l.Address, "{nomor}", l.Phone)
	out := r.Replace(body)
	lines := strings.Split(out, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimRight(spaceComma.ReplaceAllString(multiSpace.ReplaceAllString(ln, " "), "$1"), " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// minTemplate: template yang bagian tetapnya lebih pendek dari ini hanya cocok
// kalau isinya persis; "Halo {nama}" bisa jadi ketikan orang.
const minTemplate = 20

func squash(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// isTemplate: isinya template tersimpan (namanya boleh sudah diganti), atau
// pesan yang disiapkan untuk leads itu.
func isTemplate(ctx context.Context, q querier, phone, body string) (bool, error) {
	body = squash(body)
	if body == "" {
		return false, nil
	}
	l := &Lead{Phone: phone}
	if phone != "" {
		found, err := scanLead(q.QueryRowContext(ctx, `SELECT `+leadCols+` FROM leads WHERE phone = ?`, phone))
		if err == nil {
			l = found
		} else if !errors.Is(err, ErrNotFound) {
			return false, err
		}
	}
	if l.Draft != "" && squash(l.Draft) == body {
		return true, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT body FROM templates`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return false, err
		}
		if squash(RenderTemplate(t, l)) == body {
			return true, nil
		}
		fixed := 0
		for _, r := range fieldRe.ReplaceAllString(t, "") {
			if unicode.IsLetter(r) {
				fixed++
			}
		}
		if fixed < minTemplate || !fieldRe.MatchString(t) {
			continue
		}
		parts := fieldRe.Split(squash(t), -1)
		for i := range parts {
			parts[i] = regexp.QuoteMeta(strings.TrimSpace(parts[i]))
		}
		if re, err := regexp.Compile(`^` + strings.Join(parts, `.{0,120}?`) + `$`); err == nil && re.MatchString(body) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// IsTemplate: lihat isTemplate.
func (s *Store) IsTemplate(ctx context.Context, phone, body string) (bool, error) {
	return isTemplate(ctx, s.db, phone, body)
}

// ---- Kontak di balik @lid ----

// LIDPhone: nomor di balik lid yang pernah diketahui, "" = belum.
func (s *Store) LIDPhone(ctx context.Context, server, session, lid string) (string, error) {
	var n string
	err := s.db.QueryRowContext(ctx, `SELECT phone FROM wa_lids WHERE server = ? AND session = ? AND lid = ?`, server, session, lid).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return n, err
}

// LinkLID mengingat nomor di balik lid dan memindahkan jeda dan jejak yang
// tercatat atas nama lid ke nomornya. Pesannya disambungkan lewat RecordMessage.
func (s *Store) LinkLID(ctx context.Context, server, session, lid, phone string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	args := []any{sql.Named("server", server), sql.Named("session", session), sql.Named("lid", lid), sql.Named("phone", phone)}
	for _, q := range []string{
		`INSERT INTO wa_lids (server, session, lid, phone) VALUES (@server, @session, @lid, @phone) ON CONFLICT DO UPDATE SET phone = excluded.phone`,
		`INSERT INTO auto_reply_pauses (server, session, contact, until, reason, resumed_at, updated_at)
			SELECT server, session, @phone, until, reason, resumed_at, updated_at FROM auto_reply_pauses WHERE server = @server AND session = @session AND contact = @lid
			ON CONFLICT DO UPDATE SET resumed_at = MAX(resumed_at, excluded.resumed_at),
				reason = CASE WHEN until = -1 OR (excluded.until != -1 AND until >= excluded.until) THEN reason ELSE excluded.reason END,
				until = CASE WHEN until = -1 OR excluded.until = -1 THEN -1 ELSE MAX(until, excluded.until) END`,
		`DELETE FROM auto_reply_pauses WHERE server = @server AND session = @session AND contact = @lid`,
		`INSERT INTO auto_reply_skips (server, session, contact, reason, ts)
			SELECT server, session, @phone, reason, ts FROM auto_reply_skips WHERE server = @server AND session = @session AND contact = @lid
			ON CONFLICT DO UPDATE SET reason = CASE WHEN excluded.ts > ts THEN excluded.reason ELSE reason END, ts = MAX(ts, excluded.ts)`,
		`DELETE FROM auto_reply_skips WHERE server = @server AND session = @session AND contact = @lid`,
		`UPDATE auto_reply_trace SET contact = @phone WHERE server = @server AND session = @session AND contact = @lid`,
	} {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---- Jejak tahapan ----

// Tahapan satu balasan, menurut urutannya.
const (
	StageWebhook  = "webhook_received"
	StageLead     = "lead_resolved"
	StageEligible = "eligibility_checked"
	StageHuman    = "human_pause_checked"
	StagePersona  = "persona_loaded"
	StageAI       = "ai_generated"
	// StageClassified memuat Decision: jenis pesan dan boleh tidaknya dikirim otomatis.
	StageClassified = "message_classified"
	StageValidated  = "response_validated"
	StageSent       = "message_sent"

	TraceOK   = "ok"
	TraceSkip = "skip" // berhenti di sini karena aturan
	TraceFail = "fail" // berhenti di sini karena error
)

// reply_id kosong = pesannya dilewati sebelum masuk antrean. Isi pesan tidak
// disimpan di sini.
const traceSchema = `
CREATE TABLE IF NOT EXISTS auto_reply_trace (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	server   TEXT NOT NULL,
	session  TEXT NOT NULL,
	contact  TEXT NOT NULL,
	reply_id INTEGER REFERENCES auto_replies(id) ON DELETE CASCADE,
	stage    TEXT NOT NULL,
	result   TEXT NOT NULL,
	reason   TEXT NOT NULL DEFAULT '',
	ts       INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS auto_reply_trace_reply ON auto_reply_trace(reply_id);
CREATE INDEX IF NOT EXISTS auto_reply_trace_contact ON auto_reply_trace(contact, id);
CREATE INDEX IF NOT EXISTS auto_reply_trace_ts ON auto_reply_trace(ts);

-- Titik awal konteks untuk nomor testing: pesan sebelum ini tidak dibaca AI.
CREATE TABLE IF NOT EXISTS auto_reply_resets (
	server  TEXT NOT NULL,
	session TEXT NOT NULL,
	contact TEXT NOT NULL,
	since   INTEGER NOT NULL,
	PRIMARY KEY (server, session, contact)
);
`

// migrateTrace menambah keputusan terstruktur ke jejak.
func migrateTrace(db *sql.DB) error {
	var have int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('auto_reply_trace') WHERE name = 'decision'`).Scan(&have); err != nil || have > 0 {
		return err
	}
	_, err := db.Exec(`ALTER TABLE auto_reply_trace ADD COLUMN decision TEXT NOT NULL DEFAULT ''`)
	return err
}

type Trace struct {
	ReplyID int64  `json:"reply_id,omitempty"` // 0 = dilewati sebelum masuk antrean
	Stage   string `json:"stage"`
	Result  string `json:"result"`
	Reason  string `json:"reason,omitempty"`
	TS      int64  `json:"at"`
	// Decision hanya ada di StageClassified.
	Decision *TraceDecision `json:"decision,omitempty"`
}

// ReplyAbility memisahkan menulis draft, mengirim otomatis, dan mengirim atas
// persetujuan orang. Satu penghalang tidak menutup semuanya.
type ReplyAbility struct {
	CanDraft    bool `json:"can_generate_draft"`
	CanAutoSend bool `json:"can_auto_send"`
	NeedsReview bool `json:"requires_human_review"`
	// CanManualSend: orang boleh mengirimnya, lewat tombol Kirim atau kotak ketik.
	CanManualSend bool `json:"can_manual_send"`
	// Blocker: yang menahan pengiriman otomatis atau draftnya. Source: persona,
	// system_prompt, classifier, output_validation, atau backend.
	BlockerReason string `json:"blocker_reason,omitempty"`
	BlockerSource string `json:"blocker_source,omitempty"`
}

// TraceDecision: keputusan untuk satu balasan. Tanpa isi pesan.
type TraceDecision struct {
	ReplyAbility
	Class       string `json:"classification"`
	ClassReason string `json:"classification_reason,omitempty"`
	Persona     string `json:"persona"`
	// Manual: draft diminta CS, bukan auto balas.
	Manual   bool   `json:"manual"`
	Draft    string `json:"draft_status"`
	Handover string `json:"handover_reason,omitempty"`
	// Attachments: jenis lampiran di pesan yang dijawab. AI tidak membukanya.
	Attachments []string `json:"attachments,omitempty"`
}

// StageOf: tahap tempat satu kode penghalang diperiksa.
func StageOf(block string) string {
	if block == "cs" || block == "dijeda" {
		return StageHuman
	}
	return StageEligible
}

func addTrace(ctx context.Context, q querier, server, session, contact string, t Trace) error {
	decision := ""
	if t.Decision != nil {
		b, err := json.Marshal(t.Decision)
		if err != nil {
			return err
		}
		decision = string(b)
	}
	_, err := q.ExecContext(ctx, `INSERT INTO auto_reply_trace (server, session, contact, reply_id, stage, result, reason, ts, decision) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		server, session, contact, nullID(t.ReplyID), t.Stage, t.Result, t.Reason, t.TS, decision)
	return err
}

func (s *Store) AddTrace(ctx context.Context, server, session, contact string, t Trace) error {
	return addTrace(ctx, s.db, server, session, contact, t)
}

func (s *Store) traces(ctx context.Context, tail string, args ...any) ([]Trace, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(reply_id, 0), stage, result, reason, ts, decision FROM auto_reply_trace `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Trace{}
	for rows.Next() {
		var t Trace
		var decision string
		if err := rows.Scan(&t.ReplyID, &t.Stage, &t.Result, &t.Reason, &t.TS, &decision); err != nil {
			return nil, err
		}
		if decision != "" {
			if err := json.Unmarshal([]byte(decision), &t.Decision); err != nil {
				return nil, err
			}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) ReplyTrace(ctx context.Context, id int64) ([]Trace, error) {
	return s.traces(ctx, `WHERE reply_id = ? ORDER BY id LIMIT 100`, id)
}

// ContactTrace: jejak terakhir satu kontak, lama ke baru.
func (s *Store) ContactTrace(ctx context.Context, server, session, contact string, limit int) ([]Trace, error) {
	return s.traces(ctx, `WHERE id IN (SELECT id FROM auto_reply_trace WHERE server = ? AND session = ? AND contact = ? ORDER BY id DESC LIMIT ?) ORDER BY id`, server, session, contact, limit)
}

// ---- Reset konteks testing ----

// ResetReplyContext menandai awal konteks baru untuk satu kontak dan mengakhiri
// jeda karena CS membalas. Tidak ada yang dihapus. Jeda lain (manual, atau
// pengaman bot) tetap; alasannya dikembalikan.
func (s *Store) ResetReplyContext(ctx context.Context, server, session, contact string, now time.Time) (paused string, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := closeReplies(ctx, tx, server, session, contact, contact+"@c.us", ReplyDiscarded, "Konteks testing direset.", now); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO auto_reply_resets (server, session, contact, since) VALUES (?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET since = excluded.since`, server, session, contact, now.Unix()); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO auto_reply_pauses (server, session, contact, until, resumed_at, updated_at) VALUES (?, ?, ?, 0, ?, ?)
		ON CONFLICT DO UPDATE SET resumed_at = excluded.resumed_at, updated_at = excluded.updated_at,
			until = CASE WHEN reason = ? THEN 0 ELSE until END`, server, session, contact, now.Unix(), now.Unix(), PauseHuman); err != nil {
		return "", err
	}
	err = tx.QueryRowContext(ctx, `SELECT CASE WHEN until = -1 OR until > ? THEN reason ELSE '' END FROM auto_reply_pauses WHERE server = ? AND session = ? AND contact = ?`,
		now.Unix(), server, session, contact).Scan(&paused)
	if err != nil {
		return "", err
	}
	return paused, tx.Commit()
}

// ReplyContextSince: awal konteks testing satu kontak, 0 = tidak pernah direset.
func (s *Store) ReplyContextSince(ctx context.Context, server, session, contact string) (int64, error) {
	var ts int64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(since), 0) FROM auto_reply_resets WHERE server = ? AND session = ? AND contact = ?`, server, session, contact).Scan(&ts)
	return ts, err
}

// ---- Coba lagi ----

// retryNewer: pesan yang dijawab balasan j sudah tidak yang terbaru, atau sudah
// ada yang menjawabnya.
const retryNewer = `(CASE
	WHEN EXISTS (SELECT 1 FROM messages m WHERE m.server = j.server AND m.session = j.session AND m.from_me = 0 AND m.ts > j.last_ts AND (m.lead_id = j.lead_id OR m.chat_id = j.chat_id))
		OR EXISTS (SELECT 1 FROM auto_replies o WHERE o.server = j.server AND o.session = j.session AND o.contact = j.contact AND o.id > j.id) THEN 'baru'
	WHEN EXISTS (SELECT 1 FROM messages m WHERE m.server = j.server AND m.session = j.session AND m.from_me = 1 AND m.ts > j.last_ts AND (m.lead_id = j.lead_id OR m.chat_id = j.chat_id)) THEN 'dijawab'
	ELSE '' END)`

// RetryBlocked: "baru" = kontak sudah mengirim pesan lagi, "dijawab" = sudah
// ada pesan kita setelahnya, "" = masih boleh.
func (s *Store) RetryBlocked(ctx context.Context, id int64) (string, error) {
	var why string
	err := s.db.QueryRowContext(ctx, `SELECT `+retryNewer+` FROM auto_replies j WHERE j.id = ?`, id).Scan(&why)
	return why, err
}

// RetryReply mengantrekan ulang balasan yang gagal dengan isi yang sudah
// disetujui. Semua syarat dicek di perintah yang sama, jadi dua persetujuan
// bersamaan hanya berlaku sekali.
func (s *Store) RetryReply(ctx context.Context, j *Reply, notBefore, now time.Time) (bool, error) {
	return s.changed(ctx, `UPDATE auto_replies AS j SET status = 'approved', manual = 1, handled = 0, rev = rev + 1, reason = '', error = '', body = @body,
		persona = @persona, provider = @provider, model = @model, updated_at = @now
		WHERE j.id = @id AND j.rev = @rev AND j.status IN ('handover','discarded') AND j.last_ts >= @min AND `+retryNewer+` = '' AND `+replyBlock+` = ''`,
		sql.Named("body", j.Body), sql.Named("persona", j.Persona), sql.Named("provider", j.Provider), sql.Named("model", j.Model),
		sql.Named("now", now.Unix()), sql.Named("id", j.ID), sql.Named("rev", j.Rev), sql.Named("min", notBefore.Unix()))
}

// ReplyUnknownSender: ada pesan keluar ke leads ini yang pengirimnya tidak
// diketahui, jadi balasan berikutnya ditinjau dulu.
func (s *Store) ReplyUnknownSender(ctx context.Context, server, session string, l *Lead, now time.Time) (bool, error) {
	var out bool
	err := s.db.QueryRowContext(ctx, `SELECT `+unknownOut+` FROM (SELECT @server AS server, @session AS session, @contact AS contact, @contact || '@c.us' AS chat_id, @lead AS lead_id) j`,
		sql.Named("server", server), sql.Named("session", session), sql.Named("contact", l.Phone), sql.Named("lead", l.ID), sql.Named("now", now.Unix())).Scan(&out)
	return out, err
}
