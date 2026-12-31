package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/forms"
)

// Formulir dinamis. Definisi disimpan sebagai JSON (draft dan tiap versi),
// jawaban sebagai satu baris per pertanyaan. Menambah pertanyaan tidak pernah
// menambah kolom.
const formSchema = `
CREATE TABLE IF NOT EXISTS brand_assets (
	id         TEXT PRIMARY KEY,
	kind       TEXT NOT NULL,
	filename   TEXT NOT NULL,
	mimetype   TEXT NOT NULL,
	size       INTEGER NOT NULL,
	width      INTEGER NOT NULL DEFAULT 0,
	height     INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS forms (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	slug         TEXT NOT NULL,
	title        TEXT NOT NULL,
	status       TEXT NOT NULL DEFAULT 'draft',
	category     TEXT NOT NULL DEFAULT '',
	product      TEXT NOT NULL DEFAULT '',
	campaign     TEXT NOT NULL DEFAULT '',
	draft        TEXT NOT NULL,
	settings     TEXT NOT NULL,
	workflow     TEXT NOT NULL,
	rev          INTEGER NOT NULL DEFAULT 1,
	version_id   INTEGER NOT NULL DEFAULT 0,
	created_at   INTEGER NOT NULL,
	updated_at   INTEGER NOT NULL,
	published_at INTEGER NOT NULL DEFAULT 0,
	deleted_at   INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS forms_status ON forms(deleted_at, status, updated_at);

-- Semua slug yang pernah dipakai, supaya link lama tetap terbuka.
CREATE TABLE IF NOT EXISTS form_slugs (
	slug    TEXT PRIMARY KEY,
	form_id INTEGER NOT NULL REFERENCES forms(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS form_versions (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	form_id    INTEGER NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
	number     INTEGER NOT NULL,
	definition TEXT NOT NULL,
	actor      TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	UNIQUE (form_id, number)
);

CREATE TABLE IF NOT EXISTS form_links (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	form_id      INTEGER NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
	lead_id      INTEGER NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
	token_hash   TEXT NOT NULL UNIQUE,
	token_enc    TEXT NOT NULL,
	expires_at   INTEGER NOT NULL DEFAULT 0,
	revoked_at   INTEGER NOT NULL DEFAULT 0,
	sent_at      INTEGER NOT NULL DEFAULT 0,
	opened_at    INTEGER NOT NULL DEFAULT 0,
	open_count   INTEGER NOT NULL DEFAULT 0,
	preview_count INTEGER NOT NULL DEFAULT 0,
	submitted_at INTEGER NOT NULL DEFAULT 0,
	created_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS form_links_form ON form_links(form_id, id);
CREATE INDEX IF NOT EXISTS form_links_lead ON form_links(lead_id);

CREATE TABLE IF NOT EXISTS form_responses (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	form_id     INTEGER NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
	version_id  INTEGER NOT NULL REFERENCES form_versions(id),
	link_id     INTEGER REFERENCES form_links(id) ON DELETE SET NULL,
	lead_id     INTEGER REFERENCES leads(id) ON DELETE SET NULL,
	submit_key  TEXT NOT NULL,
	edit_hash   TEXT NOT NULL DEFAULT '',
	respondent  TEXT NOT NULL DEFAULT '', -- nomor yang diisi; kosong = tidak dikenal
	channel     TEXT NOT NULL DEFAULT '',
	review      TEXT NOT NULL DEFAULT 'baru',
	attention   INTEGER NOT NULL DEFAULT 0,
	note        TEXT NOT NULL DEFAULT '',
	tags        TEXT NOT NULL DEFAULT '[]',
	proposals   TEXT NOT NULL DEFAULT '[]',
	archived    INTEGER NOT NULL DEFAULT 0,
	edits       INTEGER NOT NULL DEFAULT 0,
	fired       INTEGER NOT NULL DEFAULT -1, -- pemicu workflow sudah diantrekan sampai perubahan ke-n
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL,
	UNIQUE (form_id, submit_key)
);
CREATE INDEX IF NOT EXISTS form_responses_form ON form_responses(form_id, created_at);
CREATE INDEX IF NOT EXISTS form_responses_unfired ON form_responses(id) WHERE fired < edits;
CREATE INDEX IF NOT EXISTS form_responses_lead ON form_responses(lead_id);

CREATE TABLE IF NOT EXISTS form_answers (
	response_id INTEGER NOT NULL REFERENCES form_responses(id) ON DELETE CASCADE,
	field_id    TEXT NOT NULL,
	pos         INTEGER NOT NULL,
	label       TEXT NOT NULL,
	type        TEXT NOT NULL,
	value       TEXT NOT NULL,
	text        TEXT NOT NULL,
	PRIMARY KEY (response_id, field_id)
);

-- Isinya di disk (<data>/media/forms). response_id kosong = baru diunggah,
-- dibuang kalau formulirnya tidak jadi dikirim.
CREATE TABLE IF NOT EXISTS form_files (
	id          TEXT PRIMARY KEY,
	form_id     INTEGER NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
	field_id    TEXT NOT NULL,
	response_id INTEGER REFERENCES form_responses(id) ON DELETE SET NULL,
	filename    TEXT NOT NULL,
	mimetype    TEXT NOT NULL,
	size        INTEGER NOT NULL,
	created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS form_files_response ON form_files(response_id, created_at);

CREATE TABLE IF NOT EXISTS form_workflow_runs (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	form_id     INTEGER NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
	response_id INTEGER NOT NULL REFERENCES form_responses(id) ON DELETE CASCADE,
	event       TEXT NOT NULL,
	rule_name   TEXT NOT NULL,
	action      TEXT NOT NULL,
	type        TEXT NOT NULL,
	run_key     TEXT NOT NULL UNIQUE,
	status      TEXT NOT NULL DEFAULT 'pending', -- pending, done, skipped, failed
	attempts    INTEGER NOT NULL DEFAULT 0,
	next_at     INTEGER NOT NULL DEFAULT 0,
	detail      TEXT NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS form_runs_due ON form_workflow_runs(status, next_at);
CREATE INDEX IF NOT EXISTS form_runs_response ON form_workflow_runs(response_id, id);

CREATE TABLE IF NOT EXISTS form_events (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	ts          INTEGER NOT NULL,
	form_id     INTEGER NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
	link_id     INTEGER REFERENCES form_links(id) ON DELETE CASCADE,
	response_id INTEGER REFERENCES form_responses(id) ON DELETE CASCADE,
	lead_id     INTEGER REFERENCES leads(id) ON DELETE CASCADE,
	kind        TEXT NOT NULL,
	actor       TEXT NOT NULL DEFAULT '',
	detail      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS form_events_response ON form_events(response_id, id);
CREATE INDEX IF NOT EXISTS form_events_lead ON form_events(lead_id, id);

CREATE TABLE IF NOT EXISTS form_views (
	form_id INTEGER NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
	day     TEXT NOT NULL,
	human   INTEGER NOT NULL DEFAULT 0,
	bot     INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (form_id, day)
);

CREATE TABLE IF NOT EXISTS form_ai_analyses (
	response_id INTEGER PRIMARY KEY REFERENCES form_responses(id) ON DELETE CASCADE,
	status      TEXT NOT NULL, -- pending, processing, completed, failed
	result      TEXT NOT NULL DEFAULT 'null',
	error       TEXT NOT NULL DEFAULT '',
	attempts    INTEGER NOT NULL DEFAULT 0,
	next_at     INTEGER NOT NULL DEFAULT 0,
	model       TEXT NOT NULL DEFAULT '',
	updated_at  INTEGER NOT NULL
);
-- Server berhenti di tengah analisis: ulangi.
UPDATE form_ai_analyses SET status = 'pending' WHERE status = 'processing';

CREATE TABLE IF NOT EXISTS lead_tags (
	lead_id INTEGER NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
	tag     TEXT NOT NULL,
	PRIMARY KEY (lead_id, tag)
);
CREATE TABLE IF NOT EXISTS lead_fields (
	lead_id    INTEGER NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
	key        TEXT NOT NULL,
	value      TEXT NOT NULL,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (lead_id, key)
);
`

