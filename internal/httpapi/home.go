package httpapi

import (
	"encoding/json"
	"html/template"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/sodikinnaa/waha-leads/internal/app"
)

// version diambil dari info VCS yang ditempel go build (commit pendek).
var version = func() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return s.Value[:7]
			}
		}
	}
	return "dev"
}()

var homeTmpl = template.Must(template.New("home").Parse(`<!DOCTYPE html>
<html lang="id"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Name}}</title>
{{with .Icon}}<link rel="icon" href="{{.}}">{{end}}
<style>
body{font-family:system-ui,sans-serif;max-width:560px;margin:12vh auto;padding:0 20px;color:#1f2937;line-height:1.6}
h1{font-size:1.5rem;margin:0 0 .25rem}.ok{color:{{.Color}};font-weight:600}
code{background:#f3f4f6;padding:1px 6px;border-radius:4px}small{color:#6b7280}
</style></head><body>
<h1>{{.Name}}</h1>
<p class="ok">● Backend berjalan</p>
<p><a href="/dashboard/">Buka dashboard admin →</a></p>
<p>Bisa juga dipakai dari:</p>
<ul>
<li>Aplikasi desktop admin: alamat server <code>{{.Origin}}</code></li>
<li>Connector Claude (MCP): <code>{{.Origin}}/mcp</code> dengan Bearer token</li>
</ul>
<small>versi {{.Version}}</small>
</body></html>`))

// home menampilkan status singkat di "/" supaya domain tidak 404 di browser.
func home(a *app.App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { homePage(a, w, r) }
}

func homePage(a *app.App, w http.ResponseWriter, r *http.Request) {
	if !strings.Contains(r.Header.Get("Accept"), "text/html") {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"app": "waha-leads", "status": "ok", "version": version,
		})
		return
	}
	scheme := "https"
	if r.TLS == nil && r.Header.Get("X-Forwarded-Proto") == "" {
		scheme = "http"
	}
	b := a.BrandView(r.Context())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	homeTmpl.Execute(w, map[string]any{"Name": b.BrandName, "Icon": b.Favicon, "Color": b.Primary, "Origin": scheme + "://" + r.Host, "Version": version})
}
