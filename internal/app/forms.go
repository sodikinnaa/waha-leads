package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/forms"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// formState: pratinjau dan kiriman link yang menunggu, serta tanda untuk
// proses latar.
type formState struct {
	edit     sync.Mutex // satu perubahan formulir pada satu waktu
	run      sync.Mutex
	runAI    sync.Mutex
	kick     chan struct{}
	mu       sync.Mutex
	previews map[string]formPreview
	sends    map[string]linkSend // kode konfirmasi kirim → link formulir
}

type linkSend struct {
	link  int64
	actor string
}

type formPreview struct {
	formID int64
	exp    time.Time
}

func (a *App) kickForms() {
	select {
	case a.forms.kick <- struct{}{}:
	default:
	}
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// reservedSlugs: path di bawah /f/ yang dipakai aplikasi sendiri.
var reservedSlugs = []string{"assets", "preview", "upload"}

func cleanSlug(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) < 3 || len(s) > 80 || !slugRe.MatchString(s) || slices.Contains(reservedSlugs, s) {
		return "", errors.New("alamat formulir harus 3 sampai 80 karakter: huruf kecil, angka, dan tanda hubung")
	}
	return s, nil
}

func slugify(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if s := b.String(); s != "" && !strings.HasSuffix(s, "-") {
			b.WriteByte('-')
		}
		if b.Len() >= 50 {
			break
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) < 3 {
		s = "formulir"
	}
	return s
}

// FormInput: bagian formulir yang diisi pemanggil; nil = biarkan.
type FormInput struct {
	Template   string            `json:"template"`
	Slug       *string           `json:"slug"`
	Definition *forms.Definition `json:"definition"`
	Settings   *forms.Settings   `json:"settings"`
	Workflow   *forms.Workflow   `json:"workflow"`
	// Rev mencegah menimpa perubahan orang lain; 0 = tidak diperiksa.
	Rev int64 `json:"rev"`
}

// CreateForm membuat formulir draft, dari definisi lengkap atau template.
func (a *App) CreateForm(ctx context.Context, in FormInput) (*store.Form, error) {
	f := &store.Form{Status: forms.Draft, Rev: 1, Settings: forms.DefaultSettings(), Workflow: forms.Workflow{Enabled: true}}
	switch {
	case in.Definition != nil:
		f.Draft = in.Definition.Clone()
	default:
		t := forms.FindTemplate(or(in.Template, "kosong"))
		if t == nil {
			return nil, fmt.Errorf("template %q tidak ada", in.Template)
		}
		f.Draft, f.Settings.Category = t.Definition, t.Category
	}
	if in.Settings != nil {
		f.Settings = *in.Settings
	}
	if in.Workflow != nil {
		f.Workflow = *in.Workflow
	}
	if err := a.checkForm(f, true); err != nil {
		return nil, err
	}
	return a.insertForm(ctx, f, in.Slug)
}

func (a *App) insertForm(ctx context.Context, f *store.Form, slug *string) (*store.Form, error) {
	base, fixed := slugify(f.Draft.Title), false
	if slug != nil && strings.TrimSpace(*slug) != "" {
		s, err := cleanSlug(*slug)
		if err != nil {
			return nil, err
		}
		base, fixed = s, true
	}
	f.Slug = base
	for try := 0; ; try++ {
		if slices.Contains(reservedSlugs, f.Slug) || try > 0 {
			f.Slug = base + "-" + strings.ToLower(rand.Text()[:5])
		}
		err := a.Store.CreateForm(ctx, f, a.now())
		if err == nil {
			return a.Store.GetForm(ctx, f.ID)
		}
		if !errors.Is(err, store.ErrExists) || try > 5 {
			return nil, err
		}
		if fixed {
			return nil, fmt.Errorf("alamat %q sudah dipakai formulir lain", base)
		}
	}
}

