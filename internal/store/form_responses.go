package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/forms"
)

// ---- Link personal ----

type FormLink struct {
	ID          int64  `json:"id"`
	FormID      int64  `json:"form_id"`
	FormTitle   string `json:"form_title"`
	FormSlug    string `json:"-"`
	LeadID      int64  `json:"lead_id"`
	LeadName    string `json:"lead_name"`
	TokenEnc    string `json:"-"`
	ExpiresAt   int64  `json:"expires_at"`
	RevokedAt   int64  `json:"revoked_at"`
	SentAt      int64  `json:"sent_at"`
	OpenedAt    int64  `json:"opened_at"`
	OpenCount   int    `json:"open_count"`
	Previews    int    `json:"preview_count"` // dibuka mesin pratinjau, bukan orang
	SubmittedAt int64  `json:"submitted_at"`
	CreatedAt   int64  `json:"created_at"`
	Status      string `json:"status"`
	URL         string `json:"url,omitempty"`
}

const linkCols = `SELECT k.id, k.form_id, f.title, f.slug, k.lead_id, l.name, k.token_enc, k.expires_at, k.revoked_at, k.sent_at, k.opened_at, k.open_count, k.preview_count, k.submitted_at, k.created_at
	FROM form_links k JOIN forms f ON f.id = k.form_id JOIN leads l ON l.id = k.lead_id WHERE f.deleted_at = 0 AND `

func scanLink(r scanner, now time.Time) (*FormLink, error) {
	var k FormLink
	err := r.Scan(&k.ID, &k.FormID, &k.FormTitle, &k.FormSlug, &k.LeadID, &k.LeadName, &k.TokenEnc, &k.ExpiresAt, &k.RevokedAt, &k.SentAt, &k.OpenedAt, &k.OpenCount, &k.Previews, &k.SubmittedAt, &k.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	switch {
	case k.RevokedAt > 0:
		k.Status = "revoked"
	case k.SubmittedAt > 0:
		k.Status = "submitted"
	case k.ExpiresAt > 0 && k.ExpiresAt <= now.Unix():
		k.Status = "expired"
	case k.OpenedAt > 0:
		k.Status = "opened"
	case k.SentAt > 0:
		k.Status = "sent"
	default:
		k.Status = "created"
	}
	return &k, nil
}

func (s *Store) AddFormLink(ctx context.Context, formID, leadID int64, token, enc string, expires int64, now time.Time) (int64, error) {
	r, err := s.db.ExecContext(ctx, `INSERT INTO form_links (form_id, lead_id, token_hash, token_enc, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		formID, leadID, hashToken(token), enc, expires, now.Unix())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) GetFormLink(ctx context.Context, id int64, now time.Time) (*FormLink, error) {
	return scanLink(s.db.QueryRowContext(ctx, linkCols+`k.id = ?`, id), now)
}

func (s *Store) FormLinkByToken(ctx context.Context, formID int64, token string, now time.Time) (*FormLink, error) {
	return scanLink(s.db.QueryRowContext(ctx, linkCols+`k.form_id = ? AND k.token_hash = ?`, formID, hashToken(token)), now)
}

func (s *Store) ListFormLinks(ctx context.Context, formID, leadID int64, limit, offset int, now time.Time) ([]*FormLink, int, error) {
	cond, args := `(?1 = 0 OR k.form_id = ?1) AND (?2 = 0 OR k.lead_id = ?2)`, []any{formID, leadID}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM form_links k JOIN forms f ON f.id = k.form_id WHERE f.deleted_at = 0 AND `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, linkCols+cond+` ORDER BY k.id DESC LIMIT ?3 OFFSET ?4`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []*FormLink{}
	for rows.Next() {
		k, err := scanLink(rows, now)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, k)
	}
	return out, total, rows.Err()
}

func (s *Store) RevokeFormLink(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE form_links SET revoked_at = ? WHERE id = ? AND revoked_at = 0`, now.Unix(), id)
	return err
}

func (s *Store) MarkFormLinkSent(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE form_links SET sent_at = ? WHERE id = ?`, now.Unix(), id)
	return err
}

