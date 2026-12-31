package forms

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Test membandingkan satu jawaban dengan nilai. Untuk pertanyaan pilihan,
// nilainya ID pilihan (atau labelnya).
type Test struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value any    `json:"value,omitempty"`
}

// Cond: beberapa Test digabung DAN (bawaan) atau ATAU.
type Cond struct {
	Any   bool   `json:"any,omitempty"`
	Tests []Test `json:"tests"`
}

// Tindakan logika.
const (
	Show = "show" // tampilkan Target hanya kalau cocok
	Hide = "hide" // sembunyikan Target kalau cocok
	Skip = "skip" // lewati bagian Target
	Goto = "goto" // setelah bagian From, lompat ke bagian Target
	End  = "end"  // setelah bagian From, selesai
)

// Ops adalah operator yang dikenal beserta namanya.
var Ops = []struct{ ID, Label string }{
	{"equals", "sama dengan"}, {"not_equals", "tidak sama dengan"}, {"contains", "memuat"}, {"not_contains", "tidak memuat"},
	{"greater_than", "lebih dari"}, {"less_than", "kurang dari"}, {"is_empty", "kosong"}, {"is_not_empty", "terisi"},
	{"in_list", "salah satu dari"}, {"not_in_list", "bukan salah satu dari"},
}

type Rule struct {
	ID     string `json:"id"`
	When   Cond   `json:"when"`
	Action string `json:"action"`
	Target string `json:"target,omitempty"` // ID pertanyaan atau bagian
	From   string `json:"from,omitempty"`   // goto/end: bagian asal
}

func validOp(op string) bool {
	for _, o := range Ops {
		if o.ID == op {
			return true
		}
	}
	return false
}

// CheckCond memeriksa bentuk syarat dan bahwa isiannya ada. Pilihan yang
// ditulis dengan labelnya diganti ID-nya supaya tetap benar saat label berubah.
func (d *Definition) CheckCond(c *Cond) error {
	if len(c.Tests) == 0 {
		return errors.New("syarat belum diisi")
	}
	if len(c.Tests) > 20 {
		return errors.New("syarat terlalu banyak (maksimal 20)")
	}
	for i := range c.Tests {
		t := &c.Tests[i]
		f := d.Field(t.Field)
		if f == nil || IsLayout(f.Type) {
			return fmt.Errorf("syarat merujuk pertanyaan %q yang tidak ada", t.Field)
		}
		if IsGrid(f.Type) || f.Type == File {
			if t.Op != "is_empty" && t.Op != "is_not_empty" {
				return fmt.Errorf("pertanyaan %q hanya bisa diperiksa kosong atau terisi", f.name())
			}
		}
		if !validOp(t.Op) {
			return fmt.Errorf("operator %q tidak dikenal", t.Op)
		}
		switch t.Op {
		case "is_empty", "is_not_empty":
			t.Value = nil
			continue
		case "in_list", "not_in_list":
			list := strList(t.Value)
			if len(list) == 0 {
				return errors.New("daftar nilai pada syarat masih kosong")
			}
			for j := range list {
				list[j] = f.optionID(list[j])
			}
			t.Value = list
		case "greater_than", "less_than":
			if str(t.Value) == "" {
				return errors.New("nilai pada syarat masih kosong")
			}
		default:
			s := str(t.Value)
			if s == "" {
				return errors.New("nilai pada syarat masih kosong")
			}
			t.Value = f.optionID(s)
		}
	}
	return nil
}

func (f *Field) optionID(s string) string {
	for _, o := range f.Options {
		if o.ID == s {
			return s
		}
	}
	for _, o := range f.Options {
		if strings.EqualFold(o.Label, strings.TrimSpace(s)) {
			return o.ID
		}
	}
	return s
}

// normalizeLogic menolak aturan yang bisa berputar: syarat hanya boleh melihat
// pertanyaan sebelum sasarannya, dan lompatan hanya boleh maju.
func (d *Definition) normalizeLogic() error {
	if len(d.Logic) > MaxRules {
		return fmt.Errorf("aturan terlalu banyak (maksimal %d)", MaxRules)
	}
	secAt, fieldAt := map[string]int{}, map[string][2]int{}
	n := 0
	for i := range d.Sections {
		secAt[d.Sections[i].ID] = i
		for _, f := range d.Sections[i].Fields {
			n++
			fieldAt[f.ID] = [2]int{i, n}
		}
	}
	for i := range d.Logic {
		r := &d.Logic[i]
		if r.ID == "" {
			r.ID = NewID("r")
		}
		fail := func(msg string) error { return fmt.Errorf("aturan %d: %s", i+1, msg) }
		if err := d.CheckCond(&r.When); err != nil {
			return fail(err.Error())
		}
		sec, isSec := secAt[r.Target]
		at, isField := fieldAt[r.Target]
		switch r.Action {
		case Show, Hide:
			r.From = ""
			if !isSec && !isField {
				return fail("pilih pertanyaan atau bagian yang ditampilkan atau disembunyikan")
			}
		case Skip:
			r.From = ""
			if !isSec {
				return fail("pilih bagian yang dilewati")
			}
		case Goto, End:
			from, ok := secAt[r.From]
			if !ok {
				return fail("pilih bagian asal")
			}
			if r.Action == End {
				r.Target = ""
			} else if !isSec {
				return fail("pilih bagian tujuan")
			} else if sec <= from {
				return fail("lompatan hanya boleh ke bagian sesudahnya, supaya formulir tidak berputar")
			}
			for _, t := range r.When.Tests {
				if fieldAt[t.Field][0] > from {
					return fail("syarat lompatan harus dari pertanyaan di bagian asal atau sebelumnya")
				}
			}
			continue
		default:
			return fail(fmt.Sprintf("tindakan %q tidak dikenal", r.Action))
		}
		for _, t := range r.When.Tests {
			p := fieldAt[t.Field]
			if isSec && p[0] >= sec || isField && p[1] >= at[1] {
				return fail("syarat harus dari pertanyaan sebelum bagian atau pertanyaan yang diatur")
			}
		}
	}
	return nil
}

