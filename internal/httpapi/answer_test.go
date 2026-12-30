package httpapi

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// setupAnswer: pelanggan bertanya selagi chatnya dipegang CS, jadi pesannya
// tidak pernah masuk antrean; lalu chatnya diserahkan ke AI.
func setupAnswer(t *testing.T) *replyEnv {
	t.Helper()
	re := setupReply(t, true)
	re.assign(t, "cs")
	re.in(t, "A", "Halo miss")
	re.now = re.now.Add(10 * time.Second)
	re.in(t, "B", "Apakah ada les kelas 5 SD?")
	re.now = re.now.Add(time.Hour)
	re.assign(t, "ai")
	re.tick(time.Second)
	if h := re.history(t); len(h) != 0 {
		t.Fatalf("tidak boleh ada antrean: %+v", h)
	}
	return re
}

func (re *replyEnv) assign(t *testing.T, to string) {
	t.Helper()
	if c := re.call("POST", "/api/handlers/assign", map[string]any{"to": to, "items": []any{map[string]any{"lead_id": re.lead.ID}}}, nil); c != 200 {
		t.Fatalf("serahkan ke %s: %d", to, c)
	}
}

func (re *replyEnv) answer(code string) (p app.RetryPreview, errText string) {
	var out struct {
		app.RetryPreview
		Error string `json:"error"`
	}
	c := re.call("POST", "/api/autoreply/answer", map[string]any{"server": "vps1", "session": "nomor1", "lead_id": re.lead.ID, "confirm_code": code}, &out)
	if c != 200 {
		return p, out.Error
	}
	out.RetryPreview.Error = out.Error
	return out.RetryPreview, ""
}

func TestBalasSekarang(t *testing.T) {
	re := setupAnswer(t)
	p, e := re.answer("")
	if e != "" || p.ConfirmCode == "" || p.Queued || p.Reply != "Baik Bu, kami bantu ya." || p.Incoming != "Halo miss\nApakah ada les kelas 5 SD?" {
		t.Fatalf("%q %+v", e, p)
	}
	if ask := re.ai.asked[len(re.ai.asked)-1]; !strings.Contains(ask, "Halo miss") || !strings.Contains(ask, "kelas 5 SD") {
		t.Fatalf("yang ditanyakan ke AI: %s", ask)
	}
	// Pratinjau yang dibatalkan tidak meninggalkan apa pun.
	re.tick(time.Minute)
	if st := re.state(t); len(st.Open)+len(st.NeedsHuman)+len(re.history(t)) != 0 {
		t.Fatalf("%+v", st)
	}
	re.wantSent(t, 0)

	p2, _ := re.answer("")
	re.say(answer("Teks lain", nil))
	var wg sync.WaitGroup
	ref := app.HandlerRef{LeadID: re.lead.ID}
	for _, code := range []string{p.ConfirmCode, p.ConfirmCode, p2.ConfirmCode} {
		wg.Go(func() { re.app.AnswerLead(context.Background(), ref, code, "") })
	}
	for range 3 { // pekerja lain ikut berputar
		wg.Go(func() { re.app.AutoReplyTick(context.Background()) })
	}
	wg.Wait()
	re.tick(time.Second)
	re.in(t, "B", "Apakah ada les kelas 5 SD?") // webhook yang sama datang lagi
	re.tick(time.Minute)
	re.tick(time.Minute)
	got := re.wantSent(t, 1)
	if got[0]["text"] != "Baik Bu, kami bantu ya." || got[0]["reply_to"] != "false_"+re.lead.Phone+"@c.us_B" {
		t.Fatalf("%v", got[0])
	}
	h := re.history(t)
	if len(h) != 1 || !h[0].Manual || h[0].Status != store.ReplySent || h[0].Messages != 2 || h[0].TokensIn != 1000 {
		t.Fatalf("%+v", h)
	}
	msgs, _ := re.app.Store.LeadMessages(context.Background(), re.lead.ID, 10)
	if m := msgs[len(msgs)-1]; m.Source != store.SourceAIReply {
		t.Fatalf("asal: %+v", m)
	}
	if _, e := re.answer(""); !strings.Contains(e, "belum dijawab") && !strings.Contains(e, "sudah terkirim") {
		t.Errorf("sudah dijawab: %q", e)
	}
	// Pesan berikutnya kembali dijawab otomatis.
	re.in(t, "C", "Berapa hari seminggu?")
	re.tick(time.Minute)
	re.wantSent(t, 2)
}

