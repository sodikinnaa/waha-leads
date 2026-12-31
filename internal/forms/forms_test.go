package forms

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func def(t *testing.T, raw string) *Definition {
	t.Helper()
	var d Definition
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	if err := d.Normalize(); err != nil {
		t.Fatal(err)
	}
	return &d
}

func TestTemplatesSiapPakai(t *testing.T) {
	if n := len(Templates()); n != 10 {
		t.Fatalf("template = %d, mau 10", n)
	}
	for _, x := range Templates() {
		if err := x.Definition.Normalize(); err != nil {
			t.Errorf("%s: %v", x.ID, err)
		}
		if err := x.Definition.Ready(); err != nil {
			t.Errorf("%s belum siap: %v", x.ID, err)
		}
	}
}

func TestNormalizeMenolak(t *testing.T) {
	for name, raw := range map[string]string{
		"tanpa judul":         `{"sections":[]}`,
		"jenis aneh":          `{"title":"x","sections":[{"fields":[{"type":"html","label":"a"}]}]}`,
		"id dobel":            `{"title":"x","sections":[{"fields":[{"id":"a","type":"number"},{"id":"a","type":"number"}]}]}`,
		"id kotor":            `{"title":"x","sections":[{"fields":[{"id":"a b","type":"number"}]}]}`,
		"regex rusak":         `{"title":"x","sections":[{"fields":[{"type":"short_text","pattern":"("}]}]}`,
		"skala terlalu besar": `{"title":"x","sections":[{"fields":[{"type":"scale","max":50}]}]}`,
		"gambar javascript":   `{"title":"x","sections":[{"fields":[{"type":"image","image_url":"javascript:alert(1)"}]}]}`,
		"map ngawur":          `{"title":"x","sections":[{"fields":[{"type":"short_text","map":"status"}]}]}`,
		"nomor dari teks":     `{"title":"x","sections":[{"fields":[{"type":"short_text","map":"phone"}]}]}`,
		"lompat mundur":       `{"title":"x","sections":[{"id":"a","fields":[{"id":"q","type":"short_text"}]},{"id":"b","fields":[]}],"logic":[{"action":"goto","from":"b","target":"a","when":{"tests":[{"field":"q","op":"is_empty"}]}}]}`,
		"lompat ke diri":      `{"title":"x","sections":[{"id":"a","fields":[{"id":"q","type":"short_text"}]}],"logic":[{"action":"goto","from":"a","target":"a","when":{"tests":[{"field":"q","op":"is_empty"}]}}]}`,
		"syarat sesudah":      `{"title":"x","sections":[{"fields":[{"id":"q","type":"short_text"},{"id":"z","type":"short_text"}]}],"logic":[{"action":"show","target":"q","when":{"tests":[{"field":"z","op":"is_empty"}]}}]}`,
		"syarat hilang":       `{"title":"x","sections":[{"fields":[{"id":"q","type":"short_text"}]}],"logic":[{"action":"show","target":"q","when":{"tests":[{"field":"zz","op":"is_empty"}]}}]}`,
	} {
		var d Definition
		if err := json.Unmarshal([]byte(raw), &d); err != nil {
			t.Fatal(name, err)
		}
		if err := d.Normalize(); err == nil {
			t.Errorf("%s: harus ditolak", name)
		}
	}
}

