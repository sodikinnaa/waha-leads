package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// raw: pesan mentah NOWEB di "_data", satu-satunya keterangan jenis lampiran
// kalau medianya tidak diunduh.
func raw(message map[string]any) map[string]any {
	return map[string]any{"hasMedia": true, "media": nil, "_data": map[string]any{"message": message}}
}

var attachments = map[string]struct {
	more map[string]any
	kind string
}{
	"gambar":       {raw(map[string]any{"imageMessage": map[string]any{"mimetype": "image/jpeg"}}), "gambar"},
	"sekali lihat": {raw(map[string]any{"viewOnceMessageV2": map[string]any{"message": map[string]any{"imageMessage": map[string]any{}}}}), "gambar"},
	"PDF":          {raw(map[string]any{"documentWithCaptionMessage": map[string]any{"message": map[string]any{"documentMessage": map[string]any{"mimetype": "application/pdf"}}}}), "PDF"},
	"dokumen":      {raw(map[string]any{"documentMessage": map[string]any{"mimetype": "application/zip"}}), "dokumen"},
	"video":        {raw(map[string]any{"videoMessage": map[string]any{}}), "video"},
	"pesan suara":  {raw(map[string]any{"audioMessage": map[string]any{"ptt": true}}), "pesan suara"},
	"stiker":       {raw(map[string]any{"stickerMessage": map[string]any{}}), "stiker"},
	"terunduh":     {map[string]any{"hasMedia": true, "media": map[string]any{"mimetype": "image/png", "url": "http://waha/x.png"}}, "gambar"},
	"tidak jelas":  {map[string]any{"hasMedia": true, "_data": "rusak"}, "lampiran"},
}

func (re *replyEnv) attach(t *testing.T, id, body string, more map[string]any) {
	t.Helper()
	c := re.lead.Phone + "@c.us"
	re.hook(t, "false_"+c+"_"+id, c, "", body, more)
}

// Kasus Nurul Fikri Pangkalan Asem: teks dengan lampiran yang gagal diunduh.
func TestTeksDenganLampiran(t *testing.T) {
	const text = "udah pake system barcott"
	for name, c := range attachments {
		t.Run(name, func(t *testing.T) {
			re := setupReply(t, true)
			re.say(answer("Baik Kak, sistem barcode-nya sudah berjalan lancar?", map[string]any{"attachment_needed": true}))
			re.attach(t, "A", text, c.more)
			re.tick(30 * time.Second)
			re.wantSent(t, 0)
			// AI diberi tahu jenisnya, dan bahwa lampirannya tidak bisa dibuka.
			if ask := re.lastAsk(); !strings.Contains(ask, `"lampiran":"`+c.kind+`"`) || !strings.Contains(ask, "TIDAK bisa kamu buka") || !strings.Contains(ask, text) {
				t.Fatalf("%s", ask)
			}
			d := re.decision(t)
			if d.CanAutoSend || !d.CanDraft || !d.NeedsReview || !d.CanManualSend || d.BlockerSource != app.BlockSystem || !strings.Contains(d.BlockerReason, c.kind) || len(d.Attachments) != 1 || d.Attachments[0] != c.kind {
				t.Fatalf("%+v", d)
			}
			p, e := re.answer("")
			if e != "" || p.ConfirmCode == "" || p.Reply == "" || !p.CanDraft || !p.NeedsReview || len(p.Attachments) != 1 || !strings.HasPrefix(p.Incoming, text+"\n(lampiran") {
				t.Fatalf("%q %+v", e, p)
			}
			re.tick(time.Minute)
			re.wantSent(t, 0)
		})
	}

	// Lampirannya tidak penting: tetap dijawab otomatis, kecuali pesan suara.
	for kind, sent := range map[string]int{"gambar": 1, "stiker": 1, "pesan suara": 0} {
		re := setupReply(t, true)
		re.attach(t, "A", "Ada les kelas 5?", attachments[kind].more)
		re.tick(30 * time.Second)
		if n := len(re.kiriman()); n != sent {
			t.Errorf("%s: terkirim %d", kind, n)
		}
	}
}

