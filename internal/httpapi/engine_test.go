package httpapi

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

const ujiA = "Halo Kak {nama}, kami dari bimbel. Boleh kami bantu info les untuk putra-putrinya?"

// kirimDashboard dan kirimMCP: dua jalan mengirim pesan yang memakai konfirmasi.
func (re *replyEnv) kirimDashboard(t *testing.T, text string) {
	t.Helper()
	var p app.SendPreview
	if c := re.call("POST", "/api/messages/prepare", map[string]any{"to": re.lead.Phone, "session": "nomor1", "text": text}, &p); c != 200 {
		t.Fatalf("siapkan: %d", c)
	}
	if c := re.call("POST", "/api/messages/confirm", map[string]any{"confirm_code": p.ConfirmCode}, nil); c != 200 {
		t.Fatalf("kirim: %d", c)
	}
}

func (re *replyEnv) kirimMCP(t *testing.T, text string) {
	t.Helper()
	_, r := re.callTool(t, "/mcp/admin", "token-admin", "send_message", map[string]any{"lead_id": re.lead.ID, "text": text})
	var out struct{ Preview app.SendPreview }
	s, _ := resultText(t, r)
	json.Unmarshal([]byte(s), &out)
	_, r = re.callTool(t, "/mcp/admin", "token-admin", "send_message", map[string]any{"confirm_code": out.Preview.ConfirmCode})
	if s, isErr := resultText(t, r); isErr {
		t.Fatal(s)
	}
}

func (re *replyEnv) lid(resolved bool) {
	re.waha.mu.Lock()
	defer re.waha.mu.Unlock()
	if re.waha.lidPN == nil {
		re.waha.lidPN = map[string]string{}
	}
	delete(re.waha.lidPN, "777@lid")
	if resolved {
		re.waha.lidPN["777@lid"] = re.lead.Phone + "@c.us"
	}
}

func (re *replyEnv) template(t *testing.T) string {
	t.Helper()
	if _, err := re.app.Store.SaveTemplate(context.Background(), store.Template{Name: "UJI A", Body: ujiA}); err != nil {
		t.Fatal(err)
	}
	return app.RenderTemplate(ujiA, re.lead)
}

// Kasus lead 7: template terkirim lewat dashboard atau MCP, pelanggan membalas,
// AI harus menjawab. Juga kalau balasannya datang lewat @lid.
func TestTemplateTidakDianggapCS(t *testing.T) {
	for name, c := range map[string]struct{ mcp, lid bool }{"dashboard": {}, "mcp": {mcp: true}, "dashboard lid": {lid: true}, "mcp lid": {mcp: true, lid: true}} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			text := re.template(t)
			if c.mcp {
				re.kirimMCP(t, text)
			} else {
				re.kirimDashboard(t, text)
			}
			re.now = re.now.Add(5 * time.Minute)
			if c.lid {
				re.lid(false)
				re.hook(t, "false_777@lid_Q", "777@lid", "", "Halo kak, ada les untuk kelas 2 SD?", nil)
				re.lid(true)
			} else {
				re.in(t, "Q", "Halo kak, ada les untuk kelas 2 SD?")
			}
			re.tick(30 * time.Second)
			re.tick(30 * time.Second)
			got := re.wantSent(t, 2)
			if got[1]["text"] != "Baik Bu, kami bantu ya." {
				t.Fatalf("%v", got[1])
			}
		})
	}
}

// Persis catatan lead 7: template terkirim SEBELUM auto balas dinyalakan, lalu
// pelanggan membalas lewat @lid.
func TestTemplateSebelumDinyalakan(t *testing.T) {
	re := setupReply(t, true)
	text := re.template(t)
	re.put(t, 200, map[string]any{"enabled": false})
	re.kirimDashboard(t, text)
	re.put(t, 200, map[string]any{"enabled": true, "confirm_auto": true})
	re.now = re.now.Add(5 * time.Minute)
	re.lid(false)
	re.hook(t, "false_777@lid_Q", "777@lid", "", "Halo kak, ada les untuk kelas 2 SD?", nil)
	re.lid(true)
	re.tick(30 * time.Second)
	re.tick(30 * time.Second)
	re.wantSent(t, 2)
}

func (re *replyEnv) lead1(t *testing.T) *app.LeadReplyState {
	t.Helper()
	l, err := re.app.Store.GetLead(context.Background(), re.lead.ID)
	if err != nil {
		t.Fatal(err)
	}
	st, err := re.app.LeadAIStatus(context.Background(), l)
	if err != nil {
		t.Fatal(err)
	}
	return st.AutoReply
}

