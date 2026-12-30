package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

type replyEnv struct {
	*followEnv
	persona int64
	asks    int // permintaan AI sebelum tes dimulai
}

func answer(reply string, over map[string]any) string {
	m := map[string]any{"classification": "human_message", "reply": reply, "can_answer": true, "needs_human": false, "human_reason": ""}
	for k, v := range over {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// setupReply: satu leads impor, auto follow up MATI, auto balas menyala di
// nomor1. Pesan pertama kita sudah lebih lama dari jeda ambil alih.
func setupReply(t *testing.T, auto bool) *replyEnv {
	t.Helper()
	fe := setupFollow(t)
	re := &replyEnv{followEnv: fe, persona: fe.cfg["persona_id"].(int64)}
	fe.set(t, map[string]any{"enabled": false})
	fe.now = fe.start.Add(24 * time.Hour)
	re.put(t, 200, map[string]any{"enabled": true})
	re.put(t, 200, map[string]any{"confirm_auto": auto, "number": re.number(map[string]any{"enabled": true, "auto": auto, "persona_id": re.persona})})
	re.say(answer("Baik Bu, kami bantu ya.", nil))
	re.asks = len(fe.ai.asked)
	return re
}

func (re *replyEnv) number(change map[string]any) map[string]any {
	change["server"], change["session"] = "vps1", "nomor1"
	return change
}

func (re *replyEnv) put(t *testing.T, want int, body map[string]any) map[string]any {
	t.Helper()
	var out map[string]any
	if code := re.call("PUT", "/api/autoreply", body, &out); code != want {
		t.Fatalf("pengaturan %v: %d %v", body, code, out)
	}
	return out
}

func (re *replyEnv) say(answer string) {
	re.ai.mu.Lock()
	re.ai.reply = answer
	re.ai.mu.Unlock()
}

func (re *replyEnv) asked() int {
	re.ai.mu.Lock()
	defer re.ai.mu.Unlock()
	return len(re.ai.asked) - re.asks
}

// hook mengirim webhook WAHA. from kosong = pesan keluar kita ke chat to.
func (re *replyEnv) hook(t *testing.T, id, from, to, body string, more map[string]any) {
	t.Helper()
	p := map[string]any{"id": id, "timestamp": re.now.Unix(), "from": from, "to": to, "fromMe": from == "", "body": body}
	for k, v := range more {
		p[k] = v
	}
	b, _ := json.Marshal(map[string]any{"event": "message.any", "session": "nomor1", "payload": p})
	resp, err := http.Post(re.srv.URL+"/webhook/waha/vps1?secret=rahasia-webhook", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatalf("webhook: %d", resp.StatusCode)
	}
}

func (re *replyEnv) in(t *testing.T, id, body string) {
	t.Helper()
	c := re.lead.Phone + "@c.us"
	re.hook(t, "false_"+c+"_"+id, c, "", body, nil)
}

func (re *replyEnv) out(t *testing.T, id, body string) {
	t.Helper()
	c := re.lead.Phone + "@c.us"
	re.hook(t, "true_"+c+"_"+id, "", c, body, map[string]any{"source": "app"}) // dari HP, seperti WAHA asli
}

func (re *replyEnv) tick(after time.Duration) {
	re.now = re.now.Add(after)
	re.app.AutoReplyTick(context.Background())
}

func (re *replyEnv) state(t *testing.T) app.ReplyStatus {
	t.Helper()
	var st app.ReplyStatus
	if code := re.call("GET", "/api/autoreply", nil, &st); code != 200 {
		t.Fatalf("status: %d", code)
	}
	return st
}

func (re *replyEnv) history(t *testing.T) []store.Reply {
	t.Helper()
	var out struct{ Entries []store.Reply }
	if code := re.call("GET", "/api/autoreply/history", nil, &out); code != 200 {
		t.Fatalf("riwayat: %d", code)
	}
	return out.Entries
}

func (re *replyEnv) wantSent(t *testing.T, n int) []map[string]any {
	t.Helper()
	got := re.kiriman()
	if len(got) != n {
		t.Fatalf("terkirim %d, harusnya %d: %v\n%+v", len(got), n, got, re.history(t))
	}
	return got
}

func (re *replyEnv) duringSend(fn func()) {
	re.waha.mu.Lock()
	re.waha.onCall = func(what string) {
		if what == "sendText" {
			fn()
		}
	}
	re.waha.mu.Unlock()
}

func TestAutoBalasMatiBawaannya(t *testing.T) {
	fe := setupFollow(t)
	fe.now = fe.start.Add(24 * time.Hour)
	re := &replyEnv{followEnv: fe, asks: len(fe.ai.asked)}
	st := re.state(t)
	if st.Config.Enabled || len(st.Numbers) != 1 || st.Numbers[0].Enabled || st.Numbers[0].Mode != "draft" || st.Numbers[0].Audience != "leads" {
		t.Fatalf("bawaan: %+v", st)
	}
	re.in(t, "A", "halo")
	re.tick(time.Hour)
	if re.asked() != 0 || len(re.kiriman()) != 0 || len(re.history(t)) != 0 {
		t.Fatal("fitur mati tidak boleh mengerjakan apa pun")
	}
}

// Tiga pesan beruntun dijawab sekali, setelah jeda dari pesan terakhir.
func TestAutoBalasGabungPesan(t *testing.T) {
	re := setupReply(t, true)
	re.in(t, "1", "halo kak")
	re.tick(15 * time.Second)
	re.in(t, "2", "mau tanya")
	re.tick(15 * time.Second)
	re.in(t, "3", "biayanya berapa?")
	re.tick(15 * time.Second)
	if re.asked() != 0 {
		t.Fatal("jeda harus terulang tiap pesan baru")
	}
	re.say(answer("Biayanya 150.000 per bulan, Bu.", nil))
	re.tick(5 * time.Second)
	got := re.wantSent(t, 1)
	if got[0]["text"] != "Biayanya 150.000 per bulan, Bu." || got[0]["chatId"] != re.lead.Phone+"@c.us" || re.asked() != 1 {
		t.Fatalf("%v, AI %d", got, re.asked())
	}
	ask := re.ai.asked[len(re.ai.asked)-1]
	for _, want := range []string{"halo kak", "mau tanya", "biayanya berapa?", "ada yang bisa dibantu", "Bicara hangat.", "Biaya 150.000", "Ibu Rina"} {
		if !strings.Contains(ask, want) {
			t.Errorf("prompt tidak memuat %q", want)
		}
	}
	if strings.Contains(ask, re.lead.Phone) {
		t.Error("nomor telepon tidak boleh dikirim ke AI")
	}
	re.tick(time.Hour)
	re.wantSent(t, 1)
	h := re.history(t)
	if len(h) != 1 || h[0].Status != "sent" || h[0].Messages != 3 || h[0].TokensIn != 1000 || h[0].TokensOut != 100 || h[0].Persona != "Ramah" || h[0].SentAt == 0 {
		t.Fatalf("riwayat: %+v", h)
	}
	// Tidak memakai jatah jeda kontak baru, dan tercatat di chat leads.
	if last, _ := re.app.Store.LastColdSend(context.Background(), "vps1", "nomor1"); !last.IsZero() {
		t.Error("balasan tidak boleh memakai jatah kontak baru")
	}
	msgs, _ := re.app.Store.LeadMessages(context.Background(), re.lead.ID, 10)
	if m := msgs[len(msgs)-1]; !m.FromMe || !strings.Contains(m.Body, "150.000") {
		t.Errorf("pesan terakhir: %+v", m)
	}
}

// Kontak yang terus mengetik tetap dijawab setelah batas tunggu.
func TestAutoBalasBatasTunggu(t *testing.T) {
	re := setupReply(t, true)
	for i := range 6 {
		re.in(t, fmt.Sprint("T", i), "pesan")
		re.tick(15 * time.Second)
	}
	re.wantSent(t, 1)
	// Pesan yang datang selagi AI menulis setelah batas tunggu tidak menahan
	// balasan, tapi dijawab sendiri setelahnya.
	re2 := setupReply(t, true)
	re2.put(t, 200, map[string]any{"number": re2.number(map[string]any{"delay_seconds": 10, "max_wait_seconds": 10})})
	re2.in(t, "A", "halo")
	once := false
	re2.ai.during = func() {
		if !once {
			once = true
			re2.in(t, "B", "satu lagi")
		}
	}
	re2.tick(10 * time.Second)
	re2.wantSent(t, 1)
	re2.tick(10 * time.Second)
	re2.wantSent(t, 2)
	re2.tick(time.Hour)
	re2.wantSent(t, 2)
}

// Pesan baru selagi AI menulis, masih dalam batas tunggu: ditulis ulang.
func TestAutoBalasPesanBaruSaatMenulis(t *testing.T) {
	re := setupReply(t, true)
	re.in(t, "A", "halo")
	once := false
	re.ai.during = func() {
		if !once {
			once = true
			re.in(t, "B", "eh, untuk SD ada?")
		}
	}
	re.tick(20 * time.Second)
	re.wantSent(t, 0)
	re.tick(20 * time.Second)
	re.wantSent(t, 1)
	h := re.history(t)
	if re.asked() != 2 || len(h) != 1 || h[0].Messages != 2 || h[0].TokensIn != 2000 {
		t.Fatalf("AI %d, %+v", re.asked(), h)
	}
}

// Webhook kiriman kita sendiri bisa datang sebelum WAHA menjawab kirimannya.
func TestAutoBalasGemaBukanCS(t *testing.T) {
	re := setupReply(t, true)
	re.duringSend(func() { re.out(t, "GEMA", "Baik Bu, kami bantu ya.") })
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	re.wantSent(t, 1)
	re.out(t, "GEMA", "Baik Bu, kami bantu ya.") // dan sekali lagi setelahnya
	if st := re.state(t); len(st.Paused) != 0 {
		t.Fatalf("gema dianggap CS: %+v", st.Paused)
	}
	re.now = re.now.Add(time.Minute)
	re.in(t, "B", "makasih, satu lagi")
	re.tick(20 * time.Second)
	re.wantSent(t, 2)
	if h := re.history(t); len(h) != 2 || h[0].Status != "sent" {
		t.Fatalf("%+v", h)
	}
}

// CS mengambil alih di tiap tahap: sebelum pesan, saat menunggu, saat AI
// menulis, saat draft ditinjau, dan tepat sebelum kirim.
func TestAutoBalasCSAmbilAlih(t *testing.T) {
	human := func(re *replyEnv) { re.out(t, "CS", "Halo Bu, saya Sari dari kantor") }
	for name, c := range map[string]struct {
		auto bool
		run  func(re *replyEnv)
	}{
		"sebelum pesan masuk": {true, func(re *replyEnv) { human(re); re.in(t, "A", "halo"); re.tick(20 * time.Second) }},
		"saat menunggu jeda":  {true, func(re *replyEnv) { re.in(t, "A", "halo"); human(re); re.tick(20 * time.Second) }},
		"saat AI menulis": {true, func(re *replyEnv) {
			re.in(t, "A", "halo")
			re.ai.during = func() { human(re) }
			re.tick(20 * time.Second)
		}},
		"saat draft ditinjau": {false, func(re *replyEnv) {
			re.in(t, "A", "halo")
			re.tick(20 * time.Second)
			id := re.state(t).Open[0].ID
			human(re)
			if code := re.call("POST", fmt.Sprintf("/api/autoreply/drafts/%d/approve", id), nil, nil); code != 400 {
				t.Errorf("draft setelah CS membalas harus ditolak: %d", code)
			}
			re.tick(time.Minute)
		}},
		"sudah disetujui": {false, func(re *replyEnv) {
			re.in(t, "A", "halo")
			re.tick(20 * time.Second)
			re.call("POST", fmt.Sprintf("/api/autoreply/drafts/%d/approve", re.state(t).Open[0].ID), nil, nil)
			human(re)
			re.tick(time.Minute)
		}},
		"dari dashboard": {true, func(re *replyEnv) {
			re.waha.inbox[re.lead.Phone+"@c.us"] = true
			re.in(t, "A", "halo")
			var p app.SendPreview
			re.call("POST", "/api/messages/prepare", map[string]string{"to": re.lead.Phone, "text": "Halo dari CS", "session": "nomor1"}, &p)
			if code := re.call("POST", "/api/messages/confirm", map[string]string{"confirm_code": p.ConfirmCode}, nil); code != 200 {
				t.Fatalf("kirim dashboard: %d", code)
			}
			re.waha.mu.Lock()
			re.waha.sent = nil
			re.waha.mu.Unlock()
			re.tick(20 * time.Second)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, c.auto)
			c.run(re)
			re.wantSent(t, 0)
			st := re.state(t)
			if len(st.Open) != 0 || len(st.NeedsHuman) != 0 {
				t.Fatalf("harus kosong: %+v", st)
			}
			// Tetap diam selama masa jeda, lalu jalan lagi.
			re.ai.during = nil
			re.now = re.now.Add(11 * time.Hour)
			re.in(t, "B", "masih ada?")
			re.tick(20 * time.Second)
			re.wantSent(t, 0)
			re.now = re.now.Add(2 * time.Hour)
			re.in(t, "C", "halo lagi")
			re.tick(20 * time.Second)
			if c.auto {
				re.wantSent(t, 1)
			} else if len(re.state(t).Open) != 1 {
				t.Fatal("draft harus ditulis lagi setelah jeda lewat")
			}
		})
	}
}

// Auto follow up dan auto kirim adalah mesin, bukan CS: leads yang membalasnya
// tetap dijawab, juga kalau webhook kirimannya datang sebelum tercatat. CS yang
// menulis setelahnya tetap mengambil alih.
func TestAutoBalasSetelahKirimanMesin(t *testing.T) {
	for name, prepare := range map[string]func(re *replyEnv){
		"auto follow up": func(re *replyEnv) {
			re.say("Halo Bu Rina, apa kabar?")
			re.now = re.start.Add(48 * time.Hour)
			re.set(t, map[string]any{"enabled": true, "auto": true})
			re.draft(t, 1)
			re.duringSend(func() { re.out(t, "GEMA", "Halo Bu Rina, apa kabar?") })
			re.send(t, 1)
		},
		"auto kirim": func(re *replyEnv) {
			ctx := context.Background()
			re.lead.Phone = "6281234500099"
			re.app.Store.ImportLeads(ctx, []store.Lead{{Phone: re.lead.Phone, Name: "Pak Joko", Draft: "Halo Pak Joko"}})
			re.now = time.Date(2026, 12, 4, 10, 0, 0, 0, app.WIB)
			if _, err := re.app.SetAutoSend(ctx, app.AutoSendConfig{Enabled: true, Numbers: []app.AutoSendNumber{{Account: store.Account{Server: "vps1", Session: "nomor1"}}}, IntervalMinutes: 60, StartHour: 8, EndHour: 20}); err != nil {
				t.Fatal(err)
			}
			re.duringSend(func() { re.out(t, "GEMA", "Halo Pak Joko") })
			if n := re.app.AutoSendTick(ctx); n != 1 {
				t.Fatalf("auto kirim: %d", n)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			prepare(re)
			re.waha.mu.Lock()
			re.waha.onCall = nil
			re.waha.mu.Unlock()
			re.out(t, "GEMA2", re.kiriman()[0]["text"].(string)) // webhook susulan dengan ID lain
			if p := re.state(t).Paused; len(p) != 0 {
				t.Fatalf("kiriman mesin tidak boleh menjeda: %+v", p)
			}
			re.say(answer("Senang mendengarnya.", nil))
			re.now = re.now.Add(time.Minute)
			re.in(t, "A", "baik kak, ini apa ya?")
			re.tick(20 * time.Second)
			re.wantSent(t, 2)
			re.out(t, "CS", "saya Sari, saya bantu ya")
			re.in(t, "B", "oke")
			re.tick(20 * time.Second)
			re.wantSent(t, 2)
			if len(re.state(t).Paused) != 1 {
				t.Fatal("CS yang menulis harus menjeda")
			}
		})
	}
}

func TestAutoBalasPesanDobel(t *testing.T) {
	re := setupReply(t, true)
	c := re.lead.Phone + "@c.us"
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() { defer wg.Done(); re.hook(t, "false_"+c+"_X1", c, "", "halo", nil) }()
	}
	wg.Wait()
	re.now = re.now.Add(20 * time.Second)
	for range 4 { // beberapa putaran bersamaan
		wg.Add(1)
		go func() { defer wg.Done(); re.app.AutoReplyTick(context.Background()) }()
	}
	wg.Wait()
	re.wantSent(t, 1)
	re.hook(t, "false_"+c+"_X1", c, "", "halo", nil) // WAHA mengulang webhook-nya
	re.tick(time.Minute)
	re.wantSent(t, 1)
	if re.asked() != 1 || re.history(t)[0].Messages != 1 {
		t.Fatalf("AI %d kali, %+v", re.asked(), re.history(t))
	}
}