// Yang tampil "Perlu CS" memakai baris yang sama, dan hilang dari daftar CS.
func TestBalasSekarangDariPerluCS(t *testing.T) {
	re := setupReply(t, true)
	re.say(answer("", map[string]any{"can_answer": false}))
	re.in(t, "A", "Berapa harganya?")
	re.tick(30 * time.Second)
	if p, e := re.answer(""); e != "" || p.ConfirmCode != "" || p.Result == "" {
		t.Fatalf("AI tetap tidak tahu: %q %+v", e, p)
	}
	re.say(answer("Biayanya 150.000 per bulan, Bu.", nil))
	re.now = re.now.Add(20 * time.Hour) // jauh lewat batas 12 jam
	p, e := re.answer("")
	if e != "" || p.ConfirmCode == "" || p.ReplyID == 0 {
		t.Fatalf("%q %+v", e, p)
	}
	if _, e := re.answer(p.ConfirmCode); e != "" {
		t.Fatal(e)
	}
	re.tick(time.Second)
	re.wantSent(t, 1)
	if st := re.state(t); len(st.NeedsHuman) != 0 || len(re.history(t)) != 1 {
		t.Fatalf("%+v", st)
	}
}

func TestBalasSekarangTuaDanDiLuarJam(t *testing.T) {
	re := setupAnswer(t)
	re.now = re.now.Add(3 * 24 * time.Hour)
	h := re.now.In(app.WIB).Hour()
	re.put(t, 200, map[string]any{"number": re.number(map[string]any{"start_hour": h - 2, "end_hour": h - 1})})
	p, e := re.answer("")
	if e != "" {
		t.Fatal(e)
	}
	if _, e := re.answer(p.ConfirmCode); e != "" {
		t.Fatal(e)
	}
	re.tick(time.Second)
	re.wantSent(t, 1)
}

