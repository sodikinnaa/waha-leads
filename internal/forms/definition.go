// Package forms berisi aturan formulir dinamis: bentuk definisinya, logika
// kondisional, dan pemeriksaan jawaban. Murni tanpa database dan jaringan,
// supaya dashboard, halaman publik, dan MCP memakai aturan yang sama.
//
// Logika tampil/lompat di logic.go punya kembaran di
// internal/publicweb/assets/form.js; logic_js_test.go menjaga keduanya sama.
package forms

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Batas ukuran satu formulir.
const (
	MaxSections = 50
	MaxFields   = 300
	MaxOptions  = 200
	MaxRules    = 200
	MaxText     = 5000 // jawaban teks terpanjang
)

// Jenis isian. Tata letak tidak menyimpan jawaban.
const (
	ShortText    = "short_text"
	LongText     = "long_text"
	Number       = "number"
	Email        = "email"
	Phone        = "phone"
	WhatsApp     = "whatsapp"
	URL          = "url"
	Choice       = "multiple_choice"
	Checkbox     = "checkbox"
	Dropdown     = "dropdown"
	MultiSelect  = "multi_select"
	ChoiceGrid   = "choice_grid"
	CheckboxGrid = "checkbox_grid"
	Date         = "date"
	Time         = "time"
	DateTime     = "datetime"
	File         = "file"
	Scale        = "scale"
	Rating       = "rating"
	Consent      = "consent"
	Hidden       = "hidden"
	Heading      = "heading"
	Paragraph    = "description"
	Divider      = "divider"
	Image        = "image"
	Info         = "info"
)

// Types adalah semua jenis isian beserta nama tampilannya, urut seperti di editor.
var Types = []struct{ ID, Group, Label string }{
	{ShortText, "Dasar", "Teks singkat"}, {LongText, "Dasar", "Teks panjang"}, {Number, "Dasar", "Angka"},
	{Email, "Dasar", "Email"}, {Phone, "Dasar", "Nomor telepon"}, {WhatsApp, "Dasar", "Nomor WhatsApp"}, {URL, "Dasar", "Alamat web"},
	{Choice, "Pilihan", "Pilihan ganda"}, {Checkbox, "Pilihan", "Kotak centang"}, {Dropdown, "Pilihan", "Dropdown"},
	{MultiSelect, "Pilihan", "Pilih beberapa"}, {ChoiceGrid, "Pilihan", "Kisi pilihan ganda"}, {CheckboxGrid, "Pilihan", "Kisi kotak centang"},
	{Date, "Waktu", "Tanggal"}, {Time, "Waktu", "Jam"}, {DateTime, "Waktu", "Tanggal dan jam"},
	{File, "Lanjutan", "Unggah file"}, {Scale, "Lanjutan", "Skala"}, {Rating, "Lanjutan", "Bintang"},
	{Consent, "Lanjutan", "Persetujuan"}, {Hidden, "Lanjutan", "Tersembunyi"},
	{Heading, "Tata letak", "Judul"}, {Paragraph, "Tata letak", "Deskripsi"}, {Divider, "Tata letak", "Garis pemisah"},
	{Image, "Tata letak", "Gambar"}, {Info, "Tata letak", "Teks informasi"},
}

func validType(t string) bool {
	for _, x := range Types {
		if x.ID == t {
			return true
		}
	}
	return false
}

// IsLayout: jenis yang hanya tampil, tanpa jawaban.
func IsLayout(t string) bool {
	return slices.Contains([]string{Heading, Paragraph, Divider, Image, Info}, t)
}

// HasOptions: jenis yang jawabannya dipilih dari daftar.
func HasOptions(t string) bool {
	return slices.Contains([]string{Choice, Checkbox, Dropdown, MultiSelect, ChoiceGrid, CheckboxGrid}, t)
}

// IsGrid: jawaban per baris.
func IsGrid(t string) bool { return t == ChoiceGrid || t == CheckboxGrid }

// IsMulti: jawabannya daftar ID pilihan.
func IsMulti(t string) bool { return t == Checkbox || t == MultiSelect }

func isText(t string) bool {
	return slices.Contains([]string{ShortText, LongText, Email, Phone, WhatsApp, URL, Hidden}, t)
}

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// UnmarshalJSON juga menerima teks biasa: "Ya" sama dengan {"label": "Ya"}.
func (o *Option) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*o = Option{Label: s}
		return nil
	}
	type plain Option
	return json.Unmarshal(b, (*plain)(o))
}

