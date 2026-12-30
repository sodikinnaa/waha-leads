package mcptools

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

const maxReplyList = 20

// Isian yang tidak dikirim berarti tidak diubah, jadi tidak boleh jadi 0 atau
// false diam-diam. Jenis yang salah ditolak.
func optArg[T any](req mcp.CallToolRequest, name, kind string) (*T, error) {
	v, ok := req.GetArguments()[name]
	if !ok || v == nil {
		return nil, nil
	}
	t, ok := v.(T)
	if !ok {
		return nil, fmt.Errorf("%s harus berupa %s", name, kind)
	}
	return &t, nil
}

func optInt(req mcp.CallToolRequest, name string) (*int, error) {
	f, err := optArg[float64](req, name, "angka")
	if err != nil || f == nil {
		return nil, err
	}
	if *f != math.Trunc(*f) || math.Abs(*f) > 1e9 {
		return nil, fmt.Errorf("%s harus berupa bilangan bulat", name)
	}
	n := int(*f)
	return &n, nil
}

func clip[T any](list []T, n int) []T { return list[:min(len(list), n)] }

func findPersona(ctx context.Context, a *app.App, name string) (int64, error) {
	p, err := a.Store.PersonaByName(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		return 0, fmt.Errorf("persona %q tidak ada; lihat list_personas", strings.TrimSpace(name))
	}
	if err != nil {
		return 0, err
	}
	return p.ID, nil
}

// registerAutoReply: melihat auto balas. Tidak mengubah apa pun.
func registerAutoReply(s *server.MCPServer, a *app.App) {
	s.AddTool(mcp.NewTool("auto_reply_status",
		mcp.WithDescription("Status auto balas (AI menjawab pesan pelanggan yang baru masuk; berbeda dari auto follow up): menyala atau tidak, pengaturan tiap nomor WhatsApp, "+
			"draft yang menunggu ditinjau (open), pesan yang perlu dijawab CS beserta alasannya (needs_human), kontak dan nomor yang dijeda (paused), dan pemakaian AI hari ini. "+
			"mode draft = ditinjau dulu, otomatis = langsung terkirim. audience leads = hanya leads, semua = siapa pun yang chat. "+
			"health = keadaan umum dan tiap nomor, AI dan modelnya, serta waktu webhook dan balasan terakhir."+stateHelp),
		mcp.WithString("server", mcp.Description("Hanya nomor di server ini.")),
		mcp.WithString("session", mcp.Description("Hanya nomor (sesi) ini. Kosong = semua.")),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		st, err := a.ReplyStatus(ctx)
		if err != nil {
			return errResult(err)
		}
		acc := accountArg(req)
		health, err := a.ReplyHealth(ctx, st, acc)
		if err != nil {
			return errResult(err)
		}
		out := func(server, session string) bool {
			return acc.Server != "" && server != acc.Server || acc.Session != "" && session != acc.Session
		}
		reply := func(r store.Reply) bool { return out(r.Server, r.Session) }
		st.Numbers = slices.DeleteFunc(st.Numbers, func(n app.ReplyNumberStatus) bool { return out(n.Server, n.Session) })
		st.Open, st.NeedsHuman = slices.DeleteFunc(st.Open, reply), slices.DeleteFunc(st.NeedsHuman, reply)
		st.Paused = slices.DeleteFunc(st.Paused, func(p store.ReplyPause) bool { return out(p.Server, p.Session) })
		return structured(map[string]any{"health": health, "config": st.Config, "numbers": st.Numbers, "ai_today": st.AIToday,
			"open_total": len(st.Open), "open": clip(st.Open, maxReplyList),
			"needs_human_total": len(st.NeedsHuman), "needs_human": clip(st.NeedsHuman, maxReplyList),
			"paused_total": len(st.Paused), "paused": clip(st.Paused, 50)})
	})

	s.AddTool(mcp.NewTool("auto_reply_history",
		mcp.WithDescription("Riwayat auto balas, terbaru dulu: pesan yang dijawab, isi balasan, hasilnya (sent terkirim, handover diserahkan ke CS, discarded tidak dibalas, "+
			"uncertain tidak pasti) dengan alasannya, tahapannya (trace: webhook_received, lead_resolved, eligibility_checked, human_pause_checked, persona_loaded, ai_generated, response_validated, message_sent; "+
			"hasil ok, skip, atau fail beserta sebabnya), serta token, biaya USD, latency AI, dan error. cost_usd null = harga token belum diisi di dashboard."),
		mcp.WithNumber("lead_id", mcp.Description("Hanya satu leads.")),
		mcp.WithString("server", mcp.Description("Hanya nomor di server ini.")),
		mcp.WithString("session", mcp.Description("Hanya nomor (sesi) ini.")),
		mcp.WithNumber("before", mcp.Description("ID terakhir dari halaman sebelumnya, untuk melanjutkan.")),
		mcp.WithNumber("limit", mcp.Description("Jumlah maksimal, bawaan 20, paling banyak 100.")),
		mcp.WithReadOnlyHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		limit := req.GetInt("limit", 20)
		if limit < 1 || limit > 100 {
			limit = 20
		}
		acc := accountArg(req)
		list, err := a.ReplyHistory(ctx, store.ReplyFilter{Server: acc.Server, Session: acc.Session,
			LeadID: int64(max(req.GetInt("lead_id", 0), 0)), Before: int64(max(req.GetInt("before", 0), 0))}, limit)
		if err != nil {
			return errResult(err)
		}
		return structured(map[string]any{"entries": list})
	})
}