func TestBalasSekarangDitolak(t *testing.T) {
	for name, c := range map[string]struct {
		change func(t *testing.T, re *replyEnv)
		want   string
		// draft: "" = ditolak. "manual" = draft ditulis, hanya orang yang boleh
		// mengirim. "tunggu" = draft ditulis, belum bisa dikirim siapa pun.
		draft string
	}{
		"STOP":        {func(t *testing.T, re *replyEnv) { re.in(t, "S", "STOP") }, "tidak dihubungi", ""},
		"dipegang CS": {func(t *testing.T, re *replyEnv) { re.assign(t, "cs") }, "dipegang CS", "manual"},
		"CS membalas": {func(t *testing.T, re *replyEnv) { re.out(t, "CS", "saya bantu") }, "belum dijawab", ""},
		"dimatikan":   {func(t *testing.T, re *replyEnv) { re.put(t, 200, map[string]any{"enabled": false}) }, "dimatikan", ""},
		"nomor mati": {func(t *testing.T, re *replyEnv) {
			re.put(t, 200, map[string]any{"number": re.number(map[string]any{"enabled": false})})
		}, "nomor ini mati", ""},
		"mode testing": {func(t *testing.T, re *replyEnv) {
			re.put(t, 200, map[string]any{"confirm_auto": true, "test_mode": true, "test_phones": []string{"6285555555555"}})
		}, "testing", ""},
		"terlalu lama":    {func(t *testing.T, re *replyEnv) { re.now = re.now.Add(8 * 24 * time.Hour) }, "7 hari", ""},
		"sedang diproses": {func(t *testing.T, re *replyEnv) { re.in(t, "N", "halo?") }, "sedang menyiapkan", ""},
		"nomor lepas": {func(t *testing.T, re *replyEnv) {
			if _, err := re.app.SetWebhook(context.Background(), "vps1", "nomor1", false); err != nil {
				t.Fatal(err)
			}
		}, "tidak tersambung", "tunggu"},
		"CS lalu pelanggan": {func(t *testing.T, re *replyEnv) {
			re.out(t, "CS", "saya bantu")
			re.now = re.now.Add(time.Minute)
			re.in(t, "N", "jadi berapa kak?")
		}, "dipegang CS", "manual"},
	} {
		t.Run(name, func(t *testing.T) {
			// Berlaku sebelum pratinjau dan di antara pratinjau dan persetujuan.
			re := setupAnswer(t)
			p, e := re.answer("")
			if e != "" {
				t.Fatal(e)
			}
			re.now = re.now.Add(time.Minute)
			c.change(t, re)
			p2, e := re.answer("")
			if c.draft == "" && !strings.Contains(e, c.want) {
				t.Errorf("pratinjau: %q", e)
			}
			if c.draft != "" && (e != "" || p2.Reply == "" || p2.ConfirmCode != "" || !p2.CanDraft || p2.CanAutoSend || !p2.NeedsReview ||
				p2.CanManualSend != (c.draft == "manual") || !strings.Contains(p2.BlockerReason, c.want) || p2.BlockerSource != app.BlockBackend) {
				t.Errorf("draft: %q %+v", e, p2)
			}
			if _, e := re.answer(p.ConfirmCode); e == "" {
				t.Error("persetujuan lama harus ditolak")
			}
			re.wantSent(t, 0)
		})
	}
	t.Run("batas kontak", func(t *testing.T) {
		re := setupReply(t, true)
		re.in(t, "A", "halo")
		re.tick(30 * time.Second)
		re.wantSent(t, 1)
		re.now = re.now.Add(time.Minute)
		re.assign(t, "cs")
		re.in(t, "B", "ada les?")
		re.assign(t, "ai")
		re.put(t, 200, map[string]any{"max_per_hour": 1, "max_per_day": 1})
		if p, e := re.answer(""); e != "" || p.Reply == "" || p.ConfirmCode != "" || p.CanAutoSend || !strings.Contains(p.BlockerReason, "Batas balasan") {
			t.Errorf("%q %+v", e, p)
		}
	})
	t.Run("AI habis jatah", func(t *testing.T) {
		re := setupAnswer(t)
		re.put(t, 200, map[string]any{"ai_per_day": 1})
		re.answer("")
		if _, e := re.answer(""); !strings.Contains(e, "permintaan AI") {
			t.Errorf("%q", e)
		}
	})
	t.Run("pesan baru setelah pratinjau, belum diantrekan", func(t *testing.T) {
		re := setupAnswer(t)
		p, _ := re.answer("")
		l := re.lead
		if _, err := re.app.Store.RecordMessage(context.Background(), "false_"+l.Phone+"@c.us_X", l.Phone, store.Message{Server: "vps1", Session: "nomor1", ChatID: l.Phone + "@c.us", Body: "eh satu lagi", TS: re.now.Unix()}); err != nil {
			t.Fatal(err)
		}
		if _, e := re.answer(p.ConfirmCode); !strings.Contains(e, "berubah") {
			t.Errorf("%q", e)
		}
	})
	t.Run("bukan leads", func(t *testing.T) {
		re := setupReply(t, true)
		c := "6287777777777"
		re.hook(t, "false_"+c+"@c.us_P", c+"@c.us", "", "halo", nil)
		l, err := re.app.Store.GetLeadByPhone(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := re.app.AnswerLead(context.Background(), app.HandlerRef{LeadID: l.ID}, "", ""); err == nil || !strings.Contains(err.Error(), "Bukan leads") {
			t.Errorf("%v", err)
		}
	})
	t.Run("hasil kirim tidak pasti", func(t *testing.T) {
		re := setupReply(t, true)
		re.drop(true)
		re.in(t, "A", "halo")
		re.tick(30 * time.Second)
		re.drop(false)
		if _, e := re.answer(""); !strings.Contains(e, "tidak pasti") {
			t.Errorf("%q", e)
		}
	})
	t.Run("draft menunggu ditinjau", func(t *testing.T) {
		re := setupReply(t, false)
		re.in(t, "A", "halo")
		re.tick(30 * time.Second)
		if _, e := re.answer(""); !strings.Contains(e, "ditinjau") {
			t.Errorf("%q", e)
		}
	})
}

func TestMCPBalasSekarang(t *testing.T) {
	re := setupAnswer(t)
	var p app.RetryPreview
	if s, isErr := re.mcp(t, "retry_auto_reply", map[string]any{"lead_id": re.lead.ID}, &p); isErr || p.ConfirmCode == "" {
		t.Fatalf("%s %+v", s, p)
	}
	for _, args := range []map[string]any{{}, {"lead_id": re.lead.ID, "reply_id": 1}, {"reply_id": 1, "confirm_code": p.ConfirmCode}} {
		if s, isErr := re.mcp(t, "retry_auto_reply", args, nil); !isErr {
			t.Errorf("%v harus ditolak: %s", args, s)
		}
	}
	if s, isErr := re.mcp(t, "retry_auto_reply", map[string]any{"lead_id": re.lead.ID}, &p); isErr {
		t.Fatal(s)
	}
	if s, isErr := re.mcp(t, "retry_auto_reply", map[string]any{"lead_id": re.lead.ID, "confirm_code": p.ConfirmCode}, &p); isErr || !p.Queued {
		t.Fatalf("%s %+v", s, p)
	}
	re.tick(time.Second)
	re.wantSent(t, 1)
}