// FormOpened mencatat formulir dibuka. human hanya kalau halamannya benar-benar
// dijalankan browser; mesin pratinjau link dihitung terpisah.
func (s *Store) FormOpened(ctx context.Context, formID, linkID int64, human bool, now time.Time) error {
	h, b := 0, 1
	if human {
		h, b = 1, 0
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO form_views (form_id, day, human, bot) VALUES (?, ?, ?, ?)
		ON CONFLICT(form_id, day) DO UPDATE SET human = human + excluded.human, bot = bot + excluded.bot`, formID, Day(now), h, b); err != nil {
		return err
	}
	if linkID == 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE form_links SET open_count = open_count + ?1, preview_count = preview_count + ?2,
		opened_at = CASE WHEN ?1 = 1 AND opened_at = 0 THEN ?3 ELSE opened_at END WHERE id = ?4`, h, b, now.Unix(), linkID)
	return err
}

// ---- File pengisi ----

func (s *Store) AddFormFile(ctx context.Context, formID int64, fieldID string, f forms.FileRef, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO form_files (id, form_id, field_id, filename, mimetype, size, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		f.ID, formID, fieldID, f.Name, f.Mimetype, f.Size, now.Unix())
	return err
}

// PendingFormFiles: file untuk formulir ini yang belum dilampirkan ke jawaban
// lain (responseID = jawaban yang sedang diubah, 0 = jawaban baru).
func (s *Store) PendingFormFiles(ctx context.Context, formID, responseID int64) (map[string]forms.FileRef, map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, field_id, filename, mimetype, size FROM form_files WHERE form_id = ? AND (response_id IS NULL OR response_id = ?)`, formID, responseID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	files, fields := map[string]forms.FileRef{}, map[string]string{}
	for rows.Next() {
		var f forms.FileRef
		var field string
		if err := rows.Scan(&f.ID, &field, &f.Name, &f.Mimetype, &f.Size); err != nil {
			return nil, nil, err
		}
		files[f.ID], fields[f.ID] = f, field
	}
	return files, fields, rows.Err()
}

// LooseFileBytes: ukuran semua unggahan yang belum dilampirkan ke jawaban.
func (s *Store) LooseFileBytes(ctx context.Context) (n int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size), 0) FROM form_files WHERE response_id IS NULL`).Scan(&n)
	return n, err
}