type Field struct {
	// ID tetap selamanya: jawaban lama merujuk ke sini.
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Default     any      `json:"default,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Rows        []Option `json:"rows,omitempty"`

	Min       *float64 `json:"min,omitempty"` // angka, skala, bintang (Max)
	Max       *float64 `json:"max,omitempty"`
	MinLength int      `json:"min_length,omitempty"`
	MaxLength int      `json:"max_length,omitempty"`
	MinSelect int      `json:"min_select,omitempty"`
	MaxSelect int      `json:"max_select,omitempty"`
	MinDate   string   `json:"min_date,omitempty"` // YYYY-MM-DD
	MaxDate   string   `json:"max_date,omitempty"`
	Pattern   string   `json:"pattern,omitempty"`
	FileTypes []string `json:"file_types,omitempty"` // jpg, png, pdf; kosong = semua
	MaxFileMB int      `json:"max_file_mb,omitempty"`
	MinLabel  string   `json:"min_label,omitempty"`
	MaxLabel  string   `json:"max_label,omitempty"`
	// Message menggantikan pesan kesalahan bawaan.
	Message  string `json:"message,omitempty"`
	ImageURL string `json:"image_url,omitempty"`

	// Map menghubungkan jawaban ke data leads (LeadAttrs atau custom:<kunci>).
	Map string `json:"map,omitempty"`
	// Prefill: isi awal dari data leads di link personal. Nomor, email, dan
	// alamat hanya ditampilkan tersamar.
	Prefill bool `json:"prefill,omitempty"`
}

type Section struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description,omitempty"`
	Fields      []Field `json:"fields"`
}

// Definition adalah bagian formulir yang dibekukan per versi.
type Definition struct {
	Title         string    `json:"title"`
	Description   string    `json:"description,omitempty"`
	Sections      []Section `json:"sections"`
	Logic         []Rule    `json:"logic,omitempty"`
	Success       string    `json:"success_message,omitempty"`
	ShowProgress  bool      `json:"show_progress,omitempty"`
	ShowSectionNo bool      `json:"show_section_number,omitempty"`
}

// LeadAttrs: data leads yang bisa dihubungkan ke pertanyaan.
var LeadAttrs = []struct{ ID, Label string }{
	{"name", "Nama"}, {"business", "Nama usaha"}, {"phone", "Nomor WhatsApp"}, {"email", "Email"},
	{"address", "Alamat atau lokasi"}, {"product", "Produk"}, {"campaign", "Campaign"},
}

var customKey = regexp.MustCompile(`^custom:[a-z0-9_]{1,40}$`)

// ValidAttr memeriksa tujuan pemetaan ke leads.
func ValidAttr(s string) bool {
	for _, a := range LeadAttrs {
		if a.ID == s {
			return true
		}
	}
	return customKey.MatchString(s)
}

// SensitiveAttr: hanya boleh tampil tersamar di halaman publik.
func SensitiveAttr(s string) bool { return s == "phone" || s == "email" || s == "address" }

// NewID membuat ID acak pendek, mis. f_K3J9XW2P.
func NewID(prefix string) string { return prefix + "_" + rand.Text()[:10] }

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// Each memanggil fn untuk setiap isian, berurutan.
func (d *Definition) Each(fn func(sec int, f *Field)) {
	for i := range d.Sections {
		for j := range d.Sections[i].Fields {
			fn(i, &d.Sections[i].Fields[j])
		}
	}
}

// Field mencari isian; nil kalau tidak ada.
func (d *Definition) Field(id string) *Field {
	var out *Field
	d.Each(func(_ int, f *Field) {
		if f.ID == id {
			out = f
		}
	})
	return out
}

// ByAttr mencari isian yang dipetakan ke satu data leads.
func (d *Definition) ByAttr(attr string) *Field {
	var out *Field
	d.Each(func(_ int, f *Field) {
		if out == nil && f.Map == attr {
			out = f
		}
	})
	return out
}

// RemoveField menghapus isian beserta aturan yang merujuknya, dan
// mengembalikan jumlah aturan yang ikut terhapus.
func (d *Definition) RemoveField(id string) (dropped int, ok bool) {
	for i := range d.Sections {
		n := len(d.Sections[i].Fields)
		d.Sections[i].Fields = slices.DeleteFunc(d.Sections[i].Fields, func(f Field) bool { return f.ID == id })
		ok = ok || len(d.Sections[i].Fields) < n
	}
	n := len(d.Logic)
	d.Logic = slices.DeleteFunc(d.Logic, func(r Rule) bool {
		return r.Target == id || slices.ContainsFunc(r.When.Tests, func(t Test) bool { return t.Field == id })
	})
	return n - len(d.Logic), ok
}

func (d Definition) Clone() Definition {
	b, _ := json.Marshal(d)
	var out Definition
	_ = json.Unmarshal(b, &out)
	return out
}

func trim(s *string, limit int, what string) error {
	*s = strings.TrimSpace(*s)
	if utf8.RuneCountInString(*s) > limit {
		return fmt.Errorf("%s terlalu panjang (maksimal %d huruf)", what, limit)
	}
	return nil
}