func TestLampiranTanpaTeks(t *testing.T) {
	re := setupReply(t, true)
	re.say(answer("Terima kasih Kak, lampirannya kami terima dan akan kami cek.", map[string]any{"attachment_needed": true}))
	re.attach(t, "A", "", attachments["PDF"].more)
	re.tick(30 * time.Second)
	re.wantSent(t, 0)
	if d := re.decision(t); re.asked() != 0 || d.CanDraft || d.BlockerSource != app.BlockBackend || d.Handover == "" {
		t.Fatalf("otomatis: %+v", d)
	}
	p, e := re.answer("")
	if e != "" || p.ConfirmCode == "" || p.Warning != "" || p.Incoming != "(lampiran: PDF)" {
		t.Fatalf("%q %+v", e, p)
	}
}

// Draft yang mengaku membaca lampiran ditandai dan tidak terkirim sendiri.
func TestMengakuMembacaLampiran(t *testing.T) {
	for text, claim := range map[string]bool{
		"Dari gambarnya terlihat sudah lengkap ya Kak.":     true,
		"Saya sudah lihat fotonya, bagus Kak.":              true,
		"Sesuai isi PDF tertulis kelas 5.":                  true,
		"Lampirannya kami terima, nanti tim cek dokumennya": false,
		"Baik Kak, boleh dijelaskan isi fotonya?":           false,
	} {
		re := setupReply(t, true)
		re.say(answer(text, nil))
		re.attach(t, "A", "ini kak", attachments["gambar"].more)
		re.tick(30 * time.Second)
		if n := len(re.kiriman()); (n == 0) != claim {
			t.Errorf("%q: terkirim %d", text, n)
		}
		if claim {
			if p, _ := re.answer(""); !strings.Contains(p.Warning, "lampiran") || p.BlockerSource != app.BlockOutput || p.ConfirmCode == "" {
				t.Errorf("%q: %+v", text, p)
			}
		}
	}
}

// Yang dikutip kontak ikut terbaca, dan pesan versi lama dilengkapi saat
// riwayatnya dibaca ulang.
func TestKutipanDanPesanLama(t *testing.T) {
	re := setupReply(t, true)
	re.assign(t, "cs")
	c := re.lead.Phone + "@c.us"
	if _, err := re.app.Store.RecordMessage(context.Background(), "false_"+c+"_LAMA", re.lead.Phone, store.Message{Server: "vps1", Session: "nomor1", ChatID: c, Body: "yang ini kak", TS: re.now.Unix()}); err != nil {
		t.Fatal(err)
	}
	old := raw(map[string]any{"imageMessage": map[string]any{}})
	for k, v := range map[string]any{"id": "false_" + c + "_LAMA", "timestamp": re.now.Unix(), "from": c, "fromMe": false, "body": "yang ini kak", "replyTo": map[string]any{"id": "X", "body": "Pilih paket A atau B?"}} {
		old[k] = v
	}
	re.waha.mu.Lock()
	re.waha.history = map[string][]map[string]any{c: {old}}
	re.waha.mu.Unlock()
	re.assign(t, "ai")
	if p, e := re.answer(""); e != "" || p.Incoming != "yang ini kak\n(lampiran: gambar)" {
		t.Fatalf("%q %+v", e, p)
	}
	if ask := re.lastAsk(); !strings.Contains(ask, `"mengutip":"Pilih paket A atau B?"`) || !strings.Contains(ask, `"lampiran":"gambar"`) {
		t.Fatal(ask)
	}
}

// Penyedia AI gagal: tidak ada draft, sebabnya jelas, dan bisa diulang.
func TestDraftPenyediaGagal(t *testing.T) {
	re := setupAnswer(t)
	re.ai.mu.Lock()
	re.ai.status = 500
	re.ai.mu.Unlock()
	p, e := re.answer("")
	if e != "" && p.CanDraft {
		t.Fatalf("%q %+v", e, p)
	}
	if d := re.decision(t); d.CanDraft || d.Draft != "gagal" || d.BlockerSource != app.BlockBackend {
		t.Fatalf("%+v", d)
	}
	re.ai.mu.Lock()
	re.ai.status = 0
	re.ai.mu.Unlock()
	if p, e := re.answer(""); e != "" || p.ConfirmCode == "" {
		t.Fatalf("ulang: %q %+v", e, p)
	}
	re.wantSent(t, 0)
}