func (re *replyEnv) mcp(t *testing.T, name string, args map[string]any, out any) (string, bool) {
	t.Helper()
	_, r := re.callTool(t, "/mcp/admin", "token-admin", name, args)
	s, isErr := resultText(t, r)
	if !isErr && out != nil {
		if err := json.Unmarshal([]byte(s), out); err != nil {
			t.Fatal(err)
		}
	}
	return s, isErr
}

func (re *replyEnv) sources(t *testing.T) []string {
	t.Helper()
	msgs, err := re.app.Store.LeadMessages(context.Background(), re.lead.ID, 30)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, m := range msgs {
		if m.FromMe {
			out = append(out, m.Source)
		}
	}
	return out[1:] // yang pertama pesan awal dari setup
}

// Siapa yang menulis pesan keluar menentukan apa yang terjadi pada balasan
// berikutnya: dijawab, ditinjau, atau diam.
func TestAsalPesanKeluar(t *testing.T) {
	c := "6281234567890@c.us"
	for name, tc := range map[string]struct {
		source string
		send   func(t *testing.T, re *replyEnv)
		want   string // jawab, tinjau, diam
	}{
		"CS dari dashboard": {store.SourceManualCS, func(t *testing.T, re *replyEnv) { re.kirimDashboard(t, "Halo Bu, saya Sari") }, "diam"},
		"CS lewat ChatGPT":  {store.SourceManualCS, func(t *testing.T, re *replyEnv) { re.kirimMCP(t, "Halo Bu, saya Sari") }, "diam"},
		"CS dari HP":        {store.SourceExternal, func(t *testing.T, re *replyEnv) { re.out(t, "HP", "Halo Bu, saya Sari") }, "diam"},
		"CS dari HP lewat lid": {store.SourceExternal, func(t *testing.T, re *replyEnv) {
			re.hook(t, "true_777@lid_HP", "", "777@lid", "Halo Bu, saya Sari", map[string]any{"source": "app"})
			re.lid(true)
			re.hook(t, "false_777@lid_X", "777@lid", "", "", nil) // memicu pencarian nomornya
		}, "diam"},
		"template dengan nama diubah": {store.SourceTemplate, func(t *testing.T, re *replyEnv) {
			re.kirimDashboard(t, "Halo Kak Rina, kami dari bimbel. Boleh kami bantu info les untuk putra-putrinya?")
		}, "jawab"},
		"template dari sistem lain": {store.SourceTemplate, func(t *testing.T, re *replyEnv) {
			re.hook(t, "true_"+c+"_API", "", c, app.RenderTemplate(ujiA, re.lead), map[string]any{"source": "api"})
		}, "jawab"},
		"template, webhook datang lebih dulu": {store.SourceTemplate, func(t *testing.T, re *replyEnv) {
			text := app.RenderTemplate(ujiA, re.lead)
			re.duringSend(func() { re.hook(t, "true_"+c+"_sent-1", "", c, text, map[string]any{"source": "app"}) })
			re.kirimDashboard(t, text)
			re.duringSend(func() {})
		}, "jawab"},
		"CS dashboard, webhook datang lebih dulu": {store.SourceManualCS, func(t *testing.T, re *replyEnv) {
			re.duringSend(func() { re.hook(t, "true_"+c+"_sent-1", "", c, "Halo Bu, saya Sari", nil) })
			re.kirimDashboard(t, "Halo Bu, saya Sari")
			re.duringSend(func() {})
		}, "diam"},
		"tidak diketahui": {store.SourceUnknown, func(t *testing.T, re *replyEnv) {
			re.hook(t, "true_"+c+"_API", "", c, "Pesan dari sistem lain", map[string]any{"source": "api"})
		}, "tinjau"},
		"hanya ada di riwayat WAHA": {store.SourceUnknown, func(t *testing.T, re *replyEnv) {
			// Riwayat WAHA mengisi "app" untuk semua pesan, jadi bukan bukti.
			re.waha.history = map[string][]map[string]any{c: {{"id": "true_" + c + "_LEWAT", "timestamp": re.now.Unix(), "to": c, "fromMe": true, "source": "app", "body": "saya bantu ya"}}}
		}, "tinjau"},
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			re.template(t)
			tc.send(t, re)
			before := len(re.kiriman())
			re.now = re.now.Add(5 * time.Minute)
			re.in(t, "Q", "Halo kak, ada les untuk kelas 2 SD?")
			re.tick(30 * time.Second)
			re.tick(30 * time.Second)
			if s := re.sources(t); len(s) == 0 || s[0] != tc.source {
				t.Fatalf("asal %v, harusnya %s", s, tc.source)
			}
			sent := len(re.kiriman()) - before
			switch tc.want {
			case "jawab":
				if sent != 1 || re.asked() != 1 || len(re.state(t).Paused) != 0 {
					t.Fatalf("harus dijawab: %d %+v", sent, re.lead1(t))
				}
			case "diam":
				if sent != 0 || re.asked() != 0 || !re.lead1(t).Paused {
					t.Fatalf("harus diam: %d %+v", sent, re.lead1(t))
				}
			case "tinjau":
				st := re.state(t)
				if sent != 0 || len(st.Paused) != 0 || len(st.Open) != 1 || st.Open[0].Status != store.ReplyReview || st.Open[0].Reason != store.ReplyUnknown || st.Open[0].Body == "" {
					t.Fatalf("harus ditinjau: %d %+v", sent, st)
				}
			}
			if tc.want == "jawab" {
				return
			}
			// Dilanjutkan untuk kontak ini: AI membalas lagi.
			if s, isErr := re.mcp(t, "pause_auto_reply", map[string]any{"lead_id": re.lead.ID, "resume": true}, nil); isErr {
				t.Fatal(s)
			}
			re.now = re.now.Add(time.Minute)
			re.in(t, "R", "Masih ada?")
			re.tick(30 * time.Second)
			re.tick(30 * time.Second)
			if n := len(re.kiriman()) - before; n != 1 {
				t.Fatalf("setelah dilanjutkan terkirim %d: %+v", n, re.lead1(t))
			}
		})
	}
}

