package mcptools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/phone"
)

func dayArg(req mcp.CallToolRequest) (string, error) {
	day := strings.TrimSpace(req.GetString("day", ""))
	if day != "" {
		if _, err := time.Parse("2006-01-02", day); err != nil {
			return "", fmt.Errorf("tanggal harus format YYYY-MM-DD")
		}
	}
	return day, nil
}

// Rekap leads: hanya baca. Mengirim rekap ke grup dan pengaturannya hanya dari
// jadwal server dan dashboard.
func registerRecap(s *server.MCPServer, a *app.App) {
	s.AddTool(mcp.NewTool("recap",
		mcp.WithDescription("Rekap leads per nomor WhatsApp (hanya baca, tidak mengirim apa pun): terkirim, gagal, balasan, STOP, total, "+
			"minat/tidak minat, antrian, status auto kirim, dan semua leads terbuka yang perlu di-follow up (urut paling lama menunggu). "+
			"Isi session atau phone untuk rekap satu nomor kita saja."),
		mcp.WithString("session", mcp.Description("Opsional: sesi nomor kita.")),
		mcp.WithString("phone", mcp.Description("Opsional: nomor HP kita, mis. 0831...")),
		mcp.WithString("server", mcp.Description("Opsional: server, kalau nama sesinya dipakai di lebih dari satu server.")),
		mcp.WithString("day", mcp.Description("Tanggal WIB YYYY-MM-DD untuk angka harian, default hari ini. Daftar follow up selalu keadaan sekarang.")),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		day, err := dayArg(req)
		if err != nil {
			return errResult(err)
		}
		r, err := a.Recap(ctx, day)
		if err != nil {
			return errResult(err)
		}
		srv, session := strings.TrimSpace(req.GetString("server", "")), strings.TrimSpace(req.GetString("session", ""))
		num := ""
		if p := strings.TrimSpace(req.GetString("phone", "")); p != "" {
			if num, err = phone.Normalize(p); err != nil {
				return errResult(err)
			}
		}
		if session == "" && num == "" && srv == "" {
			return jsonResult(map[string]any{"recap": r, "text": r.Text()})
		}
		// Satu nomor: baris nomornya dan leads yang dipegangnya.
		match := map[[2]string]bool{}
		numbers := []app.RecapNumber{}
		for _, n := range r.Numbers {
			if (srv == "" || n.Server == srv) && (session == "" || n.Session == session) && (num == "" || n.Phone == num) {
				numbers = append(numbers, n)
				match[[2]string{n.Server, n.Session}] = true
			}
		}
		if len(numbers) == 0 {
			return errResult(fmt.Errorf("nomor tidak ada di rekap; lihat list_accounts"))
		}
		follow := []app.RecapFollowup{}
		for _, f := range r.Followups {
			if match[[2]string{f.Server, f.Session}] {
				follow = append(follow, f)
			}
		}
		return jsonResult(map[string]any{"at": r.At, "day": r.Day, "numbers": numbers, "follow_up": follow, "warnings": r.Warnings})
	})

	s.AddTool(mcp.NewTool("recap_history",
		mcp.WithDescription("Riwayat kiriman rekap ke grup internal (hanya baca): jam, grup tujuan, nomor pengirim, berhasil atau gagal beserta alasannya. Terbaru dulu."),
		mcp.WithString("session", mcp.Description("Opsional: hanya kiriman dari sesi ini.")),
		mcp.WithString("day", mcp.Description("Opsional: tanggal WIB YYYY-MM-DD.")),
		mcp.WithNumber("limit", mcp.Description("Default 20, maksimal 200.")),
		mcp.WithBoolean("isi", mcp.Description("true = sertakan isi pesan yang dikirim.")),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		day, err := dayArg(req)
		if err != nil {
			return errResult(err)
		}
		withText := req.GetBool("isi", false)
		limit := clamp(req.GetInt("limit", 20), 1, 200)
		if withText && limit > 20 {
			limit = 20
		}
		list, err := a.Store.RecapHistory(ctx, strings.TrimSpace(req.GetString("session", "")), day, limit, withText)
		if err != nil {
			return errResult(err)
		}
		return jsonResult(map[string]any{"history": list})
	})
}