func TestCheckSetiapJenis(t *testing.T) {
	d := def(t, `{"title":"x","sections":[{"fields":[
		{"id":"short","type":"short_text","min_length":2,"max_length":5},
		{"id":"num","type":"number","min":1,"max":10},
		{"id":"mail","type":"email"},{"id":"wa","type":"whatsapp"},{"id":"web","type":"url"},
		{"id":"one","type":"multiple_choice","options":[{"id":"a","label":"Apel"},{"id":"b","label":"Belimbing"}]},
		{"id":"many","type":"checkbox","min_select":2,"max_select":2,"options":[{"id":"a","label":"A"},{"id":"b","label":"B"},{"id":"c","label":"C"}]},
		{"id":"grid","type":"choice_grid","required":true,"rows":[{"id":"r1","label":"R1"},{"id":"r2","label":"R2"}],"options":[{"id":"a","label":"A"}]},
		{"id":"day","type":"date","min_date":"2026-01-01","max_date":"2026-12-31"},
		{"id":"clock","type":"time"},{"id":"at","type":"datetime"},
		{"id":"sc","type":"scale"},{"id":"st","type":"rating"},{"id":"ok","type":"consent"},
		{"id":"doc","type":"file","file_types":["pdf"],"max_file_mb":1},
		{"id":"code","type":"short_text","pattern":"[A-Z]{3}","message":"Tiga huruf besar"},
		{"id":"utm","type":"hidden","default":"iklan"}
	]}]}`)
	files := map[string]FileRef{"f1": {ID: "f1", Name: "a.pdf", Mimetype: "application/pdf", Size: 10}, "f2": {ID: "f2", Name: "a.png", Mimetype: "image/png", Size: 10},
		"f3": {ID: "f3", Name: "b.pdf", Mimetype: "application/pdf", Size: 2 << 20}}
	grid := map[string]any{"r1": "a", "r2": "a"}
	for _, c := range []struct {
		id   string
		v    any
		text string // kosong = ditolak
	}{
		{"short", "abc", "abc"}, {"short", "a", ""}, {"short", "abcdef", ""}, {"short", 5.0, ""},
		{"num", "2,5", "2.5"}, {"num", 0.0, ""}, {"num", 11.0, ""}, {"num", "NaN", ""}, {"num", "sepuluh", ""},
		{"mail", "A@B.co", "a@b.co"}, {"mail", "a@b", ""}, {"mail", "Nama <a@b.co>", ""},
		{"wa", "0812-3456-7890", "6281234567890"}, {"wa", "123", ""},
		{"web", "contoh.com", "https://contoh.com"}, {"web", "javascript:alert(1)", ""},
		{"one", "b", "Belimbing"}, {"one", "Apel", ""},
		{"many", []any{"c", "a"}, "A, C"}, {"many", []any{"a"}, ""}, {"many", []any{"a", "b", "c"}, ""}, {"many", []any{"a", "z"}, ""}, {"many", []any{"a", "a"}, ""},
		{"grid", map[string]any{"r1": "a"}, ""},
		{"day", "2026-05-01", "01-05-2026"}, {"day", "2025-05-01", ""}, {"day", "2026-02-31", ""},
		{"clock", "09:30", "09:30"}, {"clock", "25:00", ""}, {"at", "2026-05-01T10:00", "01-05-2026 10:00"},
		{"sc", 3.0, "3"}, {"sc", 6.0, ""}, {"sc", 2.5, ""}, {"st", 4.0, "4 dari 5"}, {"ok", true, "Setuju"}, {"ok", "ya", ""},
		{"doc", "f1", "a.pdf"}, {"doc", "f2", ""}, {"doc", "f3", ""}, {"doc", "milik-orang", ""},
		{"code", "ABC", "ABC"}, {"code", "ABCD", ""},
	} {
		in := map[string]any{"grid": grid}
		in[c.id] = c.v
		out, err := d.Check(in, files, nil)
		if (err == nil) != (c.text != "") {
			t.Errorf("%s=%v: err=%v, mau teks %q", c.id, c.v, err, c.text)
			continue
		}
		for _, v := range out {
			if v.FieldID == c.id && v.Text != c.text {
				t.Errorf("%s=%v: teks %q, mau %q", c.id, c.v, v.Text, c.text)
			}
		}
	}
	_, err := d.Check(map[string]any{"grid": grid, "code": "x"}, nil, nil)
	var e Errors
	if !errors.As(err, &e) || e["code"] != "Tiga huruf besar" {
		t.Errorf("pesan khusus tidak dipakai: %v", err)
	}
	if _, err := d.Check(nil, nil, nil); err == nil {
		t.Error("kisi wajib yang kosong harus ditolak")
	}
	out, _ := d.Check(map[string]any{"grid": grid}, nil, nil)
	if last := out[len(out)-1]; last.FieldID != "utm" || last.Text != "iklan" {
		t.Errorf("nilai bawaan isian tersembunyi hilang: %+v", last)
	}
}

