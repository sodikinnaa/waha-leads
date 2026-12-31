package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/chatgpt/clientip"
	"github.com/sodikinnaa/waha-leads/internal/chatgpt/core"
	"github.com/sodikinnaa/waha-leads/internal/chatgpt/ratelimit"
	"github.com/sodikinnaa/waha-leads/internal/forms"
	"github.com/sodikinnaa/waha-leads/internal/publicweb"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Batas per alamat IP. Longgar karena satu kantor atau acara sering berbagi IP.
var formLimits = map[core.Bucket]core.Limit{
	"form_view":   {Max: 240, Per: time.Minute},
	"form_submit": {Max: 30, Per: time.Minute},
	"form_upload": {Max: 20, Per: time.Minute},
}

// botUA: pembaca yang membuat pratinjau link, bukan orang.
var botUA = regexp.MustCompile(`(?i)bot|crawl|spider|preview|facebookexternalhit|whatsapp|telegram|slack|discord|curl|wget|python|go-http|headlesschrome-preview`)

func privateNets() []netip.Prefix {
	out := []netip.Prefix{}
	for _, s := range []string{"127.0.0.0/8", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// registerPublicForms: halaman formulir tanpa login. Tidak ada satu pun galat
// internal atau pengaturan CRM yang ikut terkirim dari sini.
func registerPublicForms(mux *http.ServeMux, a *app.App) {
	limits, ips := ratelimit.New(formLimits, time.Now), clientip.New(privateNets())
	csrf := http.NewCrossOriginProtection()

	limited := func(bucket core.Bucket, h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if ok, wait := limits.Allow(bucket, ips.ClientIP(r)); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Terlalu banyak permintaan. Tunggu sebentar lalu coba lagi."})
				return
			}
			h(w, r)
		}
	}
	// post menolak kiriman dari situs lain.
	post := func(bucket core.Bucket, h http.HandlerFunc) http.Handler {
		return csrf.Handler(limited(bucket, h))
	}
	fail := func(w http.ResponseWriter, r *http.Request, err error) {
		var fields forms.Errors
		var closed app.ErrFormClosed
		var pub app.PublicError
		switch {
		case errors.As(err, &fields):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "Ada jawaban yang perlu diperbaiki.", "fields": fields})
		case errors.As(err, &closed):
			writeJSON(w, http.StatusConflict, map[string]string{"error": closed.Reason})
		case errors.As(err, &pub):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": pub.Error()})
		case errors.Is(err, store.ErrNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Formulir tidak ditemukan."})
		default:
			slog.Error("formulir publik gagal", "path", r.Pattern, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Sedang ada gangguan. Jawaban Anda masih ada di halaman ini; coba lagi sebentar lagi."})
		}
	}
	open := func(r *http.Request) (*app.PublicForm, error) {
		return a.OpenForm(r.Context(), r.PathValue("slug"), r.PathValue("token"))
	}

	show := func(w http.ResponseWriter, r *http.Request, p *app.PublicForm) {
		ctx := r.Context()
		b := a.BrandView(ctx)
		pg := publicweb.Page{Brand: b, Title: p.Def.Title, Lead: p.Def.Description, Description: brief(p.Def.Description, b.MetaDescription), Preview: p.Preview,
			NoIndex: p.Preview || r.PathValue("token") != ""}
		if base := a.PublicBase(ctx); base != "" && !p.Preview {
			pg.URL = a.FormURL(ctx, p.Form.Slug)
			if b.OGImage != "" {
				pg.Image = base + b.OGImage
			}
		}
		if p.Closed != "" {
			pg.Lead, pg.Paragraphs = "", []string{p.Closed}
			publicweb.Write(w, http.StatusOK, pg)
			return
		}
		pg.Form = a.FormClient(p)
		publicweb.Write(w, http.StatusOK, pg)
	}
	page := limited("form_view", func(w http.ResponseWriter, r *http.Request) {
		p, err := open(r)
		if errors.Is(err, store.ErrNotFound) {
			notFoundPage(a, w, r)
			return
		}
		if err != nil {
			slog.Error("formulir publik gagal dibuka", "error", err)
			publicweb.Write(w, http.StatusInternalServerError, publicweb.Page{Brand: a.BrandView(r.Context()), Title: "Sedang ada gangguan", NoIndex: true, Paragraphs: []string{"Coba buka lagi sebentar lagi."}})
			return
		}
		// Alamat lama tetap berlaku; diarahkan ke yang sekarang.
		if slug := r.PathValue("slug"); slug != p.Form.Slug {
			to := "/f/" + p.Form.Slug
			if tok := r.PathValue("token"); tok != "" {
				to += "/" + tok
			}
			if r.URL.RawQuery != "" {
				to += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		if botUA.MatchString(r.UserAgent()) && p.Closed == "" {
			_ = a.Store.FormOpened(r.Context(), p.Form.ID, linkID(p), false, time.Now())
		}
		show(w, r, p)
	})
	submit := post("form_submit", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			fail(w, r, app.PublicError("Muat ulang halaman ini lalu coba lagi."))
			return
		}
		var in app.SubmitInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&in); err != nil {
			fail(w, r, app.PublicError("Jawaban tidak terbaca atau terlalu panjang."))
			return
		}
		p, err := open(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		out, err := a.SubmitForm(r.Context(), p, in)
		if err != nil {
			fail(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, out)
	})
	upload := post("form_upload", func(w http.ResponseWriter, r *http.Request) {
		p, err := open(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, app.MaxFileSize+1<<20)
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			fail(w, r, app.PublicError("File terlalu besar atau unggahan terputus."))
			return
		}
		defer r.MultipartForm.RemoveAll()
		f, hdr, err := r.FormFile("file")
		if err != nil {
			fail(w, r, app.PublicError("Pilih file dulu."))
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			fail(w, r, app.PublicError("Unggahan terputus. Coba lagi."))
			return
		}
		ref, err := a.UploadFormFile(r.Context(), p, r.FormValue("field"), hdr.Filename, data)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"id": ref.ID, "name": ref.Name})
	})
	// Dipanggil skrip halaman, jadi hanya browser sungguhan yang tercatat.
	seen := post("form_view", func(w http.ResponseWriter, r *http.Request) {
		if p, err := open(r); err == nil && !botUA.MatchString(r.UserAgent()) {
			_ = a.Store.FormOpened(r.Context(), p.Form.ID, linkID(p), true, time.Now())
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /f/assets/{name}", publicweb.Asset)
	mux.HandleFunc("GET /f/preview/{token}", limited("form_view", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.OpenPreview(r.Context(), r.PathValue("token"))
		if err != nil {
			notFoundPage(a, w, r)
			return
		}
		show(w, r, p)
	}))
	for _, path := range []string{"/f/{slug}", "/f/{slug}/{token}"} {
		mux.HandleFunc("GET "+path, page)
		mux.Handle("POST "+path, submit)
		mux.Handle("POST "+path+"/upload", upload)
		mux.Handle("POST "+path+"/seen", seen)
	}
}

func linkID(p *app.PublicForm) int64 {
	if p.Link == nil {
		return 0
	}
	return p.Link.ID
}

// brief: satu paragraf pendek untuk pratinjau link.
func brief(list ...string) string {
	for _, s := range list {
		if s = strings.Join(strings.Fields(s), " "); s != "" {
			if r := []rune(s); len(r) > 200 {
				return string(r[:199]) + "…"
			}
			return s
		}
	}
	return ""
}
