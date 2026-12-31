package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/forms"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Sisi publik formulir: apa yang boleh dilihat pengisi, dan menerima jawaban.

// PublicForm adalah formulir yang sedang dibuka seseorang.
type PublicForm struct {
	Form    *store.Form
	Def     forms.Definition
	Version int64
	Link    *store.FormLink
	Editing *store.FormResponse // jawaban yang sedang diubah pengisinya
	Preview bool
	// Closed: alasan formulir tidak bisa diisi; kosong = terbuka.
	Closed string
	lead   *store.Lead
	extra  *store.LeadExtra
}

func (a *App) formClosed(f *store.Form) string {
	s, now := f.Settings, a.now().Unix()
	switch {
	case f.Status != forms.Published || !s.Accept:
		return "Formulir ini sudah ditutup."
	case s.StartAt > now:
		return "Formulir ini belum dibuka."
	case s.EndAt > 0 && s.EndAt <= now:
		return "Formulir ini sudah ditutup."
	case s.MaxResponses > 0 && f.Responses >= s.MaxResponses:
		return "Formulir ini sudah penuh."
	}
	return ""
}

// OpenForm mencari formulir dari alamatnya. Token yang salah dijawab sama
// seperti formulir yang tidak ada, supaya token tidak bisa ditebak-tebak.
func (a *App) OpenForm(ctx context.Context, slug, token string) (*PublicForm, error) {
	f, err := a.Store.FormBySlug(ctx, strings.ToLower(slug))
	if err != nil {
		return nil, err
	}
	if f.VersionID == 0 || f.Status == forms.Draft {
		return nil, store.ErrNotFound
	}
	v, err := a.Store.FormVersionByID(ctx, f.VersionID)
	if err != nil {
		return nil, err
	}
	p := &PublicForm{Form: f, Def: v.Definition, Version: v.ID, Closed: a.formClosed(f)}
	if token == "" {
		return p, nil
	}
	p.Link, err = a.Store.FormLinkByToken(ctx, f.ID, token, a.now())
	if errors.Is(err, store.ErrNotFound) {
		p.Link = nil
		if p.Editing, err = a.Store.ResponseByEditToken(ctx, f.ID, token); err != nil {
			return nil, err
		}
		// Batas jumlah tidak berlaku untuk jawaban yang sudah masuk.
		if f.Responses >= f.Settings.MaxResponses && f.Settings.MaxResponses > 0 {
			f.Settings.MaxResponses = 0
			p.Closed = a.formClosed(f)
		}
		if !f.Settings.AllowEdit && p.Closed == "" {
			p.Closed = "Jawaban ini tidak bisa diubah lagi."
		}
	} else if err != nil {
		return nil, err
	}
	if k := p.Link; k != nil {
		switch {
		case k.Status == "revoked" || k.Status == "expired" || k.ExpiresAt > 0 && k.ExpiresAt <= a.now().Unix():
			p.Closed = "Link ini sudah tidak berlaku. Minta link baru ke pengirimnya."
		case k.SubmittedAt > 0 && !f.Settings.AllowMultiple:
			p.Closed = "Formulir ini sudah Anda isi. Terima kasih."
		}
	}
	id := int64(0)
	if p.Link != nil {
		id = p.Link.LeadID
	} else if p.Editing != nil && p.Editing.LinkID > 0 {
		id = p.Editing.LeadID
	}
	if id > 0 && p.Closed == "" && f.Settings.Contact != forms.ContactAnonymous {
		if p.lead, err = a.Store.GetLead(ctx, id); err != nil {
			return nil, err
		}
		if p.extra, err = a.Store.LeadExtra(ctx, id); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// OpenPreview menampilkan draft; tidak bisa dikirim.
func (a *App) OpenPreview(ctx context.Context, token string) (*PublicForm, error) {
	a.forms.mu.Lock()
	x, ok := a.forms.previews[token]
	a.forms.mu.Unlock()
	if !ok || a.now().After(x.exp) {
		return nil, store.ErrNotFound
	}
	f, err := a.Store.GetForm(ctx, x.formID)
	if err != nil {
		return nil, err
	}
	return &PublicForm{Form: f, Def: f.Draft, Preview: true}, nil
}

func leadAttr(l *store.Lead, x *store.LeadExtra, attr string) string {
	switch attr {
	case "name":
		return l.Name
	case "phone":
		return l.Phone
	case "address":
		return l.Address
	}
	return x.Fields[strings.TrimPrefix(attr, "custom:")]
}

// mask menyamarkan data pribadi: cukup untuk dikenali pemiliknya sendiri.
func mask(attr, v string) string {
	r := []rune(v)
	switch {
	case attr == "phone" && len(r) > 7:
		return string(r[:4]) + strings.Repeat("•", len(r)-7) + string(r[len(r)-3:])
	case attr == "email" && strings.Contains(v, "@"):
		name, host, _ := strings.Cut(v, "@")
		return string([]rune(name)[:1]) + "•••@" + host
	case len(r) > 6:
		return string(r[:3]) + "•••"
	}
	return "•••"
}

// prefill: nilai awal dari data leads, dan isian yang nilainya hanya boleh
// tampil tersamar.
func (p *PublicForm) prefill() (values map[string]any, masked map[string]string) {
	values, masked = map[string]any{}, map[string]string{}
	if p.lead == nil {
		return
	}
	p.Def.Each(func(_ int, f *forms.Field) {
		if !f.Prefill || f.Map == "" {
			return
		}
		v := leadAttr(p.lead, p.extra, f.Map)
		if v == "" || f.Type == forms.Hidden {
			return
		}
		if forms.SensitiveAttr(f.Map) {
			masked[f.ID] = mask(f.Map, v)
			return
		}
		if !forms.HasOptions(f.Type) {
			values[f.ID] = v
			return
		}
		for _, o := range f.Options {
			if strings.EqualFold(o.Label, v) {
				if forms.IsMulti(f.Type) {
					values[f.ID] = []string{o.ID}
				} else {
					values[f.ID] = o.ID
				}
			}
		}
	})
	return
}

// Client adalah satu-satunya data yang dikirim ke browser pengisi. Pemetaan
// leads, workflow, dan pengaturan internal tidak ikut.
func (a *App) FormClient(p *PublicForm) map[string]any {
	d := p.Def.Clone()
	values, masked := p.prefill()
	files := map[string]string{}
	if p.Editing != nil {
		for _, v := range p.Editing.Answers {
			if v.Text == forms.KeptText {
				continue
			}
			if v.Type == forms.File {
				files[v.FieldID] = v.Text
			}
			if m, ok := masked[v.FieldID]; ok && m != "" {
				continue
			}
			values[v.FieldID] = v.Value
		}
	}
	d.Each(func(_ int, f *forms.Field) { f.Map, f.Prefill = "", false })
	stamp, _ := a.Box.Encrypt(strconv.FormatInt(a.now().UnixMilli(), 10))
	return map[string]any{
		"definition": d, "values": values, "masked": masked, "files": files, "stamp": stamp, "key": rand.Text(),
		"preview": p.Preview, "editing": p.Editing != nil, "once": !p.Form.Settings.AllowMultiple && p.Link == nil && p.Editing == nil,
	}
}

type SubmitInput struct {
	Answers map[string]any `json:"answers"`
	Key     string         `json:"key"`
	Stamp   string         `json:"stamp"`
	// Trap adalah isian jebakan yang tidak terlihat orang.
	Trap    string `json:"website_url"`
	Channel string `json:"channel"`
}

type SubmitResult struct {
	Message     string `json:"message"`
	RedirectURL string `json:"redirect_url,omitempty"`
	EditToken   string `json:"edit_token,omitempty"`
}

// PublicError: pesan yang aman dan memang untuk dibaca pengisi formulir. Galat
// lain hanya boleh dijawab dengan pesan umum.
type PublicError string

func (e PublicError) Error() string { return string(e) }

func publicErrorf(format string, args ...any) error { return PublicError(fmt.Sprintf(format, args...)) }

const errSpam = PublicError("Kiriman terlalu cepat atau tidak dikenali. Tunggu beberapa detik lalu kirim lagi.")

const errUploadFull = PublicError("Unggahan sedang penuh. Coba lagi nanti.")

const (
	maxLooseBytes = 1 << 30   // unggahan yang belum dikirim, semua formulir
	minDiskFree   = 512 << 20 // sisa disk yang disisakan untuk database
)

const (
	minFillTime = 2 * time.Second
	maxFillTime = 7 * 24 * time.Hour
)

func (a *App) checkSpam(in SubmitInput) error {
	raw, err := a.Box.Decrypt(in.Stamp)
	ms, perr := strconv.ParseInt(raw, 10, 64)
	if in.Trap != "" || err != nil || perr != nil {
		return errSpam
	}
	if age := a.now().Sub(time.UnixMilli(ms)); age < minFillTime || age > maxFillTime {
		return errSpam
	}
	return nil
}

// ErrFormClosed: formulir tidak menerima jawaban; pesannya aman ditampilkan.
type ErrFormClosed struct{ Reason string }

func (e ErrFormClosed) Error() string { return e.Reason }

// SubmitForm memeriksa dan menyimpan jawaban. Tindakan lain (leads, workflow,
// AI) dikerjakan proses latar, jadi gagalnya tidak pernah menghilangkan jawaban.
func (a *App) SubmitForm(ctx context.Context, p *PublicForm, in SubmitInput) (*SubmitResult, error) {
	s := p.Form.Settings
	if p.Preview {
		return nil, ErrFormClosed{"Ini hanya pratinjau; jawaban tidak dikirim."}
	}
	if len(in.Key) < 16 || len(in.Key) > 64 {
		return nil, PublicError("Muat ulang halaman ini lalu coba lagi.")
	}
	done := &SubmitResult{Message: or(p.Def.Success, "Terima kasih, jawaban Anda sudah kami terima."), RedirectURL: s.RedirectURL}
	if p.Closed != "" {
		return nil, ErrFormClosed{p.Closed}
	}
	if s.SpamGuard && p.Editing == nil {
		if err := a.checkSpam(in); err != nil {
			return nil, err
		}
	}
	editID := int64(0)
	if p.Editing != nil {
		editID = p.Editing.ID
	}
	files, owner, err := a.Store.PendingFormFiles(ctx, p.Form.ID, editID)
	if err != nil {
		return nil, err
	}
	for id, v := range in.Answers {
		if f := p.Def.Field(id); f != nil && f.Type == forms.File {
			if ref, _ := v.(string); owner[ref] != id {
				delete(files, ref)
			}
		}
	}
	_, masked := p.prefill()
	keep := map[string]bool{}
	for id := range masked {
		keep[id] = true
	}
	answers, err := p.Def.Check(in.Answers, files, keep)
	if err != nil {
		return nil, err
	}
	phone := ""
	if f := p.Def.ByAttr("phone"); f != nil && s.Contact != forms.ContactAnonymous {
		for _, v := range answers {
			if v.FieldID == f.ID {
				phone, _ = v.Value.(string)
			}
		}
	}
	if p.Editing != nil {
		if _, err := a.Store.EditResponse(ctx, p.Editing, p.Version, phone, s.Notify, answers, a.now()); err != nil {
			return nil, err
		}
		a.kickForms()
		done.Message = "Perubahan jawaban Anda sudah tersimpan."
		done.RedirectURL = ""
		return done, nil
	}
	n := store.NewResponse{FormID: p.Form.ID, VersionID: p.Version, SubmitKey: in.Key, Channel: cleanChannel(in.Channel), Attention: s.Notify,
		MaxResponses: s.MaxResponses, Once: !s.AllowMultiple, Respondent: phone, Answers: answers}
	if s.Contact != forms.ContactAnonymous {
		if p.Link != nil {
			n.LinkID, n.LeadID = p.Link.ID, p.Link.LeadID
			if n.Respondent == "" && p.lead != nil {
				n.Respondent = p.lead.Phone
			}
		}
		if s.Contact == forms.ContactRequired && n.Respondent == "" {
			return nil, PublicError("Nomor WhatsApp wajib diisi.")
		}
	}
	if s.AllowEdit {
		n.EditToken = rand.Text()
		done.EditToken = n.EditToken
	}
	_, fresh, err := a.Store.AddResponse(ctx, n, a.now())
	if errors.Is(err, store.ErrFormFull) || errors.Is(err, store.ErrAnswered) {
		msg := err.Error()
		return nil, ErrFormClosed{strings.ToUpper(msg[:1]) + msg[1:] + "."}
	}
	if err != nil {
		return nil, err
	}
	if !fresh {
		done.EditToken = "" // token pertama sudah diberikan di jawaban sebelumnya
	}
	a.kickForms()
	return done, nil
}

func cleanChannel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 40 || strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.')
	}) {
		return ""
	}
	return s
}

