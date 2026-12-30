package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Auto balas: status, pengaturan, jeda, peninjauan, riwayat, dan simulasi.
func registerAutoReply(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	reply := func(w http.ResponseWriter, v any, err error) {
		var confirm *app.ErrReplyConfirm
		switch {
		case errors.As(err, &confirm):
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "confirm_required": true, "effects": confirm.Effects})
		case err != nil:
			writeErr(w, err)
		case v == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			writeJSON(w, http.StatusOK, v)
		}
	}
	queryID := func(r *http.Request, name string) int64 {
		id, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
		return max(id, 0)
	}
	status := func(w http.ResponseWriter, r *http.Request) {
		st, err := a.ReplyStatus(r.Context())
		reply(w, st, err)
	}
	mux.Handle("GET /api/autoreply", adminOnly(status))
	// Perubahan yang mengaktifkan pengiriman otomatis ditolak 409 sampai
	// dikirim lagi dengan confirm_auto: true.
	mux.Handle("PUT /api/autoreply", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			app.ReplyChange
			ConfirmAuto bool `json:"confirm_auto"`
		}
		if !decode(w, r, &in) {
			return
		}
		if err := a.ConfigureReply(r.Context(), in.ReplyChange, in.ConfirmAuto); err != nil {
			reply(w, nil, err)
			return
		}
		status(w, r)
	}))
	mux.Handle("GET /api/autoreply/history", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		acc := accountQuery(r)
		list, err := a.Store.ReplyHistory(r.Context(), store.ReplyFilter{Server: acc.Server, Session: acc.Session, LeadID: queryID(r, "lead_id"), Before: queryID(r, "before")}, 50)
		reply(w, map[string]any{"entries": list}, err)
	}))
	mux.Handle("GET /api/autoreply/chat", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		acc := accountQuery(r)
		st, err := a.ChatReplyState(r.Context(), acc.Server, acc.Session, queryID(r, "lead_id"))
		reply(w, st, err)
	}))
	// Siapa yang memegang percakapan. POST karena daftarnya bisa panjang.
	mux.Handle("POST /api/handlers", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Items []app.HandlerRef `json:"items"`
		}
		if !decode(w, r, &in) {
			return
		}
		list, err := a.Handlers(r.Context(), in.Items)
		reply(w, map[string]any{"handlers": list}, err)
	}))
	mux.Handle("POST /api/handlers/assign", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			To    string           `json:"to"`
			Items []app.HandlerRef `json:"items"`
		}
		if !decode(w, r, &in) {
			return
		}
		out, err := a.AssignHandler(r.Context(), in.Items, in.To)
		if err != nil {
			reply(w, nil, err)
			return
		}
		reply(w, out, nil)
	}))
	mux.Handle("POST /api/autoreply/pause", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in app.ReplyPauseInput
		if !decode(w, r, &in) {
			return
		}
		out, err := a.PauseReply(r.Context(), in)
		if err != nil {
			reply(w, nil, err)
			return
		}
		reply(w, map[string]string{"message": out.Message}, nil)
	}))
	mux.Handle("POST /api/autoreply/test", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in app.ReplyTestInput
		if !decode(w, r, &in) {
			return
		}
		out, err := a.TestReply(r.Context(), in)
		reply(w, out, err)
	}))
	// Coba lagi: tanpa kode = pratinjau, dengan kode = kirim teks itu.
	mux.Handle("POST /api/autoreply/{id}/retry", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			badRequest(w, "id tidak valid")
			return
		}
		var in struct {
			Code string `json:"confirm_code"`
			Text string `json:"text"`
		}
		if r.ContentLength != 0 && !decode(w, r, &in) {
			return
		}
		out, err := a.RetryReply(r.Context(), id, in.Code, in.Text)
		reply(w, out, err)
	}))
	// Balas dengan AI: jawab semua pesan leads yang belum dijawab, dua langkah yang sama.
	mux.Handle("POST /api/autoreply/answer", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			app.HandlerRef
			Code string `json:"confirm_code"`
			Text string `json:"text"`
		}
		if !decode(w, r, &in) {
			return
		}
		out, err := a.AnswerLead(r.Context(), in.HandlerRef, in.Code, in.Text)
		reply(w, out, err)
	}))
	draft := func(act func(r *http.Request, id int64, body string) error) http.Handler {
		return adminOnly(func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil || id <= 0 {
				badRequest(w, "id tidak valid")
				return
			}
			var in struct {
				Body string `json:"body"`
			}
			if r.ContentLength != 0 && !decode(w, r, &in) {
				return
			}
			reply(w, nil, act(r, id, in.Body))
		})
	}
	mux.Handle("POST /api/autoreply/drafts/{id}/approve", draft(func(r *http.Request, id int64, body string) error {
		return a.ApproveReply(r.Context(), id, body)
	}))
	mux.Handle("POST /api/autoreply/drafts/{id}/discard", draft(func(r *http.Request, id int64, _ string) error {
		return a.DiscardReply(r.Context(), id)
	}))
}
