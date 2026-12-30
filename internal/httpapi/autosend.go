package httpapi

import (
	"encoding/json"
	"fmt"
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
// ?day=YYYY-MM-DD (default hari ini WIB), ?days=N (panjang tren, default 14),
// ?session= & ?server= untuk membatasi ke satu nomor WhatsApp.
func registerStats(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /api/stats", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		days, _ := strconv.Atoi(q.Get("days"))
		s, err := a.Stats(r.Context(), strings.TrimSpace(q.Get("day")), days, store.StatsFilter{
			Server:  strings.TrimSpace(q.Get("server")),
			Session: strings.TrimSpace(q.Get("session")),
		})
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
			WACheck    string  `json:"wa_check"`
		}
		if !decode(w, r, &in) {
			return
		}
		n, err := a.ApplyDrafts(r.Context(), in.TemplateID, in.Text, store.DraftTarget{
			IDs: in.LeadIDs, Account: store.Account{Server: strings.TrimSpace(in.Server), Session: strings.TrimSpace(in.Session)},
			OnlyEmpty: in.OnlyEmpty, Label: in.Label, WACheck: in.WACheck,
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"updated": n})
	}))

	// Pindahkan banyak leads sekaligus ke satu nomor WA. server & session
	// kosong melepaskan kepemilikannya.
	mux.Handle("POST /api/leads/delete", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			LeadIDs []int64 `json:"lead_ids"`
		}
		if !decode(w, r, &in) {
			return
		}
		if len(in.LeadIDs) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pilih leads yang akan dihapus"})
			return
		}
		n, err := a.Store.DeleteLeads(r.Context(), in.LeadIDs)
		if err != nil {
			writeErr(w, err)
			return
		}
		a.Audit(r.Context(), "dashboard", "hapus_leads", "dipilih satu per satu", true, fmt.Sprintf("%d leads: %s", n, strings.Trim(fmt.Sprint(in.LeadIDs), "[]")))
		writeJSON(w, http.StatusOK, map[string]int{"deleted": n})
	}))
	// Hapus menurut filter: tanpa confirm_code hanya pratinjau.
	mux.Handle("POST /api/leads/delete-filter", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Status      string `json:"status"`
			WACheck     string `json:"wa_check"`
			Label       string `json:"label"`
			Q           string `json:"q"`
			Server      string `json:"server"`
			Session     string `json:"session"`
			HasDraft    *bool  `json:"has_draft"`
			ConfirmCode string `json:"confirm_code"`
		}
		if !decode(w, r, &in) {
			return
		}
		res, err := a.DeleteLeads(r.Context(), "dashboard", store.LeadDelete{Filter: store.LeadFilter{
			Status: in.Status, WACheck: in.WACheck, Label: in.Label, Q: in.Q, HasDraft: in.HasDraft,
			Account: store.Account{Server: strings.TrimSpace(in.Server), Session: strings.TrimSpace(in.Session)},
		}}, strings.TrimSpace(in.ConfirmCode))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))
	mux.Handle("POST /api/leads/assign", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			LeadIDs []int64 `json:"lead_ids"`
			Server  string  `json:"server"`
			Session string  `json:"session"`
		}
		if !decode(w, r, &in) {
			return
		}
		n, err := a.AssignLeads(r.Context(), in.LeadIDs, in.Server, in.Session)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"updated": n})
	}))

	// Calon leads yang cocok dengan filter, untuk ditinjau & dipilih sebelum
	// pesannya diisi. Hanya leads berstatus belum dichat yang belum pernah
	// dikirimi, sama persis dengan sasaran POST /api/leads/drafts.
	mux.Handle("GET /api/leads/candidates", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		leads, err := a.Store.QueueCandidates(r.Context(), store.DraftTarget{
			Account:   store.Account{Server: strings.TrimSpace(q.Get("server")), Session: strings.TrimSpace(q.Get("session"))},
			OnlyEmpty: q.Get("only_empty") == "true",
			Label:     q.Get("label"),
			WACheck:   strings.TrimSpace(q.Get("wa_check")),
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, leads)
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
