package forms

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sodikinnaa/waha-leads/internal/phone"
)

// FileRef adalah file yang sudah diunggah pengisi, sebelum dilampirkan.
type FileRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Mimetype string `json:"mimetype"`
	Size     int64  `json:"size"`
}

// Value adalah satu jawaban yang sudah dirapikan. Text dibekukan memakai label
// saat dijawab, jadi tetap terbaca walau pilihannya kelak diubah atau dihapus.
type Value struct {
	FieldID string `json:"field_id"`
	Label   string `json:"label"`
	Type    string `json:"type"`
	Value   any    `json:"value"`
	Text    string `json:"text"`
}

// KeptText: isian dikosongkan karena data leads yang tersimpan sudah benar.
const KeptText = "(sesuai data leads)"

// Errors: pesan kesalahan per ID isian.
type Errors map[string]string

func (e Errors) Error() string {
	for id, m := range e {
		if len(e) == 1 {
			return m + " (" + id + ")"
		}
	}
	return fmt.Sprintf("%d jawaban belum benar", len(e))
}

var fileExt = map[string]string{"image/jpeg": "jpg", "image/png": "png", "application/pdf": "pdf"}

// FileType: jenis singkat (jpg, png, pdf) dari mimetype.
func FileType(mimetype string) string { return fileExt[mimetype] }

// Check memeriksa seluruh jawaban di server. Isian yang tidak tampil menurut
// logika dibuang, juga kalau wajib. keep berisi isian yang nilainya sudah ada
// di data leads, jadi boleh dikosongkan.
func (d *Definition) Check(answers map[string]any, files map[string]FileRef, keep map[string]bool) ([]Value, error) {
	flow, errs, out := d.Flow(answers), Errors{}, []Value{}
	d.Each(func(_ int, f *Field) {
		if IsLayout(f.Type) || !flow.Visible[f.ID] {
			return
		}
		v := answers[f.ID]
		if f.Type == Hidden && Empty(v) {
			v = f.Default
		}
		if Empty(v) && keep[f.ID] {
			out = append(out, Value{FieldID: f.ID, Label: f.Label, Type: f.Type, Value: "", Text: KeptText})
			return
		}
		if Empty(v) {
			if f.Required {
				msg := "Wajib diisi."
				if f.Type == Consent {
					msg = "Persetujuan ini wajib dicentang."
				}
				errs[f.ID] = msg
			}
			return
		}
		var text string
		var err error
		if f.Type == File {
			v, text, err = f.checkFile(v, files)
		} else {
			v, text, err = f.check(v)
		}
		if err != nil {
			errs[f.ID] = err.Error()
			if f.Message != "" {
				errs[f.ID] = f.Message
			}
			return
		}
		out = append(out, Value{FieldID: f.ID, Label: f.Label, Type: f.Type, Value: v, Text: text})
	})
	if len(errs) > 0 {
		return nil, errs
	}
	return out, nil
}

func (f *Field) checkFile(v any, files map[string]FileRef) (any, string, error) {
	id, _ := v.(string)
	ref, ok := files[id]
	if !ok {
		return nil, "", errors.New("File tidak ditemukan. Unggah lagi.")
	}
	if len(f.FileTypes) > 0 && !slices.Contains(f.FileTypes, FileType(ref.Mimetype)) {
		return nil, "", fmt.Errorf("Jenis file harus %s.", strings.ToUpper(strings.Join(f.FileTypes, ", ")))
	}
	if ref.Size > int64(f.MaxFileMB)<<20 {
		return nil, "", fmt.Errorf("File terlalu besar (maksimal %d MB).", f.MaxFileMB)
	}
	return ref.ID, ref.Name, nil
}

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// check memeriksa satu jawaban yang tidak kosong dan mengembalikan bentuk
// baku beserta teksnya.
func (f *Field) check(v any) (any, string, error) {
	bad := errors.New("Jawaban tidak sesuai.")
	switch {
	case isText(f.Type):
		s, ok := v.(string)
		if !ok {
			if n, isNum := v.(float64); isNum && f.Type == Hidden {
				s = num(n)
			} else {
				return nil, "", bad
			}
		}
		return f.checkText(strings.TrimSpace(s))
	case f.Type == Number || f.Type == Scale || f.Type == Rating:
		n, ok := v.(float64)
		if s, isStr := v.(string); isStr {
			var err error
			n, err = strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
			ok = err == nil
		}
		if !ok || n != n || n > 1e15 || n < -1e15 {
			return nil, "", errors.New("Isi dengan angka.")
		}
		if f.Type != Number && n != float64(int(n)) {
			return nil, "", bad
		}
		if f.Min != nil && n < *f.Min {
			return nil, "", fmt.Errorf("Minimal %s.", num(*f.Min))
		}
		if f.Max != nil && n > *f.Max {
			return nil, "", fmt.Errorf("Maksimal %s.", num(*f.Max))
		}
		text := num(n)
		if f.Type == Rating {
			text += " dari " + num(*f.Max)
		}
		return n, text, nil
	case f.Type == Consent:
		if b, ok := v.(bool); !ok || !b {
			return nil, "", bad
		}
		return true, "Setuju", nil
	case f.Type == Choice || f.Type == Dropdown:
		s, _ := v.(string)
		if o := f.option(s); o != nil {
			return o.ID, o.Label, nil
		}
		return nil, "", errors.New("Pilih salah satu jawaban yang tersedia.")
	case IsMulti(f.Type):
		return f.checkMulti(v)
	case IsGrid(f.Type):
		return f.checkGrid(v)
	case f.Type == Date || f.Type == Time || f.Type == DateTime:
		s, _ := v.(string)
		return f.checkTime(strings.TrimSpace(s))
	}
	return nil, "", bad
}

