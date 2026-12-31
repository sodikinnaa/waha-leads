// Package publicweb menyusun halaman yang bisa dibuka siapa saja: formulir,
// halaman kebijakan, dan halaman kesalahan. Semuanya memakai branding global.
package publicweb

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"html/template"
	"net/http"

	"github.com/sodikinnaa/waha-leads/internal/app"
)

//go:embed assets
var assets embed.FS

//go:embed page.html
var pageHTML string

var page = template.Must(template.New("page").Parse(pageHTML))

// version berubah kalau isi aset berubah, jadi browser tidak memakai yang lama.
var version = func() string {
	h := sha256.New()
	for _, n := range []string{"form.js", "form.css"} {
		b, err := assets.ReadFile("assets/" + n)
		if err != nil {
			panic(err)
		}
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}()

type Link struct{ Href, Text string }

// Page: isi satu halaman. Form terisi = halaman formulir.
type Page struct {
	Brand       app.BrandView
	Title       string
	Description string // untuk pratinjau link
	Lead        string // teks di bawah judul
	URL, Image  string
	Form        any
	Paragraphs  []string
	Links       []Link
	NoIndex     bool
	Preview     bool

	Nonce, Version string
}

// Write mengirim halaman dengan aturan keamanan yang ketat.
func Write(w http.ResponseWriter, status int, p Page) {
	p.Nonce, p.Version = rand.Text(), version
	frame := "'none'"
	if p.Preview {
		frame = "'self'" // ditampilkan di dalam editor
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'nonce-"+p.Nonce+"'; img-src 'self' https: data:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors "+frame)
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer") // alamat link personal memuat token
	h.Set("X-Content-Type-Options", "nosniff")
	// Dirender ke buffer dulu supaya halaman tidak pernah terkirim setengah jadi.
	var buf bytes.Buffer
	if err := page.Execute(&buf, p); err != nil {
		http.Error(w, "Terjadi gangguan di server.", http.StatusInternalServerError)
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// Asset menyajikan form.js dan form.css.
func Asset(w http.ResponseWriter, r *http.Request) {
	types := map[string]string{"form.js": "text/javascript; charset=utf-8", "form.css": "text/css; charset=utf-8"}
	name := r.PathValue("name")
	b, err := assets.ReadFile("assets/" + name)
	if err != nil || types[name] == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", types[name])
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("v") == version {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	_, _ = w.Write(b)
}