// Flow adalah hasil logika untuk satu set jawaban.
type Flow struct {
	Sections []string        // bagian yang dilalui, urut
	Visible  map[string]bool // isian yang tampil
}

// Flow menelusuri formulir dari atas ke bawah. Jawaban isian yang tidak tampil
// dianggap kosong, jadi sisa jawaban dari cabang lain tidak ikut menentukan.
func (d *Definition) Flow(answers map[string]any) Flow {
	out := Flow{Sections: []string{}, Visible: map[string]bool{}}
	seen := map[string]any{}
	hidden := func(target string) bool {
		hasShow, show := false, false
		for _, r := range d.Logic {
			if r.Target != target {
				continue
			}
			switch r.Action {
			case Show:
				hasShow = true
				show = show || r.When.Match(seen)
			case Hide, Skip:
				if r.When.Match(seen) {
					return true
				}
			}
		}
		return hasShow && !show
	}
	for i := 0; i < len(d.Sections); {
		s := &d.Sections[i]
		next := i + 1
		if !hidden(s.ID) {
			out.Sections = append(out.Sections, s.ID)
			for _, f := range s.Fields {
				if hidden(f.ID) {
					continue
				}
				out.Visible[f.ID] = true
				if v, ok := answers[f.ID]; ok {
					seen[f.ID] = v
				}
			}
			for _, r := range d.Logic {
				if r.From != s.ID || !r.When.Match(seen) {
					continue
				}
				if r.Action == End {
					return out
				}
				for j := i + 1; j < len(d.Sections); j++ {
					if d.Sections[j].ID == r.Target {
						next = j
					}
				}
				break
			}
		}
		i = next
	}
	return out
}

// Match menilai syarat terhadap jawaban.
func (c Cond) Match(answers map[string]any) bool {
	if len(c.Tests) == 0 {
		return false
	}
	for _, t := range c.Tests {
		if t.match(answers[t.Field]) == c.Any {
			return c.Any
		}
	}
	return !c.Any
}

func (t Test) match(v any) bool {
	list := strList(v)
	want := str(t.Value)
	has := func(s string) bool {
		return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
	}
	switch t.Op {
	case "is_empty":
		return Empty(v)
	case "is_not_empty":
		return !Empty(v)
	case "equals":
		return len(list) == 1 && has(want)
	case "not_equals":
		return !(len(list) == 1 && has(want))
	case "contains", "not_contains":
		found := has(want)
		if _, one := v.(string); one && !found {
			found = strings.Contains(strings.ToLower(str(v)), strings.ToLower(want))
		}
		return found == (t.Op == "contains")
	case "greater_than", "less_than":
		if len(list) != 1 {
			return false
		}
		a, errA := strconv.ParseFloat(list[0], 64)
		b, errB := strconv.ParseFloat(want, 64)
		c := strings.Compare(list[0], want) // tanggal dan jam: urut sebagai teks
		if errA == nil && errB == nil {
			c = 0
			if a > b {
				c = 1
			} else if a < b {
				c = -1
			}
		}
		return t.Op == "greater_than" && c > 0 || t.Op == "less_than" && c < 0
	case "in_list", "not_in_list":
		found := slices.ContainsFunc(strList(t.Value), has)
		return found == (t.Op == "in_list")
	}
	return false
}

// Empty: belum dijawab.
func Empty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case bool:
		return !x
	case []any:
		return len(x) == 0
	case []string:
		return len(x) == 0
	case map[string]any:
		for _, r := range x {
			if !Empty(r) {
				return false
			}
		}
		return true
	}
	return false
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

func strList(v any) []string {
	out := []string{}
	switch x := v.(type) {
	case []any:
		for _, i := range x {
			if s := str(i); s != "" {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, x...)
	case map[string]any:
	default:
		if s := str(v); s != "" {
			out = append(out, s)
		}
	}
	return out
}