// Normalize merapikan definisi, memberi ID yang belum ada, dan menolak bentuk
// yang tidak bisa dipakai. Draft yang belum lengkap (mis. tanpa pertanyaan)
// tetap lolos; kelengkapannya diperiksa Ready saat dipublikasikan.
func (d *Definition) Normalize() error {
	if err := trim(&d.Title, 200, "judul"); err != nil {
		return err
	}
	if err := trim(&d.Description, 3000, "deskripsi"); err != nil {
		return err
	}
	if err := trim(&d.Success, 2000, "pesan sukses"); err != nil {
		return err
	}
	if d.Title == "" {
		return errors.New("judul formulir wajib diisi")
	}
	if len(d.Sections) == 0 {
		d.Sections = []Section{{}}
	}
	if len(d.Sections) > MaxSections {
		return fmt.Errorf("bagian terlalu banyak (maksimal %d)", MaxSections)
	}
	seen := map[string]bool{}
	id := func(s *string, prefix string) error {
		if *s = strings.TrimSpace(*s); *s == "" {
			*s = NewID(prefix)
		}
		if !idRe.MatchString(*s) {
			return fmt.Errorf("ID %q tidak valid: pakai huruf, angka, _ atau -", *s)
		}
		if seen[*s] {
			return fmt.Errorf("ID %q dipakai dua kali", *s)
		}
		seen[*s] = true
		return nil
	}
	n := 0
	for i := range d.Sections {
		s := &d.Sections[i]
		if err := id(&s.ID, "s"); err != nil {
			return err
		}
		if err := trim(&s.Title, 200, "judul bagian"); err != nil {
			return err
		}
		if err := trim(&s.Description, 3000, "deskripsi bagian"); err != nil {
			return err
		}
		if s.Fields == nil {
			s.Fields = []Field{}
		}
		for j := range s.Fields {
			f := &s.Fields[j]
			if n++; n > MaxFields {
				return fmt.Errorf("pertanyaan terlalu banyak (maksimal %d)", MaxFields)
			}
			if err := id(&f.ID, "f"); err != nil {
				return err
			}
			if err := f.normalize(); err != nil {
				return fmt.Errorf("pertanyaan %q: %w", f.name(), err)
			}
		}
	}
	return d.normalizeLogic()
}

func (f *Field) name() string {
	if f.Label != "" {
		return f.Label
	}
	return f.ID
}

