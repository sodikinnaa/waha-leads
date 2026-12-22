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
		if !parseUpload(w, r) {
			return
		}
		defer r.MultipartForm.RemoveAll()
		var (
			prev *app.SendPreview
			err  error
		)
		// library_id: pakai file siap kirim, tanpa mengunggah ulang.
		if id := r.FormValue("library_id"); id != "" {
			prev, err = a.PrepareSavedFile(r.Context(), r.FormValue("server"), r.FormValue("session"),
				r.FormValue("to"), r.FormValue("caption"), id)
		} else {
			name, data, ok := uploadedFile(w, r)
			if !ok {
				return
			}
			prev, err = a.PrepareFile(r.Context(), r.FormValue("server"), r.FormValue("session"),
				r.FormValue("to"), r.FormValue("caption"), name, data)
		}
		if err != nil {
			badRequest(w, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, prev)
	}))

	mux.Handle("GET /api/library", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		list, err := a.Store.ListSavedFiles(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}))
	mux.Handle("POST /api/library", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if !parseUpload(w, r) {
			return
		}
		defer r.MultipartForm.RemoveAll()
		name, data, ok := uploadedFile(w, r)
		if !ok {
			return
		}
		f, err := a.AddSavedFile(r.Context(), r.FormValue("label"), name, data)
		if err != nil {
			badRequest(w, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, f)
	}))
	mux.Handle("DELETE /api/library/{id}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if err := a.DeleteSavedFile(r.Context(), r.PathValue("id")); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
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

func badRequest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
}

// parseUpload membaca form multipart berbatas ukuran. false = sudah dibalas.
func parseUpload(w http.ResponseWriter, r *http.Request) bool {
	// Sisa 1 MB untuk caption dan pembungkus multipart.
	r.Body = http.MaxBytesReader(w, r.Body, app.MaxFileSize+1<<20)
	err := r.ParseMultipartForm(1 << 20)
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		badRequest(w, app.ErrFileTooBig.Error())
	case err != nil:
		badRequest(w, "unggahan tidak terbaca")
	default:
		return true
	}
	return false
}

func uploadedFile(w http.ResponseWriter, r *http.Request) (string, []byte, bool) {
	f, hdr, err := r.FormFile("file")
	if err != nil {
		badRequest(w, "pilih file yang mau dikirim")
		return "", nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, app.MaxFileSize+1))
	if err != nil {
		badRequest(w, "unggahan tidak terbaca")
		return "", nil, false
	}
	return hdr.Filename, data, true
}