func (f *Field) option(id string) *Option {
	for i := range f.Options {
		if f.Options[i].ID == id {
			return &f.Options[i]
		}
	}
	return nil
}

func (f *Field) checkText(s string) (any, string, error) {
	n := utf8.RuneCountInString(s)
	most := MaxText
	if f.MaxLength > 0 {
		most = f.MaxLength
	}
	if n > most {
		return nil, "", fmt.Errorf("Maksimal %d huruf.", most)
	}
	if n < f.MinLength {
		return nil, "", fmt.Errorf("Minimal %d huruf.", f.MinLength)
	}
	switch f.Type {
	case Email:
		a, err := mail.ParseAddress(s)
		if err != nil || a.Address != s || !strings.Contains(s[strings.LastIndex(s, "@"):], ".") {
			return nil, "", errors.New("Alamat email tidak valid.")
		}
		s = strings.ToLower(s)
	case Phone, WhatsApp:
		p, err := phone.Normalize(s)
		if err != nil {
			return nil, "", errors.New("Nomor tidak valid. Contoh: 0812 3456 7890.")
		}
		s = p
	case URL:
		if !strings.Contains(s, "://") {
			s = "https://" + s
		}
		u, err := url.Parse(s)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || !strings.Contains(u.Host, ".") {
			return nil, "", errors.New("Alamat web tidak valid. Contoh: https://contoh.com.")
		}
	}
	if f.Pattern != "" {
		// Seluruh jawaban harus cocok, sama seperti atribut pattern di HTML.
		re, err := regexp.Compile(`^(?:` + f.Pattern + `)$`)
		if err != nil || !re.MatchString(s) {
			return nil, "", errors.New("Formatnya belum sesuai.")
		}
	}
	return s, s, nil
}

func (f *Field) pick(v any) ([]any, string, error) {
	raw, ok := v.([]any)
	if !ok {
		return nil, "", errors.New("Pilih dari jawaban yang tersedia.")
	}
	ids, labels := []any{}, []string{}
	for _, o := range f.Options { // urutan pilihan, dan dobel hilang sendiri
		if slices.ContainsFunc(raw, func(x any) bool { s, _ := x.(string); return s == o.ID }) {
			ids, labels = append(ids, o.ID), append(labels, o.Label)
		}
	}
	for _, x := range raw {
		if s, _ := x.(string); f.option(s) == nil {
			return nil, "", errors.New("Pilih dari jawaban yang tersedia.")
		}
	}
	return ids, strings.Join(labels, ", "), nil
}

func (f *Field) checkMulti(v any) (any, string, error) {
	ids, text, err := f.pick(v)
	if err != nil {
		return nil, "", err
	}
	if len(ids) < f.MinSelect {
		return nil, "", fmt.Errorf("Pilih minimal %d.", f.MinSelect)
	}
	if f.MaxSelect > 0 && len(ids) > f.MaxSelect {
		return nil, "", fmt.Errorf("Pilih maksimal %d.", f.MaxSelect)
	}
	return ids, text, nil
}

func (f *Field) checkGrid(v any) (any, string, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, "", errors.New("Jawaban tidak sesuai.")
	}
	out, text := map[string]any{}, []string{}
	for _, r := range f.Rows {
		c := m[r.ID]
		if Empty(c) {
			if f.Required {
				return nil, "", errors.New("Setiap baris wajib dijawab.")
			}
			continue
		}
		if f.Type == ChoiceGrid {
			s, _ := c.(string)
			o := f.option(s)
			if o == nil {
				return nil, "", errors.New("Pilih dari jawaban yang tersedia.")
			}
			out[r.ID] = o.ID
			text = append(text, r.Label+": "+o.Label)
			continue
		}
		ids, t, err := f.pick(c)
		if err != nil {
			return nil, "", err
		}
		out[r.ID] = ids
		text = append(text, r.Label+": "+t)
	}
	return out, strings.Join(text, "; "), nil
}

func (f *Field) checkTime(s string) (any, string, error) {
	layout, show, msg := "2006-01-02", "02-01-2006", "Tanggal tidak valid."
	switch f.Type {
	case Time:
		layout, show, msg = "15:04", "15:04", "Jam tidak valid."
	case DateTime:
		layout, show, msg = "2006-01-02T15:04", "02-01-2006 15:04", "Tanggal atau jam tidak valid."
	}
	t, err := time.Parse(layout, s)
	if err != nil {
		return nil, "", errors.New(msg)
	}
	if f.Type != Time {
		day := s[:10]
		if f.MinDate != "" && day < f.MinDate {
			return nil, "", fmt.Errorf("Paling awal %s.", f.MinDate)
		}
		if f.MaxDate != "" && day > f.MaxDate {
			return nil, "", fmt.Errorf("Paling akhir %s.", f.MaxDate)
		}
	}
	return s, t.Format(show), nil
}
