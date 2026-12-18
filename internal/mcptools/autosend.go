package mcptools

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

func ids(req mcp.CallToolRequest, key string) []int64 {
	var out []int64
	for _, v := range req.GetIntSlice(key, nil) {
		if v > 0 {
			out = append(out, int64(v))
		}
	}
	return out
}

var numberItems = mcp.Items(map[string]any{"type": "number"})

// Cek nomor, lihat template, status auto kirim. Automation di MCP sengaja
// hanya-baca: memasang pesan ke leads, mengubah template, dan menyalakan
// rotator hanya dari dashboard.
func registerAutoSendDaily(s *server.MCPServer, a *app.App) {
	s.AddTool(mcp.NewTool("check_numbers",
		mcp.WithDescription("Cek apakah nomor valid dan terdaftar di WhatsApp (maks 30 per panggilan, dijeda supaya aman). "+
			"Isi phones untuk nomor bebas, atau lead_ids untuk leads tertentu, atau kosongkan keduanya untuk mengecek leads yang belum pernah dicek "+
			"(filter status opsional). Hasil disimpan di leads (wa_check: ok / invalid); nomor invalid otomatis dilewati auto kirim. "+
			"Hasil per nomor: ok, invalid (tidak terdaftar), format (bukan nomor), error (gagal dicek)."),
		mcp.WithArray("phones", mcp.Description("Nomor HP, mis. 0812..., +62812..."), mcp.Items(map[string]any{"type": "string"})),
		mcp.WithArray("lead_ids", mcp.Description("ID leads."), numberItems),
		mcp.WithString("status", mcp.Description("Saat mengecek leads yang belum dicek: hanya status ini."), mcp.Enum(store.Statuses...)),
		mcp.WithNumber("limit", mcp.Description("Leads yang belum dicek: berapa banyak, default dan maksimal 30.")),
		optServer, mcp.WithString("session", mcp.Description("Opsional: nomor yang dipakai mengecek. Default nomor aktif pertama.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		srv, sess := req.GetString("server", ""), req.GetString("session", "")
		var (
			rep *app.CheckReport
			err error
		)
		if phones := req.GetStringSlice("phones", nil); len(phones) > 0 {
			rep, err = a.CheckNumbers(ctx, srv, sess, phones)
		} else {
			rep, err = a.CheckLeads(ctx, srv, sess, ids(req, "lead_ids"), req.GetString("status", ""), store.Account{}, req.GetInt("limit", app.MaxCheck))
		}
		if err != nil {
			return errResult(err)
		}
		return jsonResult(rep)
	})

	s.AddTool(mcp.NewTool("list_templates",
		mcp.WithDescription("Daftar template pesan WhatsApp (hanya baca; template diubah dari dashboard). Isian otomatis: {nama}, {kategori}, {alamat}, {nomor} diisi dari data leads."),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		list, err := a.Store.ListTemplates(ctx)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(list)
	})

	s.AddTool(mcp.NewTool("render_template",
		mcp.WithDescription("Lihat hasil template (atau teks) untuk satu leads: {nama}, {kategori}, {alamat}, {nomor} diisi dari data leads. "+
			"Hanya membaca, tidak menyimpan dan tidak mengirim; hasilnya bisa dipakai untuk send_message."),
		mcp.WithNumber("lead_id", mcp.Required(), mcp.Description("ID leads.")),
		mcp.WithNumber("template_id", mcp.Description("Template dari list_templates.")),
		mcp.WithString("template_name", mcp.Description("Atau nama template (tanpa beda huruf besar/kecil).")),
		mcp.WithString("text", mcp.Description("Atau teks bebas dengan isian {nama} dst.")),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		l, err := a.Store.GetLead(ctx, int64(req.GetInt("lead_id", 0)))
		if err != nil {
			return errResult(fmt.Errorf("leads: %w", err))
		}
		body, name := req.GetString("text", ""), ""
		tid, tname := int64(req.GetInt("template_id", 0)), strings.TrimSpace(req.GetString("template_name", ""))
		if tid > 0 || tname != "" {
			list, err := a.Store.ListTemplates(ctx)
			if err != nil {
				return errResult(err)
			}
			for _, t := range list {
				if t.ID == tid || (tname != "" && strings.EqualFold(t.Name, tname)) {
					body, name = t.Body, t.Name
				}
			}
			if name == "" {
				return errResult(fmt.Errorf("template tidak ditemukan; lihat list_templates"))
			}
		}
		if strings.TrimSpace(body) == "" {
			return errResult(fmt.Errorf("isi template_id, template_name, atau text"))
		}
		return jsonResult(map[string]any{"lead_id": l.ID, "nama": l.Name, "nomor": l.Phone, "label": l.Category,
			"template": name, "text": app.RenderTemplate(body, l), "bisa_auto_kirim": l.Queueable()})
	})

	s.AddTool(mcp.NewTool("autosend_status",
		mcp.WithDescription("Status auto kirim: menyala atau tidak, nomor rotator, jeda per nomor, jam aktif (WIB), jumlah antrian, "+
			"kapan tiap nomor boleh kirim lagi, dan log kiriman terakhir. Hanya baca: pengaturan dan pemasangan pesan ke leads dilakukan pemilik dari dashboard. "+
			"Leads yang sudah dipasangi pesan: list_leads dengan ada_pesan=true."),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		st, err := a.AutoSendStatus(ctx)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(st)
	})

	s.AddTool(mcp.NewTool("stats",
		mcp.WithDescription("Ringkasan monitoring (hanya baca). Angka satu hari WIB: pesan auto kirim terkirim & gagal, kiriman manual, "+
			"balasan masuk, leads baru, serta perubahan status jadi minat/deal/tidak minat. Juga hasil per nomor WhatsApp hari itu "+
			"(terkirim, gagal, terakhir kirim, error terakhir), tren beberapa hari terakhir, corong leads (total, dichat, membalas, minat, deal), "+
			"kegagalan terakhir beserta alasannya, antrian, dan kapasitas kiriman per hari dengan pengaturan sekarang."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("day", mcp.Description("Tanggal WIB, format YYYY-MM-DD. Default hari ini.")),
		mcp.WithNumber("days", mcp.Description("Panjang tren dalam hari, 1-90. Default 14.")),
		mcp.WithString("session", mcp.Description("Batasi ke satu nomor WhatsApp (nama sesi). Kosong = semua nomor. "+
			"Tabel per nomor tetap menampilkan semua nomor supaya bisa dibandingkan.")),
		mcp.WithString("server", mcp.Description("Server WAHA dari sesi itu, kalau nama sesinya dipakai di lebih dari satu server.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		st, err := a.Stats(ctx, strings.TrimSpace(req.GetString("day", "")), req.GetInt("days", 14),
			store.StatsFilter{
				Server:  strings.TrimSpace(req.GetString("server", "")),
				Session: strings.TrimSpace(req.GetString("session", "")),
			})
		if err != nil {
			return errResult(err)
		}
		return jsonResult(st)
	})
}
