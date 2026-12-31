package forms

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// Status formulir.
const (
	Draft     = "draft"
	Published = "published"
	Closed    = "closed"
	Archived  = "archived"
)

var Statuses = []string{Draft, Published, Closed, Archived}

// Identitas pengisi.
const (
	ContactAnonymous = "anonymous" // tanpa identitas, tidak pernah dihubungkan ke leads
	ContactOptional  = "optional"
	ContactRequired  = "required" // harus ada pertanyaan nomor WhatsApp yang wajib
)

// Settings berlaku langsung, tidak menunggu versi baru.
type Settings struct {
	Category      string `json:"category"`
	Product       string `json:"product"`
	Campaign      string `json:"campaign"`
	Accept        bool   `json:"accept_responses"`
	StartAt       int64  `json:"start_at"` // unix, 0 = tanpa batas
	EndAt         int64  `json:"end_at"`
	MaxResponses  int    `json:"max_responses"` // 0 = tanpa batas
	AllowMultiple bool   `json:"allow_multiple"`
	AllowEdit     bool   `json:"allow_edit"`
	Contact       string `json:"contact"`
	RedirectURL   string `json:"redirect_url"`
	SpamGuard     bool   `json:"spam_protection"`
	Notify        bool   `json:"notify"`
	// RetentionDays: jawaban lebih lama dari ini dihapus permanen. 0 = disimpan terus.
	RetentionDays int        `json:"retention_days"`
	AI            AISettings `json:"ai"`
}

type AISettings struct {
	Enabled      bool   `json:"enabled"` // analisis otomatis setiap jawaban baru
	Instructions string `json:"instructions"`
}

// DefaultSettings: formulir baru hanya menyimpan jawaban.
func DefaultSettings() Settings {
	return Settings{Accept: true, AllowMultiple: true, Contact: ContactOptional, SpamGuard: true, Notify: true}
}

func (s *Settings) Normalize() error {
	for _, x := range []struct {
		s     *string
		limit int
		what  string
	}{{&s.Category, 60, "kategori"}, {&s.Product, 100, "produk"}, {&s.Campaign, 100, "campaign"}, {&s.AI.Instructions, 3000, "instruksi AI"}} {
		if err := trim(x.s, x.limit, x.what); err != nil {
			return err
		}
	}
	if s.Contact == "" {
		s.Contact = ContactOptional
	}
	if !slices.Contains([]string{ContactAnonymous, ContactOptional, ContactRequired}, s.Contact) {
		return errors.New("identitas pengisi: anonymous, optional, atau required")
	}
	if s.StartAt < 0 || s.EndAt < 0 || s.StartAt > 0 && s.EndAt > 0 && s.StartAt >= s.EndAt {
		return errors.New("waktu tutup harus sesudah waktu buka")
	}
	if s.MaxResponses < 0 || s.RetentionDays < 0 || s.RetentionDays > 3650 {
		return errors.New("batas jawaban atau lama simpan tidak valid")
	}
	if s.RedirectURL = strings.TrimSpace(s.RedirectURL); s.RedirectURL != "" {
		if u, err := url.Parse(s.RedirectURL); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(s.RedirectURL) > 1000 {
			return errors.New("alamat setelah mengisi harus diawali https://")
		}
	}
	return nil
}

// Fits memeriksa pengaturan terhadap pertanyaannya, sebelum dipublikasikan.
func (s *Settings) Fits(d *Definition) error {
	p := d.ByAttr("phone")
	switch {
	case s.Contact == ContactRequired && (p == nil || !p.Required):
		return errors.New("identitas wajib, tetapi belum ada pertanyaan nomor WhatsApp yang wajib diisi dan dihubungkan ke nomor leads")
	case s.Contact == ContactAnonymous:
		for _, a := range []string{"name", "phone", "email", "address", "business"} {
			if f := d.ByAttr(a); f != nil {
				return fmt.Errorf("formulir anonim tidak boleh meminta identitas: pertanyaan %q dihubungkan ke data leads", f.name())
			}
		}
	}
	return nil
}

// Pemicu workflow.
const (
	OnSubmitted = "submitted"
	OnUpdated   = "updated"
	OnMatched   = "answer_matched" // dikirim atau diubah, dan syaratnya cocok
	OnReviewed  = "reviewed"
)

// Tindakan workflow.
const (
	ActLinkLead   = "link_lead"
	ActCreateLead = "create_lead"
	ActUpdateLead = "update_lead"
	ActAddTag     = "add_tag"
	ActRemoveTag  = "remove_tag"
	ActSetStatus  = "set_lead_status"
	ActAssignCS   = "assign_cs"
	ActNotify     = "notify"
	ActHandover   = "request_handover"
	ActPauseReply = "pause_auto_reply"
	ActAI         = "ai_analysis"
	ActWebhook    = "webhook"
)