func (a *App) checkForm(f *store.Form, workflow bool) error {
	if err := f.Draft.Normalize(); err != nil {
		return err
	}
	if err := f.Settings.Normalize(); err != nil {
		return err
	}
	if workflow {
		return f.Workflow.Normalize(&f.Draft, &f.Settings, store.ValidStatus)
	}
	return nil
}

// EditForm membaca, mengubah, memeriksa, lalu menyimpan satu formulir.
func (a *App) EditForm(ctx context.Context, id, rev int64, change func(*store.Form) error) (*store.Form, error) {
	a.forms.edit.Lock()
	defer a.forms.edit.Unlock()
	f, err := a.Store.GetForm(ctx, id)
	if err != nil {
		return nil, err
	}
	if rev > 0 && rev != f.Rev {
		return nil, store.ErrConflict
	}
	if err := change(f); err != nil {
		return nil, err
	}
	if err := a.Store.SaveForm(ctx, f, a.now()); errors.Is(err, store.ErrExists) {
		return nil, fmt.Errorf("alamat %q sudah dipakai formulir lain", f.Slug)
	} else if err != nil {
		return nil, err
	}
	return a.Store.GetForm(ctx, id)
}

// UpdateForm menyimpan draft. Yang sudah dipublikasikan tetap memakai versi
// lamanya sampai dipublikasikan lagi; pengaturan dan workflow langsung berlaku.
func (a *App) UpdateForm(ctx context.Context, id int64, in FormInput) (*store.Form, error) {
	return a.EditForm(ctx, id, in.Rev, func(f *store.Form) error {
		if f.Status == forms.Archived {
			return errors.New("formulir diarsipkan; keluarkan dulu dari arsip di dashboard")
		}
		if in.Slug != nil {
			s, err := cleanSlug(*in.Slug)
			if err != nil {
				return err
			}
			f.Slug = s
		}
		if in.Definition != nil {
			f.Draft = in.Definition.Clone()
		}
		if in.Settings != nil {
			f.Settings = *in.Settings
		}
		if in.Workflow != nil {
			f.Workflow = *in.Workflow
		}
		if err := a.checkForm(f, in.Workflow != nil); err != nil {
			return err
		}
		if in.Settings == nil || f.VersionID == 0 {
			return nil
		}
		v, err := a.Store.FormVersionByID(ctx, f.VersionID)
		if err != nil {
			return err
		}
		return f.Settings.Fits(&v.Definition)
	})
}

// EditDefinition mengubah draft lewat fungsi (tools per pertanyaan).
func (a *App) EditDefinition(ctx context.Context, id int64, change func(*forms.Definition) error) (*store.Form, error) {
	return a.EditForm(ctx, id, 0, func(f *store.Form) error {
		if f.Status == forms.Archived {
			return errors.New("formulir diarsipkan; keluarkan dulu dari arsip di dashboard")
		}
		if err := change(&f.Draft); err != nil {
			return err
		}
		return f.Draft.Normalize()
	})
}

// PublishForm membekukan draft sebagai versi baru dan membuka formulir.
func (a *App) PublishForm(ctx context.Context, actor string, id, rev int64) (*store.Form, error) {
	a.forms.edit.Lock()
	defer a.forms.edit.Unlock()
	f, err := a.Store.GetForm(ctx, id)
	if err != nil {
		return nil, err
	}
	if rev > 0 && rev != f.Rev {
		return nil, store.ErrConflict
	}
	if f.Status == forms.Archived {
		return nil, errors.New("formulir diarsipkan; keluarkan dulu dari arsip di dashboard")
	}
	if err := a.checkForm(f, true); err != nil {
		return nil, err
	}
	if err := f.Draft.Ready(); err != nil {
		return nil, err
	}
	if err := f.Settings.Fits(&f.Draft); err != nil {
		return nil, err
	}
	if err := a.Store.PublishForm(ctx, f, actor, a.now()); err != nil {
		return nil, err
	}
	return a.Store.GetForm(ctx, id)
}