func (f *Field) normalize() error {
	if !validType(f.Type) {
		return fmt.Errorf("jenis %q tidak dikenal", f.Type)
	}
	for _, x := range []struct {
		s     *string
		limit int
		what  string
	}{{&f.Label, 500, "label"}, {&f.Description, 3000, "deskripsi"}, {&f.Placeholder, 200, "placeholder"},
		{&f.Message, 300, "pesan kesalahan"}, {&f.MinLabel, 60, "label nilai terendah"}, {&f.MaxLabel, 60, "label nilai tertinggi"}, {&f.Pattern, 300, "pola"}} {
		if err := trim(x.s, x.limit, x.what); err != nil {
			return err
		}
	}
	if IsLayout(f.Type) || f.Type == Hidden {
		f.Required = false
	}
	if IsLayout(f.Type) {
		f.Map, f.Default = "", nil
	}
	if f.Map = strings.TrimSpace(f.Map); f.Map != "" && !ValidAttr(f.Map) {
		return fmt.Errorf("pemetaan leads %q tidak dikenal", f.Map)
	}
	if f.Map == "phone" && f.Type != Phone && f.Type != WhatsApp && f.Type != Hidden {
		return errors.New("nomor WhatsApp leads hanya bisa diisi dari pertanyaan nomor telepon atau WhatsApp")
	}
	if f.Map == "" || IsGrid(f.Type) || f.Type == File {
		f.Prefill = false
	}
	opts := func(list []Option, what string) error {
		if len(list) > MaxOptions {
			return fmt.Errorf("%s terlalu banyak (maksimal %d)", what, MaxOptions)
		}
		ids := map[string]bool{}
		for i := range list {
			if err := trim(&list[i].Label, 300, what); err != nil {
				return err
			}
			if list[i].ID == "" {
				list[i].ID = NewID("o")
			}
			if !idRe.MatchString(list[i].ID) || ids[list[i].ID] {
				return fmt.Errorf("ID %s %q tidak valid atau dobel", what, list[i].ID)
			}
			ids[list[i].ID] = true
		}
		return nil
	}
	if !HasOptions(f.Type) {
		f.Options = nil
	}
	if !IsGrid(f.Type) {
		f.Rows = nil
	}
	if err := opts(f.Options, "pilihan"); err != nil {
		return err
	}
	if err := opts(f.Rows, "baris"); err != nil {
		return err
	}
	num := func(v float64) *float64 { return &v }
	switch f.Type {
	case Scale:
		if f.Min == nil {
			f.Min = num(1)
		}
		if f.Max == nil {
			f.Max = num(5)
		}
		if *f.Min != float64(int(*f.Min)) || *f.Max != float64(int(*f.Max)) || *f.Min < 0 || *f.Max > 10 || *f.Min >= *f.Max {
			return errors.New("skala harus bilangan bulat antara 0 dan 10")
		}
	case Rating:
		f.Min = num(1)
		if f.Max == nil {
			f.Max = num(5)
		}
		if *f.Max != float64(int(*f.Max)) || *f.Max < 3 || *f.Max > 10 {
			return errors.New("jumlah bintang antara 3 dan 10")
		}
	case Number:
		if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
			return errors.New("nilai minimal lebih besar dari maksimal")
		}
	default:
		f.Min, f.Max = nil, nil
	}
	if f.MinLength < 0 || f.MaxLength < 0 || f.MaxLength > MaxText || f.MaxLength > 0 && f.MinLength > f.MaxLength {
		return fmt.Errorf("batas panjang teks tidak valid (maksimal %d huruf)", MaxText)
	}
	if f.MinSelect < 0 || f.MaxSelect < 0 || f.MaxSelect > 0 && f.MinSelect > f.MaxSelect {
		return errors.New("batas jumlah pilihan tidak valid")
	}
	if f.Pattern != "" {
		if _, err := regexp.Compile(f.Pattern); err != nil {
			return errors.New("pola (regex) tidak valid")
		}
	}
	for _, v := range []string{f.MinDate, f.MaxDate} {
		if v != "" && !validDate(v) {
			return fmt.Errorf("batas tanggal %q harus format YYYY-MM-DD", v)
		}
	}
	if f.MinDate != "" && f.MaxDate != "" && f.MinDate > f.MaxDate {
		return errors.New("tanggal awal lebih akhir dari tanggal akhir")
	}
	if f.Type == File {
		if f.MaxFileMB == 0 {
			f.MaxFileMB = 5
		}
		if f.MaxFileMB < 1 || f.MaxFileMB > 16 {
			return errors.New("ukuran file maksimal antara 1 dan 16 MB")
		}
		for _, t := range f.FileTypes {
			if !slices.Contains([]string{"jpg", "png", "pdf"}, t) {
				return errors.New("jenis file yang didukung: jpg, png, pdf")
			}
		}
	} else {
		f.FileTypes, f.MaxFileMB = nil, 0
	}
	if f.ImageURL = strings.TrimSpace(f.ImageURL); f.ImageURL != "" {
		u, err := url.Parse(f.ImageURL)
		if err != nil || !(u.Scheme == "https" && u.Host != "" || strings.HasPrefix(f.ImageURL, "/brand/asset/")) {
			return errors.New("alamat gambar harus https://")
		}
	}
	return nil
}

// Ready memeriksa apakah definisi siap dipublikasikan.
func (d *Definition) Ready() error {
	inputs := 0
	var err error
	d.Each(func(_ int, f *Field) {
		if err != nil {
			return
		}
		if !IsLayout(f.Type) {
			inputs++
			if f.Label == "" {
				err = errors.New("ada pertanyaan yang belum punya teks")
				return
			}
		}
		if HasOptions(f.Type) && len(f.Options) == 0 {
			err = fmt.Errorf("pertanyaan %q belum punya pilihan jawaban", f.name())
			return
		}
		for _, o := range append(slices.Clone(f.Options), f.Rows...) {
			if o.Label == "" {
				err = fmt.Errorf("pertanyaan %q punya pilihan kosong", f.name())
				return
			}
		}
		if IsGrid(f.Type) && len(f.Rows) == 0 {
			err = fmt.Errorf("pertanyaan %q belum punya baris", f.name())
			return
		}
		if f.MinSelect > len(f.Options) && IsMulti(f.Type) {
			err = fmt.Errorf("pertanyaan %q meminta lebih banyak pilihan daripada yang tersedia", f.name())
			return
		}
		if f.Type == Image && f.ImageURL == "" {
			err = errors.New("ada blok gambar yang belum punya alamat gambar")
			return
		}
		if f.Default != nil && !IsLayout(f.Type) && f.Type != File {
			if _, _, e := f.check(f.Default); e != nil {
				err = fmt.Errorf("nilai awal pertanyaan %q: %w", f.name(), e)
			}
		}
	})
	if err == nil && inputs == 0 {
		err = errors.New("formulir belum punya pertanyaan")
	}
	return err
}
