package mcptools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// readOnlyPrefix: tools lama yang hanya membaca tapi tanpa anotasi.
var readOnlyPrefix = []string{"list_", "get_", "read_", "find_", "render_"}

// auditTools mencatat tiap pemanggilan tool yang mengubah sesuatu. Hanya
// pengenal yang dicatat, bukan isi pesan.
func auditTools(a *app.App, actor string, tools func(name string) *server.ServerTool) server.ToolHandlerMiddleware {
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			res, err := next(ctx, req)
			name := req.Params.Name
			if t := tools(name); t != nil && t.Tool.Annotations.ReadOnlyHint != nil && *t.Tool.Annotations.ReadOnlyHint {
				return res, err
			}
			for _, p := range readOnlyPrefix {
				if strings.HasPrefix(name, p) {
					return res, err
				}
			}
			var target []string
			args := req.GetArguments()
			for _, k := range []string{"lead_id", "reply_id", "server", "session", "to", "name", "form_id", "field_id", "link_id", "response_id", "asset_id", "version"} {
				if v, ok := args[k]; ok && fmt.Sprint(v) != "" {
					target = append(target, fmt.Sprintf("%s=%v", k, v))
				}
			}
			detail := ""
			if name == "send_message" || name == "retry_auto_reply" || name == "save_persona" || name == "delete_session" || name == "delete_leads" || slices.Contains(formConfirms, name) || strings.HasPrefix(name, "configure_") || strings.HasPrefix(name, "toggle_") {
				detail = "pratinjau"
				if req.GetBool("dry_run", false) {
					detail = "simulasi"
				} else if req.GetString("confirm_code", "") != "" {
					detail = "dikonfirmasi"
				} else if appliedNow(res) {
					detail = "diterapkan"
				}
			}
			a.Audit(ctx, actor, name, strings.Join(target, " "), err == nil && (res == nil || !res.IsError), detail)
			return res, err
		}
	}
}

// appliedNow: perubahan auto balas langsung diterapkan, bukan pratinjau.
func appliedNow(res *mcp.CallToolResult) bool {
	if res == nil || len(res.Content) == 0 {
		return false
	}
	t, ok := res.Content[0].(mcp.TextContent)
	return ok && strings.Contains(t.Text, `"diterapkan": true`)
}

func leadID(req mcp.CallToolRequest) (int64, error) {
	id := int64(req.GetInt("lead_id", 0))
	if id <= 0 {
		return 0, errors.New("lead_id wajib diisi; lihat list_leads atau list_hot_leads")
	}
	return id, nil
}

