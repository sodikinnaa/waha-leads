package mcptools

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// registerDeleteLeads: server admin dan ChatGPT.
func registerDeleteLeads(s *server.MCPServer, a *app.App, actor string) {
	s.AddTool(mcp.NewTool("delete_leads",
		mcp.WithDescription("Hapus leads permanen, satu atau banyak sekaligus, dua langkah. Pilih dengan lead_ids, filter, atau keduanya (digabung dengan DAN); "+
			"mis. status=belum_dichat dan wa_check=invalid. Langkah 1: panggil TANPA confirm_code; belum ada yang dihapus, hasilnya jumlah dan ID leads yang terdampak, "+
			"yang dilindungi, dan confirm_code. Tunjukkan ke pemilik. Langkah 2: setelah pemilik setuju, panggil lagi dengan parameter yang persis sama plus confirm_code. "+
			"Selalu dilindungi: nomor valid, leads yang punya percakapan, dan kontak STOP. Nomor yang belum dicek hanya ikut kalau wa_check=none; "+
			"lebih baik cek dulu dengan check_numbers. Paling banyak 1000 per sekali hapus."+onlyOnRequest),
		mcp.WithArray("lead_ids", mcp.Description("ID leads, dari list_leads."), mcp.Items(map[string]any{"type": "integer"})),
		mcp.WithString("status", mcp.Enum(store.Statuses...)),
		mcp.WithString("wa_check", mcp.Description("invalid = nomor tidak terdaftar di WhatsApp, none = belum dicek."), mcp.Enum("invalid", "none")),
		mcp.WithString("label", mcp.Description("Label leads (kategori). \"-\" = belum berlabel.")),
		accServer, accSession,
		mcp.WithString("confirm_code", mcp.Description("Langkah 2: kode dari langkah 1, hanya setelah pemilik setuju.")),
		mcp.WithDestructiveHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		ids, err := leadIDs(req)
		if err != nil {
			return errResult(err)
		}
		res, err := a.DeleteLeads(ctx, actor, store.LeadDelete{IDs: ids, Filter: store.LeadFilter{
			Status: req.GetString("status", ""), WACheck: req.GetString("wa_check", ""), Label: req.GetString("label", ""), Account: accountArg(req),
		}}, strings.TrimSpace(req.GetString("confirm_code", "")))
		if err != nil {
			return errResult(err)
		}
		return jsonResult(res)
	})
}

// leadIDs menolak isi yang bukan ID. Diabaikan diam-diam, filternya saja yang
// berlaku dan sasarannya jadi lebih luas dari yang diminta.
func leadIDs(req mcp.CallToolRequest) ([]int64, error) {
	bad := errors.New("lead_ids harus daftar ID leads, mis. [12, 15]")
	v, ok := req.GetArguments()["lead_ids"]
	if !ok || v == nil {
		return nil, nil
	}
	if s, ok := v.(string); ok { // sebagian klien mengirim daftar sebagai teks JSON
		var l []any
		if json.Unmarshal([]byte(s), &l) != nil {
			return nil, bad
		}
		v = l
	}
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, bad
	}
	var out []int64
	for _, x := range list {
		f, ok := x.(float64)
		if !ok || f <= 0 || f != math.Trunc(f) {
			return nil, bad
		}
		out = append(out, int64(f))
	}
	return out, nil
}
