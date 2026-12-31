package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestJembatanFormulir(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.String() + " " + string(b)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	a := &App{baseURL: srv.URL, token: "t", http: srv.Client()}
	out, err := a.CallAPI("PUT", "/api/forms/3?x=1", `{"rev":1}`)
	if err != nil || out != `{"ok":true}` || got != `PUT /api/forms/3?x=1 {"rev":1}` {
		t.Fatal(out, err, got)
	}
	for _, p := range []string{"/api/leads/3", "/api/servers", "/api/forms/../servers", "/api/formsx", "@evil.test/api/forms", "/api/forms/%2e%2e/servers"} {
		if _, err := a.CallAPI("GET", p, ""); err == nil {
			t.Errorf("%s seharusnya ditolak", p)
		}
	}
	for _, p := range []string{"/brand.json", "/api/branding/preview", "/api/leads/12/forms", "/api/form-responses/4/files/ABC", "/api/forms/1/export?format=csv"} {
		if err := allowedPath(p); err != nil {
			t.Errorf("%s seharusnya boleh", p)
		}
	}
}
