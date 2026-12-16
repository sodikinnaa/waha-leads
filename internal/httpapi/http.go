// Package httpapi memasang semua endpoint HTTP: MCP, webhook WAHA, dan API admin.
package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/server"
	"golang.org/x/crypto/bcrypt"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/mcptools"
	"github.com/sodikinnaa/waha-leads/internal/waha"
)

func Handler(a *app.App) http.Handler {
	mux := http.NewServeMux()

	var mcpOpts []server.StreamableHTTPOption
	if a.Cfg.PublicURL != "" {
		if u, err := url.Parse(a.Cfg.PublicURL); err == nil && u.Host != "" {
			mcpOpts = append(mcpOpts, server.WithAllowedHosts(u.Host))
		}
	}
	daily := server.NewStreamableHTTPServer(mcptools.NewServer(a, false),
		append(mcpOpts, server.WithEndpointPath("/mcp"), server.WithStateLess(true))...)
	admin := server.NewStreamableHTTPServer(mcptools.NewServer(a, true),
		append(mcpOpts, server.WithEndpointPath("/mcp/admin"), server.WithStateLess(true))...)

	// Token harian TIDAK bisa membuka /mcp/admin.
	mux.Handle("/mcp", requireBearer(func(r *http.Request, tok string) bool {
		return eq(tok, a.Cfg.MCPToken) || eq(tok, a.Cfg.MCPAdminToken)
	}, daily))
	mux.Handle("/mcp/admin", requireBearer(func(r *http.Request, tok string) bool {
		return eq(tok, a.Cfg.MCPAdminToken) || a.Store.ValidAdminSession(r.Context(), tok)
	}, admin))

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
		userOK := eq(in.Username, a.Cfg.AdminUsername)
		passOK := bcrypt.CompareHashAndPassword([]byte(a.Cfg.AdminPasswordHash), []byte(in.Password)) == nil
		if !userOK || !passOK {
			time.Sleep(time.Second) // perlambat tebak-tebakan password
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "username atau password salah"})
			return
		}
		tok, exp, err := a.Store.CreateAdminSession(r.Context(), a.Cfg.AdminSessionTTL.Duration)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal membuat sesi"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"token": tok, "expires_at": exp.Format(time.RFC3339)})
	})

	adminOnly := func(h http.HandlerFunc) http.Handler {
		return requireBearer(func(r *http.Request, tok string) bool { return a.Store.ValidAdminSession(r.Context(), tok) }, h)
	}
	mux.Handle("POST /api/admin/logout", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		_ = a.Store.DeleteAdminSession(r.Context(), bearer(r))
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("GET /api/accounts", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.Accounts(r.Context()))
	}))
	mux.Handle("GET /api/leads", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		list, err := a.Store.ListLeads(r.Context(), r.URL.Query().Get("status"), r.URL.Query().Get("q"), 500)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, list)
	}))

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	return mux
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
