package store

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/forms"
)

type NameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type FieldStats struct {
	FieldID  string `json:"field_id"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Answered int    `json:"answered"`
	// Kind: options, numbers, grid, atau text.
	Kind    string       `json:"kind"`
	Options []NameCount  `json:"options,omitempty"`
	Rows    []GridRow    `json:"rows,omitempty"`
	Numbers *NumberStats `json:"numbers,omitempty"`
	Samples []string     `json:"samples,omitempty"` // jawaban teks terbaru
	Removed bool         `json:"removed,omitempty"` // pertanyaannya sudah tidak ada di versi sekarang
	counts  map[string]int
	labels  map[string]string
	order   []string
	grid    map[string]map[string]int
	values  []float64
}

type GridRow struct {
	Row     string      `json:"row"`
	Options []NameCount `json:"options"`
}

type NumberStats struct {
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
}

type DayCount struct {
	Day       string `json:"day"`
	Responses int    `json:"responses"`
	Views     int    `json:"views"`
}

type FormAnalytics struct {
	Forms          int `json:"total_forms"`
	PublishedForms int `json:"published_forms"`
	Responses      int `json:"total_responses"`
	Identified     int `json:"identified_responses"`
	// UniqueRespondents hanya menghitung pengisi yang nomornya diketahui.
	UniqueRespondents int          `json:"unique_identified_respondents"`
	Views             int          `json:"views"`
	BotViews          int          `json:"preview_bot_views"`
	LinksCreated      int          `json:"links_created"`
	LinksSent         int          `json:"links_sent"`
	LinksOpened       int          `json:"links_opened"`
	LinksSubmitted    int          `json:"links_submitted"`
	ConversionRate    *float64     `json:"conversion_rate"`      // jawaban per kunjungan
	LinkRate          *float64     `json:"link_conversion_rate"` // link personal terisi per dibuat
	Trend             []DayCount   `json:"trend"`
	ByForm            []NameCount  `json:"by_form,omitempty"`
	ByProduct         []NameCount  `json:"by_product"`
	ByCampaign        []NameCount  `json:"by_campaign"`
	ByLeadSource      []NameCount  `json:"by_lead_source"`
	ByChannel         []NameCount  `json:"by_channel"`
	Workflow          []NameCount  `json:"workflow"`
	WorkflowRate      *float64     `json:"workflow_success_rate"`
	AI                []NameCount  `json:"ai"`
	Fields            []FieldStats `json:"fields,omitempty"`
}

func rate(a, b int) *float64 {
	if b == 0 {
		return nil
	}
	v := math.Round(float64(a)/float64(b)*1000) / 1000
	return &v
}

// FormAnalytics menghitung ringkasan satu formulir (formID > 0) atau semuanya.
func (s *Store) FormAnalytics(ctx context.Context, formID int64, days int, now time.Time) (*FormAnalytics, error) {
	out := &FormAnalytics{Trend: []DayCount{}}
	const one = `(?1 = 0 OR form_id = ?1) AND form_id IN (SELECT id FROM forms WHERE deleted_at = 0)`
	for _, q := range []struct {
		sql string
		to  []any
	}{
		{`SELECT COUNT(*), COALESCE(SUM(status = 'published'), 0) FROM forms WHERE deleted_at = 0 AND (?1 = 0 OR id = ?1)`, []any{&out.Forms, &out.PublishedForms}},
		{`SELECT COUNT(*), COALESCE(SUM(who != ''), 0), COUNT(DISTINCT NULLIF(who, '')) FROM (SELECT CASE WHEN lead_id IS NOT NULL THEN 'l' || lead_id ELSE respondent END AS who FROM form_responses WHERE ` + one + `)`,
			[]any{&out.Responses, &out.Identified, &out.UniqueRespondents}},
		{`SELECT COALESCE(SUM(human), 0), COALESCE(SUM(bot), 0) FROM form_views WHERE ` + one, []any{&out.Views, &out.BotViews}},
		{`SELECT COUNT(*), COALESCE(SUM(sent_at > 0), 0), COALESCE(SUM(opened_at > 0), 0), COALESCE(SUM(submitted_at > 0), 0) FROM form_links WHERE ` + one,
			[]any{&out.LinksCreated, &out.LinksSent, &out.LinksOpened, &out.LinksSubmitted}},
	} {
		if err := s.db.QueryRowContext(ctx, q.sql, formID).Scan(q.to...); err != nil {
			return nil, err
		}
	}
	if out.Responses <= out.Views { // formulir lama tanpa hitungan kunjungan: jangan mengarang
		out.ConversionRate = rate(out.Responses, out.Views)
	}
	out.LinkRate = rate(out.LinksSubmitted, out.LinksCreated)

	group := func(q string) ([]NameCount, error) {
		rows, err := s.db.QueryContext(ctx, q, formID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		l := []NameCount{}
		for rows.Next() {
			var n NameCount
			if err := rows.Scan(&n.Name, &n.Count); err != nil {
				return nil, err
			}
			l = append(l, n)
		}
		return l, rows.Err()
	}
	const from = ` FROM form_responses r JOIN forms f ON f.id = r.form_id AND f.deleted_at = 0 LEFT JOIN leads l ON l.id = r.lead_id WHERE (?1 = 0 OR r.form_id = ?1) `
	const top = ` GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 20`
	var err error
	for _, q := range []struct {
		to  *[]NameCount
		sql string
	}{
		{&out.ByProduct, `SELECT f.product, COUNT(*)` + from + `AND f.product != ''` + top},
		{&out.ByCampaign, `SELECT f.campaign, COUNT(*)` + from + `AND f.campaign != ''` + top},
		{&out.ByLeadSource, `SELECT CASE WHEN l.source = '' THEN '(tidak diketahui)' ELSE l.source END, COUNT(*)` + from + `AND l.id IS NOT NULL` + top},
		{&out.ByChannel, `SELECT CASE WHEN r.link_id IS NOT NULL THEN 'link personal' WHEN r.channel = '' THEN 'link publik' ELSE r.channel END, COUNT(*)` + from + top},
		{&out.Workflow, `SELECT status, COUNT(*) FROM form_workflow_runs WHERE ` + one + top},
		{&out.AI, `SELECT a.status, COUNT(*) FROM form_ai_analyses a JOIN form_responses r ON r.id = a.response_id JOIN forms f ON f.id = r.form_id AND f.deleted_at = 0 WHERE (?1 = 0 OR r.form_id = ?1)` + top},
	} {
		if *q.to, err = group(q.sql); err != nil {
			return nil, err
		}
	}
	done, failed := 0, 0
	for _, n := range out.Workflow {
		switch n.Name {
		case "done":
			done = n.Count
		case "failed":
			failed = n.Count
		}
	}
	out.WorkflowRate = rate(done, done+failed)
	if formID == 0 {
		if out.ByForm, err = group(`SELECT f.title || ' (#' || f.id || ')', COUNT(*)` + from + top); err != nil {
			return nil, err
		}
	}
	if err := s.formTrend(ctx, out, formID, days, now); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) formTrend(ctx context.Context, out *FormAnalytics, formID int64, days int, now time.Time) error {
	at := map[string]int{}
	for i := days - 1; i >= 0; i-- {
		d := Day(now.AddDate(0, 0, -i))
		at[d] = len(out.Trend)
		out.Trend = append(out.Trend, DayCount{Day: d})
	}
	rows, err := s.db.QueryContext(ctx, `SELECT date(r.created_at + ?3, 'unixepoch'), COUNT(*), 0 FROM form_responses r JOIN forms f ON f.id = r.form_id AND f.deleted_at = 0
			WHERE (?1 = 0 OR r.form_id = ?1) AND r.created_at >= ?4 GROUP BY 1
		UNION ALL SELECT w.day, 0, SUM(w.human) FROM form_views w JOIN forms f ON f.id = w.form_id AND f.deleted_at = 0 WHERE (?1 = 0 OR w.form_id = ?1) AND w.day >= ?2 GROUP BY 1`,
		formID, out.Trend[0].Day, wibOffset, now.AddDate(0, 0, -days).Unix())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		var n, v int
		if err := rows.Scan(&d, &n, &v); err != nil {
			return err
		}
		if i, ok := at[d]; ok {
			out.Trend[i].Responses += n
			out.Trend[i].Views += v
		}
	}
	return rows.Err()
}

// FieldAnalytics menghitung sebaran jawaban per pertanyaan dari semua versi.
// Label diambil dari versi yang dipakai saat menjawab, jadi pilihan yang sudah
// dihapus tetap terhitung.
func (s *Store) FieldAnalytics(ctx context.Context, f *Form) ([]FieldStats, error) {
	versions, err := s.FormVersions(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	by, order := map[string]*FieldStats{}, []string{}
	live := map[string]bool{}
	for i, v := range versions { // terbaru dulu
		v.Definition.Each(func(_ int, q *forms.Field) {
			if forms.IsLayout(q.Type) {
				return
			}
			if v.Current {
				live[q.ID] = true
			}
			st := by[q.ID]
			if st == nil {
				st = &FieldStats{FieldID: q.ID, Label: q.Label, Type: q.Type, Removed: i > 0, counts: map[string]int{}, labels: map[string]string{}, grid: map[string]map[string]int{}}
				by[q.ID], order = st, append(order, q.ID)
			}
			for _, o := range append(append([]forms.Option{}, q.Options...), prefixed("row:", q.Rows)...) {
				if _, ok := st.labels[o.ID]; !ok {
					st.labels[o.ID], st.order = o.Label, append(st.order, o.ID)
				}
			}
		})
	}
	rows, err := s.db.QueryContext(ctx, `SELECT x.field_id, x.type, x.value, x.text FROM form_answers x JOIN form_responses r ON r.id = x.response_id WHERE r.form_id = ? ORDER BY r.id DESC`, f.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, typ, raw, text string
		if err := rows.Scan(&id, &typ, &raw, &text); err != nil {
			return nil, err
		}
		st := by[id]
		if st == nil {
			continue
		}
		st.Answered++
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		st.add(typ, v, text)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []FieldStats{}
	for _, id := range order {
		st := by[id]
		st.Removed = !live[id]
		if st.Removed && st.Answered == 0 {
			continue
		}
		st.finish()
		out = append(out, *st)
	}
	return out, nil
}

func prefixed(p string, list []forms.Option) []forms.Option {
	out := []forms.Option{}
	for _, o := range list {
		out = append(out, forms.Option{ID: p + o.ID, Label: o.Label})
	}
	return out
}

func (st *FieldStats) add(typ string, v any, text string) {
	switch x := v.(type) {
	case float64:
		st.values = append(st.values, x)
		return
	case bool:
		st.counts["ya"]++
		if st.labels["ya"] == "" {
			st.labels["ya"], st.order = "Setuju", append(st.order, "ya")
		}
		return
	case []any:
		for _, o := range x {
			if id, ok := o.(string); ok {
				st.counts[id]++
			}
		}
		return
	case map[string]any:
		for row, c := range x {
			if st.grid[row] == nil {
				st.grid[row] = map[string]int{}
			}
			list, ok := c.([]any)
			if !ok {
				list = []any{c}
			}
			for _, o := range list {
				if id, ok := o.(string); ok {
					st.grid[row][id]++
				}
			}
		}
		return
	case string:
		if forms.HasOptions(typ) {
			st.counts[x]++
			return
		}
	}
	if len(st.Samples) < 20 {
		st.Samples = append(st.Samples, text)
	}
}

func (st *FieldStats) finish() {
	switch {
	case forms.IsGrid(st.Type):
		st.Kind = "grid"
		for _, r := range st.order {
			row, isRow := cut(r, "row:")
			if !isRow {
				continue
			}
			g := GridRow{Row: st.labels[r]}
			for _, o := range st.order {
				if _, isRow := cut(o, "row:"); !isRow {
					g.Options = append(g.Options, NameCount{st.labels[o], st.grid[row][o]})
				}
			}
			st.Rows = append(st.Rows, g)
		}
	case forms.HasOptions(st.Type) || st.Type == forms.Consent:
		st.Kind = "options"
		for _, o := range st.order {
			st.Options = append(st.Options, NameCount{st.labels[o], st.counts[o]})
		}
	case len(st.values) > 0:
		st.Kind = "numbers"
		sort.Float64s(st.values)
		n, sum, count := len(st.values), 0.0, map[float64]int{}
		for _, v := range st.values {
			sum += v
			count[v]++
		}
		st.Numbers = &NumberStats{Min: st.values[0], Max: st.values[n-1], Mean: math.Round(sum/float64(n)*100) / 100, Median: (st.values[(n-1)/2] + st.values[n/2]) / 2}
		if st.Type != forms.Number || len(count) <= 12 {
			last := math.Inf(-1)
			for _, v := range st.values {
				if v != last {
					b, _ := json.Marshal(v)
					st.Options = append(st.Options, NameCount{string(b), count[v]})
					last = v
				}
			}
		}
	default:
		st.Kind = "text"
	}
}

func cut(s, p string) (string, bool) {
	if len(s) > len(p) && s[:len(p)] == p {
		return s[len(p):], true
	}
	return s, false
}
