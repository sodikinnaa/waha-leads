package forms

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"
)

// Browser dan server harus sepakat soal pertanyaan yang tampil. Kalau tidak,
// pengisi bisa ditolak karena pertanyaan wajib yang tidak pernah ia lihat.
func TestLogikaSamaDenganBrowser(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node tidak terpasang")
	}
	d := def(t, branching)
	d2 := def(t, `{"title":"x","sections":[{"id":"a","fields":[{"id":"t","type":"short_text"},{"id":"m","type":"checkbox","options":[{"id":"x","label":"X"},{"id":"y","label":"Y"}]},{"id":"d","type":"date"},{"id":"g","type":"choice_grid"},{"id":"c","type":"consent"},
		{"id":"p1","type":"short_text"},{"id":"p2","type":"short_text"},{"id":"p3","type":"short_text"},{"id":"p4","type":"short_text"},{"id":"p5","type":"short_text"},{"id":"p6","type":"short_text"},{"id":"p7","type":"short_text"}]}],
		"logic":[
		{"action":"show","target":"p1","when":{"tests":[{"field":"t","op":"contains","value":"Rumah"}]}},
		{"action":"show","target":"p2","when":{"tests":[{"field":"m","op":"contains","value":"x"},{"field":"m","op":"not_equals","value":"x"}]}},
		{"action":"show","target":"p3","when":{"tests":[{"field":"d","op":"greater_than","value":"2026-06-01"}]}},
		{"action":"show","target":"p4","when":{"tests":[{"field":"g","op":"is_not_empty"}]}},
		{"action":"show","target":"p5","when":{"tests":[{"field":"c","op":"equals","value":"true"}]}},
		{"action":"hide","target":"p6","when":{"tests":[{"field":"t","op":"not_in_list","value":["a","B"]}]}},
		{"action":"show","target":"p7","when":{"tests":[{"field":"t","op":"less_than","value":"10"}]}}]}`)
	type item struct {
		Def     *Definition    `json:"def"`
		Answers map[string]any `json:"answers"`
	}
	cases := []item{}
	for _, a := range []map[string]any{{}, {"jenis": "a"}, {"jenis": "b", "alasan": "lebih MURAH"}, {"jenis": "c", "alasan": "murah"}, {"umur": 12.0}, {"umur": "70"}, {"umur": 0.0}, {"jenis": "a", "umur": 5.0}} {
		cases = append(cases, item{d, a})
	}
	for _, a := range []map[string]any{{}, {"t": "rumah besar", "m": []any{"x"}}, {"m": []any{"x", "y"}, "d": "2026-07-01"}, {"d": "2026-05-01", "g": map[string]any{"r": ""}}, {"g": map[string]any{"r": "a"}, "c": true}, {"t": " b ", "c": false}, {"t": "9"}, {"t": "10"}, {"t": "abc", "m": []any{}}} {
		cases = append(cases, item{d2, a})
	}
	in, _ := json.Marshal(cases)
	cmd := exec.Command(node, "-e", `const {flow}=require("../publicweb/assets/form.js");let s="";process.stdin.on("data",d=>s+=d).on("end",()=>console.log(JSON.stringify(JSON.parse(s).map(c=>flow(c.def,c.answers)))))`)
	stdin, _ := cmd.StdinPipe()
	go func() { stdin.Write(in); stdin.Close() }()
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var got []struct {
		Sections []string        `json:"sections"`
		Visible  map[string]bool `json:"visible"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		want := c.Def.Flow(c.Answers)
		if !reflect.DeepEqual(got[i].Sections, want.Sections) || !reflect.DeepEqual(got[i].Visible, want.Visible) {
			t.Errorf("%v:\n browser %+v\n server  %+v", c.Answers, got[i], want)
		}
	}
}
