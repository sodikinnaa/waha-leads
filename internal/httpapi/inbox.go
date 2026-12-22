package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/sodikinnaa/waha-leads/internal/app"
)

// Halaman Chat (ala WhatsApp Web): hanya nomor yang webhook sistem ini
// terpasang. Nomor lain dijawab 403.
func registerInbox(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	inboxErr := func(w http.ResponseWriter, err error) {
		if errors.Is(err, app.ErrNotInbox) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeErr(w, err)
	}
	limit := func(r *http.Request) int {
		n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		return n
	}

	mux.Handle("GET /api/inbox/accounts", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.InboxAccounts(r.Context()))
	}))
	mux.Handle("GET /api/inbox/chats", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		chats, warnings, err := a.InboxChats(r.Context(), q.Get("server"), q.Get("session"), limit(r))
		if err != nil {
			inboxErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"chats": chats, "warnings": warnings})
	}))
	mux.Handle("GET /api/inbox/messages", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("session") == "" || q.Get("chat") == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session dan chat wajib diisi"})
			return
		}
		msgs, lead, err := a.InboxMessages(r.Context(), q.Get("server"), q.Get("session"), q.Get("chat"), limit(r))
		if err != nil {
			inboxErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "lead": lead})
	}))
}