// ErrConflict: data berubah sejak dibaca.
var ErrConflict = errors.New("formulir sudah berubah sejak dibuka; muat ulang dulu")

type Form struct {
	ID          int64            `json:"id"`
	Slug        string           `json:"slug"`
	Title       string           `json:"title"`
	Status      string           `json:"status"`
	Rev         int64            `json:"rev"`
	Draft       forms.Definition `json:"definition"`
	Settings    forms.Settings   `json:"settings"`
	Workflow    forms.Workflow   `json:"workflow"`
	VersionID   int64            `json:"-"`
	Version     int              `json:"version"` // 0 = belum pernah dipublikasikan
	Changed     bool             `json:"has_unpublished_changes"`
	CreatedAt   int64            `json:"created_at"`
	UpdatedAt   int64            `json:"updated_at"`
	PublishedAt int64            `json:"published_at"`
	Responses   int              `json:"responses"`
	LastAt      int64            `json:"last_response_at"`
}

const formCols = `f.id, f.slug, f.title, f.status, f.rev, f.draft, f.settings, f.workflow, f.version_id, COALESCE(v.number, 0),
	f.version_id > 0 AND f.draft != COALESCE(v.definition, ''), f.created_at, f.updated_at, f.published_at,
	(SELECT COUNT(*) FROM form_responses r WHERE r.form_id = f.id), COALESCE((SELECT MAX(created_at) FROM form_responses r WHERE r.form_id = f.id), 0)`

