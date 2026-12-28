package waha

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMaybeSent(t *testing.T) {
	send := func(h http.HandlerFunc) error {
		srv := httptest.NewServer(h)
		defer srv.Close()
		c := New(srv.URL, "")
		c.HTTP.Timeout = 100 * time.Millisecond
		_, err := c.SendText(context.Background(), "s", "628@c.us", "x")
		return err
	}
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }
	}
	for name, tc := range map[string]struct {
		h    http.HandlerFunc
		want bool
	}{
		"waktu habis":         {func(w http.ResponseWriter, r *http.Request) { time.Sleep(200 * time.Millisecond) }, true},
		"koneksi putus":       {func(w http.ResponseWriter, r *http.Request) { panic(http.ErrAbortHandler) }, true},
		"respons tak terbaca": {func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"id":{"x":1}}`)) }, true},
		"gateway timeout":     {status(504), true},
		"ditolak WAHA":        {status(422), false},
		"error di dalam WAHA": {status(500), false},
	} {
		err := send(tc.h)
		if err == nil || MaybeSent(err) != tc.want {
			t.Errorf("%s: MaybeSent(%v) harus %v", name, err, tc.want)
		}
	}

	// Server mati: permintaan tidak pernah sampai.
	srv := httptest.NewServer(status(200))
	srv.Close()
	_, err := New(srv.URL, "").SendText(context.Background(), "s", "628@c.us", "x")
	if err == nil || MaybeSent(err) {
		t.Errorf("gagal menyambung berarti belum terkirim: %v", err)
	}
	if MaybeSent(nil) || !MaybeSent(errors.New("lain")) {
		t.Error("nil = tidak ada masalah; error tak dikenal = anggap tidak pasti")
	}
}