// Pesan yang sama lewat @lid dan @c.us dihitung sekali, dan nomor di balik
// @lid dipakai untuk mencari leads dan permintaan berhenti.
func TestAutoBalasLID(t *testing.T) {
	const phone, lid = "6282222222222", "99887766@lid"
	re := setupReply(t, true)
	ctx := context.Background()
	re.app.Store.ImportLeads(ctx, []store.Lead{{Phone: phone, Name: "Pak Budi"}})
	re.hook(t, "false_"+lid+"_L1", lid, "", "halo", nil)
	re.hook(t, "false_"+phone+"@c.us_L1", phone+"@c.us", "", "halo", nil)
	re.tick(20 * time.Second)
	if got := re.wantSent(t, 1); got[0]["chatId"] != lid && got[0]["chatId"] != phone+"@c.us" {
		t.Fatalf("%v", got)
	}
	// CS membalas lewat chat nomornya: berlaku juga untuk chat @lid-nya.
	re.now = re.now.Add(time.Minute)
	re.hook(t, "true_"+phone+"@c.us_CS", "", phone+"@c.us", "saya bantu", nil)
	re.hook(t, "false_"+lid+"_L2", lid, "", "oke", nil)
	re.tick(20 * time.Second)
	re.wantSent(t, 1)

	// STOP lewat nomornya, lalu pesan dari @lid.
	re2 := setupReply(t, true)
	re2.app.Store.ImportLeads(ctx, []store.Lead{{Phone: phone, Name: "Pak Budi"}})
	re2.app.Store.OptOut(ctx, phone, re2.now.Unix())
	re2.hook(t, "false_"+lid+"_L3", lid, "", "halo", nil)
	re2.tick(20 * time.Second)
	re2.wantSent(t, 0)
}