// ResponseFile: file yang terlampir di satu jawaban.
func (s *Store) ResponseFile(ctx context.Context, responseID int64, id string) (*forms.FileRef, error) {
	f := forms.FileRef{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT filename, mimetype, size FROM form_files WHERE id = ? AND response_id = ?`, id, responseID).Scan(&f.Name, &f.Mimetype, &f.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &f, err
}

// DropLooseFiles melepas file yang tidak jadi dilampirkan sejak sebelum itu,
// dan mengembalikan ID-nya supaya isinya dihapus dari disk.
func (s *Store) DropLooseFiles(ctx context.Context, before time.Time) ([]string, error) {
	return s.ids(ctx, `DELETE FROM form_files WHERE response_id IS NULL AND created_at < ? RETURNING id`, before.Unix())
}

func (s *Store) ids(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ---- Jawaban ----

// Tinjauan jawaban.
var ReviewStates = []string{"baru", "ditinjau", "selesai"}

// Proposal: isian yang berbeda dari data leads, menunggu diputuskan orang.
type Proposal struct {
	Attr  string `json:"attr"`
	Old   string `json:"old"`
	New   string `json:"new"`
	State string `json:"state"` // pending, accepted, rejected
}

type FormResponse struct {
	ID         int64         `json:"id"`
	FormID     int64         `json:"form_id"`
	FormTitle  string        `json:"form_title"`
	VersionID  int64         `json:"-"`
	Version    int           `json:"version"`
	LinkID     int64         `json:"link_id,omitempty"`
	LeadID     int64         `json:"lead_id,omitempty"`
	LeadName   string        `json:"lead_name,omitempty"`
	Product    string        `json:"product,omitempty"`
	Campaign   string        `json:"campaign,omitempty"`
	Respondent string        `json:"respondent,omitempty"`
	Channel    string        `json:"channel,omitempty"`
	Review     string        `json:"review_status"`
	Attention  bool          `json:"needs_attention"`
	Note       string        `json:"note"`
	Tags       []string      `json:"tags"`
	Proposals  []Proposal    `json:"proposed_changes"`
	Archived   bool          `json:"archived"`
	Edits      int           `json:"edits"`
	CreatedAt  int64         `json:"submitted_at"`
	UpdatedAt  int64         `json:"updated_at"`
	AIStatus   string        `json:"ai_status,omitempty"`
	Answers    []forms.Value `json:"answers"`
}

// Map: jawaban sebagai peta untuk menilai syarat.
func (r *FormResponse) Map() map[string]any {
	out := map[string]any{}
	for _, v := range r.Answers {
		out[v.FieldID] = v.Value
	}
	return out
}

type NewResponse struct {
	FormID, VersionID, LinkID, LeadID         int64
	SubmitKey, EditToken, Respondent, Channel string
	Attention                                 bool
	MaxResponses                              int  // 0 = tanpa batas
	Once                                      bool // satu jawaban per link atau nomor
	Answers                                   []forms.Value
}

var (
	ErrFormFull = errors.New("formulir ini sudah penuh")
	ErrAnswered = errors.New("formulir ini hanya bisa diisi sekali")
)

// AddResponse menyimpan jawaban dalam satu transaksi. Kunci kirim yang sama
// mengembalikan jawaban yang sudah ada (fresh = false), jadi tombol yang
// ditekan dua kali tidak membuat jawaban dobel.
func (s *Store) AddResponse(ctx context.Context, n NewResponse, now time.Time) (id int64, fresh bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT id FROM form_responses WHERE form_id = ? AND submit_key = ?`, n.FormID, n.SubmitKey).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	var total, mine int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM((?2 > 0 AND link_id = ?2) OR (?3 != '' AND respondent = ?3)), 0) FROM form_responses WHERE form_id = ?1`,
		n.FormID, n.LinkID, n.Respondent).Scan(&total, &mine); err != nil {
		return 0, false, err
	}
	if n.MaxResponses > 0 && total >= n.MaxResponses {
		return 0, false, ErrFormFull
	}
	if n.Once && mine > 0 {
		return 0, false, ErrAnswered
	}
	hash := ""
	if n.EditToken != "" {
		hash = hashToken(n.EditToken)
	}
	t := now.Unix()
	r, err := tx.ExecContext(ctx, `INSERT INTO form_responses (form_id, version_id, link_id, lead_id, submit_key, edit_hash, respondent, channel, attention, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, n.FormID, n.VersionID, nullID(n.LinkID), nullID(n.LeadID), n.SubmitKey, hash, n.Respondent, n.Channel, n.Attention, t, t)
	if err != nil {
		return 0, false, err
	}
	if id, err = r.LastInsertId(); err != nil {
		return 0, false, err
	}
	if err := putAnswers(ctx, tx, n.FormID, id, n.Answers); err != nil {
		return 0, false, err
	}
	if n.LinkID > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE form_links SET submitted_at = ? WHERE id = ?`, t, n.LinkID); err != nil {
			return 0, false, err
		}
	}
	if err := addEvent(ctx, tx, FormEvent{FormID: n.FormID, LinkID: n.LinkID, ResponseID: id, LeadID: n.LeadID, Kind: "submitted", Actor: "pengisi"}, now); err != nil {
		return 0, false, err
	}
	return id, true, tx.Commit()
}

func putAnswers(ctx context.Context, tx *sql.Tx, formID, id int64, answers []forms.Value) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM form_answers WHERE response_id = ?`, id); err != nil {
		return err
	}
	// File yang diganti dilepas; dibersihkan bersama unggahan yang tidak jadi.
	if _, err := tx.ExecContext(ctx, `UPDATE form_files SET response_id = NULL WHERE response_id = ?`, id); err != nil {
		return err
	}
	for i, v := range answers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO form_answers (response_id, field_id, pos, label, type, value, text) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, v.FieldID, i, v.Label, v.Type, toJSON(v.Value), v.Text); err != nil {
			return err
		}
		if v.Type == forms.File {
			r, err := tx.ExecContext(ctx, `UPDATE form_files SET response_id = ? WHERE id = ? AND form_id = ? AND response_id IS NULL`, id, v.Value, formID)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return errors.New("file sudah dipakai jawaban lain; unggah lagi")
			}
		}
	}
	return nil
}

