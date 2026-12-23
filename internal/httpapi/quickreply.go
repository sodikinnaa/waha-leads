package httpapi

import (
	"net/http"
	"strconv"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Balasan cepat ("/shortcut" di kolom chat).
func registerQuickReplies(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /api/quick-replies", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		list, err := a.Store.ListQuickReplies(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}))
	save := func(w http.ResponseWriter, r *http.Request, id int64) {
		var q store.QuickReply
		if !decode(w, r, &q) {
			return
		}
		q.ID = id
		out, err := a.Store.SaveQuickReply(r.Context(), q)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
	mux.Handle("POST /api/quick-replies", adminOnly(func(w http.ResponseWriter, r *http.Request) { save(w, r, 0) }))
	mux.Handle("PUT /api/quick-replies/{id}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id tidak valid"})
			return
		}
		save(w, r, id)
	}))
	mux.Handle("DELETE /api/quick-replies/{id}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err := a.Store.DeleteQuickReply(r.Context(), id); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