// SetFormStatus: close, reopen, archive, atau unarchive.
func (a *App) SetFormStatus(ctx context.Context, id int64, action string) (*store.Form, error) {
	return a.EditForm(ctx, id, 0, func(f *store.Form) error {
		switch {
		case action == "close" && f.Status == forms.Published:
			f.Status = forms.Closed
		case action == "reopen" && f.Status == forms.Closed:
			f.Status = forms.Published
		case action == "archive" && f.Status != forms.Archived:
			f.Status = forms.Archived
		case action == "unarchive" && f.Status == forms.Archived:
			// Tidak langsung menerima jawaban lagi: pemilik membukanya sendiri.
			f.Status = forms.Draft
			if f.VersionID > 0 {
				f.Status = forms.Closed
			}
		default:
			return fmt.Errorf("formulir berstatus %s tidak bisa di-%s", f.Status, action)
		}
		return nil
	})
}

// DuplicateForm menyalin draft. Workflow salinannya dimatikan supaya tidak ada
// tindakan yang jalan tanpa disadari.
func (a *App) DuplicateForm(ctx context.Context, id int64, title string) (*store.Form, error) {
	f, err := a.Store.GetForm(ctx, id)
	if err != nil {
		return nil, err
	}
	n := &store.Form{Draft: f.Draft, Settings: f.Settings, Workflow: f.Workflow}
	n.Draft.Title = or(strings.TrimSpace(title), short("Salinan "+f.Draft.Title, 200))
	n.Workflow.Enabled = false
	n.Settings.StartAt, n.Settings.EndAt = 0, 0
	if err := a.checkForm(n, false); err != nil {
		return nil, err
	}
	return a.insertForm(ctx, n, nil)
}

// RestoreForm menaruh isi versi lama ke draft. Publikasikan supaya berlaku.
func (a *App) RestoreForm(ctx context.Context, id int64, number int) (*store.Form, error) {
	v, err := a.Store.FormVersion(ctx, id, number)
	if err != nil {
		return nil, err
	}
	return a.EditDefinition(ctx, id, func(d *forms.Definition) error {
		*d = v.Definition
		return nil
	})
}

// FormURL: alamat publik formulir; hanya path-nya kalau domain belum diatur.
func (a *App) FormURL(ctx context.Context, slug string) string {
	return a.PublicBase(ctx) + "/f/" + url.PathEscape(slug)
}

// PreviewForm membuat alamat pratinjau draft, berlaku 30 menit.
func (a *App) PreviewForm(ctx context.Context, id int64) (string, error) {
	if _, err := a.Store.GetForm(ctx, id); err != nil {
		return "", err
	}
	tok := rand.Text()
	a.forms.mu.Lock()
	defer a.forms.mu.Unlock()
	for k, p := range a.forms.previews {
		if a.now().After(p.exp) {
			delete(a.forms.previews, k)
		}
	}
	if a.forms.previews == nil {
		a.forms.previews = map[string]formPreview{}
	}
	a.forms.previews[tok] = formPreview{id, a.now().Add(30 * time.Minute)}
	return "/f/preview/" + tok, nil
}

// ---- Link personal ----

// CreateFormLink membuat link khusus satu leads. days = masa berlaku; 0 =
// tanpa batas. Tidak mengirim apa pun.
func (a *App) CreateFormLink(ctx context.Context, actor string, formID, leadID int64, days int) (*store.FormLink, error) {
	if days < 0 || days > 365 {
		return nil, errors.New("masa berlaku antara 1 dan 365 hari; 0 = tanpa batas")
	}
	f, err := a.Store.GetForm(ctx, formID)
	if err != nil {
		return nil, err
	}
	if f.VersionID == 0 || f.Status == forms.Archived {
		return nil, errors.New("publikasikan formulirnya dulu")
	}
	if f.Settings.Contact == forms.ContactAnonymous {
		return nil, errors.New("formulir anonim tidak bisa dibuatkan link personal")
	}
	if _, err := a.Store.GetLead(ctx, leadID); err != nil {
		return nil, err
	}
	tok := rand.Text() // 130 bit acak; tidak memuat ID maupun nomor leads
	enc, err := a.Box.Encrypt(tok)
	if err != nil {
		return nil, err
	}
	exp := int64(0)
	if days > 0 {
		exp = a.now().AddDate(0, 0, days).Unix()
	}
	id, err := a.Store.AddFormLink(ctx, formID, leadID, tok, enc, exp, a.now())
	if err != nil {
		return nil, err
	}
	a.formEvent(ctx, store.FormEvent{FormID: formID, LinkID: id, LeadID: leadID, Kind: "link_created", Actor: actor})
	return a.FormLink(ctx, id)
}

