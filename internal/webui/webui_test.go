package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func built() bool {
	_, err := fs.Stat(embedded, "dist/index.html")
	return err == nil
}

func TestDashboardServing(t *testing.T) {
	if !built() {
		rec := get(t, "/dashboard/")
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("tanpa build harus 503, dapat %d", rec.Code)
		}
		t.Skip("dashboard belum di-build; sisa tes dilewati")
	}

	for _, p := range []string{"/dashboard/", "/dashboard/leads", "/dashboard/../../etc/passwd"} {
		rec := get(t, p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `<div id="root">`) {
			t.Fatalf("%s harus index.html, dapat %d", p, rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: index.html tidak boleh di-cache lama", p)
		}
		if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatalf("%s: CSP tidak terpasang", p)
		}
	}

	assets, _ := fs.ReadDir(embedded, "dist/assets")
	for _, a := range assets {
		if strings.HasSuffix(a.Name(), ".js") {
			rec := get(t, "/dashboard/assets/"+a.Name())
			if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
				t.Fatalf("asset %s: %d %q", a.Name(), rec.Code, rec.Header().Get("Cache-Control"))
			}
			if !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
				t.Fatalf("asset %s content-type %q", a.Name(), rec.Header().Get("Content-Type"))
			}
			return
		}
	}
	t.Fatal("tidak ada file .js di dist/assets")
}