// Nomor di balik @lid baru diketahui belakangan, atau tidak pernah.
func TestAutoBalasLIDBelumDikenal(t *testing.T) {
	const lid = "555@lid"
	ctx := context.Background()
	for name, c := range map[string]struct {
		audience, body, status string
		known                  bool
		sent                   int
	}{
		"dikenal belakangan":           {"leads", "halo", "sent", true, 1},
		"dikenal, ternyata STOP":       {"leads", "STOP", "discarded", true, 0},
		"tetap tersembunyi, leads":     {"leads", "halo", "", false, 0},
		"tetap tersembunyi, semua":     {"semua", "halo", "handover", false, 0},
		"dikenal, ternyata bukan lead": {"leads", "halo nak", "", true, 0},
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, false)
			re.put(t, 200, map[string]any{"confirm_auto": true, "number": re.number(map[string]any{"auto": true, "audience": c.audience})})
			if name != "dikenal, ternyata bukan lead" {
				re.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6285555555555", Name: "Pak Joko"}})
			}
			re.hook(t, "false_"+lid+"_Z", lid, "", c.body, nil)
			re.tick(20 * time.Second)
			re.wantSent(t, 0)
			if c.known {
				re.waha.mu.Lock()
				re.waha.lidPN = map[string]string{lid: "6285555555555@c.us"}
				re.waha.mu.Unlock()
			}
			for range 10 {
				re.tick(20 * time.Second)
			}
			re.wantSent(t, c.sent)
			if re.asked() != c.sent {
				t.Errorf("AI dipanggil %d kali", re.asked())
			}
			if out, _ := re.app.Store.OptedOut(ctx, "6285555555555"); out != (c.body == "STOP") {
				t.Errorf("STOP tercatat: %v", out)
			}
			h := re.history(t)
			if c.status == "" && len(h) != 0 || c.status != "" && (len(h) != 1 || h[0].Status != c.status) {
				t.Errorf("riwayat: %+v", h)
			}
		})
	}
}