// Actions: urutan dan nama tampilannya. Menyimpan jawaban selalu terjadi dan
// bukan tindakan. Mengirim WhatsApp sengaja tidak ada: kiriman hanya lewat
// jalur kirim yang sudah ada, dengan persetujuan.
var Actions = []struct{ ID, Label string }{
	{ActLinkLead, "Hubungkan ke leads yang sudah ada"}, {ActCreateLead, "Buat leads kalau belum ada"}, {ActUpdateLead, "Isi data leads dari jawaban"},
	{ActAddTag, "Tambah tag"}, {ActRemoveTag, "Hapus tag"}, {ActSetStatus, "Ubah status leads"}, {ActAssignCS, "Serahkan percakapan ke CS"},
	{ActNotify, "Tandai perlu perhatian"}, {ActHandover, "Minta ditangani orang"}, {ActPauseReply, "Jeda auto balas untuk leads ini"},
	{ActAI, "Analisis dengan AI"}, {ActWebhook, "Panggil webhook"},
}

type Action struct {
	Type    string `json:"type"`
	Tag     string `json:"tag,omitempty"`
	Status  string `json:"status,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	URL     string `json:"url,omitempty"`
}

type WorkflowRule struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Enabled bool     `json:"enabled"`
	On      string   `json:"on"`
	When    *Cond    `json:"when,omitempty"`
	Actions []Action `json:"actions"`
}

type Workflow struct {
	Enabled bool           `json:"enabled"`
	Rules   []WorkflowRule `json:"rules"`
}

// NeedsLead: tindakan yang hanya bisa jalan kalau jawaban terhubung ke leads.
func NeedsLead(action string) bool {
	return slices.Contains([]string{ActUpdateLead, ActAddTag, ActRemoveTag, ActSetStatus, ActAssignCS, ActHandover, ActPauseReply}, action)
}

// Normalize memeriksa workflow terhadap definisi dan pengaturan formulirnya.
func (w *Workflow) Normalize(d *Definition, s *Settings, validStatus func(string) bool) error {
	if w.Rules == nil {
		w.Rules = []WorkflowRule{}
	}
	if len(w.Rules) > 30 {
		return errors.New("aturan workflow terlalu banyak (maksimal 30)")
	}
	ids := map[string]bool{}
	for i := range w.Rules {
		r := &w.Rules[i]
		if r.ID == "" {
			r.ID = NewID("w")
		}
		if !idRe.MatchString(r.ID) || ids[r.ID] {
			return fmt.Errorf("ID aturan workflow %q tidak valid atau dobel", r.ID)
		}
		ids[r.ID] = true
		if err := trim(&r.Name, 100, "nama aturan"); err != nil {
			return err
		}
		if r.Name == "" {
			r.Name = fmt.Sprintf("Aturan %d", i+1)
		}
		fail := func(msg string) error { return fmt.Errorf("workflow %q: %s", r.Name, msg) }
		if !slices.Contains([]string{OnSubmitted, OnUpdated, OnMatched, OnReviewed}, r.On) {
			return fail("pemicu harus submitted, updated, answer_matched, atau reviewed")
		}
		if r.When != nil && len(r.When.Tests) == 0 {
			r.When = nil
		}
		if r.On == OnMatched && r.When == nil {
			return fail("pemicu jawaban tertentu butuh syarat")
		}
		if r.When != nil {
			if err := d.CheckCond(r.When); err != nil {
				return fail(err.Error())
			}
		}
		if len(r.Actions) == 0 || len(r.Actions) > 15 {
			return fail("isi 1 sampai 15 tindakan")
		}
		for j := range r.Actions {
			if err := r.Actions[j].normalize(s, validStatus); err != nil {
				return fail(err.Error())
			}
		}
	}
	return nil
}

func (a *Action) normalize(s *Settings, validStatus func(string) bool) error {
	if !slices.ContainsFunc(Actions, func(x struct{ ID, Label string }) bool { return x.ID == a.Type }) {
		return fmt.Errorf("tindakan %q tidak dikenal", a.Type)
	}
	if s.Contact == ContactAnonymous && (NeedsLead(a.Type) || a.Type == ActLinkLead || a.Type == ActCreateLead) {
		return errors.New("formulir anonim tidak bisa dihubungkan ke leads")
	}
	out := Action{Type: a.Type}
	switch a.Type {
	case ActAddTag, ActRemoveTag:
		out.Tag = CleanTag(a.Tag)
		if out.Tag == "" {
			return errors.New("isi nama tag")
		}
	case ActSetStatus:
		if out.Status = a.Status; !validStatus(a.Status) {
			return errors.New("status leads tidak dikenal")
		}
	case ActPauseReply:
		if out.Minutes = a.Minutes; a.Minutes < 0 || a.Minutes > 365*24*60 {
			return errors.New("lama jeda antara 1 menit dan 365 hari; 0 = sampai dilanjutkan")
		}
	case ActWebhook:
		out.URL = strings.TrimSpace(a.URL)
		if u, err := url.Parse(out.URL); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(out.URL) > 1000 {
			return errors.New("alamat webhook harus diawali https://")
		}
	}
	*a = out
	return nil
}

// CleanTag merapikan tag: huruf kecil, satu spasi, maksimal 40 huruf.
func CleanTag(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, ",", " ")), " "))
	if r := []rune(s); len(r) > 40 {
		s = strings.TrimSpace(string(r[:40]))
	}
	return s
}

// Fires: apakah aturan ini jalan untuk pemicu dan jawaban tersebut.
func (r *WorkflowRule) Fires(on string, answers map[string]any) bool {
	hit := r.On == on || r.On == OnMatched && (on == OnSubmitted || on == OnUpdated)
	return r.Enabled && hit && (r.When == nil || r.When.Match(answers))
}
