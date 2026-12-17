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

// Cek nomor, template, pesan auto kirim, status auto kirim (token harian).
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
		mcp.WithDescription("Daftar template pesan WhatsApp. Isian otomatis: {nama}, {kategori}, {alamat}, {nomor} diisi dari data leads."),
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
			"Hanya membaca, tidak menyimpan dan tidak mengirim; hasilnya bisa dipakai untuk send_message atau set_lead_draft."),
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

	s.AddTool(mcp.NewTool("save_template",
		mcp.WithDescription("Buat (tanpa id) atau ubah template pesan. Boleh memakai {nama}, {kategori}, {alamat}, {nomor}. "+
			"Tunjukkan isi template ke pemilik dan simpan setelah pemilik setuju."),
		mcp.WithNumber("id", mcp.Description("ID template yang diubah; kosong = buat baru.")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Nama template, mis. \"Sapaan pertama\".")),
		mcp.WithString("body", mcp.Required(), mcp.Description("Isi pesan.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		t, err := a.Store.SaveTemplate(ctx, store.Template{ID: int64(req.GetInt("id", 0)), Name: req.GetString("name", ""), Body: req.GetString("body", "")})
		if err != nil {
			return errResult(err)
		}
		return jsonResult(t)
	})

	s.AddTool(mcp.NewTool("set_lead_draft",
		mcp.WithDescription("Isi pesan auto kirim di calon leads (status belum_dichat yang belum pernah dikirimi), dari template (diisi per leads) atau teks. "+
			"Leads dengan pesan masuk antrian dan dikirim otomatis kalau auto kirim menyala (lihat autosend_status). "+
			"Tanpa lead_ids = semua calon leads (filter nomor pemegang opsional). Teks kosong tanpa template = keluarkan dari antrian. "+
			"WAJIB tunjukkan isi pesan dan jumlah leads ke pemilik dan jalankan setelah pemilik setuju."),
		mcp.WithArray("lead_ids", mcp.Description("ID leads; kosong = semua calon leads."), numberItems),
		mcp.WithNumber("template_id", mcp.Description("Template dari list_templates.")),
		mcp.WithString("text", mcp.Description("Teks pesan (kalau tanpa template). Boleh memakai {nama} dst.")),
		mcp.WithBoolean("only_empty", mcp.Description("true = jangan timpa leads yang sudah punya pesan.")),
		mcp.WithString("label", mcp.Description("Hanya calon leads berlabel ini, mis. bimbel. \"-\" = belum berlabel.")),
		accServer, accSession,
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		tid, text, leadIDs := int64(req.GetInt("template_id", 0)), req.GetString("text", ""), ids(req, "lead_ids")
		if tid == 0 && strings.TrimSpace(text) == "" {
			if len(leadIDs) == 0 {
				return errResult(fmt.Errorf("isi template_id atau text; untuk mengosongkan, sebutkan lead_ids"))
			}
			n := 0
			for _, id := range leadIDs {
				empty := ""
				if _, err := a.Store.UpdateLead(ctx, id, store.LeadUpdate{Draft: &empty}); err == nil {
					n++
				}
			}
			return jsonResult(map[string]any{"cleared": n})
		}
		n, err := a.ApplyDrafts(ctx, tid, text, store.DraftTarget{IDs: leadIDs, Account: accountArg(req), OnlyEmpty: req.GetBool("only_empty", false), Label: req.GetString("label", "")})
		if err != nil {
			return errResult(err)
		}
		q, _ := a.Store.CountQueued(ctx)
		return jsonResult(map[string]any{"updated": n, "queued_total": q})
	})

	s.AddTool(mcp.NewTool("autosend_status",
		mcp.WithDescription("Status auto kirim: menyala atau tidak, nomor rotator, jeda per nomor, jam aktif (WIB), jumlah antrian, "+
			"kapan tiap nomor boleh kirim lagi, dan log kiriman terakhir."),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		st, err := a.AutoSendStatus(ctx)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(st)
	})
}

// Mengubah pengaturan auto kirim (token admin).
func registerAutoSendAdmin(s *server.MCPServer, a *app.App) {
	s.AddTool(mcp.NewTool("set_autosend",
		mcp.WithDescription("Ubah pengaturan auto kirim: nyala/mati, nomor rotator, jeda per nomor (menit, minimal 60), jam aktif WIB. "+
			"Field yang tidak diisi memakai nilai sekarang. Menyalakan berarti sistem mengirim pesan ke antrian tanpa konfirmasi per pesan. "+
			"WAJIB minta persetujuan pemilik dulu, lalu panggil dengan confirm=true."),
		mcp.WithBoolean("enabled", mcp.Description("true = nyalakan, false = matikan.")),
		mcp.WithArray("sessions", mcp.Description("Nama sesi pengirim (rotator), lihat list_accounts."), mcp.Items(map[string]any{"type": "string"})),
		optServer,
		mcp.WithNumber("interval_minutes", mcp.Description("Jeda minimal antarpesan per nomor, menit (>= 60).")),
		mcp.WithNumber("start_hour", mcp.Description("Jam mulai (WIB), 0-23.")),
		mcp.WithNumber("end_hour", mcp.Description("Jam selesai (WIB), 1-24.")),
		mcp.WithBoolean("confirm", mcp.Required(), mcp.Description("Harus true, setelah pemilik setuju.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		cfg, err := a.AutoSend(ctx)
		if err != nil {
			return errResult(err)
		}
		args := req.GetArguments()
		if _, ok := args["enabled"]; ok {
			cfg.Enabled = req.GetBool("enabled", false)
		}
		if sess := req.GetStringSlice("sessions", nil); sess != nil {
			cfg.Numbers = nil
			for _, x := range sess {
				cfg.Numbers = append(cfg.Numbers, store.Account{Server: req.GetString("server", ""), Session: x})
			}
		}
		cfg.IntervalMinutes = req.GetInt("interval_minutes", cfg.IntervalMinutes)
		cfg.StartHour = req.GetInt("start_hour", cfg.StartHour)
		cfg.EndHour = req.GetInt("end_hour", cfg.EndHour)
		if !req.GetBool("confirm", false) {
			return mcp.NewToolResultText(fmt.Sprintf("Belum dijalankan. Pengaturan baru: menyala=%v, nomor=%v, jeda %d menit per nomor, jam %02d:00-%02d:00 WIB. "+
				"Minta persetujuan pemilik, lalu panggil lagi dengan confirm=true.", cfg.Enabled, cfg.Numbers, cfg.IntervalMinutes, cfg.StartHour, cfg.EndHour)), nil
		}
		if _, err := a.SetAutoSend(ctx, cfg); err != nil {
			return errResult(err)
		}
		st, err := a.AutoSendStatus(ctx)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(st)
	})
}
