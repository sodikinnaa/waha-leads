package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestPublicIP(t *testing.T) {
	for _, s := range []string{"8.8.8.8", "43.173.28.197", "2606:4700:4700::1111"} {
		if !publicIP(netip.MustParseAddr(s)) {
			t.Errorf("%s harusnya publik", s)
		}
	}
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.100.0.1",
		"0.0.0.0", "255.255.255.255", "224.0.0.1", "::1", "::", "fe80::1", "fc00::1", "::ffff:127.0.0.1",
		"64:ff9b::a9fe:a9fe", "2002:7f00:1::"} {
		if publicIP(netip.MustParseAddr(s)) {
			t.Errorf("%s harusnya ditolak", s)
		}
	}
}

// Pengunduh bawaan tidak mau menyambung ke mesin sendiri, juga lewat nama.
func TestFetcherTolakInternal(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server internal tidak boleh dihubungi")
	}))
	defer srv.Close()
	a := &App{Fetcher: safeFetcher()}
	for _, link := range []string{srv.URL, "https://localhost/x.pdf", "https://169.254.169.254/x"} {
		_, err := a.AddSavedFileFromURL(context.Background(), "x", link, "")
		if err != errBlockedAddr {
			t.Errorf("%s: %v", link, err)
		}
	}
	for _, link := range []string{"http://example.com/x.pdf", "file:///etc/passwd", "https://u:p@example.com/x", "x.pdf"} {
		if _, err := a.AddSavedFileFromURL(context.Background(), "x", link, ""); err == nil || !strings.Contains(err.Error(), "https://") {
			t.Errorf("%s: %v", link, err)
		}
	}
}

func TestDriveDirect(t *testing.T) {
	want := "https://drive.google.com/uc?export=download&id=abc123"
	for _, s := range []string{"https://drive.google.com/file/d/abc123/view?usp=sharing", "https://drive.google.com/open?id=abc123", want} {
		u, _ := url.Parse(s)
		if got := driveDirect(u).String(); got != want {
			t.Errorf("%s -> %s", s, got)
		}
	}
	u, _ := url.Parse("https://example.com/file/d/abc/view")
	if got := driveDirect(u); got != u {
		t.Errorf("link lain tidak boleh diubah: %s", got)
	}
}