func (a *App) formEvent(ctx context.Context, e store.FormEvent) {
	_ = a.Store.AddFormEvent(ctx, e, a.now())
}

// FormLink membaca link beserta alamatnya.
func (a *App) FormLink(ctx context.Context, id int64) (*store.FormLink, error) {
	k, err := a.Store.GetFormLink(ctx, id, a.now())
	if err != nil {
		return nil, err
	}
	return k, a.linkURL(ctx, k)
}

func (a *App) linkURL(ctx context.Context, k *store.FormLink) error {
	tok, err := a.Box.Decrypt(k.TokenEnc)
	if err != nil {
		return err
	}
	k.URL = a.FormURL(ctx, k.FormSlug) + "/" + tok
	return nil
}

func (a *App) FormLinks(ctx context.Context, formID, leadID int64, limit, offset int) ([]*store.FormLink, int, error) {
	list, total, err := a.Store.ListFormLinks(ctx, formID, leadID, limit, offset, a.now())
	if err != nil {
		return nil, 0, err
	}
	for _, k := range list {
		if err := a.linkURL(ctx, k); err != nil {
			return nil, 0, err
		}
	}
	return list, total, nil
}

func (a *App) RevokeFormLink(ctx context.Context, actor string, id int64) (*store.FormLink, error) {
	k, err := a.FormLink(ctx, id)
	if err != nil {
		return nil, err
	}
	if k.RevokedAt == 0 {
		if err := a.Store.RevokeFormLink(ctx, id, a.now()); err != nil {
			return nil, err
		}
		a.formEvent(ctx, store.FormEvent{FormID: k.FormID, LinkID: id, LeadID: k.LeadID, Kind: "link_revoked", Actor: actor})
	}
	return a.FormLink(ctx, id)
}

const defaultLinkText = "Halo Kak {nama}, mohon bantu isi formulir ini ya: {link}"