// UploadFormFile menyimpan file pengisi sebelum formulirnya dikirim. Disimpan
// di folder privat; hanya admin yang bisa membukanya.
func (a *App) UploadFormFile(ctx context.Context, p *PublicForm, fieldID, filename string, data []byte) (*forms.FileRef, error) {
	if p.Closed != "" || p.Preview {
		return nil, ErrFormClosed{or(p.Closed, "Ini hanya pratinjau; file tidak diunggah.")}
	}
	f := p.Def.Field(fieldID)
	if f == nil || f.Type != forms.File {
		return nil, PublicError("Pertanyaan ini tidak menerima file.")
	}
	mimetype, err := checkFile(data)
	if err != nil {
		return nil, PublicError("File harus JPG, PNG, atau PDF dan tidak boleh kosong.")
	}
	if len(f.FileTypes) > 0 && !slices.Contains(f.FileTypes, forms.FileType(mimetype)) {
		return nil, publicErrorf("Jenis file harus %s.", strings.ToUpper(strings.Join(f.FileTypes, ", ")))
	}
	if len(data) > f.MaxFileMB<<20 {
		return nil, publicErrorf("File terlalu besar (maksimal %d MB).", f.MaxFileMB)
	}
	// Unggahan yang tidak pernah dikirim dibuang setelah sehari; sampai saat itu
	// jumlahnya dibatasi supaya disk tidak bisa dipenuhi orang iseng.
	if loose, _, err := a.Store.PendingFormFiles(ctx, p.Form.ID, 0); err != nil {
		return nil, err
	} else if len(loose) >= 300 {
		return nil, errUploadFull
	}
	if used, err := a.Store.LooseFileBytes(ctx); err != nil {
		return nil, err
	} else if used+int64(len(data)) > maxLooseBytes {
		return nil, errUploadFull
	}
	// Database ada di disk yang sama. Kalau disk penuh, chat dan leads ikut
	// berhenti tercatat, jadi unggahan ditolak lebih dulu.
	if free, ok := diskFree(filepath.Dir(a.Cfg.DBPath)); ok && free < minDiskFree {
		slog.Warn("unggahan formulir ditolak: disk hampir penuh", "sisa_mb", free>>20)
		return nil, errUploadFull
	}
	ref := forms.FileRef{ID: rand.Text(), Name: cleanFilename(filename, mimetype), Mimetype: mimetype, Size: int64(len(data))}
	if err := os.MkdirAll(a.formDir(), 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(a.formDir(), ref.ID)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}
	if err := a.Store.AddFormFile(ctx, p.Form.ID, fieldID, ref, a.now()); err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return &ref, nil
}