// EditResponse mengganti isi jawaban oleh pengisinya sendiri.
func (s *Store) EditResponse(ctx context.Context, r *FormResponse, versionID int64, respondent string, attention bool, answers []forms.Value, now time.Time) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var edits int
	if err := tx.QueryRowContext(ctx, `UPDATE form_responses SET version_id = ?, edits = edits + 1, updated_at = ?, review = 'baru',
		attention = attention OR ?, respondent = COALESCE(NULLIF(?, ''), respondent) WHERE id = ? RETURNING edits`, versionID, now.Unix(), attention, respondent, r.ID).Scan(&edits); err != nil {
		return 0, err
	}
	if err := putAnswers(ctx, tx, r.FormID, r.ID, answers); err != nil {
		return 0, err
	}
	// Jawaban sebelumnya disimpan di riwayat supaya perubahannya bisa ditelusuri.
	old := make([]string, 0, len(r.Answers))
	for _, x := range r.Answers {
		old = append(old, x.Label+": "+x.Text)
	}
	if err := addEvent(ctx, tx, FormEvent{FormID: r.FormID, LinkID: r.LinkID, ResponseID: r.ID, LeadID: r.LeadID, Kind: "updated", Actor: "pengisi", Detail: "sebelumnya: " + strings.Join(old, "; ")}, now); err != nil {
		return 0, err
	}
	return edits, tx.Commit()
}

const respCols = `SELECT r.id, r.form_id, f.title, r.version_id, v.number, COALESCE(r.link_id, 0), COALESCE(r.lead_id, 0), COALESCE(l.name, ''), f.product, f.campaign, r.respondent, r.channel,
	r.review, r.attention, r.note, r.tags, r.proposals, r.archived, r.edits, r.created_at, r.updated_at, COALESCE(a.status, '')
	FROM form_responses r JOIN forms f ON f.id = r.form_id JOIN form_versions v ON v.id = r.version_id LEFT JOIN leads l ON l.id = r.lead_id
	LEFT JOIN form_ai_analyses a ON a.response_id = r.id WHERE f.deleted_at = 0 AND `