// checkFormSend: link boleh dikirim ke kontaknya sekarang.
func (a *App) checkFormSend(ctx context.Context, id int64) (*store.FormLink, *store.Lead, error) {
	k, err := a.FormLink(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	switch k.Status {
	case "revoked", "expired", "submitted":
		return nil, nil, fmt.Errorf("link ini tidak bisa dikirim (status %s); buat link baru", k.Status)
	}
	f, err := a.Store.GetForm(ctx, k.FormID)
	if err != nil {
		return nil, nil, err
	}
	if why := a.formClosed(f); why != "" {
		return nil, nil, errors.New(why)
	}
	if !strings.HasPrefix(k.URL, "https://") {
		return nil, nil, errors.New("alamat publik belum diatur; isi alamat https di Pengaturan umum > Situs publik")
	}
	l, err := a.Store.GetLead(ctx, k.LeadID)
	if err != nil {
		return nil, nil, err
	}
	stopped, err := a.Store.OptedOut(ctx, l.Phone)
	if err != nil {
		return nil, nil, err
	}
	if stopped {
		return nil, nil, errors.New("kontak ini sudah minta berhenti dihubungi (STOP)")
	}
	return k, l, nil
}

// PrepareFormLink membuat pratinjau kiriman link lewat jalur kirim biasa:
// nomor dicek, jeda kontak baru berlaku, dan belum ada yang terkirim.
func (a *App) PrepareFormLink(ctx context.Context, actor string, id int64, server, session, text string) (*SendPreview, error) {
	k, l, err := a.checkFormSend(ctx, id)
	if err != nil {
		return nil, err
	}
	text = or(strings.TrimSpace(text), defaultLinkText)
	if l.Name == "" {
		text = strings.ReplaceAll(text, " {nama}", "")
	}
	text = strings.NewReplacer("{nama}", l.Name, "{link}", k.URL).Replace(text)
	if !strings.Contains(text, k.URL) {
		text += "\n\n" + k.URL
	}
	p, err := a.PrepareSend(ctx, server, session, l.Phone, text)
	if err != nil {
		return nil, err
	}
	a.forms.mu.Lock()
	defer a.forms.mu.Unlock()
	if a.forms.sends == nil || len(a.forms.sends) > 1000 {
		a.forms.sends = map[string]linkSend{}
	}
	a.forms.sends[p.ConfirmCode] = linkSend{id, actor}
	return p, nil
}

// ConfirmFormLink mengirim pratinjau setelah disetujui. STOP dan keadaan link
// diperiksa lagi karena bisa berubah sejak pratinjau.
func (a *App) ConfirmFormLink(ctx context.Context, code string) (*store.FormLink, error) {
	a.forms.mu.Lock()
	sent, ok := a.forms.sends[code]
	a.forms.mu.Unlock()
	if !ok {
		return nil, errors.New("kode konfirmasi tidak dikenal atau kedaluwarsa; buat pratinjau lagi")
	}
	if _, _, err := a.checkFormSend(ctx, sent.link); err != nil {
		a.CancelSend(code)
		return nil, err
	}
	if msg, _, err := a.ConfirmSend(ctx, code); err != nil && msg == nil {
		return nil, err
	}
	return a.FormLink(context.WithoutCancel(ctx), sent.link)
}

// formLinkSent dipanggil ConfirmSend setelah pesan terkirim, dari mana pun
// konfirmasinya.
func (a *App) formLinkSent(ctx context.Context, code string) {
	a.forms.mu.Lock()
	sent, ok := a.forms.sends[code]
	delete(a.forms.sends, code)
	a.forms.mu.Unlock()
	if !ok {
		return
	}
	ctx = context.WithoutCancel(ctx)
	_ = a.Store.MarkFormLinkSent(ctx, sent.link, a.now())
	if k, err := a.Store.GetFormLink(ctx, sent.link, a.now()); err == nil {
		a.formEvent(ctx, store.FormEvent{FormID: k.FormID, LinkID: sent.link, LeadID: k.LeadID, Kind: "link_sent", Actor: sent.actor})
	}
}

// ---- Jawaban di sisi admin ----

type ReviewInput struct {
	Review    *string   `json:"review_status"`
	Note      *string   `json:"note"`
	Tags      *[]string `json:"tags"`
	Archived  *bool     `json:"archived"`
	LeadID    *int64    `json:"lead_id"` // hubungkan ke leads; 0 = lepaskan
	Accept    []string  `json:"accept"`  // data leads yang perubahannya disetujui
	Reject    []string  `json:"reject"`
	Attention *bool     `json:"needs_attention"`
}

// ReviewResponse menyimpan tinjauan admin, termasuk menyetujui perubahan data
// leads yang berasal dari jawaban.
func (a *App) ReviewResponse(ctx context.Context, actor string, id int64, in ReviewInput) (*store.FormResponse, error) {
	r, err := a.Store.GetResponse(ctx, id)
	if err != nil {
		return nil, err
	}
	was := r.Review
	if in.Review != nil {
		if !slices.Contains(store.ReviewStates, *in.Review) {
			return nil, fmt.Errorf("status tinjauan harus salah satu dari: %s", strings.Join(store.ReviewStates, ", "))
		}
		r.Review = *in.Review
		r.Attention = r.Attention && r.Review == "baru" // sudah dibuka orang
	}
	if in.Note != nil {
		if r.Note = strings.TrimSpace(*in.Note); len(r.Note) > 5000 {
			return nil, errors.New("catatan terlalu panjang")
		}
	}
	if in.Tags != nil {
		r.Tags = []string{}
		for _, t := range *in.Tags {
			if t = forms.CleanTag(t); t != "" && !slices.Contains(r.Tags, t) {
				r.Tags = append(r.Tags, t)
			}
		}
		if len(r.Tags) > 20 {
			return nil, errors.New("tag terlalu banyak (maksimal 20)")
		}
	}
	if in.Archived != nil {
		r.Archived = *in.Archived
	}
	if in.Attention != nil {
		r.Attention = *in.Attention
	}
	if in.LeadID != nil && *in.LeadID != r.LeadID {
		f, err := a.Store.GetForm(ctx, r.FormID)
		if err != nil {
			return nil, err
		}
		if *in.LeadID > 0 && f.Settings.Contact == forms.ContactAnonymous {
			return nil, errors.New("jawaban formulir anonim tidak bisa dihubungkan ke leads")
		}
		if *in.LeadID > 0 {
			if _, err := a.Store.GetLead(ctx, *in.LeadID); err != nil {
				return nil, err
			}
		}
		// Usulan lama dibuat untuk leads yang lain.
		r.LeadID, r.Proposals = *in.LeadID, []store.Proposal{}
	}
	for i := range r.Proposals {
		p := &r.Proposals[i]
		if p.State != "pending" {
			continue
		}
		switch {
		case slices.Contains(in.Accept, p.Attr):
			if r.LeadID == 0 {
				return nil, errors.New("jawaban belum terhubung ke leads")
			}
			if err := a.Store.SetLeadAttr(ctx, r.LeadID, p.Attr, p.New, false, a.now()); err != nil {
				return nil, err
			}
			p.State = "accepted"
		case slices.Contains(in.Reject, p.Attr):
			p.State = "rejected"
		}
	}
	if err := a.Store.SaveReview(ctx, r, a.now()); err != nil {
		return nil, err
	}
	a.formEvent(ctx, store.FormEvent{FormID: r.FormID, ResponseID: r.ID, LeadID: r.LeadID, Kind: "reviewed", Actor: actor, Detail: r.Review})
	if r.Review != was && r.Review != "baru" {
		if err := a.queueWorkflow(ctx, r, forms.OnReviewed, fmt.Sprintf("%s-%d", r.Review, a.now().UnixNano())); err != nil {
			return nil, err
		}
		a.kickForms()
	}
	return a.Store.GetResponse(ctx, id)
}

func (a *App) formDir() string { return filepath.Join(a.mediaDir(), "forms") }

func (a *App) dropFormFiles(ids []string) {
	for _, id := range ids {
		_ = os.Remove(filepath.Join(a.formDir(), id))
	}
}

// DeleteResponse menghapus jawaban beserta filenya, permanen.
func (a *App) DeleteResponse(ctx context.Context, id int64) error {
	files, err := a.Store.DeleteResponse(ctx, id)
	if err != nil {
		return err
	}
	a.dropFormFiles(files)
	return nil
}

// ResponseFile: file unggahan pengisi; hanya untuk admin.
func (a *App) ResponseFile(ctx context.Context, responseID int64, fileID string) (*forms.FileRef, string, error) {
	f, err := a.Store.ResponseFile(ctx, responseID, fileID)
	if err != nil {
		return nil, "", err
	}
	return f, filepath.Join(a.formDir(), f.ID), nil
}

// ResponseDetail: satu jawaban beserta analisis, workflow, dan riwayatnya.
type ResponseDetail struct {
	*store.FormResponse
	Analysis *store.FormAnalysis  `json:"ai_analysis"`
	Runs     []*store.WorkflowRun `json:"workflow_runs"`
	Events   []store.FormEvent    `json:"activity"`
}

func (a *App) ResponseDetail(ctx context.Context, id int64) (*ResponseDetail, error) {
	r, err := a.Store.GetResponse(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &ResponseDetail{FormResponse: r}
	if out.Analysis, err = a.Store.GetAnalysis(ctx, id); err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if out.Runs, err = a.Store.WorkflowRuns(ctx, 0, id, "", 100, 0); err != nil {
		return nil, err
	}
	out.Events, err = a.Store.FormEvents(ctx, id, 0)
	return out, err
}

// LeadForms: semua yang berkaitan dengan formulir untuk satu leads.
type LeadForms struct {
	Links     []*store.FormLink `json:"links"`
	Responses []*ResponseDetail `json:"responses"`
	Events    []store.FormEvent `json:"activity"`
	Extra     *store.LeadExtra  `json:"extra"`
}

func (a *App) LeadForms(ctx context.Context, leadID int64) (*LeadForms, error) {
	if _, err := a.Store.GetLead(ctx, leadID); err != nil {
		return nil, err
	}
	out := &LeadForms{Responses: []*ResponseDetail{}}
	var err error
	if out.Links, _, err = a.FormLinks(ctx, 0, leadID, 50, 0); err != nil {
		return nil, err
	}
	list, _, err := a.Store.ListResponses(ctx, store.ResponseFilter{LeadID: leadID, Limit: 20})
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		d, err := a.ResponseDetail(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		out.Responses = append(out.Responses, d)
	}
	if out.Events, err = a.Store.FormEvents(ctx, 0, leadID); err != nil {
		return nil, err
	}
	out.Extra, err = a.Store.LeadExtra(ctx, leadID)
	return out, err
}

// FormSummary: formulir di daftar, tanpa isi pertanyaannya.
type FormSummary struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	URL       string `json:"url"`
	Status    string `json:"status"`
	Version   int    `json:"version"`
	Changed   bool   `json:"has_unpublished_changes"`
	Category  string `json:"category"`
	Product   string `json:"product"`
	Campaign  string `json:"campaign"`
	Contact   string `json:"contact"`
	Questions int    `json:"questions"`
	Responses int    `json:"responses"`
	LastAt    int64  `json:"last_response_at"`
	UpdatedAt int64  `json:"updated_at"`
}

func (a *App) FormSummaries(ctx context.Context, f store.FormFilter) ([]FormSummary, int, error) {
	list, total, err := a.Store.ListForms(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	out := make([]FormSummary, 0, len(list))
	for _, x := range list {
		n := 0
		x.Draft.Each(func(_ int, q *forms.Field) {
			if !forms.IsLayout(q.Type) {
				n++
			}
		})
		out = append(out, FormSummary{x.ID, x.Title, x.Slug, a.FormURL(ctx, x.Slug), x.Status, x.Version, x.Changed, x.Settings.Category, x.Settings.Product, x.Settings.Campaign, x.Settings.Contact, n, x.Responses, x.LastAt, x.UpdatedAt})
	}
	return out, total, nil
}

// FormView: formulir lengkap beserta alamat publiknya.
type FormView struct {
	*store.Form
	URL string `json:"url"`
}

func (a *App) FormView(ctx context.Context, f *store.Form, err error) (*FormView, error) {
	if err != nil {
		return nil, err
	}
	return &FormView{f, a.FormURL(ctx, f.Slug)}, nil
}

// FormReport: analitik satu formulir, atau semua formulir kalau formID 0.
func (a *App) FormReport(ctx context.Context, formID int64, days int) (*store.FormAnalytics, error) {
	if days == 0 {
		days = 30
	}
	if days < 1 || days > 366 {
		return nil, errors.New("rentang antara 1 dan 366 hari")
	}
	var f *store.Form
	var err error
	if formID > 0 {
		if f, err = a.Store.GetForm(ctx, formID); err != nil {
			return nil, err
		}
	}
	out, err := a.Store.FormAnalytics(ctx, formID, days, a.now())
	if err != nil || f == nil {
		return out, err
	}
	out.Fields, err = a.Store.FieldAnalytics(ctx, f)
	return out, err
}
