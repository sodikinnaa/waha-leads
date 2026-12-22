package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/sodikinnaa/waha-leads/internal/app"
)

// Kirim file dari dashboard: unggah -> pratinjau + kode -> POST
// /api/messages/confirm (sama dengan teks), atau /api/messages/cancel.
func registerFiles(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	mux.Handle("POST /api/files/prepare", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		fail := func(msg string) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		}
		// Sisa 1 MB untuk caption dan pembungkus multipart.
		r.Body = http.MaxBytesReader(w, r.Body, app.MaxFileSize+1<<20)
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				fail(app.ErrFileTooBig.Error())
				return
			}
			fail("unggahan tidak terbaca")
			return
		}
		defer r.MultipartForm.RemoveAll()
		f, hdr, err := r.FormFile("file")
		if err != nil {
			fail("pilih file yang mau dikirim")
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, app.MaxFileSize+1))
		if err != nil {
			fail("unggahan tidak terbaca")
			return
		}
		prev, err := a.PrepareFile(r.Context(), r.FormValue("server"), r.FormValue("session"),
			r.FormValue("to"), r.FormValue("caption"), hdr.Filename, data)
		if err != nil {
			fail(err.Error())
			return
		}
		writeJSON(w, http.StatusOK, prev)
	}))

	mux.Handle("POST /api/messages/cancel", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code string `json:"confirm_code"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
			return
		}
		a.CancelSend(strings.TrimSpace(in.Code))
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.Handle("GET /api/files/{id}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		att, f, err := a.OpenAttachment(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		defer f.Close()
		h := w.Header()
		h.Set("Content-Type", att.Mimetype)
		h.Set("Content-Length", strconv.FormatInt(att.Size, 10))
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": att.Filename}))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "private, max-age=86400")
		_, _ = io.Copy(w, f)
	}))
}