func scanResponse(r scanner) (*FormResponse, error) {
	var x FormResponse
	var tags, props string
	err := r.Scan(&x.ID, &x.FormID, &x.FormTitle, &x.VersionID, &x.Version, &x.LinkID, &x.LeadID, &x.LeadName, &x.Product, &x.Campaign, &x.Respondent, &x.Channel,
		&x.Review, &x.Attention, &x.Note, &tags, &props, &x.Archived, &x.Edits, &x.CreatedAt, &x.UpdatedAt, &x.AIStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	x.Answers = []forms.Value{}
	if err := json.Unmarshal([]byte(tags), &x.Tags); err != nil {
		return nil, err
	}
	return &x, json.Unmarshal([]byte(props), &x.Proposals)
}

func (s *Store) fillAnswers(ctx context.Context, list []*FormResponse) error {
	at := map[int64]*FormResponse{}
	for start := 0; start < len(list); start += 500 {
		part := list[start:min(start+500, len(list))]
		args := []any{}
		for _, r := range part {
			at[r.ID] = r
			args = append(args, r.ID)
		}
		rows, err := s.db.QueryContext(ctx, `SELECT response_id, field_id, label, type, value, text FROM form_answers WHERE response_id IN (?`+strings.Repeat(",?", len(args)-1)+`) ORDER BY response_id, pos`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var v forms.Value
			var raw string
			if err := rows.Scan(&id, &v.FieldID, &v.Label, &v.Type, &raw, &v.Text); err != nil {
				rows.Close()
				return err
			}
			if err := json.Unmarshal([]byte(raw), &v.Value); err != nil {
				rows.Close()
				return err
			}
			at[id].Answers = append(at[id].Answers, v)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetResponse(ctx context.Context, id int64) (*FormResponse, error) {
	return s.response(ctx, `r.id = ?`, id)
}

func (s *Store) ResponseByEditToken(ctx context.Context, formID int64, token string) (*FormResponse, error) {
	return s.response(ctx, `r.form_id = ? AND r.edit_hash = ?`, formID, hashToken(token))
}

func (s *Store) response(ctx context.Context, cond string, args ...any) (*FormResponse, error) {
	r, err := scanResponse(s.db.QueryRowContext(ctx, respCols+cond, args...))
	if err != nil {
		return nil, err
	}
	return r, s.fillAnswers(ctx, []*FormResponse{r})
}

type ResponseFilter struct {
	FormID, LeadID int64
	Q, Review, Tag string
	From, To       int64
	Archived       bool
	Oldest         bool
	Limit, Offset  int
	Version        int
	AttentionOnly  bool
}

func (f ResponseFilter) where() (string, []any) {
	where, args := []string{"r.archived = ?"}, []any{f.Archived}
	add := func(on bool, cond string, v ...any) {
		if on {
			where, args = append(where, cond), append(args, v...)
		}
	}
	add(f.FormID > 0, "r.form_id = ?", f.FormID)
	add(f.LeadID > 0, "r.lead_id = ?", f.LeadID)
	add(f.Review != "", "r.review = ?", f.Review)
	add(f.From > 0, "r.created_at >= ?", f.From)
	add(f.To > 0, "r.created_at < ?", f.To)
	add(f.Version > 0, "v.number = ?", f.Version)
	add(f.AttentionOnly, "r.attention = 1")
	add(f.Tag != "", "EXISTS (SELECT 1 FROM json_each(r.tags) j WHERE j.value = ?)", f.Tag)
	add(f.Q != "", "(EXISTS (SELECT 1 FROM form_answers x WHERE x.response_id = r.id AND instr(lower(x.text), lower(?)) > 0) OR instr(lower(COALESCE(l.name, '')), lower(?)) > 0)", f.Q, f.Q)
	return strings.Join(where, " AND "), args
}

func (s *Store) ListResponses(ctx context.Context, f ResponseFilter) ([]*FormResponse, int, error) {
	cond, args := f.where()
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM form_responses r JOIN forms f ON f.id = r.form_id JOIN form_versions v ON v.id = r.version_id LEFT JOIN leads l ON l.id = r.lead_id
		WHERE f.deleted_at = 0 AND `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := ` ORDER BY r.id DESC`
	if f.Oldest {
		order = ` ORDER BY r.id`
	}
	rows, err := s.db.QueryContext(ctx, respCols+cond+order+` LIMIT ? OFFSET ?`, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	out := []*FormResponse{}
	for rows.Next() {
		r, err := scanResponse(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, s.fillAnswers(ctx, out)
}

// AttentionCount: jawaban yang masih ditandai perlu perhatian.
func (s *Store) AttentionCount(ctx context.Context) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM form_responses r JOIN forms f ON f.id = r.form_id WHERE f.deleted_at = 0 AND r.attention = 1 AND r.archived = 0`).Scan(&n)
	return n, err
}

// SaveReview menyimpan bagian jawaban yang diatur admin.
func (s *Store) SaveReview(ctx context.Context, r *FormResponse, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE form_responses SET lead_id = ?, review = ?, attention = ?, note = ?, tags = ?, proposals = ?, archived = ?, updated_at = ? WHERE id = ?`,
		nullID(r.LeadID), r.Review, r.Attention, r.Note, toJSON(r.Tags), toJSON(r.Proposals), r.Archived, now.Unix(), r.ID)
	return err
}

// UnfiredResponses: jawaban yang pemicu workflow-nya belum diantrekan. Ditandai
// di baris jawabannya sendiri, jadi pemicu tidak hilang walau server mati tepat
// setelah jawaban tersimpan.
func (s *Store) UnfiredResponses(ctx context.Context) (ids []int64, fired []int, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, fired FROM form_responses WHERE fired < edits ORDER BY id LIMIT 50`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, nil, err
		}
		ids, fired = append(ids, id), append(fired, n)
	}
	return ids, fired, rows.Err()
}

func (s *Store) MarkFired(ctx context.Context, id int64, edits int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE form_responses SET fired = ? WHERE id = ?`, edits, id)
	return err
}

func (s *Store) SetProposals(ctx context.Context, id int64, p []Proposal) error {
	_, err := s.db.ExecContext(ctx, `UPDATE form_responses SET proposals = ? WHERE id = ?`, toJSON(p), id)
	return err
}

func (s *Store) SetAttention(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE form_responses SET attention = 1 WHERE id = ?`, id)
	return err
}