func TestAutoBalasYangDiabaikan(t *testing.T) {
	const mama = "6281333344444"
	old := map[string]any{"timestamp": time.Date(2026, 12, 2, 9, 0, 0, 0, app.WIB).Unix()}
	for name, send := range map[string]func(re *replyEnv, c string){
		"grup":      func(re *replyEnv, c string) { re.hook(t, "false_1@g.us_G", "1@g.us", "", "halo semua", nil) },
		"status":    func(re *replyEnv, c string) { re.hook(t, "false_s_S", "status@broadcast", "", "halo", nil) },
		"saluran":   func(re *replyEnv, c string) { re.hook(t, "false_n_N", "9@newsletter", "", "halo", nil) },
		"siaran":    func(re *replyEnv, c string) { re.hook(t, "false_b_B", "9@broadcast", "", "halo", nil) },
		"chat lama": func(re *replyEnv, c string) { re.hook(t, "false_"+c+"_LAMA", c, "", "halo", old) },
		"tanpa waktu": func(re *replyEnv, c string) {
			re.hook(t, "false_"+c+"_NOL", c, "", "halo", map[string]any{"timestamp": 0})
		},
		"kosong": func(re *replyEnv, c string) { re.hook(t, "false_"+c+"_KOSONG", c, "", "", nil) },
		"STOP":   func(re *replyEnv, c string) { re.in(t, "STOP", "STOP") },
		"chat pribadi": func(re *replyEnv, c string) {
			re.hook(t, "false_"+mama+"@c.us_M", mama+"@c.us", "", "nak, sudah makan?", nil)
		},
		"pesan kita sendiri": func(re *replyEnv, c string) { re.out(t, "KITA", "halo") },
		"nomor kita yang lain": func(re *replyEnv, c string) {
			re.app.Store.ImportLeads(context.Background(), []store.Lead{{Phone: "6281111111111"}})
			re.hook(t, "false_6281111111111@c.us_K", "6281111111111@c.us", "", "halo", nil)
		},
		"balasan otomatis": func(re *replyEnv, c string) {
			re.in(t, "AUTO", "Terima kasih telah menghubungi Toko Maju. Kami akan segera membalas pesan Anda.")
		},
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			send(re, re.lead.Phone+"@c.us")
			re.tick(time.Minute)
			re.tick(time.Hour)
			if re.asked() != 0 || len(re.kiriman()) != 0 {
				t.Errorf("AI %d kali, kiriman %v", re.asked(), re.kiriman())
			}
			if st := re.state(t); len(st.NeedsHuman) != 0 || len(st.Open) != 0 {
				t.Errorf("%+v", st)
			}
		})
	}
	// Chat pribadi tidak meninggalkan salinan di riwayat auto balas.
	re := setupReply(t, true)
	re.hook(t, "false_"+mama+"@c.us_M", mama+"@c.us", "", "nak, sudah makan?", nil)
	re.tick(time.Minute)
	if h := re.history(t); len(h) != 0 {
		t.Fatalf("%+v", h)
	}
	// Ditandai minat, atau pengaturannya diperluas: dibalas.
	l, _ := re.app.Store.GetLeadByPhone(context.Background(), mama)
	minat := "minat"
	re.app.Store.UpdateLead(context.Background(), l.ID, store.LeadUpdate{Status: &minat})
	re.hook(t, "false_"+mama+"@c.us_M2", mama+"@c.us", "", "halo", nil)
	re.tick(time.Minute)
	re.wantSent(t, 1)
}

func TestAutoBalasOptOut(t *testing.T) {
	// Setelah draft ditulis: draftnya batal, dan tidak bisa disetujui.
	re := setupReply(t, false)
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	id := re.state(t).Open[0].ID
	re.in(t, "B", "jangan chat saya lagi")
	if len(re.state(t).Open) != 0 {
		t.Fatal("draft harus batal")
	}
	if code := re.call("POST", fmt.Sprintf("/api/autoreply/drafts/%d/approve", id), nil, nil); code != 400 {
		t.Fatalf("setujui: %d", code)
	}
	re.tick(time.Minute)
	re.wantSent(t, 0)

	// Dicatat dari tempat lain setelah disetujui.
	re2 := setupReply(t, false)
	re2.in(t, "A", "halo")
	re2.tick(20 * time.Second)
	re2.call("POST", fmt.Sprintf("/api/autoreply/drafts/%d/approve", re2.state(t).Open[0].ID), nil, nil)
	re2.app.Store.OptOut(context.Background(), re2.lead.Phone, re2.now.Unix())
	re2.tick(time.Minute)
	re2.wantSent(t, 0)
	// Selagi AI menulis.
	re3 := setupReply(t, true)
	re3.in(t, "A", "halo")
	re3.ai.during = func() { re3.app.Store.OptOut(context.Background(), re3.lead.Phone, re3.now.Unix()) }
	re3.tick(20 * time.Second)
	re3.wantSent(t, 0)
}

// AI gagal, tidak tahu, atau menulis hal di luar fakta: tidak dikirim,
// diserahkan ke CS dengan alasannya.
func TestAutoBalasSerahkanKeCS(t *testing.T) {
	for name, c := range map[string]struct {
		answer, body, reason, draft string
		status, asks                int
		more                        map[string]any
	}{
		"tidak tahu":          {answer: answer("", map[string]any{"can_answer": false}), reason: "tidak tahu", asks: 1},
		"minta orang":         {answer: answer("Baik", map[string]any{"needs_human": true, "human_reason": "Minta bicara dengan admin"}), reason: "Minta bicara", draft: "Baik", asks: 1},
		"harga karangan":      {answer: answer("Biayanya 99.000 saja", nil), reason: "99.000", draft: "Biayanya 99.000 saja", asks: 1},
		"link karangan":       {answer: answer("Daftar di bit.ly/promo", nil), reason: "link", draft: "Daftar di bit.ly/promo", asks: 1},
		"isian kosong":        {answer: answer("Halo [nama]", nil), reason: "isian", draft: "Halo [nama]", asks: 1},
		"bukan JSON":          {answer: "Halo Bu", reason: "AI gagal", asks: 2},
		"JSON tidak lengkap":  {answer: `{"reply":"Halo"}`, reason: "AI gagal", asks: 2},
		"penyedia gangguan":   {status: 500, reason: "AI gagal", asks: 1},
		"hanya lampiran":      {body: "-", more: map[string]any{"body": "", "hasMedia": true}, reason: "lampiran", asks: 0},
		"dinilai bot oleh AI": {answer: answer("", map[string]any{"classification": "automated_menu"}), asks: 1},
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			re.ai.mu.Lock()
			re.ai.reply, re.ai.status = c.answer, c.status
			re.ai.mu.Unlock()
			p := re.lead.Phone + "@c.us"
			re.hook(t, "false_"+p+"_Q", p, "", "ada diskon?", c.more)
			re.tick(20 * time.Second)
			re.tick(time.Hour)
			re.wantSent(t, 0)
			if re.asked() != c.asks {
				t.Errorf("AI dipanggil %d, harusnya %d", re.asked(), c.asks)
			}
			st, h := re.state(t), re.history(t)
			if c.reason == "" {
				if len(st.NeedsHuman) != 0 || h[0].Status != "discarded" {
					t.Fatalf("%+v", h)
				}
				return
			}
			if len(st.NeedsHuman) != 1 || !strings.Contains(st.NeedsHuman[0].Reason, c.reason) || st.NeedsHuman[0].Body != c.draft || len(h) != 1 {
				t.Fatalf("%+v", st.NeedsHuman)
			}
			if (c.asks == 2 || c.status != 0) != (h[0].Error != "") {
				t.Errorf("error: %q", h[0].Error)
			}
			// Selesai sendiri begitu CS membalas.
			re.out(t, "CS", "saya cek dulu ya Bu")
			if n := len(re.state(t).NeedsHuman); n != 0 {
				t.Errorf("masih %d di daftar CS", n)
			}
		})
	}
}