const branching = `{"title":"x","sections":[
	{"id":"s1","fields":[{"id":"jenis","type":"multiple_choice","options":[{"id":"a","label":"A"},{"id":"b","label":"B"},{"id":"c","label":"C"}]},
		{"id":"alasan","type":"short_text","required":true},{"id":"umur","type":"number"}]},
	{"id":"s2","fields":[{"id":"khusus","type":"short_text","required":true}]},
	{"id":"s3","fields":[{"id":"lanjut","type":"short_text","required":true},{"id":"turunan","type":"short_text"}]},
	{"id":"s4","fields":[{"id":"akhir","type":"short_text"}]}],
	"logic":[
		{"action":"show","target":"alasan","when":{"tests":[{"field":"jenis","op":"equals","value":"B"}]}},
		{"action":"goto","from":"s1","target":"s3","when":{"tests":[{"field":"jenis","op":"equals","value":"a"}]}},
		{"action":"end","from":"s1","when":{"tests":[{"field":"umur","op":"less_than","value":17},{"field":"umur","op":"is_not_empty"}]}},
		{"action":"skip","target":"s4","when":{"any":true,"tests":[{"field":"jenis","op":"in_list","value":["C"]},{"field":"umur","op":"greater_than","value":"60"}]}},
		{"action":"hide","target":"turunan","when":{"tests":[{"field":"alasan","op":"not_contains","value":"MURAH"}]}}
	]}`

func TestFlow(t *testing.T) {
	d := def(t, branching)
	if d.Logic[0].When.Tests[0].Value != "b" {
		t.Fatalf("label pilihan harus diganti ID-nya: %v", d.Logic[0].When.Tests[0].Value)
	}
	for _, c := range []struct {
		in       map[string]any
		sections string
		visible  string
	}{
		{nil, "s1 s2 s3 s4", "jenis umur khusus lanjut akhir"},
		{map[string]any{"jenis": "a"}, "s1 s3 s4", "jenis umur lanjut akhir"},
		{map[string]any{"jenis": "b", "alasan": "lebih murah"}, "s1 s2 s3 s4", "jenis alasan umur khusus lanjut turunan akhir"},
		// Jawaban alasan tersisa dari pilihan B; karena tidak tampil, dianggap kosong.
		{map[string]any{"jenis": "c", "alasan": "murah"}, "s1 s2 s3", "jenis umur khusus lanjut"},
		{map[string]any{"umur": 12.0}, "s1", "jenis umur"},
		{map[string]any{"umur": 70.0}, "s1 s2 s3", "jenis umur khusus lanjut"},
	} {
		got := d.Flow(c.in)
		vis := []string{}
		d.Each(func(_ int, f *Field) {
			if got.Visible[f.ID] {
				vis = append(vis, f.ID)
			}
		})
		if s := strings.Join(got.Sections, " "); s != c.sections || strings.Join(vis, " ") != c.visible {
			t.Errorf("%v: bagian %q isian %q", c.in, s, vis)
		}
	}
	// Isian wajib yang tersembunyi tidak menghalangi, dan isinya tidak disimpan.
	out, err := d.Check(map[string]any{"jenis": "a", "alasan": "sisa", "khusus": "sisa", "lanjut": "ok"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, v := range out {
		ids = append(ids, v.FieldID)
	}
	if !reflect.DeepEqual(ids, []string{"jenis", "lanjut"}) {
		t.Fatalf("tersimpan %v", ids)
	}
}