// LinkResponse menghubungkan jawaban ke leads, tanpa mengganti yang sudah ada.
func (s *Store) LinkResponse(ctx context.Context, id, leadID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE form_responses SET lead_id = ? WHERE id = ? AND lead_id IS NULL`, leadID, id)
	return err
}

// DeleteResponses menghapus permanen dan mengembalikan ID file yang harus
// dihapus dari disk.
func (s *Store) DeleteResponses(ctx context.Context, cond string, args ...any) (int, []string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `DELETE FROM form_files WHERE response_id IN (SELECT r.id FROM form_responses r WHERE `+cond+`) RETURNING id`, args...)
	if err != nil {
		return 0, nil, err
	}
	files := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, nil, err
		}
		files = append(files, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	r, err := tx.ExecContext(ctx, `DELETE FROM form_responses AS r WHERE `+cond, args...)
	if err != nil {
		return 0, nil, err
	}
	n, _ := r.RowsAffected()
	return int(n), files, tx.Commit()
}

func (s *Store) DeleteResponse(ctx context.Context, id int64) ([]string, error) {
	n, files, err := s.DeleteResponses(ctx, `r.id = ?`, id)
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	return files, err
}

func (s *Store) DeleteOldResponses(ctx context.Context, formID int64, before time.Time) (int, []string, error) {
	return s.DeleteResponses(ctx, `r.form_id = ? AND r.created_at < ?`, formID, before.Unix())
}

// ---- Riwayat ----

type FormEvent struct {
	TS         int64  `json:"ts"`
	FormID     int64  `json:"form_id"`
	LinkID     int64  `json:"link_id,omitempty"`
	ResponseID int64  `json:"response_id,omitempty"`
	LeadID     int64  `json:"lead_id,omitempty"`
	Kind       string `json:"kind"`
	Actor      string `json:"actor"`
	Detail     string `json:"detail,omitempty"`
}

func addEvent(ctx context.Context, db execer, e FormEvent, now time.Time) error {
	_, err := db.ExecContext(ctx, `INSERT INTO form_events (ts, form_id, link_id, response_id, lead_id, kind, actor, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		now.Unix(), e.FormID, nullID(e.LinkID), nullID(e.ResponseID), nullID(e.LeadID), e.Kind, e.Actor, e.Detail)
	return err
}