func TestAutoBalasModeDraft(t *testing.T) {
	re := setupReply(t, false)
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	re.wantSent(t, 0)
	d := re.state(t).Open
	if len(d) != 1 || d[0].Status != "review" || d[0].Body != "Baik Bu, kami bantu ya." || d[0].Name != "Ibu Rina" {
		t.Fatalf("%+v", d)
	}
	path := fmt.Sprintf("/api/autoreply/drafts/%d/", d[0].ID)
	if code := re.call("POST", path+"approve", map[string]string{"body": "Halo Bu, dengan Sari."}, nil); code != 204 {
		t.Fatalf("setujui: %d", code)
	}
	re.tick(time.Second)
	if got := re.wantSent(t, 1); got[0]["text"] != "Halo Bu, dengan Sari." {
		t.Fatalf("%v", got)
	}
	if code := re.call("POST", path+"approve", nil, nil); code != 400 {
		t.Fatalf("yang terkirim tidak bisa disetujui lagi: %d", code)
	}

	// Kontak menulis lagi sebelum draftnya terkirim: draft lama diganti.
	re.now = re.now.Add(time.Minute)
	re.in(t, "B", "biayanya?")
	re.tick(20 * time.Second)
	old := re.state(t).Open[0].ID
	re.in(t, "C", "eh jadwalnya?")
	re.tick(20 * time.Second)
	d = re.state(t).Open
	if len(d) != 1 || d[0].ID == old {
		t.Fatalf("%+v", d)
	}
	if code := re.call("POST", fmt.Sprintf("/api/autoreply/drafts/%d/approve", old), nil, nil); code != 400 {
		t.Fatalf("draft lama: %d", code)
	}
	// Dibuang.
	if code := re.call("POST", fmt.Sprintf("/api/autoreply/drafts/%d/discard", d[0].ID), nil, nil); code != 204 {
		t.Fatalf("buang: %d", code)
	}
	// Tidak ditinjau terlalu lama: kedaluwarsa, tapi pertanyaannya tetap terlihat.
	re.in(t, "D", "halo?")
	re.tick(20 * time.Second)
	re.tick(13 * time.Hour)
	st := re.state(t)
	if len(st.Open) != 0 || len(st.NeedsHuman) != 1 || !strings.Contains(st.NeedsHuman[0].Reason, "Kedaluwarsa") {
		t.Fatalf("%+v", st)
	}
	re.tick(time.Minute)
	re.wantSent(t, 1)

	// Teks yang tertahan di daftar CS bisa dikirim setelah disetujui.
	re2 := setupReply(t, true)
	re2.say(answer("Biayanya 99.000", nil))
	re2.in(t, "A", "biaya?")
	re2.tick(20 * time.Second)
	id := re2.state(t).NeedsHuman[0].ID
	re2.call("POST", fmt.Sprintf("/api/autoreply/drafts/%d/approve", id), map[string]string{"body": "Biayanya 150.000"}, nil)
	re2.tick(time.Second)
	if got := re2.wantSent(t, 1); got[0]["text"] != "Biayanya 150.000" {
		t.Fatalf("%v", got)
	}
}

// Kiriman yang hasilnya tidak pasti tidak diulang, juga setelah server mulai
// ulang; webhook-nya kemudian membuktikan pesannya sampai.
func TestAutoBalasTidakPasti(t *testing.T) {
	re := setupReply(t, true)
	re.drop(true)
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	re.drop(false)
	re.tick(time.Minute)
	re.wantSent(t, 1)
	if n := re.state(t).NeedsHuman; len(n) != 1 || n[0].Status != "uncertain" {
		t.Fatalf("%+v", n)
	}
	re.out(t, "GEMA", "Baik Bu, kami bantu ya.")
	if st := re.state(t); len(st.NeedsHuman) != 0 || len(st.Paused) != 0 || re.history(t)[0].Status != "sent" {
		t.Fatalf("%+v", st)
	}

	// Server mati selagi mengirim dan selagi menulis.
	re2 := setupReply(t, true)
	re2.in(t, "A", "halo")
	re2.now = re2.now.Add(20 * time.Second)
	ctx := context.Background()
	j, err := re2.app.Store.ClaimWrite(ctx, re2.now)
	if err != nil {
		t.Fatal(err)
	}
	reopen := func() *store.Store {
		s, err := store.Open(re2.app.Cfg.DBPath)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	reopen().Close()
	if j, _ = re2.app.Store.GetReply(ctx, j.ID); j.Status != "waiting" {
		t.Fatalf("yang sedang ditulis harus antre lagi: %s", j.Status)
	}
	j, _ = re2.app.Store.ClaimWrite(ctx, re2.now)
	j.Body = "Halo"
	re2.app.Store.FinishWrite(ctx, j, store.ReplyReady, "", re2.now)
	if ok, err := re2.app.Store.ClaimSend(ctx, j.ID, 0, re2.now); !ok || err != nil {
		t.Fatal(ok, err)
	}
	reopen().Close()
	re2.tick(time.Minute)
	re2.wantSent(t, 0)
	if h := re2.history(t); len(h) != 1 || h[0].Status != "uncertain" {
		t.Fatalf("%+v", h)
	}
}

func TestAutoBalasGagalKirim(t *testing.T) {
	re := setupReply(t, true)
	re.waha.refused = map[string]bool{"nomor1": true}
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	n := re.state(t).NeedsHuman
	if len(n) != 1 || n[0].Reason != "Gagal terkirim." || n[0].Body == "" || n[0].Error == "" {
		t.Fatalf("%+v", n)
	}
}

// Dimatikan, dijeda, atau mode diubah tepat sebelum kirim.
func TestAutoBalasDihentikanTepatWaktu(t *testing.T) {
	for name, c := range map[string]struct {
		stop   func(re *replyEnv)
		review bool
	}{
		"dimatikan umum": {func(re *replyEnv) { re.put(t, 200, map[string]any{"enabled": false}) }, false},
		"nomor dimatikan": {func(re *replyEnv) {
			re.put(t, 200, map[string]any{"number": re.number(map[string]any{"enabled": false})})
		}, false},
		"pindah ke draft": {func(re *replyEnv) { re.put(t, 200, map[string]any{"number": re.number(map[string]any{"auto": false})}) }, true},
		"kontak dijeda": {func(re *replyEnv) {
			re.call("POST", "/api/autoreply/pause", map[string]any{"lead_id": re.lead.ID}, nil)
		}, false},
		"nomor dijeda": {func(re *replyEnv) {
			re.call("POST", "/api/autoreply/pause", map[string]any{"session": "nomor1", "minutes": 60}, nil)
		}, false},
		"nomor dihapus": {func(re *replyEnv) {
			if err := re.app.DeleteSession(context.Background(), "vps1", "nomor1"); err != nil {
				t.Error(err)
			}
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			// Selagi AI menulis.
			re := setupReply(t, true)
			re.in(t, "A", "halo")
			re.ai.during = func() { c.stop(re) }
			re.tick(20 * time.Second)
			re.tick(time.Minute)
			re.wantSent(t, 0)
			st := re.state(t)
			if c.review && (len(st.Open) != 1 || st.Open[0].Status != "review") || !c.review && len(st.NeedsHuman) != 1 {
				t.Errorf("%+v", st)
			}
			// Tepat sebelum mengambil giliran kirim, saat riwayat WAHA dibaca.
			re = setupReply(t, true)
			calls := 0
			re.waha.onCall = func(what string) {
				if what == "messages" {
					if calls++; calls == 2 {
						c.stop(re)
					}
				}
			}
			re.in(t, "A", "halo")
			re.tick(20 * time.Second)
			re.tick(time.Minute)
			re.wantSent(t, 0)
		})
	}
	// Webhook dilepas setelah pesannya masuk.
	re := setupReply(t, true)
	re.in(t, "A", "halo")
	if _, err := re.app.SetWebhook(context.Background(), "vps1", "nomor1", false); err != nil {
		t.Fatal(err)
	}
	re.tick(20 * time.Second)
	re.wantSent(t, 0)
}

// Berubah di antara pengecekan terakhir dan pengambilan giliran kirim, tanpa
// lewat webhook: hanya syarat di perintah pengambilan yang bisa menahannya.
func TestAutoBalasSyaratSaatMengambilGiliran(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]func(re *replyEnv){
		"STOP": func(re *replyEnv) { re.app.Store.OptOut(ctx, re.lead.Phone, re.now.Unix()) },
		"CS menulis dari HP, webhook terlewat": func(re *replyEnv) {
			c := re.lead.Phone + "@c.us"
			re.waha.history = map[string][]map[string]any{c: {{"id": "true_" + c + "_LEWAT", "timestamp": re.now.Unix(), "to": c, "fromMe": true, "body": "saya bantu ya"}}}
		},
		"leads dihapus": func(re *replyEnv) { re.app.Store.DeleteLeads(ctx, []int64{re.lead.ID}) },
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			calls := 0
			re.waha.onCall = func(what string) {
				if what == "messages" {
					if calls++; calls == 2 {
						change(re)
					}
				}
			}
			re.in(t, "A", "halo")
			re.tick(20 * time.Second)
			re.tick(time.Minute)
			if calls < 2 {
				t.Fatal("riwayat WAHA harus dibaca lagi sebelum kirim")
			}
			re.wantSent(t, 0)
		})
	}
}

