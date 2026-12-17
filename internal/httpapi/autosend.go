package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
		return false
	}
	return true
}

// Ringkasan monitoring: angka hari ini, per nomor, tren, corong, kegagalan.
// ?day=YYYY-MM-DD (default hari ini WIB) & ?days=N (panjang tren, default 14).
func registerStats(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /api/stats", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		s, err := a.Stats(r.Context(), strings.TrimSpace(r.URL.Query().Get("day")), days)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, s)
	}))
}

// Template pesan, pesan auto kirim per leads, pengaturan auto kirim, cek nomor.
func registerAutoSend(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /api/templates", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		list, err := a.Store.ListTemplates(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}))
	save := func(w http.ResponseWriter, r *http.Request, id int64) {
		var t store.Template
		if !decode(w, r, &t) {
			return
		}
		t.ID = id
		out, err := a.Store.SaveTemplate(r.Context(), t)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
	mux.Handle("POST /api/templates", adminOnly(func(w http.ResponseWriter, r *http.Request) { save(w, r, 0) }))
	mux.Handle("PUT /api/templates/{id}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id tidak valid"})
			return
		}
		save(w, r, id)
	}))
	mux.Handle("DELETE /api/templates/{id}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err := a.Store.DeleteTemplate(r.Context(), id); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	// Isi pesan auto kirim: lead_ids tertentu, atau semua calon leads (filter nomor).
	mux.Handle("POST /api/leads/drafts", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			TemplateID int64   `json:"template_id"`
			Text       string  `json:"text"`
			LeadIDs    []int64 `json:"lead_ids"`
			Server     string  `json:"server"`
			Session    string  `json:"session"`
			OnlyEmpty  bool    `json:"only_empty"`
			Label      string  `json:"label"`
		}
		if !decode(w, r, &in) {
			return
		}
		n, err := a.ApplyDrafts(r.Context(), in.TemplateID, in.Text, store.DraftTarget{
			IDs: in.LeadIDs, Account: store.Account{Server: strings.TrimSpace(in.Server), Session: strings.TrimSpace(in.Session)}, OnlyEmpty: in.OnlyEmpty, Label: in.Label,
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"updated": n})
	}))

	mux.Handle("GET /api/autosend", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		st, err := a.AutoSendStatus(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, st)
	}))
	mux.Handle("PUT /api/autosend", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var cfg app.AutoSendConfig
		if !decode(w, r, &cfg) {
			return
		}
		if _, err := a.SetAutoSend(r.Context(), cfg); err != nil {
			writeErr(w, err)
			return
		}
		st, err := a.AutoSendStatus(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, st)
	}))

	// Cek nomor terdaftar di WhatsApp: phones bebas, atau leads (lead_ids /
	// yang belum pernah dicek, filter status & nomor).
	mux.Handle("POST /api/numbers/check", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Phones  []string `json:"phones"`
			LeadIDs []int64  `json:"lead_ids"`
			Status  string   `json:"status"`
			Holder  string   `json:"holder_session"` // filter leads per nomor pemegang ("-" = belum)
			Limit   int      `json:"limit"`
			Server  string   `json:"server"`  // nomor yang dipakai untuk mengecek
			Session string   `json:"session"` // kosong = nomor aktif pertama
		}
		if !decode(w, r, &in) {
			return
		}
		var (
			rep *app.CheckReport
			err error
		)
		if len(in.Phones) > 0 {
			rep, err = a.CheckNumbers(r.Context(), in.Server, in.Session, in.Phones)
		} else {
			rep, err = a.CheckLeads(r.Context(), in.Server, in.Session, in.LeadIDs, in.Status, store.Account{Session: in.Holder}, in.Limit)
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rep)
	}))
}