func (s *Store) AddFormEvent(ctx context.Context, e FormEvent, now time.Time) error {
	return addEvent(ctx, s.db, e, now)
}

func (s *Store) FormEvents(ctx context.Context, responseID, leadID int64) ([]FormEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT ts, form_id, COALESCE(link_id, 0), COALESCE(response_id, 0), COALESCE(lead_id, 0), kind, actor, detail FROM form_events
		WHERE (?1 > 0 AND response_id = ?1) OR (?2 > 0 AND lead_id = ?2) ORDER BY id DESC LIMIT 100`, responseID, leadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FormEvent{}
	for rows.Next() {
		var e FormEvent
		if err := rows.Scan(&e.TS, &e.FormID, &e.LinkID, &e.ResponseID, &e.LeadID, &e.Kind, &e.Actor, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---- Antrean workflow ----

type WorkflowRun struct {
	ID         int64        `json:"id"`
	FormID     int64        `json:"form_id"`
	ResponseID int64        `json:"response_id"`
	Event      string       `json:"event"`
	Rule       string       `json:"rule"`
	Action     forms.Action `json:"action"`
	Key        string       `json:"-"`
	Status     string       `json:"status"`
	Attempts   int          `json:"attempts"`
	NextAt     int64        `json:"next_at,omitempty"`
	Detail     string       `json:"detail"`
	CreatedAt  int64        `json:"created_at"`
	FinishedAt int64        `json:"finished_at,omitempty"`
}

// QueueRuns memasukkan tindakan ke antrean; kunci yang sama dilewati, jadi satu
// kejadian tidak pernah dijalankan dua kali.
func (s *Store) QueueRuns(ctx context.Context, runs []WorkflowRun, now time.Time) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for _, r := range runs {
		res, err := tx.ExecContext(ctx, `INSERT INTO form_workflow_runs (form_id, response_id, event, rule_name, action, type, run_key, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(run_key) DO NOTHING`, r.FormID, r.ResponseID, r.Event, r.Rule, toJSON(r.Action), r.Action.Type, r.Key, now.Unix())
		if err != nil {
			return 0, err
		}
		c, _ := res.RowsAffected()
		n += int(c)
	}
	return n, tx.Commit()
}

const runCols = `SELECT q.id, q.form_id, q.response_id, q.event, q.rule_name, q.action, q.run_key, q.status, q.attempts, q.next_at, q.detail, q.created_at, q.finished_at FROM form_workflow_runs q `

func (s *Store) runs(ctx context.Context, q string, args ...any) ([]*WorkflowRun, error) {
	rows, err := s.db.QueryContext(ctx, runCols+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*WorkflowRun{}
	for rows.Next() {
		var r WorkflowRun
		var raw string
		if err := rows.Scan(&r.ID, &r.FormID, &r.ResponseID, &r.Event, &r.Rule, &raw, &r.Key, &r.Status, &r.Attempts, &r.NextAt, &r.Detail, &r.CreatedAt, &r.FinishedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &r.Action); err != nil {
			return nil, err
		}
		out = append(out, &r)
	}
	return out, rows.Err()
}

// NextRun: tindakan berikutnya yang boleh jalan. Tindakan yang menghubungkan
// atau mengisi leads menahan tindakan sesudahnya di jawaban yang sama; yang
// lain (mis. webhook yang sedang diulang) tidak.
func (s *Store) NextRun(ctx context.Context, now time.Time) (*WorkflowRun, error) {
	list, err := s.runs(ctx, `WHERE q.status = 'pending' AND q.next_at <= ? AND NOT EXISTS (SELECT 1 FROM form_workflow_runs p
		WHERE p.response_id = q.response_id AND p.id < q.id AND p.status = 'pending' AND p.type IN ('link_lead','create_lead','update_lead')) ORDER BY q.id LIMIT 1`, now.Unix())
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return list[0], nil
}

func (s *Store) SaveRun(ctx context.Context, r *WorkflowRun) error {
	_, err := s.db.ExecContext(ctx, `UPDATE form_workflow_runs SET status = ?, attempts = ?, next_at = ?, detail = ?, finished_at = ? WHERE id = ?`,
		r.Status, r.Attempts, r.NextAt, r.Detail, r.FinishedAt, r.ID)
	return err
}

func (s *Store) WorkflowRuns(ctx context.Context, formID, responseID int64, status string, limit, offset int) ([]*WorkflowRun, error) {
	return s.runs(ctx, `WHERE (?1 = 0 OR q.form_id = ?1) AND (?2 = 0 OR q.response_id = ?2) AND (?3 = '' OR q.status = ?3) ORDER BY q.id DESC LIMIT ?4 OFFSET ?5`, formID, responseID, status, limit, offset)
}

// RetryRun mengulang tindakan yang gagal.
func (s *Store) RetryRun(ctx context.Context, id int64) error {
	r, err := s.db.ExecContext(ctx, `UPDATE form_workflow_runs SET status = 'pending', attempts = 0, next_at = 0, finished_at = 0 WHERE id = ? AND status = 'failed'`, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return errors.New("hanya tindakan yang gagal yang bisa diulang")
	}
	return nil
}

// ---- Analisis AI ----

type FormAnalysis struct {
	ResponseID int64           `json:"response_id"`
	Status     string          `json:"status"`
	Result     json.RawMessage `json:"result"`
	Error      string          `json:"error,omitempty"`
	Attempts   int             `json:"attempts"`
	NextAt     int64           `json:"-"`
	Model      string          `json:"model,omitempty"`
	UpdatedAt  int64           `json:"updated_at"`
}

// QueueAnalysis meminta analisis (ulang). Hasil lama tetap ada sampai diganti.
func (s *Store) QueueAnalysis(ctx context.Context, responseID int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO form_ai_analyses (response_id, status, updated_at) VALUES (?, 'pending', ?)
		ON CONFLICT(response_id) DO UPDATE SET status = 'pending', attempts = 0, next_at = 0, error = '', updated_at = excluded.updated_at WHERE status != 'processing'`, responseID, now.Unix())
	return err
}