func TestAutoBalasJeda(t *testing.T) {
	re := setupReply(t, true)
	pause := func(body map[string]any) {
		t.Helper()
		if code := re.call("POST", "/api/autoreply/pause", body, nil); code != 200 {
			t.Fatalf("jeda %v: %d", body, code)
		}
	}
	chat := func() app.ChatReplyState {
		var st app.ChatReplyState
		re.call("GET", fmt.Sprintf("/api/autoreply/chat?server=vps1&session=nomor1&lead_id=%d", re.lead.ID), nil, &st)
		return st
	}
	if st := chat(); !st.Available || st.Paused {
		t.Fatalf("%+v", st)
	}
	pause(map[string]any{"lead_id": re.lead.ID, "minutes": 30})
	if st := chat(); !st.Paused || st.Until != re.now.Add(30*time.Minute).Unix() {
		t.Fatalf("%+v", st)
	}
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	re.wantSent(t, 0)
	re.now = re.now.Add(31 * time.Minute)
	re.in(t, "B", "halo")
	re.tick(20 * time.Second)
	re.wantSent(t, 1)
	// Seluruh nomor, sampai dilanjutkan.
	pause(map[string]any{"session": "nomor1"})
	re.now = re.now.Add(48 * time.Hour)
	re.in(t, "C", "halo")
	re.tick(20 * time.Second)
	re.wantSent(t, 1)
	if st := re.state(t); len(st.Paused) != 1 || st.Paused[0].Until != -1 || st.Numbers[0].Active {
		t.Fatalf("%+v", st)
	}
	pause(map[string]any{"session": "nomor1", "resume": true})
	re.in(t, "D", "halo")
	re.tick(20 * time.Second)
	re.wantSent(t, 2)
}

// Dua bot saling membalas: berhenti setelah batasnya, dijeda, dan CS diberi tahu.
func TestAutoBalasCegahSalingBalas(t *testing.T) {
	re := setupReply(t, true)
	re.put(t, 200, map[string]any{"max_per_hour": 3})
	for i := range 6 {
		re.in(t, fmt.Sprint("BOT", i), "Silakan pilih menu")
		re.tick(30 * time.Second)
	}
	re.wantSent(t, 3)
	st := re.state(t)
	if len(st.Paused) != 1 || len(st.NeedsHuman) != 1 || !strings.Contains(st.NeedsHuman[0].Reason, "bot") || re.asked() != 3 {
		t.Fatalf("%+v, AI %d", st, re.asked())
	}
	_, r := re.callTool(t, "/mcp/admin", "token-admin", "audit_log", map[string]any{})
	if text, _ := resultText(t, r); !strings.Contains(text, "auto_balas_dijeda") {
		t.Error("jeda karena bot harus tercatat di audit log")
	}
}

func TestAutoBalasBatasDanJam(t *testing.T) {
	re := setupReply(t, true)
	re.put(t, 200, map[string]any{"ai_per_day": 1})
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	re.in(t, "B", "halo lagi")
	re.tick(20 * time.Second)
	re.wantSent(t, 1)
	if n := re.state(t).NeedsHuman; re.asked() != 1 || len(n) != 1 || !strings.Contains(n[0].Reason, "Batas") {
		t.Fatalf("%+v", n)
	}
	re = setupReply(t, true) // jam 10 WIB
	re.put(t, 200, map[string]any{"number": re.number(map[string]any{"start_hour": 11, "end_hour": 20})})
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	re.wantSent(t, 0)
	if n := re.state(t).NeedsHuman; re.asked() != 0 || len(n) != 1 || !strings.Contains(n[0].Reason, "jam aktif") {
		t.Fatalf("%+v", n)
	}
	// Server mati lama: pesannya tidak dijawab terlambat.
	re = setupReply(t, true)
	re.in(t, "A", "halo")
	re.tick(2 * time.Hour)
	re.wantSent(t, 0)
	if n := re.state(t).NeedsHuman; len(n) != 1 || !strings.Contains(n[0].Reason, "Terlambat") {
		t.Fatalf("%+v", n)
	}
}

// Dua kontak bersamaan di satu nomor: ada jeda di antara kirimannya.
func TestAutoBalasJedaAntarKontak(t *testing.T) {
	re := setupReply(t, true)
	re.app.Store.ImportLeads(context.Background(), []store.Lead{{Phone: "6285555555555", Name: "Pak Joko"}})
	re.in(t, "A", "halo")
	re.hook(t, "false_6285555555555@c.us_J", "6285555555555@c.us", "", "halo", nil)
	re.tick(20 * time.Second)
	re.wantSent(t, 1)
	re.tick(5 * time.Second)
	re.wantSent(t, 2)
}