// Pesan yang asalnya tidak diketahui muncul selagi AI menulis, dan setelah
// balasannya siap: tetap tidak dikirim otomatis.
func TestAsalTidakDiketahuiDiTengahJalan(t *testing.T) {
	c := "6281234567890@c.us"
	unknown := func(t *testing.T, re *replyEnv) {
		re.hook(t, "true_"+c+"_API", "", c, "Pesan dari sistem lain", map[string]any{"source": "api"})
	}
	for name, run := range map[string]func(t *testing.T, re *replyEnv){
		"saat AI menulis": func(t *testing.T, re *replyEnv) { re.ai.during = func() { unknown(t, re) } },
		"sebelum kirim": func(t *testing.T, re *replyEnv) {
			n := 0
			re.waha.onCall = func(what string) {
				if what == "messages" {
					if n++; n == 2 { // pembacaan riwayat tepat sebelum kirim
						unknown(t, re)
					}
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			run(t, re)
			re.in(t, "A", "halo")
			re.tick(30 * time.Second)
			re.tick(time.Second)
			re.wantSent(t, 0)
			if st := re.state(t); len(st.Open) != 1 || st.Open[0].Status != store.ReplyReview {
				t.Fatalf("%+v", st.Open)
			}
		})
	}
}

func TestTemplateLaluStopDanDobel(t *testing.T) {
	re := setupReply(t, true)
	re.kirimDashboard(t, re.template(t))
	re.now = re.now.Add(time.Minute)
	for range 3 { // webhook berulang, juga setelah dibalas
		re.in(t, "Q", "Halo kak, ada les?")
		re.tick(30 * time.Second)
	}
	re.wantSent(t, 2)
	re.in(t, "S", "STOP")
	re.in(t, "T", "ada promo?")
	re.tick(30 * time.Second)
	re.wantSent(t, 2)
	if st := re.lead1(t); st.WouldReply || st.LastSkip == nil || st.LastSkip.Reason != store.ReplyBlocks["stop"] {
		t.Fatalf("%+v", st)
	}
}

func TestModeTesting(t *testing.T) {
	re := setupReply(t, true)
	other := "6285555555555"
	re.chat(t, "6284444444444", "Leads lain")
	re.now = re.now.Add(24 * time.Hour)
	say := func(id, num, body string) {
		t.Helper()
		re.hook(t, "false_"+num+"@c.us_"+id, num+"@c.us", "", body, nil)
		re.tick(30 * time.Second)
	}
	var p app.ReplyPreview
	args := map[string]any{"test_mode": true, "test_phones": []string{"0855-5555-5555"}}
	if s, isErr := re.mcp(t, "configure_auto_reply", args, &p); isErr || p.ConfirmCode == "" {
		t.Fatalf("menambah nomor testing harus disetujui: %s", s)
	}
	args["confirm_code"] = p.ConfirmCode
	if s, isErr := re.mcp(t, "configure_auto_reply", args, nil); isErr || !re.state(t).Config.TestMode || re.state(t).Config.TestPhones[0] != other {
		t.Fatalf("%s", s)
	}
	// Leads biasa dilewati tanpa menyentuh AI, nomor testing dibalas walau bukan leads.
	say("A", re.lead.Phone, "halo")
	if re.asked() != 0 || re.lead1(t).LastSkip == nil || re.lead1(t).LastSkip.Reason != store.ReplyBlocks["mode_tes"] || re.lead1(t).WouldReply {
		t.Fatalf("leads biasa: %+v", re.lead1(t))
	}
	say("B", other, "halo, mau coba")
	if got := re.wantSent(t, 1); got[0]["chatId"] != other+"@c.us" {
		t.Fatalf("%v", got)
	}
	// Nomor tersembunyi yang ternyata bukan nomor testing: isinya tidak disimpan.
	re.hook(t, "false_777@lid_L", "777@lid", "", "rahasia pelanggan", nil)
	re.lid(true)
	re.tick(30 * time.Second)
	if s, _ := re.mcp(t, "auto_reply_history", nil, nil); re.asked() != 1 || strings.Contains(s, "rahasia pelanggan") {
		t.Fatalf("lid bukan testing: %s", s)
	}
	// Batas dan STOP tetap berlaku di nomor testing.
	re.put(t, 200, map[string]any{"max_per_hour": 1})
	say("C", other, "lagi")
	re.wantSent(t, 1)
	re.app.PauseReply(context.Background(), app.ReplyPauseInput{Server: "vps1", Session: "nomor1", Phone: other, Resume: true})
	re.put(t, 200, map[string]any{"max_per_hour": 10})
	say("D", other, "STOP")
	say("E", other, "halo")
	re.wantSent(t, 1)
	// Kembali ke semua leads harus disetujui.
	re.put(t, 409, map[string]any{"test_mode": false})
	re.put(t, 409, map[string]any{"test_phones": []string{other, "6286666666666"}})
	re.put(t, 200, map[string]any{"test_phones": []string{}})
	re.put(t, 400, map[string]any{"test_phones": []string{"abc"}})
	re.put(t, 200, map[string]any{"test_mode": false, "confirm_auto": true})
	say("F", re.lead.Phone, "halo lagi")
	re.wantSent(t, 2)
}

func TestResetKonteksTesting(t *testing.T) {
	re := setupReply(t, true)
	ctx := context.Background()
	reset := func() (string, bool) {
		return re.mcp(t, "reset_test_context", map[string]any{"phone": re.lead.Phone}, nil)
	}
	if s, isErr := reset(); !isErr {
		t.Fatalf("di luar mode testing harus ditolak: %s", s)
	}
	re.put(t, 200, map[string]any{"test_mode": true, "test_phones": []string{re.lead.Phone}, "confirm_auto": true})
	if err := re.app.SaveMemory(ctx, re.lead.ID, "ingatan lama sekali", nil); err != nil {
		t.Fatal(err)
	}
	re.in(t, "A", "pertanyaan lama")
	re.tick(30 * time.Second)
	re.wantSent(t, 1)
	re.now = re.now.Add(time.Minute)
	re.out(t, "CS", "saya ambil alih")
	if !re.lead1(t).Paused {
		t.Fatal("harus dijeda")
	}
	re.now = re.now.Add(time.Minute)
	if s, isErr := reset(); isErr {
		t.Fatal(s)
	}
	re.in(t, "B", "pertanyaan baru") // detik yang sama dengan reset
	re.tick(30 * time.Second)
	re.wantSent(t, 2)
	ask := re.ai.asked[len(re.ai.asked)-1]
	if strings.Contains(ask, "pertanyaan lama") || strings.Contains(ask, "saya ambil alih") || strings.Contains(ask, "ingatan lama") || !strings.Contains(ask, "pertanyaan baru") {
		t.Fatalf("konteks lama terbawa: %s", ask)
	}
	msgs, _ := re.app.Store.LeadMessages(ctx, re.lead.ID, 30)
	n, _ := re.app.Store.CountAutoReplies(ctx, "vps1", "nomor1", re.lead.Phone, re.now.Add(-time.Hour))
	if len(msgs) < 6 || n != 2 {
		t.Fatalf("riwayat %d, hitungan batas %d", len(msgs), n)
	}
	// Jeda manual dan STOP tidak ikut hilang.
	re.mcp(t, "pause_auto_reply", map[string]any{"lead_id": re.lead.ID}, nil)
	if s, isErr := reset(); isErr || !strings.Contains(s, "still_paused") || !re.lead1(t).Paused {
		t.Fatalf("jeda manual: %s", s)
	}
	re.in(t, "S", "STOP")
	if s, _ := reset(); !strings.Contains(s, `"opted_out": true`) {
		t.Fatalf("STOP: %s", s)
	}
	// Keluar dari mode testing: konteks lengkap kembali.
	re.put(t, 200, map[string]any{"test_mode": false, "confirm_auto": true})
	if re.lead1(t).ContextSince != "" {
		t.Error("konteks testing harus berakhir")
	}
}

func TestCobaLagi(t *testing.T) {
	setup := func(t *testing.T) (*replyEnv, int64) {
		re := setupReply(t, true)
		re.ai.mu.Lock()
		re.ai.status = 500
		re.ai.mu.Unlock()
		re.in(t, "A", "Ada les kelas 2 SD?")
		re.tick(30 * time.Second)
		re.ai.mu.Lock()
		re.ai.status = 0
		re.ai.mu.Unlock()
		h := re.history(t)
		if len(h) != 1 || h[0].Status != store.ReplyHandover {
			t.Fatalf("%+v", h)
		}
		return re, h[0].ID
	}
	retry := func(t *testing.T, re *replyEnv, id int64, code string) (app.RetryPreview, string) {
		t.Helper()
		var p app.RetryPreview
		args := map[string]any{"reply_id": id}
		if code != "" {
			args["confirm_code"] = code
		}
		s, isErr := re.mcp(t, "retry_auto_reply", args, &p)
		if !isErr {
			s = ""
		}
		return p, s
	}
	t.Run("dua langkah, sekali kirim", func(t *testing.T) {
		re, id := setup(t)
		p, e := retry(t, re, id, "")
		p2, _ := retry(t, re, id, "")
		if e != "" || p.ConfirmCode == "" || p.Queued || p.Reply != "Baik Bu, kami bantu ya." {
			t.Fatalf("%s %+v", e, p)
		}
		re.tick(time.Second)
		re.wantSent(t, 0)
		re.say(answer("Teks lain", nil)) // yang dikirim tetap teks yang disetujui
		var wg sync.WaitGroup
		for _, code := range []string{p.ConfirmCode, p.ConfirmCode, p2.ConfirmCode} {
			wg.Go(func() { re.app.RetryReply(context.Background(), id, code, "") })
		}
		wg.Wait()
		re.tick(time.Second)
		re.tick(time.Minute)
		if got := re.wantSent(t, 1); got[0]["text"] != "Baik Bu, kami bantu ya." {
			t.Fatalf("%v", got)
		}
		if _, e := retry(t, re, id, ""); !strings.Contains(e, "sudah terkirim") {
			t.Errorf("sudah terkirim: %q", e)
		}
	})
	for name, c := range map[string]struct {
		change func(t *testing.T, re *replyEnv)
		want   string
	}{
		"STOP":              {func(t *testing.T, re *replyEnv) { re.in(t, "S", "STOP") }, "tidak dihubungi"},
		"CS mengambil alih": {func(t *testing.T, re *replyEnv) { re.out(t, "CS", "saya bantu") }, "dijeda"},
		"pesan baru":        {func(t *testing.T, re *replyEnv) { re.in(t, "B", "halo?") }, "lebih baru"},
		"dimatikan":         {func(t *testing.T, re *replyEnv) { re.put(t, 200, map[string]any{"enabled": false}) }, "dimatikan"},
		"terlalu lama":      {func(t *testing.T, re *replyEnv) { re.now = re.now.Add(13 * time.Hour) }, "12 jam"},
	} {
		t.Run(name, func(t *testing.T) {
			// Berlaku sebelum pratinjau dan di antara pratinjau dan persetujuan.
			re, id := setup(t)
			p, _ := retry(t, re, id, "")
			re.now = re.now.Add(time.Minute)
			c.change(t, re)
			if _, e := retry(t, re, id, ""); !strings.Contains(e, c.want) {
				t.Errorf("pratinjau: %q", e)
			}
			if _, e := retry(t, re, id, p.ConfirmCode); e == "" {
				t.Error("persetujuan lama harus ditolak")
			}
			re.app.Store.SettleReplies(context.Background(), re.now)
			for _, m := range re.kiriman() {
				if m["text"] == p.Reply && name != "pesan baru" {
					t.Errorf("terkirim: %v", m)
				}
			}
		})
	}
	t.Run("hasil kirim tidak pasti", func(t *testing.T) {
		re := setupReply(t, true)
		re.drop(true)
		re.in(t, "A", "halo")
		re.tick(30 * time.Second)
		re.drop(false)
		if _, e := retry(t, re, re.history(t)[0].ID, ""); !strings.Contains(e, "tidak pasti") {
			t.Errorf("%q", e)
		}
	})
	t.Run("AI tetap tidak tahu", func(t *testing.T) {
		re, id := setup(t)
		re.say(answer("", map[string]any{"can_answer": false}))
		if p, e := retry(t, re, id, ""); e != "" || p.ConfirmCode != "" || p.Result == "" {
			t.Errorf("%s %+v", e, p)
		}
	})
	t.Run("dashboard", func(t *testing.T) {
		re, id := setup(t)
		var p app.RetryPreview
		if c := re.call("POST", "/api/autoreply/"+strconv.FormatInt(id, 10)+"/retry", nil, &p); c != 200 || p.ConfirmCode == "" {
			t.Fatalf("%d %+v", c, p)
		}
		if c := re.call("POST", "/api/autoreply/"+strconv.FormatInt(id, 10)+"/retry", map[string]any{"confirm_code": p.ConfirmCode}, &p); c != 200 || !p.Queued {
			t.Fatalf("%d %+v", c, p)
		}
		re.tick(time.Second)
		re.wantSent(t, 1)
	})
}

func TestJejakTahapan(t *testing.T) {
	re := setupReply(t, true)
	re.in(t, "A", "isi pesan rahasia")
	re.tick(30 * time.Second)
	var out struct{ Entries []store.Reply }
	s, _ := re.mcp(t, "auto_reply_history", nil, &out)
	last := map[string]string{}
	for _, x := range out.Entries[0].Trace {
		last[x.Stage] = x.Result
		if strings.Contains(x.Reason, "rahasia") || strings.Contains(x.Reason, "kami bantu") {
			t.Errorf("isi pesan di jejak: %+v", x)
		}
	}
	if len(last) != 9 || strings.Contains(s, aiKey) {
		t.Fatalf("tahapan: %v", last)
	}
	for stage, r := range last {
		if r != "ok" {
			t.Errorf("%s: %s", stage, r)
		}
	}
	// AI gagal: berhenti di ai_generated beserta sebabnya.
	re.ai.mu.Lock()
	re.ai.status = 500
	re.ai.mu.Unlock()
	re.now = re.now.Add(time.Minute)
	re.in(t, "B", "lagi")
	re.tick(30 * time.Second)
	re.mcp(t, "auto_reply_history", nil, &out)
	if tr := out.Entries[0].Trace; tr[len(tr)-1].Stage != store.StageAI || tr[len(tr)-1].Result != "fail" || tr[len(tr)-1].Reason == "" {
		t.Fatalf("%+v", tr)
	}
	// Dilewati sebelum antrean: terlihat di status leads.
	re.now = re.now.Add(time.Minute)
	re.out(t, "CS", "saya bantu")
	re.in(t, "C", "ok")
	tr := re.lead1(t).Trace
	if x := tr[len(tr)-1]; x.Stage != store.StageHuman || x.Result != "skip" || x.ReplyID != 0 {
		t.Fatalf("%+v", x)
	}
	if _, err := re.app.Store.DeleteLeads(context.Background(), []int64{re.lead.ID}); err != nil {
		t.Fatal(err)
	}
	if left, _ := re.app.Store.ContactTrace(context.Background(), "vps1", "nomor1", re.lead.Phone, 10); len(left) != 0 {
		t.Errorf("jejak tertinggal: %+v", left)
	}
}

// File yang dikirim orang menjeda, juga tanpa keterangan.
func TestFileDariCS(t *testing.T) {
	for _, caption := range []string{"", "Ini brosurnya Bu"} {
		re := setupReply(t, true)
		png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)
		p, err := re.app.PrepareFile(context.Background(), "vps1", "nomor1", re.lead.Phone, caption, "a.png", png)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := re.app.ConfirmSend(context.Background(), p.ConfirmCode); err != nil {
			t.Fatal(err)
		}
		if s := re.sources(t); s[0] != store.SourceManualCS || !re.lead1(t).Paused {
			t.Errorf("%q: %v", caption, s)
		}
	}
}
