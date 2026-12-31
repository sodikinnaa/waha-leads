// Package httpapi memasang semua endpoint HTTP: MCP, webhook WAHA, dan API admin.
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/server"
	"golang.org/x/crypto/bcrypt"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/chatgpt"
	"github.com/sodikinnaa/waha-leads/internal/config"
	"github.com/sodikinnaa/waha-leads/internal/mcptools"
	"github.com/sodikinnaa/waha-leads/internal/store"
	"github.com/sodikinnaa/waha-leads/internal/waha"
	"github.com/sodikinnaa/waha-leads/internal/webui"
)

// Handler memasang semua endpoint. connector (NewChatGPT) boleh dikosongkan; tanpa
// itu path connector ChatGPT dijawab 404.
func Handler(a *app.App, connector ...*chatgpt.Module) http.Handler {
	mux := http.NewServeMux()

	daily, admin := mcpHandler(a, mcptools.NewServer(a, false), "/mcp"), mcpHandler(a, mcptools.NewServer(a, true), "/mcp/admin")
	for _, m := range connector {
		m.Mount(mux)
	}

	// Halaman status; hanya tepat "/", path lain tetap 404.
	mux.HandleFunc("GET /{$}", home(a))
	// Dashboard admin (SPA). "/dashboard" dialihkan mux ke "/dashboard/".
	mux.Handle("GET "+webui.Prefix, webui.Handler(brandIndex(a)))

	// Token harian TIDAK bisa membuka /mcp/admin.
	mux.Handle("/mcp", requireBearer(func(r *http.Request, tok string) bool {
		return eq(tok, a.Cfg.MCPToken) || eq(tok, a.Cfg.MCPAdminToken)
	}, daily))
	mux.Handle("/mcp/admin", requireBearer(func(r *http.Request, tok string) bool {
		return eq(tok, a.Cfg.MCPAdminToken) || a.Store.ValidAdminSession(r.Context(), tok)
	}, admin))

	// Untuk connector claude.ai (Settings > Connectors), yang tidak bisa
	// mengirim header Authorization: token ada di path URL. Token salah = 404
	// (bukan 401) supaya klien tidak mencoba login OAuth.
	inPath := func(token func() string, h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !eq(r.PathValue("token"), token()) {
				http.NotFound(w, r)
				return
			}
			h.ServeHTTP(w, r)
		})
	}
	mux.Handle("/mcp/k/{token}", inPath(func() string { return a.Cfg.MCPToken }, daily))
	mux.Handle("/mcp/admin/k/{token}", inPath(func() string { return a.Cfg.MCPAdminToken }, admin))

	mux.HandleFunc("POST /webhook/waha/{server}", func(w http.ResponseWriter, r *http.Request) {
		if !eq(r.URL.Query().Get("secret"), a.Cfg.WebhookSecret) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		srv := r.PathValue("server")
		if _, _, err := a.Client(srv); err != nil {
			http.Error(w, "server tidak dikenal", http.StatusNotFound)
			return
		}
		var ev waha.Event
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&ev); err != nil {
			http.Error(w, "body tidak valid", http.StatusBadRequest)
			return
		}
		if err := a.HandleEvent(r.Context(), srv, ev); err != nil {
			log.Printf("webhook %s: %v", srv, err)
			http.Error(w, "gagal mencatat", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// ---- API admin untuk aplikasi desktop ----

	mux.HandleFunc("POST /api/admin/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Username, Password string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
			return
		}
		if !validAdminLogin(a.Cfg, in.Username, in.Password) {
			a.Audit(r.Context(), "dashboard", "login", "", false, "username atau password salah")
			time.Sleep(time.Second) // perlambat tebak-tebakan password
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "username atau password salah"})
			return
		}
		tok, exp, err := a.Store.CreateAdminSession(r.Context(), a.Cfg.AdminSessionTTL.Duration)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal membuat sesi"})
			return
		}
		a.Audit(r.Context(), "dashboard", "login", "", true, "")
		writeJSON(w, http.StatusOK, map[string]any{"token": tok, "expires_at": exp.Format(time.RFC3339)})
	})

	adminOnly := func(h http.HandlerFunc) http.Handler {
		return requireBearer(func(r *http.Request, tok string) bool { return a.Store.ValidAdminSession(r.Context(), tok) }, audited(a, h))
	}
	registerAutoSend(mux, a, adminOnly)
	registerStats(mux, a, adminOnly)
	registerRecap(mux, a, adminOnly)
	registerInbox(mux, a, adminOnly)
	registerFiles(mux, a, adminOnly)
	registerQuickReplies(mux, a, adminOnly)
	registerFollowUp(mux, a, adminOnly)
	registerInsight(mux, a, adminOnly)
	registerAutoReply(mux, a, adminOnly)
	registerBranding(mux, a, adminOnly)
	registerForms(mux, a, adminOnly)
	registerPublicForms(mux, a)
	for _, m := range connector {
		registerChatGPT(mux, m, adminOnly)
	}
	mux.Handle("POST /api/admin/logout", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		_ = a.Store.DeleteAdminSession(r.Context(), bearer(r))
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("GET /api/accounts", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.Accounts(r.Context()))
	}))
	mux.Handle("GET /api/leads", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f := store.LeadFilter{
			Status: q.Get("status"), Q: q.Get("q"), Account: accountQuery(r), WACheck: q.Get("wa_check"), Label: q.Get("label"),
		}
		// has_draft: "true" sudah dipasangi pesan auto kirim, "false" belum.
		if v := q.Get("has_draft"); v == "true" || v == "false" {
			b := v == "true"
			f.HasDraft = &b
		}
		list, err := a.Store.ListLeads(r.Context(), f, 500)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, list)
	}))
	mux.Handle("GET /api/leads/labels", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		c, err := a.Store.CountByLabel(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, c)
	}))
	mux.Handle("GET /api/leads/counts", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		c, err := a.Store.CountByStatus(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, c)
	}))
	mux.Handle("GET /api/leads/{id}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id tidak valid"})
			return
		}
		l, err := a.Store.GetLead(r.Context(), id)
		if err != nil {
			writeErr(w, err)
			return
		}
		// Tarik riwayat dari WAHA dulu supaya chat keluar ikut tampil.
		// Gagal (WAHA mati/lambat) tidak menghalangi panel terbuka.
		syncErr := ""
		sctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		if err := a.SyncLeadChat(sctx, l); err != nil {
			slog.Warn("sinkron riwayat chat gagal", "lead", id, "error", err)
			syncErr = err.Error()
		}
		cancel()
		if nl, err := a.Store.GetLead(r.Context(), id); err == nil {
			l = nl
		}
		msgs, err := a.Store.LeadMessages(r.Context(), id, 100)
		if err != nil {
			writeErr(w, err)
			return
		}
		stop, err := a.Store.OptOutOf(r.Context(), l.Phone)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"lead": l, "messages": msgs, "sync_error": syncErr, "opt_out": stop})
	}))
	mux.Handle("PATCH /api/leads/{id}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id tidak valid"})
			return
		}
		var in struct {
			Status       *string `json:"status"`
			NextFollowup *string `json:"next_followup"`
			Note         *string `json:"note"`
			Name         *string `json:"name"`
			Label        *string `json:"label"`
			// Nomor WA yang memegang leads; keduanya "" = kosongkan.
			WAServer  *string `json:"wa_server"`
			WASession *string `json:"wa_session"`
			// Pesan auto kirim; "" = keluarkan dari antrian.
			Draft *string `json:"draft"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
			return
		}
		u := store.LeadUpdate{Status: in.Status, NextFollowup: in.NextFollowup, AppendNote: in.Note, Name: in.Name, Draft: in.Draft, Category: in.Label}
		if in.WAServer != nil || in.WASession != nil {
			acc, err := a.LeadAccount(deref(in.WAServer), deref(in.WASession))
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			u.Account = &acc
		}
		l, err := a.Store.UpdateLead(r.Context(), id, u)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, l)
	}))
	mux.Handle("POST /api/leads/import", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			CSV    string `json:"csv"`
			Source string `json:"source"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
			return
		}
		leads, invalid, err := mcptools.ParseLeadsCSV(in.CSV, in.Source)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		res, warn, err := a.ImportLeads(r.Context(), leads)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"inserted": res.Inserted, "duplicates": res.Duplicates, "updated": res.Updated, "invalid": append(invalid, warn...)})
	}))
	mux.Handle("GET /api/followups", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		until := r.URL.Query().Get("until")
		if until == "" {
			until = time.Now().In(mcptools.Jakarta).Format("2006-01-02")
		}
		list, err := a.Store.ListFollowups(r.Context(), until, accountQuery(r), 500)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"until": until, "leads": list})
	}))

	// Info koneksi MCP untuk halaman "Akses MCP". Hanya admin; sesi admin
	// sendiri sudah bisa membuka /mcp/admin, jadi ini bukan tambahan hak.
	mux.Handle("GET /api/mcp", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		base := a.Cfg.PublicURL
		if base == "" {
			scheme := "https"
			if r.TLS == nil && r.Header.Get("X-Forwarded-Proto") == "" {
				scheme = "http"
			}
			base = scheme + "://" + r.Host
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"endpoints": []map[string]string{
				{"kind": "daily", "url": base + "/mcp", "token": a.Cfg.MCPToken, "connector_url": base + "/mcp/k/" + a.Cfg.MCPToken},
				{"kind": "admin", "url": base + "/mcp/admin", "token": a.Cfg.MCPAdminToken, "connector_url": base + "/mcp/admin/k/" + a.Cfg.MCPAdminToken},
			},
		})
	}))

	// Server WAHA
	mux.Handle("GET /api/servers", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		list, err := a.ListServers(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}))
	saveServer := func(w http.ResponseWriter, r *http.Request, name string) {
		var in app.ServerInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
			return
		}
		var (
			info     *app.ServerInfo
			sessions int
			err      error
		)
		if name == "" {
			info, sessions, err = a.AddServer(r.Context(), in)
		} else {
			info, sessions, err = a.UpdateServer(r.Context(), name, in)
		}
		var unreachable *app.ErrUnreachable
		switch {
		case errors.As(err, &unreachable):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "unreachable": true})
		case err != nil:
			writeErr(w, err)
		default:
			writeJSON(w, http.StatusOK, map[string]any{"server": info, "sessions": sessions})
		}
	}
	mux.Handle("POST /api/servers", adminOnly(func(w http.ResponseWriter, r *http.Request) { saveServer(w, r, "") }))
	mux.Handle("PUT /api/servers/{name}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		saveServer(w, r, r.PathValue("name"))
	}))
	mux.Handle("DELETE /api/servers/{name}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if err := a.DeleteServer(r.Context(), r.PathValue("name")); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	// Sesi WAHA
	mux.Handle("POST /api/sessions", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Server, Session string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || in.Session == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "isi server dan session"})
			return
		}
		if !validSessionName(in.Session) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nama sesi hanya huruf kecil, angka, - dan _"})
			return
		}
		srv, c, err := a.Client(in.Server)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if _, err := c.CreateSession(r.Context(), in.Session, a.WebhookURL(srv)); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"server": srv, "session": in.Session, "webhook": a.WebhookURL(srv) != ""})
	}))
	mux.Handle("GET /api/sessions/{server}/{session}/qr", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		_, c, err := a.Client(r.PathValue("server"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		qr, err := c.QR(r.Context(), r.PathValue("session"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, qr)
	}))
	// Kirim pesan dari dashboard: dua langkah seperti send_message di MCP
	// (pratinjau + kode konfirmasi), dengan jeda kontak dingin yang sama.
	mux.Handle("POST /api/messages/prepare", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ To, Text, Server, Session string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
			return
		}
		if refuseGroup(w, in.To) {
			return
		}
		prev, err := a.PrepareSend(r.Context(), in.Server, in.Session, in.To, in.Text)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, prev)
	}))
	mux.Handle("POST /api/messages/confirm", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code string `json:"confirm_code"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
			return
		}
		msg, p, err := a.ConfirmSend(r.Context(), strings.TrimSpace(in.Code))
		if err != nil && msg == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		out := map[string]any{"sent": true, "server": p.Server, "session": p.Session, "to": p.ChatID, "message_id": msg.ID}
		if err != nil {
			out["warning"] = err.Error()
		} else if f := p.Attachment(); f != nil {
			out["file"] = f
		}
		writeJSON(w, http.StatusOK, out)
	}))

	// Pasang / lepas webhook sistem ini di satu sesi. Lebih spesifik dari {action}.
	mux.Handle("POST /api/sessions/{server}/{session}/webhook", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body tidak valid"})
			return
		}
		st, err := a.SetWebhook(r.Context(), r.PathValue("server"), r.PathValue("session"), in.On)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"webhook": st})
	}))
	// Nyalakan penyimpanan chat (store NOWEB) di sesi yang sudah ada.
	mux.Handle("POST /api/sessions/{server}/{session}/store", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		if err := a.EnableChatStore(r.Context(), r.PathValue("server"), r.PathValue("session")); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("POST /api/sessions/{server}/{session}/{action}", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		_, c, err := a.Client(r.PathValue("server"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		action := r.PathValue("action")
		if action != "restart" && action != "stop" && action != "logout" && action != "start" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "aksi tidak dikenal"})
			return
		}
		if err := c.SessionAction(r.Context(), r.PathValue("session"), action); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	return brandedNotFound(a, mux)
}

// mcpHandler menyajikan satu server MCP (tools) di path.
func mcpHandler(a *app.App, tools *server.MCPServer, path string) http.Handler {
	// upload_file menerima base64 di badan request: batas bawaan 4 MB dinaikkan
	// supaya muat file sebesar app.MaxFileSize (base64 + baris baru).
	opts := []server.StreamableHTTPOption{
		server.WithMaxRequestBodyBytes(app.MaxFileSize*3/2 + 1<<20),
		server.WithEndpointPath(path),
		server.WithStateLess(true),
	}
	if u, err := url.Parse(a.Cfg.PublicURL); err == nil && u.Host != "" {
		opts = append(opts, server.WithAllowedHosts(u.Host))
	}
	return server.NewStreamableHTTPServer(tools, opts...)
}

// validAdminLogin memeriksa akun admin. bcrypt selalu dijalankan supaya lama
// jawabannya tidak membocorkan apakah username-nya benar.
func validAdminLogin(cfg *config.Config, username, password string) bool {
	userOK := eq(username, cfg.AdminUsername)
	passOK := bcrypt.CompareHashAndPassword([]byte(cfg.AdminPasswordHash), []byte(password)) == nil
	return userOK && passOK
}

func requireBearer(ok func(*http.Request, string) bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ok(r, bearer(r)) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="waha-leads"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if t, ok := strings.CutPrefix(h, "Bearer "); ok {
		return strings.TrimSpace(t)
	}
	return ""
}

func eq(a, b string) bool {
	return a != "" && b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// writeErr memetakan error ke status HTTP yang masuk akal.
func writeErr(w http.ResponseWriter, err error) {
	var apiErr *waha.APIError
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "tidak ditemukan"})
	case errors.As(err, &apiErr):
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
}

func validSessionName(s string) bool {
	if len(s) == 0 || len(s) > 40 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// accountQuery: filter nomor WA dari ?server=&session= (session "-" = belum dipegang).
func accountQuery(r *http.Request) store.Account {
	q := r.URL.Query()
	return store.Account{Server: strings.TrimSpace(q.Get("server")), Session: strings.TrimSpace(q.Get("session"))}
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
