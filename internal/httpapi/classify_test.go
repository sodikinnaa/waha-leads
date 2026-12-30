package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Kasus dari audit production. Isi pesannya disusun ulang dari ringkasan audit,
// bukan salinan chat aslinya.
const (
	lavenderForm = "Halo, selamat datang di Bimbel Lavender! Silakan isi formulir pendaftaran:\nNama siswa:\nKelas:\nAsal sekolah:\nProgram yang diminati:"
	sparksMenu   = "Welcome to Sparks English! Reply with a number:\n1. Course info\n2. Registration\n3. Talk to us"
	sparksTeam   = "Untuk kerja sama silakan hubungi tim partnership kami di partnership@example.com ya."
	fikriPromo   = "PROMO Nurul Fikri Malaka Sari! Diskon pendaftaran untuk kelas 6, 9, dan 12. Daftar sekarang!"
	fikriAdmin   = "Penawarannya seperti apa ya kak? Boleh dijelaskan?"
	nusaGreeting = "Halo, dengan CS Nusa Privat. Ada yang bisa kami bantu?"
	nusaMore     = "Kakak dari mana ya?"
)

func classified(class, why, reply string, over map[string]any) string {
	m := map[string]any{"classification": class, "classification_reason": why}
	for k, v := range over {
		m[k] = v
	}
	return answer(reply, m)
}

// decision: keputusan terakhir di jejak kontak.
func (re *replyEnv) decision(t *testing.T) store.TraceDecision {
	t.Helper()
	list, err := re.app.Store.ContactTrace(context.Background(), "vps1", "nomor1", re.lead.Phone, 50)
	if err != nil {
		t.Fatal(err)
	}
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Decision != nil {
			return *list[i].Decision
		}
	}
	t.Fatalf("tidak ada keputusan: %+v", list)
	return store.TraceDecision{}
}

func (re *replyEnv) lastAsk() string {
	re.ai.mu.Lock()
	defer re.ai.mu.Unlock()
	return re.ai.asked[len(re.ai.asked)-1]
}

// Pesan mesin tidak dibalas otomatis, tapi CS tetap bisa meminta draftnya.
func TestKlasifikasiPesanMesin(t *testing.T) {
	for name, c := range map[string]struct {
		in, class, status string
	}{
		"Bimbel Lavender": {lavenderForm, app.ClassForm, store.ReplyDiscarded},
		"Sparks menu":     {sparksMenu, app.ClassMenu, store.ReplyDiscarded},
		"Sparks redirect": {sparksTeam, app.ClassRedirect, store.ReplyHandover},
		"Fikri promo":     {fikriPromo, app.ClassGreeting, store.ReplyDiscarded},
		"tutup":           {"Mohon maaf kami tutup, buka lagi besok jam 8.", app.ClassAway, store.ReplyDiscarded},
		"tidak pasti":     {"ok", app.ClassUnknown, store.ReplyReview},
		"jenis asing":     {"ok", "robot", store.ReplyReview},
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			// Walau AI menulis balasan dan yakin bisa menjawab, kode yang memutuskan.
			re.say(classified(c.class, "Kalimat baku", "Halo Kak, boleh disambungkan dengan timnya?", nil))
			re.in(t, "A", c.in)
			re.tick(30 * time.Second)
			re.tick(time.Minute)
			re.wantSent(t, 0)
			list := append(re.history(t), re.state(t).Open...)
			if len(list) != 1 || list[0].Status != c.status {
				t.Fatalf("%+v", list)
			}
			want := c.class
			if want == "robot" {
				want = app.ClassUnknown
			}
			d := re.decision(t)
			if d.Class != want || d.CanAutoSend || d.Manual || d.Persona != "Ramah" || d.BlockerSource != app.BlockClass || d.BlockerReason == "" || d.ClassReason == "" || (d.Handover != "") != (c.status == store.ReplyHandover) {
				t.Fatalf("%+v", d)
			}
			if c.status == store.ReplyReview {
				return // drafnya sendiri yang ditinjau
			}
			// Manual: draft ada, tidak terkirim sebelum disetujui.
			re.now = re.now.Add(time.Hour)
			p, e := re.answer("")
			if e != "" || p.ConfirmCode == "" || p.Reply == "" || p.Class != want || p.CanAutoSend || !p.CanDraft || !p.NeedsReview || !p.CanManualSend || p.BlockerReason == "" || p.BlockerSource != app.BlockClass {
				t.Fatalf("draft: %q %+v", e, p)
			}
			ask := re.lastAsk()
			if !strings.Contains(ask, "DRAFT untuk CS") || !strings.Contains(ask, "Jangan mengisi formulir") || !strings.Contains(ask, "Bicara hangat.") {
				t.Fatalf("permintaan draft: %s", ask)
			}
			if d := re.decision(t); !d.Manual || d.CanAutoSend || d.Draft != "dibuat" {
				t.Fatalf("%+v", d)
			}
			re.tick(time.Minute)
			re.tick(time.Minute)
			re.wantSent(t, 0)
			if name != "Bimbel Lavender" {
				return
			}
			// Isi yang diubah CS yang terkirim, sekali.
			var out app.RetryPreview
			body := map[string]any{"lead_id": re.lead.ID, "confirm_code": p.ConfirmCode, "text": " Halo, kami mau menawarkan kerja sama. "}
			if code := re.call("POST", "/api/autoreply/answer", body, &out); code != 200 || !out.Queued {
				t.Fatalf("%d %+v", code, out)
			}
			if code := re.call("POST", "/api/autoreply/answer", body, nil); code == 200 {
				t.Fatal("kode sekali pakai")
			}
			re.tick(time.Second)
			re.tick(time.Minute)
			if got := re.wantSent(t, 1); got[0]["text"] != "Halo, kami mau menawarkan kerja sama." {
				t.Fatalf("%v", got)
			}
		})
	}
}