const replyConfirm = " Kalau perubahannya membuat pesan terkirim tanpa ditinjau, panggilan pertama BELUM mengubah apa pun: hasilnya daftar yang akan terjadi dan confirm_code. " +
	"Tunjukkan ke pemilik, dan hanya setelah pemilik setuju panggil lagi dengan parameter yang persis sama plus confirm_code (berlaku 10 menit, sekali pakai)."

// registerAutoReplyActions: mengubah auto balas. Tidak untuk token harian.
func registerAutoReplyActions(s *server.MCPServer, a *app.App) {
	optNumber := mcp.WithString("session", mcp.Description("Nama sesi (nomor WhatsApp) dari auto_reply_status."))
	code := mcp.WithString("confirm_code", mcp.Description("Kode dari panggilan pertama, hanya setelah pemilik setuju."))
	apply := func(ctx context.Context, req mcp.CallToolRequest, ch app.ReplyChange) (*mcp.CallToolResult, error) {
		dry, err := dryRun(req)
		if err != nil {
			return errResult(err)
		}
		res, err := a.ConfigureReplyWithCode(ctx, ch, strings.TrimSpace(req.GetString("confirm_code", "")), dry)
		if err != nil {
			return errResult(err)
		}
		if !res.Applied {
			return structured(res)
		}
		st, err := a.ReplyStatus(ctx)
		if err != nil {
			return errResult(fmt.Errorf("perubahan tersimpan, tapi statusnya tidak terbaca: %w", err))
		}
		return structured(map[string]any{"diterapkan": true, "config": st.Config, "numbers": st.Numbers})
	}

	s.AddTool(mcp.NewTool("configure_auto_reply",
		mcp.WithDescription("Ubah pengaturan auto balas. Dengan session: pengaturan nomor itu (persona, mode, audience, jeda, jam). Tanpa session: pengaturan umum. "+
			"Hanya yang diisi yang berubah. Menyalakan atau mematikan lewat toggle_auto_reply."+replyConfirm+onlyOnRequest),
		optServer, optNumber,
		mcp.WithString("persona", mcp.Description("Nama persona dari list_personas untuk nomor ini.")),
		mcp.WithString("mode", mcp.Enum("draft", "otomatis"), mcp.Description("draft = ditinjau dulu di dashboard (bawaan); otomatis = AI langsung mengirim.")),
		mcp.WithString("audience", mcp.Enum(store.AudienceLeads, store.AudienceAll), mcp.Description("leads (bawaan) = leads impor atau berstatus minat/deal. semua = siapa pun yang chat, "+
			"TERMASUK chat pribadi keluarga dan teman di nomor yang sama; isi chatnya dikirim ke penyedia AI. Peringatkan pemilik dulu.")),
		mcp.WithNumber("delay_seconds", mcp.Description("Tunggu sekian detik setelah pesan terakhir, supaya pesan beruntun dijawab sekali. 5-600, bawaan 20.")),
		mcp.WithNumber("max_wait_seconds", mcp.Description("Paling lama menunggu sejak pesan pertama walau pesannya terus berdatangan. Bawaan 90, maksimal 1800.")),
		mcp.WithNumber("start_hour", mcp.Description("Jam mulai aktif WIB, 0-23. Bawaan 0.")),
		mcp.WithNumber("end_hour", mcp.Description("Jam selesai aktif WIB, 1-24. Bawaan 24. Di luar jam ini pesannya diserahkan ke CS.")),
		mcp.WithNumber("human_pause_minutes", mcp.Description("Umum: lama auto balas diam untuk satu kontak setelah CS membalas sendiri. Bawaan 720 (12 jam).")),
		mcp.WithNumber("max_per_hour", mcp.Description("Umum: batas balasan otomatis per kontak per jam, pencegah bot saling membalas. Bawaan 10.")),
		mcp.WithNumber("max_per_day", mcp.Description("Umum: batas balasan otomatis per kontak per 24 jam. Bawaan 30.")),
		mcp.WithNumber("ai_per_day", mcp.Description("Umum: batas permintaan AI per hari untuk semua nomor. Bawaan 300.")),
		mcp.WithBoolean("test_mode", mcp.Description("Umum: mode testing. true = hanya nomor di test_phones yang dibalas, juga kalau bukan leads; kontak lain dilewati. STOP, jeda, dan semua batas tetap berlaku.")),
		mcp.WithArray("test_phones", mcp.Description("Umum: seluruh daftar nomor testing (menggantikan yang lama), maksimal 20. Hanya nomor yang disebut pemilik."), mcp.WithStringItems()),
		optDryRun, code, mcp.WithDestructiveHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var ch app.ReplyChange
		n := app.ReplyNumberChange{Server: req.GetString("server", ""), Session: strings.TrimSpace(req.GetString("session", ""))}
		general, number := 0, 0
		for _, f := range []struct {
			name  string
			dst   **int
			count *int
		}{{"human_pause_minutes", &ch.HumanPauseMinutes, &general}, {"max_per_hour", &ch.MaxPerHour, &general}, {"max_per_day", &ch.MaxPerDay, &general}, {"ai_per_day", &ch.AIPerDay, &general},
			{"delay_seconds", &n.Delay, &number}, {"max_wait_seconds", &n.MaxWait, &number}, {"start_hour", &n.StartHour, &number}, {"end_hour", &n.EndHour, &number}} {
			v, err := optInt(req, f.name)
			if err != nil {
				return errResult(err)
			}
			if *f.dst = v; v != nil {
				*f.count++
			}
		}
		test, err := optArg[bool](req, "test_mode", "true atau false")
		if err != nil {
			return errResult(err)
		}
		phones, err := optArg[[]any](req, "test_phones", "daftar nomor")
		if err != nil {
			return errResult(err)
		}
		if ch.TestMode = test; test != nil {
			general++
		}
		if phones != nil {
			list := []string{}
			for _, p := range *phones {
				s, ok := p.(string)
				if !ok {
					return errResult(errors.New("test_phones harus berupa daftar teks, mis. [\"628123456789\"]"))
				}
				list = append(list, s)
			}
			ch.TestPhones = &list
			general++
		}
		if v := strings.TrimSpace(req.GetString("persona", "")); v != "" {
			id, err := findPersona(ctx, a, v)
			if err != nil {
				return errResult(err)
			}
			n.PersonaID = &id
			number++
		}
		if v := req.GetString("mode", ""); v != "" {
			if v != "draft" && v != "otomatis" {
				return errResult(errors.New("mode: draft atau otomatis"))
			}
			auto := v == "otomatis"
			n.Auto = &auto
			number++
		}
		if v := req.GetString("audience", ""); v != "" {
			n.Audience = &v
			number++
		}
		switch {
		case general+number == 0:
			return errResult(errors.New("tidak ada pengaturan yang diubah"))
		case number > 0 && n.Session == "":
			return errResult(errors.New("sebutkan session untuk mengubah pengaturan nomor; lihat auto_reply_status"))
		case number > 0:
			ch.Number = &n
		}
		return apply(ctx, req, ch)
	})

	s.AddTool(mcp.NewTool("toggle_auto_reply",
		mcp.WithDescription("Nyalakan atau matikan auto balas. Tanpa session: saklar umum untuk semua nomor. Dengan session: satu nomor. Pesan hanya dibalas kalau keduanya menyala. "+
			"Mematikan berlaku seketika; yang belum terkirim diserahkan ke CS."+replyConfirm+onlyOnRequest),
		mcp.WithBoolean("enabled", mcp.Required(), mcp.Description("true = nyalakan, false = matikan.")),
		optServer, optNumber, optDryRun, code, mcp.WithDestructiveHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		on, err := optArg[bool](req, "enabled", "true atau false")
		if err == nil && on == nil {
			err = errors.New("enabled wajib diisi: true atau false")
		}
		if err != nil {
			return errResult(err)
		}
		if session := strings.TrimSpace(req.GetString("session", "")); session != "" {
			return apply(ctx, req, app.ReplyChange{Number: &app.ReplyNumberChange{Server: req.GetString("server", ""), Session: session, Enabled: on}})
		}
		if strings.TrimSpace(req.GetString("server", "")) != "" {
			return errResult(errors.New("sebutkan session juga, atau kosongkan server untuk saklar umum"))
		}
		return apply(ctx, req, app.ReplyChange{Enabled: on})
	})

	s.AddTool(mcp.NewTool("test_auto_reply",
		mcp.WithDescription("Simulasi: apa yang terjadi kalau pelanggan mengirim pesan ini. Hasil: result (kirim, draft, serahkan_ke_cs, tidak_dibalas), isi balasan, alasannya, "+
			"dan blockers = penghalang saat ini (mati, dijeda, di luar jam, bukan leads, STOP). Tidak mengirim dan tidak menyimpan pesan apa pun, tapi memakai kuota penyedia AI."),
		mcp.WithString("message", mcp.Required(), mcp.Description("Contoh pesan dari pelanggan.")),
		optServer, mcp.WithString("session", mcp.Description("Nomor yang menerima pesannya. Kosong = nomor pemegang leads, atau satu-satunya nomor yang diatur.")),
		mcp.WithString("persona", mcp.Description("Coba dengan persona lain dari list_personas. Kosong = persona nomor itu.")),
		mcp.WithNumber("lead_id", mcp.Description("Pakai riwayat chat leads ini. Kosong = kontak baru.")),
		mcp.WithDestructiveHintAnnotation(false),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		in := app.ReplyTestInput{Message: req.GetString("message", ""), Server: req.GetString("server", ""), Session: req.GetString("session", ""), LeadID: int64(max(req.GetInt("lead_id", 0), 0))}
		if v := strings.TrimSpace(req.GetString("persona", "")); v != "" {
			id, err := findPersona(ctx, a, v)
			if err != nil {
				return errResult(err)
			}
			in.PersonaID = id
		}
		out, err := a.TestReply(ctx, in)
		if err != nil {
			return errResult(err)
		}
		return structured(out)
	})

	s.AddTool(mcp.NewTool("pause_auto_reply",
		mcp.WithDescription("Jeda auto balas untuk satu kontak (lead_id atau phone) atau satu nomor WhatsApp (session saja), atau lanjutkan lagi dengan resume=true. "+
			"Berlaku seketika; yang belum terkirim diserahkan ke CS. Melanjutkan kontak juga mengakhiri jeda karena CS membalas sendiri. Tidak mengirim pesan."+onlyOnRequest),
		mcp.WithNumber("lead_id", mcp.Description("ID leads.")),
		mcp.WithString("phone", mcp.Description("Nomor kontak, kalau lead_id tidak diketahui.")),
		optServer, mcp.WithString("session", mcp.Description("Nomor WhatsApp kita. Kosong = nomor yang memegang leads itu. Tanpa lead_id dan phone: seluruh nomor ini.")),
		mcp.WithNumber("minutes", mcp.Description("Lama jeda dalam menit. Kosong atau 0 = sampai dilanjutkan.")),
		mcp.WithBoolean("resume", mcp.Description("true = lanjutkan auto balas.")),
		mcp.WithDestructiveHintAnnotation(false),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		in := app.ReplyPauseInput{Server: req.GetString("server", ""), Session: req.GetString("session", ""), Phone: req.GetString("phone", "")}
		lead, err := optInt(req, "lead_id")
		if err != nil {
			return errResult(err)
		}
		minutes, err := optInt(req, "minutes")
		if err != nil {
			return errResult(err)
		}
		resume, err := optArg[bool](req, "resume", "true atau false")
		if err != nil {
			return errResult(err)
		}
		if lead != nil {
			if *lead <= 0 {
				return errResult(errors.New("lead_id tidak valid")) // jangan sampai menjeda seluruh nomor
			}
			in.LeadID = int64(*lead)
		}
		if minutes != nil {
			in.Minutes = *minutes
		}
		in.Resume = resume != nil && *resume
		res, err := a.PauseReply(ctx, in)
		if err != nil {
			return errResult(err)
		}
		return structured(res)
	})

	s.AddTool(mcp.NewTool("retry_auto_reply",
		mcp.WithDescription("Coba lagi satu balasan yang gagal, diserahkan ke CS, atau tidak dibalas (reply_id dari auto_reply_history atau auto_reply_status), dua langkah. "+
			"Tanpa confirm_code: AI menulis ulang dan teksnya ditunjukkan, belum dikirim. Setelah pemilik setuju, panggil lagi dengan confirm_code: teks itu persis dikirim, sekali. "+
			"Ditolak kalau hasil kirimnya tidak pasti, kontak sudah STOP, CS mengambil alih, ada pesan yang lebih baru, atau sudah lebih dari 12 jam. "+
			"Dengan lead_id sebagai ganti reply_id: AI menjawab semua pesan leads itu yang belum dijawab, juga yang tidak pernah masuk antrean dan di luar jam aktif, sampai 7 hari ke belakang. "+
			"Draft tetap ditulis untuk sapaan otomatis, menu, dan formulir (lihat classification); can_auto_send, requires_human_review, blocker_reason, dan blocker_source menjelaskan kenapa auto balas tidak mengirimnya sendiri. Kalau ada draft tanpa confirm_code, AI sedang tidak boleh mengirim. AI tidak membuka lampiran (attachments); sampaikan itu, beserta warning, ke pemilik."+onlyOnRequest),
		mcp.WithNumber("reply_id", mcp.Description("ID balasan. Isi salah satu: reply_id atau lead_id.")),
		mcp.WithNumber("lead_id", mcp.Description("ID leads yang pesannya belum dijawab.")), code, mcp.WithDestructiveHintAnnotation(true),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := optInt(req, "reply_id")
		if err != nil {
			return errResult(err)
		}
		lead, err := optLead(req)
		if err == nil && ((id == nil) == (lead == 0) || id != nil && *id <= 0) {
			err = errors.New("isi salah satu: reply_id (lihat auto_reply_history) atau lead_id")
		}
		if err != nil {
			return errResult(err)
		}
		var out *app.RetryPreview
		if code := strings.TrimSpace(req.GetString("confirm_code", "")); lead > 0 {
			out, err = a.AnswerLead(ctx, app.HandlerRef{LeadID: lead}, code, "")
		} else {
			out, err = a.RetryReply(ctx, int64(*id), code, "")
		}
		if err != nil {
			return errResult(err)
		}
		return structured(out)
	})

	s.AddTool(mcp.NewTool("reset_test_context",
		mcp.WithDescription("Mulai ulang percakapan satu nomor testing: AI tidak membaca pesan dan ingatan sebelum ini, dan jeda karena CS membalas berakhir. "+
			"Tidak menghapus riwayat, permintaan berhenti (STOP), atau batas pengiriman, dan tidak mengirim pesan. Hanya untuk nomor di test_phones selama test_mode menyala."+onlyOnRequest),
		mcp.WithString("phone", mcp.Required(), mcp.Description("Nomor testing.")),
		optServer, mcp.WithString("session", mcp.Description("Nomor WhatsApp kita. Kosong = nomor yang memegang kontak itu.")),
		mcp.WithDestructiveHintAnnotation(false),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		out, err := a.ResetTestContext(ctx, req.GetString("server", ""), req.GetString("session", ""), req.GetString("phone", ""))
		if err != nil {
			return errResult(err)
		}
		return structured(out)
	})
}
