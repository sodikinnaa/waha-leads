package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/forms"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

const maxExport = 20_000

// ExportResponses menulis jawaban sebagai "csv" atau "xlsx". Kolomnya gabungan
// pertanyaan dari semua versi, jadi jawaban lama tidak ada yang hilang.
func (a *App) ExportResponses(ctx context.Context, formID int64, format string, filter store.ResponseFilter) (name string, data []byte, rows int, err error) {
	if format != "csv" && format != "xlsx" {
		return "", nil, 0, fmt.Errorf("format harus csv atau xlsx")
	}
	f, err := a.Store.GetForm(ctx, formID)
	if err != nil {
		return "", nil, 0, err
	}
	filter.FormID, filter.Limit, filter.Offset, filter.Oldest = formID, maxExport, 0, true
	list, total, err := a.Store.ListResponses(ctx, filter)
	if err != nil {
		return "", nil, 0, err
	}
	if total > maxExport {
		return "", nil, 0, fmt.Errorf("terlalu banyak jawaban (%d); persempit rentang tanggalnya, maksimal %d per ekspor", total, maxExport)
	}
	versions, err := a.Store.FormVersions(ctx, formID)
	if err != nil {
		return "", nil, 0, err
	}
	brand := a.BrandView(ctx)
	loc, err := time.LoadLocation(brand.Timezone)
	if err != nil {
		loc = WIB
	}
	head := []string{"ID", "Dikirim", "Versi", "Tinjauan", "Leads", "Nomor", "Asal", "Tag", "Catatan"}
	at := map[string]int{}
	for _, v := range versions { // terbaru dulu, supaya urutannya seperti formulir sekarang
		v.Definition.Each(func(_ int, q *forms.Field) {
			if _, ok := at[q.ID]; !ok && !forms.IsLayout(q.Type) {
				at[q.ID] = len(head)
				head = append(head, q.Label)
			}
		})
	}
	table := [][]string{head}
	for _, r := range list {
		row := make([]string, len(head))
		from := r.Channel
		if r.LinkID > 0 {
			from = "link personal"
		}
		copy(row, []string{fmt.Sprint(r.ID), time.Unix(r.CreatedAt, 0).In(loc).Format("2006-01-02 15:04"), fmt.Sprint(r.Version), r.Review, r.LeadName, r.Respondent, from, strings.Join(r.Tags, ", "), r.Note})
		for _, v := range r.Answers {
			if i, ok := at[v.FieldID]; ok {
				row[i] = v.Text
			}
		}
		table = append(table, row)
	}
	var b bytes.Buffer
	if format == "csv" {
		b.WriteString("\ufeff") // supaya Excel membaca huruf non-ASCII dengan benar
		w := csv.NewWriter(&b)
		for _, row := range table {
			for i := range row {
				row[i] = safeCell(row[i])
			}
			if err := w.Write(row); err != nil {
				return "", nil, 0, err
			}
		}
		w.Flush()
		err = w.Error()
	} else {
		err = writeXLSX(&b, brand.BrandName, f.Title, table, a.now())
	}
	return fmt.Sprintf("%s-%s.%s", f.Slug, a.now().In(loc).Format("20060102"), format), b.Bytes(), len(list), err
}

// safeCell mencegah jawaban seperti "=HYPERLINK(...)" dijalankan sebagai rumus
// saat CSV dibuka.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func xmlText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func column(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// writeXLSX menulis satu lembar. Semua sel berupa teks, jadi rumus tidak
// pernah dijalankan dan nol di depan nomor tidak hilang.
func writeXLSX(w io.Writer, brand, title string, table [][]string, now time.Time) error {
	z := zip.NewWriter(w)
	put := func(name, body string) error {
		f, err := z.Create(name)
		if err == nil {
			_, err = io.WriteString(f, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+body)
		}
		return err
	}
	const doc = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	const pkg = "http://schemas.openxmlformats.org/package/2006/"
	const main = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	for _, p := range [][2]string{
		{"[Content_Types].xml", `<Types xmlns="` + pkg + `content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/></Types>`},
		{"_rels/.rels", `<Relationships xmlns="` + pkg + `relationships"><Relationship Id="rId1" Type="` + doc + `/officeDocument" Target="xl/workbook.xml"/>` +
			`<Relationship Id="rId2" Type="` + pkg + `relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`},
		{"docProps/core.xml", `<cp:coreProperties xmlns:cp="` + pkg + `metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
			`<dc:title>` + xmlText(title) + `</dc:title><dc:creator>` + xmlText(brand) + `</dc:creator><dcterms:created xsi:type="dcterms:W3CDTF">` + now.UTC().Format(time.RFC3339) + `</dcterms:created></cp:coreProperties>`},
		{"xl/workbook.xml", `<workbook xmlns="` + main + `" xmlns:r="` + doc + `"><sheets><sheet name="Jawaban" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="` + pkg + `relationships"><Relationship Id="rId1" Type="` + doc + `/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="` + doc + `/styles" Target="styles.xml"/></Relationships>`},
		{"xl/styles.xml", `<styleSheet xmlns="` + main + `"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
			`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs>` +
			`<cellXfs count="2"><xf/><xf fontId="1" applyFont="1"/></cellXfs></styleSheet>`},
	} {
		if err := put(p[0], p[1]); err != nil {
			return err
		}
	}
	f, err := z.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return err
	}
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="` + main + `"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><sheetData>`)
	for i, row := range table {
		style := ""
		if i == 0 {
			style = ` s="1"`
		}
		fmt.Fprintf(&b, `<row r="%d">`, i+1)
		for j, c := range row {
			if c != "" {
				fmt.Fprintf(&b, `<c r="%s%d"%s t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, column(j), i+1, style, xmlText(c))
			}
		}
		b.WriteString(`</row>`)
		if _, err := b.WriteTo(f); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(f, `</sheetData></worksheet>`); err != nil {
		return err
	}
	return z.Close()
}
