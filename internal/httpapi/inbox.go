package httpapi

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/sodikinnaa/waha-leads/internal/app"
)

// refuseGroup menolak kiriman ke grup: di dashboard grup hanya bisa dibaca.
// Rekap ke grup dan MCP memakai jalurnya sendiri.
func refuseGroup(w http.ResponseWriter, to string) bool {
	if !app.IsGroup(to) {
		return false
	}
	badRequest(w, "grup hanya bisa dibaca; pesan ke grup tidak bisa dikirim dari dashboard")
	return true
}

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
	type lister func(ctx context.Context, server, session string, limit int) ([]app.InboxChat, []string, []app.Account, error)
	list := func(chats lister) http.Handler {
		return adminOnly(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			chats, warnings, needStore, err := chats(r.Context(), q.Get("server"), q.Get("session"), limit(r))
			if err != nil {
				inboxErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"chats": chats, "warnings": warnings, "need_store": needStore})
		})
	}
	mux.Handle("GET /api/inbox/chats", list(a.InboxChats))
	mux.Handle("GET /api/inbox/groups", list(a.InboxGroups))
	mux.Handle("DELETE /api/inbox/chats", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("session") == "" || q.Get("chat") == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session dan chat wajib diisi"})
			return
		}
		if err := a.DeleteChat(r.Context(), q.Get("server"), q.Get("session"), q.Get("chat")); err != nil {
			inboxErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	// Isi media satu pesan (gambar, video, suara, dokumen).
	mux.Handle("GET /api/inbox/media", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("session") == "" || q.Get("chat") == "" || q.Get("id") == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session, chat, dan id wajib diisi"})
			return
		}
		m, err := a.InboxMedia(r.Context(), q.Get("server"), q.Get("session"), q.Get("chat"), q.Get("id"))
		if err != nil {
			inboxErr(w, err)
			return
		}
		defer m.Body.Close()
		h := w.Header()
		// Jenisnya ditentukan pengirim, jadi selalu sebagai lampiran.
		ct := "application/octet-stream"
		if t, params, err := mime.ParseMediaType(m.Mimetype); err == nil {
			ct = mime.FormatMediaType(t, params)
		}
		h.Set("Content-Type", ct)
		if m.Size >= 0 {
			h.Set("Content-Length", strconv.FormatInt(m.Size, 10))
		}
		h.Set("Content-Disposition", "attachment")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "private, max-age=86400")
		_, _ = io.Copy(w, m.Body)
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
