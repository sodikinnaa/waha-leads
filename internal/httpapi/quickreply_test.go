package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

func TestQuickReplies(t *testing.T) {
	e := setup(t)

	resp, err := http.Get(e.srv.URL + "/api/quick-replies")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa token: %d", resp.StatusCode)
	}

	call := adminLogin(t, e)
	var list []store.QuickReply
	if code := call("GET", "/api/quick-replies", nil, &list); code != 200 || list == nil || len(list) != 0 {
		t.Fatalf("daftar awal: %d %#v", code, list)
	}

	var made store.QuickReply
	if code := call("POST", "/api/quick-replies", map[string]any{"shortcut": "salam", "body": "  Halo Kak {nama}  "}, &made); code != 200 {
		t.Fatalf("buat: %d", code)
	}
	if made.ID == 0 || made.Shortcut != "salam" || made.Body != "Halo Kak {nama}" {
		t.Fatalf("hasil buat: %+v", made)
	}
	if code := call("POST", "/api/quick-replies", map[string]any{"shortcut": "demo-1", "body": "Kapan bisa demo?"}, nil); code != 200 {
		t.Fatalf("buat kedua: %d", code)
	}

	for name, body := range map[string]map[string]any{
		"dobel":            {"shortcut": "salam", "body": "x"},
		"spasi":            {"shortcut": "dua kata", "body": "x"},
		"huruf besar":      {"shortcut": "Salam", "body": "x"},
		"pakai garis":      {"shortcut": "/salam", "body": "x"},
		"shortcut kosong":  {"shortcut": "", "body": "x"},
		"shortcut panjang": {"shortcut": strings.Repeat("a", 33), "body": "x"},
		"isi kosong":       {"shortcut": "kosong", "body": "   "},
		"isi panjang":      {"shortcut": "panjang", "body": strings.Repeat("a", 4001)},
	} {
		if code := call("POST", "/api/quick-replies", body, nil); code != 400 {
			t.Errorf("%s: dapat %d, mau 400", name, code)
		}
	}

	path := "/api/quick-replies/" + itoa(made.ID)
	if code := call("PUT", path, map[string]any{"shortcut": "halo", "body": "Halo lagi"}, nil); code != 200 {
		t.Fatalf("ubah: %d", code)
	}
	if code := call("PUT", path, map[string]any{"shortcut": "demo-1", "body": "x"}, nil); code != 400 {
		t.Fatalf("ubah ke shortcut terpakai: %d", code)
	}
	if code := call("PUT", "/api/quick-replies/999", map[string]any{"shortcut": "apa", "body": "x"}, nil); code != 404 {
		t.Fatalf("ubah yang tidak ada: %d", code)
	}
	if code := call("PUT", "/api/quick-replies/abc", map[string]any{"shortcut": "apa", "body": "x"}, nil); code != 400 {
		t.Fatalf("id ngawur: %d", code)
	}
	call("GET", "/api/quick-replies", nil, &list)
	if len(list) != 2 || list[0].Shortcut != "demo-1" || list[1].Shortcut != "halo" || list[1].Body != "Halo lagi" {
		t.Fatalf("daftar: %+v", list)
	}
	if code := call("DELETE", path, nil, nil); code != http.StatusNoContent {
		t.Fatalf("hapus: %d", code)
	}
	call("GET", "/api/quick-replies", nil, &list)
	if len(list) != 1 {
		t.Fatalf("setelah hapus: %+v", list)
	}
}