// registerInsight: membaca hasil analisis, skor, dan pemakaian AI.
func registerInsight(s *server.MCPServer, a *app.App) {
	argLead := mcp.WithNumber("lead_id", mcp.Required(), mcp.Description("ID leads."))
	s.AddTool(mcp.NewTool("list_hot_leads",
		mcp.WithDescription("Leads yang sudah dianalisis AI, urut dari yang perlu ditangani orang lalu skor tertinggi (0-100). "+
			"Tiap leads berisi skor beserta alasan dan poinnya, intent terakhir, kutipan dasarnya, ringkasan, dan saran tindakan."),
		mcp.WithString("intent", mcp.Description("Saring intent: "+strings.Join(app.Intents, ", ")+".")),
		mcp.WithBoolean("needs_human", mcp.Description("true = hanya yang perlu ditangani orang.")),
		mcp.WithNumber("min_score", mcp.Description("Skor minimal, 0-100.")),
		mcp.WithNumber("limit", mcp.Description("Jumlah maksimal, bawaan 20, paling banyak 100.")),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		limit := req.GetInt("limit", 20)
		if limit < 1 || limit > 100 {
			limit = 20
		}
		list, total, err := a.RankedLeads(ctx, strings.TrimSpace(req.GetString("intent", "")), req.GetBool("needs_human", false), req.GetInt("min_score", 0), limit)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(map[string]any{"total": total, "leads": list})
	})
	s.AddTool(mcp.NewTool("get_lead_insight",
		mcp.WithDescription("Skor 0-100 dengan alasannya, intent dan riwayatnya, tahap penjualan, dan ingatan tentang satu leads. "+
			"insight null berarti belum dianalisis; skornya tetap dihitung dari data yang ada."),
		argLead, mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := leadID(req)
		if err != nil {
			return errResult(err)
		}
		out, err := a.LeadInsight(ctx, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(out)
	})
	s.AddTool(mcp.NewTool("ai_usage",
		mcp.WithDescription("Pemakaian AI per tujuan, penyedia, dan model: jumlah permintaan, error, token, biaya USD, dan rata-rata latency. "+
			"unpriced = permintaan yang biayanya tidak diketahui karena harga tokennya belum diisi di dashboard."),
		mcp.WithNumber("days", mcp.Description("Berapa hari terakhir, bawaan 30.")),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		days := req.GetInt("days", 30)
		if days < 1 || days > 365 {
			days = 30
		}
		rows, err := a.Store.AIUsageSummary(ctx, time.Now().AddDate(0, 0, -days))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(map[string]any{"days": days, "rows": rows})
	})
}

// registerInsightActions: tidak untuk token harian.
func registerInsightActions(s *server.MCPServer, a *app.App) {
	argLead := mcp.WithNumber("lead_id", mcp.Required(), mcp.Description("ID leads."))
	s.AddTool(mcp.NewTool("analyze_lead",
		mcp.WithDescription("Analisis satu leads sekarang: intent, tahap, ringkasan, dan ingatan diperbarui dari chat terakhirnya. "+
			"Isi chat dikirim ke penyedia AI utama dan memakai kuotanya. Tidak mengirim pesan apa pun. "+
			"Kalau kontak jelas minta tidak dihubungi lagi, nomornya dicatat STOP sampai dibatalkan pemilik di dashboard."+onlyOnRequest),
		argLead, mcp.WithDestructiveHintAnnotation(false),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := leadID(req)
		if err != nil {
			return errResult(err)
		}
		out, err := a.AnalyzeLead(ctx, id)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(out)
	})
	s.AddTool(mcp.NewTool("save_lead_memory",
		mcp.WithDescription("Ganti ingatan tentang satu leads: ringkasan dan daftar fakta. Baca dulu isinya dengan get_lead_insight, karena isi lama diganti seluruhnya. "+
			"Isi dengan hal yang dinyatakan pemilik atau kontak; jangan menyimpan kata sandi, OTP, atau nomor kartu."+onlyOnRequest),
		argLead,
		mcp.WithString("summary", mcp.Required(), mcp.Description("Ringkasan, maksimal 600 karakter. Kosong = hapus.")),
		mcp.WithArray("facts", mcp.Required(), mcp.Description("Daftar fakta, masing-masing satu kalimat, maksimal 15. [] = hapus."), mcp.WithStringItems()),
		mcp.WithDestructiveHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := leadID(req)
		if err != nil {
			return errResult(err)
		}
		summary, err := req.RequireString("summary")
		if err != nil {
			return errResult(errors.New("summary wajib diisi"))
		}
		texts, err := req.RequireStringSlice("facts")
		if err != nil {
			return errResult(errors.New("facts wajib berupa daftar teks"))
		}
		// Jenis fakta lama dipertahankan kalau teksnya tidak berubah.
		kinds := map[string]string{}
		if old, err := a.Store.GetInsight(ctx, id); err == nil {
			for _, f := range old.Facts {
				kinds[f.Text] = f.Kind
			}
		}
		facts := []store.Fact{}
		for _, t := range texts {
			facts = append(facts, store.Fact{Kind: kinds[strings.TrimSpace(t)], Text: t})
		}
		if err := a.SaveMemory(ctx, id, summary, facts); err != nil {
			return errResult(err)
		}
		return mcp.NewToolResultText("Ingatan tersimpan."), nil
	})
	s.AddTool(mcp.NewTool("resolve_handover",
		mcp.WithDescription("Tandai leads sudah ditangani orang, supaya hilang dari daftar yang perlu ditangani. Tidak mengirim pesan."+onlyOnRequest),
		argLead, mcp.WithDestructiveHintAnnotation(false),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := leadID(req)
		if err != nil {
			return errResult(err)
		}
		if _, err := a.Store.GetLead(ctx, id); err != nil {
			return errResult(err)
		}
		if err := a.Store.CloseHandover(ctx, id); err != nil {
			return errResult(err)
		}
		return mcp.NewToolResultText("Ditandai sudah ditangani."), nil
	})
}

// registerAudit: hanya server admin.
func registerAudit(s *server.MCPServer, a *app.App) {
	s.AddTool(mcp.NewTool("audit_log",
		mcp.WithDescription("Siapa mengubah apa: dari dashboard, MCP, ChatGPT, atau sistem. Terbaru dulu, 100 per panggilan."),
		mcp.WithNumber("before", mcp.Description("ID terakhir dari halaman sebelumnya, untuk melanjutkan.")),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		list, err := a.Store.AuditLog(ctx, int64(max(req.GetInt("before", 0), 0)), 100)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(map[string]any{"entries": list})
	})
}
