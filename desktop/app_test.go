//go:build e2e

// Tes sambungan aplikasi desktop ke backend yang sedang jalan: memanggil
// fungsi Go yang dipakai tampilan (sama persis dengan yang di-bind Wails).
//
//	E2E_BASE_URL=http://127.0.0.1:8080 E2E_ADMIN_PASS=... \
//	E2E_WAHA_URL=http://waha:3000 E2E_WAHA_KEY=... \
//	go test -tags e2e -v .
//
// Tes ini membuat server "e2edesk" dan sesi sess, lalu menghapusnya.
// Tidak ada pesan WhatsApp yang terkirim.
package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func need(t *testing.T, k string) string {
	t.Helper()
	v := os.Getenv(k)
	if v == "" {
		t.Skipf("%s belum diisi", k)
	}
	return v
}

func strp(s string) *string { return &s }

func TestDesktopAgainstBackend(t *testing.T) {
	base := need(t, "E2E_BASE_URL")
	pass := need(t, "E2E_ADMIN_PASS")
	wahaURL, wahaKey := need(t, "E2E_WAHA_URL"), need(t, "E2E_WAHA_KEY")
	user := os.Getenv("E2E_ADMIN_USER")
	if user == "" {
		user = "admin"
	}
	// Pengaturan (alamat server, username) ditulis ke folder sementara,
	// bukan ke folder config aplikasi di komputer ini.
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("AppData", tmp)
	t.Setenv("HOME", tmp)

	a := NewApp()
	cleaned := false // data tes sudah dibersihkan sebelum logout

	// Belum login: semua panggilan minta login.
	if _, err := a.Accounts(); err == nil || err.Error() != ErrSessionExpired {
		t.Fatalf("sebelum login harus %s, dapat %v", ErrSessionExpired, err)
	}

	// ---- Login ----
	if _, err := a.Login(base, user, "password-salah"); err == nil || err.Error() != "username atau password salah" {
		t.Fatalf("password salah: %v", err)
	}
	if _, err := a.Login("http://leads.contoh.id", user, pass); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("http ke host non-lokal harus ditolak: %v", err)
	}
	if _, err := a.Login("leads.contoh.id", user, pass); err == nil {
		t.Fatal("alamat tanpa skema harus ditolak")
	}
	res, err := a.Login(base+"/", user, pass)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, res.ExpiresAt); err != nil {
		t.Fatalf("expiresAt tidak valid: %q", res.ExpiresAt)
	}
	if s := a.GetSettings(); s.BaseURL != strings.TrimRight(base, "/") || s.Username != user {
		t.Fatalf("pengaturan tidak tersimpan: %+v", s)
	}
	t.Log("login: OK")

	// ---- Server WAHA ----
	_ = a.DeleteServer("e2edesk") // sisa tes sebelumnya
	_, err = a.AddServer(ServerInput{Name: "e2edesk", URL: wahaURL, APIKey: strp("kunci-salah")})
	if err == nil || !strings.HasPrefix(err.Error(), ErrUnreachablePrefix) {
		t.Fatalf("key salah harus berawalan %s: %v", ErrUnreachablePrefix, err)
	}
	saved, err := a.AddServer(ServerInput{Name: "e2edesk", URL: wahaURL, APIKey: strp(wahaKey)})
	if err != nil {
		t.Fatalf("tambah server: %v", err)
	}
	if saved.Server.Name != "e2edesk" || !saved.Server.HasAPIKey || !strings.HasPrefix(saved.Server.APIKeyHint, "…") {
		t.Fatalf("data server tersimpan salah: %+v", saved.Server)
	}
	defer func() {
		if !cleaned {
			_ = a.DeleteServer("e2edesk")
		}
	}()
	list, err := a.Servers()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range list {
		if s.Name == "e2edesk" {
			found = true
			if strings.Contains(s.APIKeyHint, wahaKey) {
				t.Fatal("API key utuh bocor ke aplikasi")
			}
		}
	}
	if !found {
		t.Fatalf("server e2edesk tidak ada di daftar: %+v", list)
	}
	// Ubah alamat tanpa ganti key.
	if _, err := a.UpdateServer("e2edesk", ServerInput{URL: wahaURL}); err != nil {
		t.Fatalf("ubah server tanpa ganti key: %v", err)
	}
	t.Log("server: tambah, daftar, ubah OK")

	// ---- Sesi ----
	// Nama unik: logout di WAHA tidak menghapus sesi, jadi sisa tes lama bisa bentrok.
	sess := fmt.Sprintf("e2edesk%d", time.Now().Unix()%1000000)
	t.Cleanup(func() { deleteWAHASession(t, sess, wahaKey) })
	if err := a.CreateSession("e2edesk", sess); err != nil {
		t.Fatalf("buat sesi: %v", err)
	}
	defer func() {
		if !cleaned {
			_ = a.SessionAction("e2edesk", sess, "logout")
		}
	}()
	accs, err := a.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	var st string
	for _, acc := range accs {
		if acc.Server == "e2edesk" && acc.Session == sess {
			st = acc.Status
		}
	}
	if st == "" {
		t.Fatalf("sesi baru tidak muncul: %+v", accs)
	}
	qr, err := a.QR("e2edesk", sess)
	switch {
	case err == nil && qr.Mimetype == "image/png" && len(qr.Data) > 100:
		t.Log("QR: gambar PNG asli")
	case err != nil && strings.Contains(err.Error(), "WAHA membalas") && !strings.Contains(err.Error(), ErrSessionExpired):
		t.Logf("QR belum ada (status %s), pesan jelas: %.120s", st, err.Error())
	default:
		t.Fatalf("QR: %+v %v", qr, err)
	}
	if err := a.SessionAction("e2edesk", sess, "hapus"); err == nil || !strings.Contains(err.Error(), "aksi tidak dikenal") {
		t.Fatalf("aksi tak dikenal harus ditolak: %v", err)
	}
	t.Logf("sesi: buat, daftar (status %s), QR OK", st)

	// ---- Leads ----
	counts, err := a.Counts()
	if err != nil || len(counts) != 6 {
		t.Fatalf("hitungan status: %v %v", counts, err)
	}
	name := fmt.Sprintf("E2E Desktop %d", time.Now().UnixNano())
	// Buat leads tes lewat webhook tidak bisa dari sini; pakai leads yang ada, atau lewati kalau kosong.
	leads, err := a.Leads("", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(leads) == 0 {
		t.Log("database belum punya leads; bagian leads dilewati (jalankan e2e backend dulu untuk mengisi)")
	} else {
		l := leads[0]
		d, err := a.Lead(l.ID)
		if err != nil || d.Lead.ID != l.ID {
			t.Fatalf("detail leads: %+v %v", d, err)
		}
		today := time.Now().In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02")
		upd, err := a.UpdateLead(l.ID, LeadPatch{Status: strp("minat"), NextFollowup: strp(today), Note: strp("cek desktop " + name)})
		if err != nil || upd.Status != "minat" || upd.NextFollowup != today || !strings.Contains(upd.Notes, name) {
			t.Fatalf("update leads: %+v %v", upd, err)
		}
		if _, err := a.UpdateLead(l.ID, LeadPatch{Status: strp("ngasal")}); err == nil || !strings.Contains(err.Error(), "tidak dikenal") {
			t.Fatalf("status ngasal harus ditolak: %v", err)
		}
		fu, err := a.Followups()
		if err != nil {
			t.Fatal(err)
		}
		in := false
		for _, f := range fu {
			in = in || f.ID == l.ID
		}
		if !in {
			t.Fatal("leads yang dijadwalkan hari ini tidak muncul di follow up")
		}
		filtered, err := a.Leads("minat", "")
		if err != nil || len(filtered) == 0 {
			t.Fatalf("filter status: %v", err)
		}
		for _, f := range filtered {
			if f.Status != "minat" {
				t.Fatalf("filter status bocor: %+v", f)
			}
		}
		// Kembalikan jadwal dan tandai sebagai data tes.
		if _, err := a.UpdateLead(l.ID, LeadPatch{Status: strp("tidak_minat"), NextFollowup: strp(""), Note: strp("data tes desktop, abaikan")}); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Lead(999999999); err == nil || !strings.Contains(err.Error(), "tidak ditemukan") {
			t.Fatalf("leads tidak ada: %v", err)
		}
		t.Log("leads: daftar, detail, update, filter, follow up OK")
	}

	// ---- Logout ----
	// Bersihkan sesi dan server sebelum logout (defer di atas butuh login).
	if err := a.SessionAction("e2edesk", sess, "logout"); err != nil {
		t.Errorf("logout sesi: %v", err)
	}
	if err := a.DeleteServer("e2edesk"); err != nil {
		t.Errorf("hapus server: %v", err)
	}
	cleaned = true
	a.Logout()
	for name, f := range map[string]func() error{
		"Accounts":  func() error { _, err := a.Accounts(); return err },
		"Servers":   func() error { _, err := a.Servers(); return err },
		"Leads":     func() error { _, err := a.Leads("", ""); return err },
		"Followups": func() error { _, err := a.Followups(); return err },
	} {
		if err := f(); err == nil || err.Error() != ErrSessionExpired {
			t.Fatalf("%s setelah logout harus %s, dapat %v", name, ErrSessionExpired, err)
		}
	}
	// Token lama juga sudah mati di server: login lagi lalu pakai token lama tidak mungkin dari luar,
	// jadi cukup pastikan login ulang berjalan.
	if _, err := a.Login(base, user, pass); err != nil {
		t.Fatalf("login ulang: %v", err)
	}
	a.Logout()
	t.Log("logout: semua panggilan minta login lagi")
}

// deleteWAHASession menghapus sesi tes langsung di WAHA, kalau alamatnya diketahui.
func deleteWAHASession(t *testing.T, name, key string) {
	direct := strings.TrimRight(os.Getenv("E2E_WAHA_DIRECT_URL"), "/")
	if direct == "" {
		t.Logf("E2E_WAHA_DIRECT_URL kosong: sesi %s masih ada di WAHA, hapus manual kalau perlu", name)
		return
	}
	req, _ := http.NewRequest(http.MethodDelete, direct+"/api/sessions/"+name, nil)
	req.Header.Set("X-Api-Key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Logf("hapus sesi %s di WAHA: %v", name, err)
		return
	}
	resp.Body.Close()
	t.Logf("sesi %s dihapus dari WAHA (%d)", name, resp.StatusCode)
}