// Persona berbeda tiap nomor.
func TestAutoBalasPersonaPerNomor(t *testing.T) {
	re := setupReply(t, true)
	var p store.Persona
	re.call("POST", "/api/personas", map[string]any{"name": "Tegas", "instructions": "Bicara singkat dan tegas."}, &p)
	re.put(t, 200, map[string]any{"confirm_auto": true, "number": re.number(map[string]any{"persona_id": p.ID})})
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	if ask := re.ai.asked[len(re.ai.asked)-1]; !strings.Contains(ask, "singkat dan tegas") || strings.Contains(ask, "Bicara hangat") {
		t.Fatal("persona nomor tidak dipakai")
	}
	for path, id := range map[string]int64{"/api/personas/": p.ID, "/api/ai/providers/": re.prov.ID} {
		if code := re.call("DELETE", fmt.Sprint(path, id), nil, nil); code != 400 {
			t.Errorf("%s yang dipakai auto balas tidak boleh dihapus: %d", path, code)
		}
	}
}

// Dashboard: mengaktifkan pengiriman otomatis harus disetujui secara eksplisit.
func TestAutoBalasKonfirmasiHTTP(t *testing.T) {
	re := setupReply(t, false)
	for name, body := range map[string]map[string]any{
		"mode otomatis":   {"number": re.number(map[string]any{"auto": true})},
		"dengan audience": {"number": re.number(map[string]any{"auto": true, "audience": "semua"})},
	} {
		out := re.put(t, 409, body)
		if out["confirm_required"] != true || re.state(t).Numbers[0].Auto {
			t.Fatalf("%s: %v", name, out)
		}
	}
	re.put(t, 200, map[string]any{"confirm_auto": true, "number": re.number(map[string]any{"auto": true})})
	// Memperluas yang dibalas juga menambah kiriman tanpa ditinjau.
	if out := re.put(t, 409, map[string]any{"number": re.number(map[string]any{"audience": "semua"})}); !strings.Contains(fmt.Sprint(out["effects"]), "SEMUA") {
		t.Fatalf("%v", out)
	}
	re.put(t, 200, map[string]any{"enabled": false}) // mematikan langsung
	re.put(t, 409, map[string]any{"enabled": true})
	re.put(t, 200, map[string]any{"number": re.number(map[string]any{"enabled": false})})
	re.put(t, 200, map[string]any{"enabled": true}) // tidak ada nomor otomatis yang menyala
	re.put(t, 409, map[string]any{"number": re.number(map[string]any{"enabled": true})})
	for name, n := range map[string]map[string]any{
		"jeda terlalu pendek": {"delay_seconds": 1}, "tunggu di bawah jeda": {"delay_seconds": 60, "max_wait_seconds": 30},
		"jam terbalik": {"start_hour": 20, "end_hour": 8}, "audience": {"audience": "grup"}, "persona": {"persona_id": 999},
	} {
		if out := re.put(t, 400, map[string]any{"number": re.number(n)}); out["error"] == "" {
			t.Errorf("%s: %v", name, out)
		}
	}
	re.put(t, 400, map[string]any{"number": map[string]any{"server": "vps1", "session": "asing", "enabled": true, "persona_id": re.persona}})
}

func TestMCPAutoBalas(t *testing.T) {
	re := setupReply(t, false)
	tool := func(name string, args map[string]any) (string, bool) {
		t.Helper()
		_, r := re.callTool(t, "/mcp/admin", "token-admin", name, args)
		return resultText(t, r)
	}
	code := func(text string) string {
		t.Helper()
		var p app.ReplyPreview
		if err := json.Unmarshal([]byte(text), &p); err != nil || p.Applied || p.ConfirmCode == "" || len(p.Effects) == 0 {
			t.Fatalf("harus pratinjau: %s", text)
		}
		return p.ConfirmCode
	}
	auto := map[string]any{"session": "nomor1", "mode": "otomatis"}
	with := func(args map[string]any, code string) map[string]any {
		out := map[string]any{"confirm_code": code}
		for k, v := range args {
			out[k] = v
		}
		return out
	}
	text, _ := tool("configure_auto_reply", auto)
	c := code(text)
	if !strings.Contains(text, "TANPA ditinjau") || re.state(t).Numbers[0].Auto {
		t.Fatalf("pratinjau: %s", text)
	}
	// Kode hanya untuk perubahan itu, dan hangus begitu dipakai.
	if text, isErr := tool("configure_auto_reply", with(map[string]any{"session": "nomor1", "mode": "otomatis", "audience": "semua"}, c)); !isErr {
		t.Fatalf("perubahan lain: %s", text)
	}
	if _, isErr := tool("configure_auto_reply", with(auto, c)); !isErr {
		t.Fatal("kode yang sudah hangus tidak boleh dipakai")
	}
	text, _ = tool("configure_auto_reply", auto)
	c = code(text)
	re.now = re.now.Add(11 * time.Minute)
	if _, isErr := tool("configure_auto_reply", with(auto, c)); !isErr {
		t.Fatal("kode kedaluwarsa")
	}
	// Keadaan berubah setelah pratinjau: pratinjaunya tidak berlaku lagi.
	text, _ = tool("configure_auto_reply", auto)
	c = code(text)
	tool("configure_auto_reply", map[string]any{"session": "nomor1", "delay_seconds": 30})
	if _, isErr := tool("configure_auto_reply", with(auto, c)); !isErr {
		t.Fatal("pratinjau basi")
	}
	text, _ = tool("configure_auto_reply", auto)
	if text, isErr := tool("configure_auto_reply", with(auto, code(text))); isErr || !re.state(t).Numbers[0].Auto {
		t.Fatalf("terapkan: %s", text)
	}

	// Saklar: mematikan langsung, menyalakan lagi butuh kode.
	if text, isErr := tool("toggle_auto_reply", map[string]any{"enabled": false}); isErr || re.state(t).Config.Enabled {
		t.Fatalf("matikan: %s", text)
	}
	text, _ = tool("toggle_auto_reply", map[string]any{"enabled": true})
	c = code(text)
	if re.state(t).Config.Enabled {
		t.Fatal("belum boleh menyala")
	}
	if text, isErr := tool("toggle_auto_reply", map[string]any{"enabled": true, "confirm_code": c}); isErr || !re.state(t).Config.Enabled {
		t.Fatalf("nyalakan: %s", text)
	}
	tool("toggle_auto_reply", map[string]any{"enabled": false, "session": "nomor1"})
	text, _ = tool("toggle_auto_reply", map[string]any{"enabled": true, "session": "nomor1"})
	code(text)
	// Kembali ke draft langsung berlaku.
	tool("configure_auto_reply", map[string]any{"session": "nomor1", "mode": "draft"})
	tool("toggle_auto_reply", map[string]any{"enabled": true, "session": "nomor1"})
	if n := re.state(t).Numbers[0]; n.Auto || !n.Enabled || n.Delay != 30 {
		t.Fatalf("%+v", n)
	}

	for name, args := range map[string]map[string]any{
		"toggle_auto_reply":    {},
		"configure_auto_reply": {"mode": "otomatis"},
		"pause_auto_reply":     {"lead_id": "abc", "session": "nomor1"},
		"test_auto_reply":      {},
	} {
		if text, isErr := tool(name, args); !isErr {
			t.Errorf("%s %v harus ditolak: %s", name, args, text)
		}
	}
	if text, isErr := tool("configure_auto_reply", map[string]any{"session": "nomor1", "delay_seconds": "20"}); !isErr {
		t.Errorf("jenis salah harus ditolak: %s", text)
	}

	re.in(t, "A", "pesan rahasia pelanggan")
	re.tick(30 * time.Second)
	text, _ = tool("auto_reply_status", nil)
	if !strings.Contains(text, `"open_total": 1`) || strings.Contains(text, aiKey) {
		t.Fatalf("status: %s", text)
	}
	if text, isErr := tool("pause_auto_reply", map[string]any{"lead_id": re.lead.ID, "minutes": 60}); isErr || !strings.Contains(text, "Ibu Rina") || len(re.state(t).Paused) != 1 {
		t.Fatalf("jeda: %s", text)
	}
	if text, _ := tool("auto_reply_history", map[string]any{"lead_id": re.lead.ID}); !strings.Contains(text, `"handover"`) || !strings.Contains(text, `"tokens_in": 1000`) {
		t.Fatalf("riwayat: %s", text)
	}
	tool("pause_auto_reply", map[string]any{"lead_id": re.lead.ID, "resume": true})
	if len(re.state(t).Paused) != 0 {
		t.Fatal("harus dilanjutkan")
	}
	tool("test_auto_reply", map[string]any{"message": "teks simulasi rahasia", "lead_id": re.lead.ID})

	log, _ := tool("audit_log", nil)
	for _, want := range []string{`"configure_auto_reply"`, `"toggle_auto_reply"`, `"pause_auto_reply"`, "pratinjau", "dikonfirmasi", "diterapkan", "PUT /api/autoreply"} {
		if !strings.Contains(log, want) {
			t.Errorf("audit log tidak memuat %s", want)
		}
	}
	for _, bad := range []string{aiKey, "pesan rahasia pelanggan", "teks simulasi rahasia", "kami bantu ya", "auto_reply_status", c} {
		if strings.Contains(log, bad) {
			t.Errorf("audit log memuat %q", bad)
		}
	}
	// Token harian hanya melihat.
	for _, name := range []string{"configure_auto_reply", "toggle_auto_reply", "test_auto_reply", "pause_auto_reply"} {
		if _, r := re.callTool(t, "/mcp", "token-harian", name, map[string]any{"enabled": false}); r["error"] == nil {
			t.Errorf("%s tidak boleh ada di token harian", name)
		}
	}
	for _, name := range []string{"auto_reply_status", "auto_reply_history"} {
		_, r := re.callTool(t, "/mcp", "token-harian", name, nil)
		if text, isErr := resultText(t, r); isErr {
			t.Errorf("%s: %s", name, text)
		}
	}
	re.wantSent(t, 0)
}