const analysisCols = `SELECT response_id, status, result, error, attempts, next_at, model, updated_at FROM form_ai_analyses `

func scanAnalysis(r scanner) (*FormAnalysis, error) {
	var a FormAnalysis
	var raw string
	err := r.Scan(&a.ResponseID, &a.Status, &raw, &a.Error, &a.Attempts, &a.NextAt, &a.Model, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	a.Result = json.RawMessage(raw)
	return &a, err
}

func (s *Store) GetAnalysis(ctx context.Context, responseID int64) (*FormAnalysis, error) {
	return scanAnalysis(s.db.QueryRowContext(ctx, analysisCols+`WHERE response_id = ?`, responseID))
}

// ClaimAnalysis mengambil satu antrean dan menandainya sedang dikerjakan.
func (s *Store) ClaimAnalysis(ctx context.Context, now time.Time) (*FormAnalysis, error) {
	return scanAnalysis(s.db.QueryRowContext(ctx, `UPDATE form_ai_analyses SET status = 'processing', updated_at = ?1 WHERE response_id =
		(SELECT response_id FROM form_ai_analyses WHERE status = 'pending' AND next_at <= ?1 ORDER BY updated_at, response_id LIMIT 1)
		RETURNING response_id, status, result, error, attempts, next_at, model, updated_at`, now.Unix()))
}

func (s *Store) SaveAnalysis(ctx context.Context, a *FormAnalysis, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE form_ai_analyses SET status = ?, result = ?, error = ?, attempts = ?, next_at = ?, model = ?, updated_at = ? WHERE response_id = ?`,
		a.Status, string(a.Result), a.Error, a.Attempts, a.NextAt, a.Model, now.Unix(), a.ResponseID)
	return err
}
