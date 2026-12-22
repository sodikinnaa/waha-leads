package httpapi

import (
	"net/http"

	"github.com/sodikinnaa/waha-leads/internal/app"
)

// Rekap leads ke grup: pengaturan, pratinjau, dan log kiriman.
func registerRecap(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	status := func(w http.ResponseWriter, r *http.Request) {
		cfg, err := a.RecapConfig(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		history, err := a.Store.RecapHistory(r.Context(), "", "", 30, false)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"config": cfg, "history": history})
	}
	mux.Handle("GET /api/recap", adminOnly(status))
	mux.Handle("PUT /api/recap", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in app.RecapConfig
		if !decode(w, r, &in) {
			return
		}
		if _, err := a.SetRecapConfig(r.Context(), in); err != nil {
			writeErr(w, err)
			return
		}
		status(w, r)
	}))
	// Daftar grup untuk dipilih sebagai tujuan.
	mux.Handle("GET /api/recap/groups", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		groups, warnings, err := a.RecapGroups(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"groups": groups, "warnings": warnings})
	}))
	// Pratinjau hanya menyusun teks; tidak mengirim apa pun.
	mux.Handle("GET /api/recap/preview", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		rec, err := a.Recap(r.Context(), "")
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"text": rec.Text()})
	}))
}