const formFrom = ` FROM forms f LEFT JOIN form_versions v ON v.id = f.version_id `

type scanner interface{ Scan(...any) error }

func scanForm(r scanner) (*Form, error) {
	var f Form
	var draft, settings, workflow string
	err := r.Scan(&f.ID, &f.Slug, &f.Title, &f.Status, &f.Rev, &draft, &settings, &workflow, &f.VersionID, &f.Version, &f.Changed,
		&f.CreatedAt, &f.UpdatedAt, &f.PublishedAt, &f.Responses, &f.LastAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	for _, x := range []struct {
		raw string
		v   any
	}{{draft, &f.Draft}, {settings, &f.Settings}, {workflow, &f.Workflow}} {
		if err := json.Unmarshal([]byte(x.raw), x.v); err != nil {
			return nil, fmt.Errorf("isi formulir %d rusak: %w", f.ID, err)
		}
	}
	return &f, nil
}

func (s *Store) GetForm(ctx context.Context, id int64) (*Form, error) {
	return scanForm(s.db.QueryRowContext(ctx, `SELECT `+formCols+formFrom+`WHERE f.id = ? AND f.deleted_at = 0`, id))
}

// FormBySlug menerima slug sekarang maupun slug lama.
func (s *Store) FormBySlug(ctx context.Context, slug string) (*Form, error) {
	return scanForm(s.db.QueryRowContext(ctx, `SELECT `+formCols+formFrom+`WHERE f.id = (SELECT form_id FROM form_slugs WHERE slug = ?) AND f.deleted_at = 0`, slug))
}

type FormFilter struct {
	Status, Q, Category, Product, Campaign string
	Limit, Offset                          int
}

func (s *Store) ListForms(ctx context.Context, f FormFilter) ([]*Form, int, error) {
	where, args := []string{"f.deleted_at = 0"}, []any{}
	add := func(cond string, v string) {
		if v != "" {
			where, args = append(where, cond), append(args, v)
		}
	}
	if f.Status == "" {
		where = append(where, "f.status != 'archived'")
	} else if f.Status != "all" {
		add("f.status = ?", f.Status)
	}
	add("f.category = ?", f.Category)
	add("f.product = ?", f.Product)
	add("f.campaign = ?", f.Campaign)
	if f.Q != "" {
		where, args = append(where, `(instr(lower(f.title), lower(?)) > 0 OR instr(f.slug, lower(?)) > 0 OR instr(lower(f.product), lower(?)) > 0 OR instr(lower(f.campaign), lower(?)) > 0)`), append(args, f.Q, f.Q, f.Q, f.Q)
	}
	cond := `WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM forms f `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+formCols+formFrom+cond+` ORDER BY f.updated_at DESC, f.id DESC LIMIT ? OFFSET ?`, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []*Form{}
	for rows.Next() {
		x, err := scanForm(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}

// FormRetention: formulir yang membatasi masa simpan jawaban (hari). Yang sudah
// dihapus ikut, karena jawabannya masih tersimpan.
func (s *Store) FormRetention(ctx context.Context) (map[int64]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, json_extract(settings, '$.retention_days') FROM forms WHERE json_extract(settings, '$.retention_days') > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var days int
		if err := rows.Scan(&id, &days); err != nil {
			return nil, err
		}
		out[id] = days
	}
	return out, rows.Err()
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint")
}

func (s *Store) CreateForm(ctx context.Context, f *Form, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t := now.Unix()
	r, err := tx.ExecContext(ctx, `INSERT INTO forms (slug, title, status, category, product, campaign, draft, settings, workflow, created_at, updated_at)
		VALUES (?, ?, 'draft', ?, ?, ?, ?, ?, ?, ?, ?)`, f.Slug, f.Draft.Title, f.Settings.Category, f.Settings.Product, f.Settings.Campaign,
		toJSON(f.Draft), toJSON(f.Settings), toJSON(f.Workflow), t, t)
	if err != nil {
		return err
	}
	if f.ID, err = r.LastInsertId(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO form_slugs (slug, form_id) VALUES (?, ?)`, f.Slug, f.ID); isUnique(err) {
		return ErrExists
	} else if err != nil {
		return err
	}
	return tx.Commit()
}

// SaveForm menyimpan draft, pengaturan, workflow, slug, dan status, asal belum
// diubah pihak lain sejak dibaca (rev).
func (s *Store) SaveForm(ctx context.Context, f *Form, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := saveForm(ctx, tx, f, now); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	f.Rev++
	return nil
}

func saveForm(ctx context.Context, tx *sql.Tx, f *Form, now time.Time) error {
	r, err := tx.ExecContext(ctx, `UPDATE forms SET slug = ?, title = ?, status = ?, category = ?, product = ?, campaign = ?, draft = ?, settings = ?, workflow = ?,
		version_id = ?, published_at = ?, rev = rev + 1, updated_at = ? WHERE id = ? AND rev = ? AND deleted_at = 0`,
		f.Slug, f.Draft.Title, f.Status, f.Settings.Category, f.Settings.Product, f.Settings.Campaign, toJSON(f.Draft), toJSON(f.Settings), toJSON(f.Workflow),
		f.VersionID, f.PublishedAt, now.Unix(), f.ID, f.Rev)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrConflict
	}
	// Slug lama milik formulir ini sendiri boleh dipakai lagi.
	r, err = tx.ExecContext(ctx, `INSERT INTO form_slugs (slug, form_id) VALUES (?, ?) ON CONFLICT(slug) DO UPDATE SET form_id = form_id WHERE form_id = excluded.form_id`, f.Slug, f.ID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrExists
	}
	return nil
}

// PublishForm membekukan draft jadi versi baru (kalau isinya berubah) dan
// membuka formulirnya. Formulir yang sengaja ditutup tetap tertutup.
func (s *Store) PublishForm(ctx context.Context, f *Form, actor string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if f.VersionID == 0 || f.Changed {
		if err := tx.QueryRowContext(ctx, `INSERT INTO form_versions (form_id, number, definition, actor, created_at)
			VALUES (?1, 1 + COALESCE((SELECT MAX(number) FROM form_versions WHERE form_id = ?1), 0), ?2, ?3, ?4) RETURNING id, number`,
			f.ID, toJSON(f.Draft), actor, now.Unix()).Scan(&f.VersionID, &f.Version); err != nil {
			return err
		}
	}
	if f.Status != forms.Closed {
		f.Status = forms.Published
	}
	f.PublishedAt = now.Unix()
	if err := saveForm(ctx, tx, f, now); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	f.Rev++
	f.Changed = false
	return nil
}

func (s *Store) DeleteForm(ctx context.Context, id int64, now time.Time) error {
	r, err := s.db.ExecContext(ctx, `UPDATE forms SET deleted_at = ?, status = 'archived', rev = rev + 1 WHERE id = ? AND deleted_at = 0`, now.Unix(), id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type FormVersion struct {
	ID         int64            `json:"-"`
	Number     int              `json:"version"`
	Actor      string           `json:"published_by"`
	CreatedAt  int64            `json:"published_at"`
	Responses  int              `json:"responses"`
	Current    bool             `json:"current"`
	Definition forms.Definition `json:"definition"`
}

const versionCols = `v.id, v.number, v.actor, v.created_at, (SELECT COUNT(*) FROM form_responses r WHERE r.version_id = v.id), v.id = f.version_id, v.definition
	FROM form_versions v JOIN forms f ON f.id = v.form_id WHERE f.deleted_at = 0 AND `

func scanVersion(r scanner) (*FormVersion, error) {
	var v FormVersion
	var raw string
	err := r.Scan(&v.ID, &v.Number, &v.Actor, &v.CreatedAt, &v.Responses, &v.Current, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, json.Unmarshal([]byte(raw), &v.Definition)
}

func (s *Store) FormVersions(ctx context.Context, formID int64) ([]*FormVersion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+versionCols+`v.form_id = ? ORDER BY v.number DESC`, formID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*FormVersion{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) FormVersion(ctx context.Context, formID int64, number int) (*FormVersion, error) {
	return scanVersion(s.db.QueryRowContext(ctx, `SELECT `+versionCols+`v.form_id = ? AND v.number = ?`, formID, number))
}

func (s *Store) FormVersionByID(ctx context.Context, id int64) (*FormVersion, error) {
	return scanVersion(s.db.QueryRowContext(ctx, `SELECT `+versionCols+`v.id = ?`, id))
}

// ---- Brand ----

type BrandAsset struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Filename  string `json:"filename"`
	Mimetype  string `json:"mimetype"`
	Size      int64  `json:"size"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	CreatedAt int64  `json:"created_at"`
}

const assetCols = `SELECT id, kind, filename, mimetype, size, width, height, created_at FROM brand_assets `

func scanAsset(r scanner) (*BrandAsset, error) {
	var a BrandAsset
	err := r.Scan(&a.ID, &a.Kind, &a.Filename, &a.Mimetype, &a.Size, &a.Width, &a.Height, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

func (s *Store) AddBrandAsset(ctx context.Context, a BrandAsset) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO brand_assets (id, kind, filename, mimetype, size, width, height, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Kind, a.Filename, a.Mimetype, a.Size, a.Width, a.Height, a.CreatedAt)
	return err
}

func (s *Store) GetBrandAsset(ctx context.Context, id string) (*BrandAsset, error) {
	return scanAsset(s.db.QueryRowContext(ctx, assetCols+`WHERE id = ?`, id))
}

func (s *Store) ListBrandAssets(ctx context.Context) ([]*BrandAsset, error) {
	rows, err := s.db.QueryContext(ctx, assetCols+`ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*BrandAsset{}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) DeleteBrandAsset(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM brand_assets WHERE id = ?`, id)
	return err
}

// ---- Data tambahan leads ----

type LeadExtra struct {
	Tags   []string          `json:"tags"`
	Fields map[string]string `json:"fields"`
}

func (s *Store) LeadExtra(ctx context.Context, leadID int64) (*LeadExtra, error) {
	out := &LeadExtra{Tags: []string{}, Fields: map[string]string{}}
	rows, err := s.db.QueryContext(ctx, `SELECT '', tag FROM lead_tags WHERE lead_id = ?1 UNION ALL SELECT key, value FROM lead_fields WHERE lead_id = ?1 ORDER BY 1, 2`, leadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		if k == "" {
			out.Tags = append(out.Tags, v)
		} else {
			out.Fields[k] = v
		}
	}
	return out, rows.Err()
}

func (s *Store) TagLead(ctx context.Context, leadID int64, tag string, on bool) error {
	q := `DELETE FROM lead_tags WHERE lead_id = ? AND tag = ?`
	if on {
		q = `INSERT INTO lead_tags (lead_id, tag) VALUES (?, ?) ON CONFLICT DO NOTHING`
	}
	_, err := s.db.ExecContext(ctx, q, leadID, tag)
	return err
}

// SetLeadAttr mengisi satu data leads. onlyEmpty: jangan menimpa yang sudah
// ada. Nomor utama tidak pernah diubah di sini karena riwayat chat, STOP, dan
// nomor pemegangnya terikat ke nomor itu.
func (s *Store) SetLeadAttr(ctx context.Context, leadID int64, attr, value string, onlyEmpty bool, now time.Time) error {
	if attr == "name" || attr == "address" {
		q := `UPDATE leads SET ` + attr + ` = ?, updated_at = ? WHERE id = ?`
		if onlyEmpty {
			q += ` AND ` + attr + ` = ''`
		}
		_, err := s.db.ExecContext(ctx, q, value, now.Unix(), leadID)
		return err
	}
	if attr == "phone" {
		attr = "phone_other"
	}
	q := `INSERT INTO lead_fields (lead_id, key, value, updated_at) VALUES (?, ?, ?, ?) ON CONFLICT(lead_id, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`
	if onlyEmpty {
		q += ` WHERE value = ''`
	}
	_, err := s.db.ExecContext(ctx, q, leadID, strings.TrimPrefix(attr, "custom:"), value, now.Unix())
	return err
}

// FlagHandover menandai leads perlu ditangani orang, di daftar yang sama
// dengan permintaan dari analisis AI.
func (s *Store) FlagHandover(ctx context.Context, leadID int64, reason string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO lead_insights (lead_id, handover, handover_reason, source, updated_at) VALUES (?, 1, ?, 'formulir', ?)
		ON CONFLICT(lead_id) DO UPDATE SET handover = 1, handover_reason = excluded.handover_reason, updated_at = excluded.updated_at`, leadID, reason, now.Unix())
	return err
}
