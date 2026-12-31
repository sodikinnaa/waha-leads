package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"net/http"
	"regexp"
	"strings"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/publicweb"
)

type brandInput struct {
	Changes map[string]string `json:"changes"`
}

func brandReply(ctx context.Context, a *app.App, b app.Branding, diff []app.BrandChange) (map[string]any, error) {
	list, err := a.BrandAssets(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"settings": b, "view": b.View(), "assets": list, "public_base": a.PublicBase(ctx), "changes": diff}, nil
}

// registerBranding: pengaturan global di dashboard, dan gambar serta tampilan
// yang boleh dibaca siapa saja.
func registerBranding(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	reply := func(w http.ResponseWriter, r *http.Request, b app.Branding, diff []app.BrandChange, err error) {
		var out map[string]any
		if err == nil {
			out, err = brandReply(r.Context(), a, b, diff)
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
	mux.Handle("GET /api/branding", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		b, err := a.Branding(r.Context())
		reply(w, r, b, nil, err)
	}))
	mux.Handle("POST /api/branding/preview", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in brandInput
		if readJSON(w, r, 256<<10, &in) {
			b, diff, err := a.PlanBranding(r.Context(), in.Changes)
			reply(w, r, b, diff, err)
		}
	}))
	mux.Handle("PUT /api/branding", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in brandInput
		if readJSON(w, r, 256<<10, &in) {
			b, diff, err := a.SaveBranding(r.Context(), in.Changes)
			reply(w, r, b, diff, err)
		}
	}))
	mux.Handle("POST /api/branding/assets", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if !parseUpload(w, r) {
			return
		}
		defer r.MultipartForm.RemoveAll()
		name, data, ok := uploadedFile(w, r)
		if !ok {
			return
		}
		x, err := a.AddBrandAsset(r.Context(), r.FormValue("kind"), name, data)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, app.BrandAssetInfo{BrandAsset: x, URL: app.AssetURL(x.ID), UsedAs: []string{}})
	}))
	mux.Handle("DELETE /api/branding/assets/{id}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if err := a.RemoveBrandAsset(r.Context(), r.PathValue("id")); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("GET /brand.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		writeJSON(w, http.StatusOK, struct {
			app.BrandView
			Install string `json:"install_id"`
		}{a.BrandView(r.Context()), a.InstallID(r.Context())})
	})
	mux.HandleFunc("GET /brand/asset/{id}", func(w http.ResponseWriter, r *http.Request) {
		x, path, err := a.BrandFile(r.Context(), r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", x.Mimetype)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'")
		h.Set("Cross-Origin-Resource-Policy", "cross-origin") // dipakai pratinjau link dan aplikasi desktop
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, path)
	})
	legal := func(title string, text func(app.Branding) (string, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, err := a.Branding(r.Context())
			body, link := text(b)
			switch {
			case err == nil && link != "":
				http.Redirect(w, r, link, http.StatusFound)
			case err != nil || body == "":
				notFoundPage(a, w, r)
			default:
				publicweb.Write(w, http.StatusOK, publicweb.Page{Brand: b.View(), Title: title, Paragraphs: paragraphs(body)})
			}
		}
	}
	mux.HandleFunc("GET /kebijakan-privasi", legal("Kebijakan privasi", func(b app.Branding) (string, string) { return b.PrivacyText, b.PrivacyURL }))
	mux.HandleFunc("GET /ketentuan", legal("Ketentuan", func(b app.Branding) (string, string) { return b.TermsText, b.TermsURL }))
}

func paragraphs(s string) []string {
	out := []string{}
	for _, p := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func readJSON(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		badRequest(w, "body tidak valid: "+err.Error())
		return false
	}
	return true
}

var titleRe = regexp.MustCompile(`<title>[^<]*</title>`)
var iconRe = regexp.MustCompile(`<link rel="icon"[^>]*>`)

// brandIndex memasang nama, ikon, dan warna brand ke index.html dashboard, jadi
// tampilan sudah benar sejak gambar pertama, termasuk di halaman login.
func brandIndex(a *app.App) func(context.Context, []byte) []byte {
	return func(ctx context.Context, page []byte) []byte {
		b := a.BrandView(ctx)
		data, err := json.Marshal(b) // < > & di dalam teks ikut di-escape
		if err != nil {
			return page
		}
		set := func(re *regexp.Regexp, s string) {
			page = re.ReplaceAllLiteral(page, []byte(s))
		}
		title := b.AppName
		if b.BrandName != b.AppName {
			title = b.BrandName + " | " + b.AppName
		}
		set(titleRe, "<title>"+html.EscapeString(title)+"</title>")
		if b.Favicon != "" {
			set(iconRe, `<link rel="icon" href="`+b.Favicon+`">`)
		}
		head := `<style>:root{--color-accent:` + b.Primary + `;--color-accent-hover:` + b.PrimaryHover + `;--color-accent-soft:` + b.PrimarySoft + `}</style>` +
			`<script type="application/json" id="brand">` + string(data) + `</script></head>`
		return bytes.Replace(page, []byte("</head>"), []byte(head), 1)
	}
}

// notFoundPage: halaman kesalahan bermerek untuk orang, teks biasa untuk mesin.
func notFoundPage(a *app.App, w http.ResponseWriter, r *http.Request) {
	if !strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.NotFound(w, r)
		return
	}
	publicweb.Write(w, http.StatusNotFound, publicweb.Page{Brand: a.BrandView(r.Context()), Title: "Halaman tidak ditemukan", NoIndex: true,
		Paragraphs: []string{"Alamatnya mungkin salah ketik atau sudah tidak berlaku. Minta link yang baru ke pengirimnya."}})
}

func brandedNotFound(a *app.App, mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern == "" && r.Method == http.MethodGet {
			notFoundPage(a, w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