func TestAutoBalasCoba(t *testing.T) {
	re := setupReply(t, false)
	try := func(body map[string]any) app.ReplyTest {
		t.Helper()
		var out app.ReplyTest
		if code := re.call("POST", "/api/autoreply/test", body, &out); code != 200 {
			t.Fatalf("coba %v: %d", body, code)
		}
		return out
	}
	if r := try(map[string]any{"message": "halo", "lead_id": re.lead.ID}); r.Result != "draft" || r.Reply == "" || len(r.Blockers) != 0 || !r.AICalled || r.TokensIn != 1000 {
		t.Fatalf("%+v", r)
	}
	if ask := re.ai.asked[len(re.ai.asked)-1]; !strings.Contains(ask, "ada yang bisa dibantu") || strings.Contains(ask, re.lead.Phone) {
		t.Fatal("riwayat leads harus dipakai, tanpa nomornya")
	}
	re.say(answer("Biayanya 77.000", nil))
	if r := try(map[string]any{"message": "biaya?"}); r.Result != "serahkan_ke_cs" || !strings.Contains(r.Reason, "77.000") {
		t.Fatalf("%+v", r)
	}
	n := re.asked()
	if r := try(map[string]any{"message": "STOP"}); r.Result != "tidak_dibalas" || r.AICalled {
		t.Fatalf("%+v", r)
	}
	// Chat pribadi tidak dikirim ke AI walau hanya mencoba.
	re.hook(t, "false_6281333344444@c.us_M", "6281333344444@c.us", "", "nak", nil)
	mama, _ := re.app.Store.GetLeadByPhone(context.Background(), "6281333344444")
	if r := try(map[string]any{"message": "nak sudah makan?", "lead_id": mama.ID}); r.Result != "tidak_dibalas" || r.AICalled || len(r.Blockers) == 0 || re.asked() != n {
		t.Fatalf("%+v", r)
	}
	re.put(t, 200, map[string]any{"enabled": false})
	re.call("POST", "/api/autoreply/pause", map[string]any{"lead_id": re.lead.ID}, nil)
	if r := try(map[string]any{"message": "halo", "lead_id": re.lead.ID}); len(r.Blockers) != 2 {
		t.Fatalf("%+v", r)
	}
	re.tick(time.Hour)
	if st := re.state(t); len(st.Open)+len(st.NeedsHuman)+len(re.history(t))+len(re.kiriman()) != 0 {
		t.Fatalf("simulasi tidak boleh meninggalkan pekerjaan: %+v", st)
	}
}

// Biaya dan ingatan pelanggan.
func TestAutoBalasBiayaDanIngatan(t *testing.T) {
	re := setupReply(t, true)
	re.call("PUT", fmt.Sprintf("/api/ai/providers/%d", re.prov.ID), map[string]any{"name": "Utama", "kind": "custom", "base_url": re.ai.url, "model": "model-a", "price_in": 2.0, "price_out": 10.0}, nil)
	re.app.SaveMemory(context.Background(), re.lead.ID, "Mencari les untuk anak kelas enam", nil)
	re.in(t, "A", "halo")
	re.tick(20 * time.Second)
	h := re.history(t)
	if len(h) != 1 || h[0].CostUSD == nil || *h[0].CostUSD < 0.00299 || *h[0].CostUSD > 0.00301 {
		t.Fatalf("biaya: %+v", h)
	}
	if ask := re.ai.asked[len(re.ai.asked)-1]; !strings.Contains(ask, "anak kelas enam") {
		t.Error("ingatan harus ikut dikirim")
	}
	rows, _ := re.app.Store.AIUsageSummary(context.Background(), re.start)
	found := false
	for _, r := range rows {
		found = found || r.Purpose == "auto_balas" && r.Calls == 1
	}
	if !found {
		t.Errorf("pemakaian: %+v", rows)
	}
	// Chat dihapus dari dashboard: salinannya di auto balas ikut hilang.
	if code := re.call("DELETE", "/api/inbox/chats?server=vps1&session=nomor1&chat="+re.lead.Phone+"@c.us", nil, nil); code >= 300 {
		t.Fatalf("hapus chat: %d", code)
	}
	if h := re.history(t); len(h) != 0 {
		t.Fatalf("%+v", h)
	}
}