// Promo otomatis, lalu admin bertanya: penilaian lama tidak menghalangi.
func TestOrangSetelahPesanMesin(t *testing.T) {
	re := setupReply(t, true)
	re.say(classified(app.ClassGreeting, "Promo massal", "", nil))
	re.in(t, "A", fikriPromo)
	re.tick(30 * time.Second)
	re.wantSent(t, 0)
	re.say(classified(app.ClassHuman, "Menanggapi penawaran", "Kami bantu sistem absensinya, Kak.", nil))
	re.now = re.now.Add(5 * time.Minute)
	re.in(t, "B", fikriAdmin)
	re.tick(30 * time.Second)
	if got := re.wantSent(t, 1); got[0]["reply_to"] != "false_"+re.lead.Phone+"@c.us_B" {
		t.Fatalf("%v", got)
	}
	if ask := re.lastAsk(); !strings.Contains(ask, "PROMO Nurul Fikri") || !strings.Contains(ask, "Penilaian pesan sebelumnya tidak berlaku") {
		t.Fatalf("konteks: %s", ask)
	}
	if d := re.decision(t); d.Class != app.ClassHuman || !d.CanAutoSend || d.NeedsReview || d.BlockerSource != "" || d.Handover != "" {
		t.Fatalf("%+v", d)
	}

	// Masuk berdekatan, dijawab sekaligus.
	re = setupReply(t, true)
	re.say(classified(app.ClassMixed, "Sapaan, lalu orang", "Kami dari sistem absensi, Kak.", nil))
	re.in(t, "A", nusaGreeting)
	re.now = re.now.Add(5 * time.Second)
	re.in(t, "B", nusaMore)
	re.tick(30 * time.Second)
	re.wantSent(t, 1)

	// Yang sama lewat tombol, selagi mode Tinjau dulu: tidak ada yang terkirim.
	re = setupReply(t, false)
	re.assign(t, "cs")
	re.in(t, "A", nusaGreeting)
	re.now = re.now.Add(time.Minute)
	re.in(t, "B", nusaMore)
	re.assign(t, "ai")
	re.say(classified(app.ClassMixed, "Sapaan, lalu orang", "Kami dari sistem absensi, Kak.", nil))
	p, e := re.answer("")
	if e != "" || p.ConfirmCode == "" || p.CanAutoSend || !strings.Contains(p.BlockerReason, "Tinjau dulu") || p.Incoming != nusaGreeting+"\n"+nusaMore {
		t.Fatalf("%q %+v", e, p)
	}
	re.tick(time.Minute)
	re.wantSent(t, 0)
}

// Draft tetap dibuat dengan peringatan; sumber penghalangnya disebut.
func TestSumberPenghalang(t *testing.T) {
	for name, c := range map[string]struct {
		answer, blocker, warning, draft string
		code                            bool
	}{
		"fakta tidak ada": {classified(app.ClassHuman, "", "Kami cek dulu ya Kak.", map[string]any{"can_answer": false, "blocked_by": "persona", "human_reason": "Harga tidak ada"}), app.BlockPersona, "", "dibuat", true},
		"aturan sistem":   {classified(app.ClassHuman, "", "Kami sambungkan ya Kak.", map[string]any{"needs_human": true, "blocked_by": "system", "human_reason": "Menawar"}), app.BlockSystem, "", "dibuat", true},
		"angka karangan":  {classified(app.ClassHuman, "", "Biayanya 99.000 Kak.", nil), app.BlockOutput, "99.000", "dibuat, perlu dicek", true},
		"minta berhenti":  {classified(app.ClassOptOut, "", "Baik Kak", nil), app.BlockClass, "", "tidak ada", false},
		"tanpa isi":       {classified(app.ClassHuman, "", "", map[string]any{"can_answer": false}), app.BlockPersona, "", "tidak ada", false},
	} {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			re.say(c.answer)
			re.in(t, "A", "Berapa biayanya?")
			re.tick(30 * time.Second)
			re.wantSent(t, 0)
			if d := re.decision(t); d.BlockerSource != c.blocker || d.CanAutoSend || d.Handover == "" {
				t.Fatalf("otomatis: %+v", d)
			}
			p, e := re.answer("")
			if e != "" || (p.ConfirmCode != "") != c.code || p.BlockerSource != c.blocker || p.CanDraft != c.code || !strings.Contains(p.Warning, c.warning) || (c.warning == "") != (p.Warning == "") {
				t.Fatalf("%q %+v", e, p)
			}
			if d := re.decision(t); d.Draft != c.draft || !d.Manual {
				t.Fatalf("manual: %+v", d)
			}
			re.tick(time.Minute)
			re.wantSent(t, 0)
		})
	}
	// STOP tetap menutup tombolnya, tanpa bertanya ke AI.
	re := setupReply(t, true)
	re.in(t, "A", "STOP")
	n := re.asked()
	if p, e := re.answer(""); e == "" || re.asked() != n {
		t.Fatalf("STOP: %q %+v", e, p)
	}
}
