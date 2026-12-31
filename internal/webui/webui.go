// Package webui menyajikan dashboard admin (React, dari desktop/frontend)
// yang ditanam ke binary. Build-nya: cd desktop/frontend && npm run build:web
// (CI melakukannya sebelum go build). Tanpa build, /dashboard/ memberi pesan.
package webui

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var embedded embed.FS

// Prefix tempat dashboard disajikan; harus sama dengan --base di build:web.
const Prefix = "/dashboard/"

// Handler melayani Prefix: file statis kalau ada, selain itu index.html (SPA).
// render (boleh kosong) memasang branding ke index.html di setiap permintaan,
// jadi perubahan langsung terlihat tanpa build ulang.
func Handler(render ...func(ctx context.Context, index []byte) []byte) http.Handler {
	dist, _ := fs.Sub(embedded, "dist")
	index, err := fs.ReadFile(dist, "index.html")
	files := http.FileServer(http.FS(dist))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: blob:; media-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; "+
				"font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")

		if err != nil {
			h.Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("Dashboard belum di-build: jalankan `npm run build:web` di desktop/frontend.\n"))
			return
		}

		name := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, Prefix)), "/")
		if name != "" && name != "index.html" {
			if st, statErr := fs.Stat(dist, name); statErr == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					// Nama file sudah memuat hash, aman di-cache lama.
					h.Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/" + name
				files.ServeHTTP(w, r2)
				return
			}
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		page := index
		for _, f := range render {
			page = f(r.Context(), page)
		}
		w.Write(page)
	})
}
