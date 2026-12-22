package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

var (
	pdfData = []byte("%PDF-1.4\n% price list\n%%EOF\n")
	pngData = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR isi gambar")
)

type filePrev struct {
	ConfirmCode string `json:"confirm_code"`
	Session     string
	Text        string
	Cold        bool
	File        *app.FileInfo
	Error       string
}

func adminToken(t *testing.T, e *env) string {
	t.Helper()
	tok, _, err := e.app.Store.CreateAdminSession(context.Background(), e.app.Cfg.AdminSessionTTL.Duration)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func upload(t *testing.T, e *env, tok string, fields map[string]string, name string, data []byte) (int, filePrev) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	mw.Close()
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/files/prepare", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out filePrev
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func (e *env) mediaFiles(t *testing.T, sub string) []string {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(filepath.Dir(e.app.Cfg.DBPath), "media", sub))
	var out []string
	for _, f := range entries {
		if !f.IsDir() {
			out = append(out, f.Name())
		}
	}
	return out
}

// Kirim file: pratinjau tidak mengirim, konfirmasi mengirim sekali, tercatat
// di riwayat, bisa diunduh lagi, dan kontak dingin kena jeda seperti teks.
func TestKirimFile(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6282222222222", Name: "Bimbel A"}, {Phone: "6283333333333", Name: "Kursus B"}})
	lead, _ := e.app.Store.GetLeadByPhone(ctx, "6282222222222")
	call := adminLogin(t, e)
	tok := adminToken(t, e)
	to := map[string]string{"to": "6282222222222", "server": "vps1", "session": "nomor1", "caption": " Daftar harga "}

	if code, _ := upload(t, e, "", to, "a.pdf", pdfData); code != 401 {
		t.Fatalf("tanpa login harus 401, dapat %d", code)
	}
	code, prev := upload(t, e, tok, to, `..\..\Harga 2026.PDF`, pdfData)
	if code != 200 || prev.ConfirmCode == "" || !prev.Cold || prev.Text != "Daftar harga" {
		t.Fatalf("pratinjau: %d %+v", code, prev)
	}
	if prev.File == nil || prev.File.Name != "Harga 2026.PDF" || prev.File.Mimetype != "application/pdf" || prev.File.Size != int64(len(pdfData)) {
		t.Fatalf("info file: %+v", prev.File)
	}
	if len(e.waha.media) != 0 {
		t.Fatal("pratinjau tidak boleh mengirim")
	}

	var sent struct {
		Sent    bool
		Warning string
		Error   string
		File    *store.Attachment
	}
	if code := call("POST", "/api/messages/confirm", map[string]string{"confirm_code": prev.ConfirmCode}, &sent); code != 200 || !sent.Sent || sent.Warning != "" {
		t.Fatalf("confirm: %d %+v", code, sent)
	}
	if sent.File == nil || sent.File.ID == "" || sent.File.Filename != "Harga 2026.PDF" {
		t.Fatalf("hasil kirim harus menyertakan file: %+v", sent.File)
	}
	if len(e.waha.media) != 1 || e.waha.media[0]["kind"] != "file" || e.waha.media[0]["caption"] != "Daftar harga" {
		t.Fatalf("kiriman ke WAHA: %v", e.waha.media)
	}
	file := e.waha.media[0]["file"].(map[string]any)
	if file["filename"] != "Harga 2026.PDF" || file["mimetype"] != "application/pdf" || file["data"] == "" {
		t.Fatalf("isi file ke WAHA: %v", file)
	}
	if code := call("POST", "/api/messages/confirm", map[string]string{"confirm_code": prev.ConfirmCode}, &sent); code != 400 || len(e.waha.media) != 1 {
		t.Fatalf("kode sekali pakai: %d, terkirim %d", code, len(e.waha.media))
	}

	// Riwayat leads: satu pesan (tidak dobel setelah sinkron WAHA), ada file-nya.
	var det struct {
		Lead     store.Lead
		Messages []store.Message
	}
	call("GET", "/api/leads/"+strconv.FormatInt(lead.ID, 10), nil, &det)
	if len(det.Messages) != 1 || det.Messages[0].File == nil || det.Messages[0].File.Filename != "Harga 2026.PDF" || det.Messages[0].Body != "Daftar harga" {
		t.Fatalf("riwayat: %+v", det.Messages)
	}
	if det.Lead.Status != "sudah_dichat" {
		t.Fatalf("status harus sudah_dichat: %s", det.Lead.Status)
	}

	// Unduh lagi: hanya admin, sebagai lampiran.
	url := e.srv.URL + "/api/files/" + det.Messages[0].File.ID
	get := func(token string) (*http.Response, []byte) {
		req, _ := http.NewRequest("GET", url, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}
	if resp, _ := get(""); resp.StatusCode != 401 {
		t.Fatalf("unduh tanpa login harus 401, dapat %d", resp.StatusCode)
	}
	resp, body := get(tok)
	if resp.StatusCode != 200 || !bytes.Equal(body, pdfData) || resp.Header.Get("Content-Type") != "application/pdf" ||
		!strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("unduh: %d %v", resp.StatusCode, resp.Header)
	}

	// Kontak dingin kedua dalam jeda: ditolak, file sementara tidak tertinggal.
	code, p2 := upload(t, e, tok, map[string]string{"to": "6283333333333", "session": "nomor1"}, "b.pdf", pdfData)
	if code != 400 || !strings.Contains(p2.Error, "tunggu") {
		t.Fatalf("harus kena jeda: %d %s", code, p2.Error)
	}
	if left := e.mediaFiles(t, "pending"); len(left) != 0 {
		t.Fatalf("file sementara tertinggal: %v", left)
	}
	if kept := e.mediaFiles(t, ""); len(kept) != 1 {
		t.Fatalf("harus 1 file tersimpan: %v", kept)
	}
}

func TestKirimFileGambarTanpaCaptionDanBatal(t *testing.T) {
	e := setup(t)
	tok := adminToken(t, e)
	call := adminLogin(t, e)
	e.waha.inbox["6282222222222@c.us"] = true // sudah pernah membalas
	to := map[string]string{"to": "6282222222222", "session": "nomor1"}

	_, prev := upload(t, e, tok, to, "foto.exe", pngData)
	if prev.File == nil || prev.File.Name != "foto.png" || prev.Cold {
		t.Fatalf("akhiran harus mengikuti isi: %+v", prev)
	}
	if code := call("POST", "/api/messages/cancel", map[string]string{"confirm_code": prev.ConfirmCode}, nil); code != 204 {
		t.Fatalf("batal: %d", code)
	}
	if code := call("POST", "/api/messages/confirm", map[string]string{"confirm_code": prev.ConfirmCode}, nil); code != 400 {
		t.Fatalf("setelah batal harus 400, dapat %d", code)
	}
	if len(e.waha.media) != 0 || len(e.mediaFiles(t, "pending")) != 0 {
		t.Fatalf("batal tidak boleh mengirim atau menyisakan file")
	}

	_, prev = upload(t, e, tok, to, "foto.png", pngData)
	if code := call("POST", "/api/messages/confirm", map[string]string{"confirm_code": prev.ConfirmCode}, nil); code != 200 {
		t.Fatalf("confirm: %d", code)
	}
	if len(e.waha.media) != 1 || e.waha.media[0]["kind"] != "image" {
		t.Fatalf("gambar harus lewat sendImage: %v", e.waha.media)
	}
	if _, ok := e.waha.media[0]["caption"]; ok {
		t.Fatal("caption kosong tidak boleh dikirim")
	}
}

func TestKirimFileDitolak(t *testing.T) {
	e := setup(t)
	tok := adminToken(t, e)
	call := adminLogin(t, e)
	to := map[string]string{"to": "6282222222222", "session": "nomor1"}

	for name, tc := range map[string]struct {
		file string
		data []byte
		want string
	}{
		"teks berkedok pdf":  {"a.pdf", []byte("halo ini teks"), "tidak didukung"},
		"html":               {"a.png", []byte("<html><script>x</script>"), "tidak didukung"},
		"kosong":             {"a.pdf", nil, "kosong"},
		"terlalu besar":      {"a.pdf", append([]byte("%PDF-1.4\n"), make([]byte, app.MaxFileSize)...), "terlalu besar"},
		"jauh terlalu besar": {"a.pdf", make([]byte, app.MaxFileSize+3<<20), "terlalu besar"},
	} {
		code, out := upload(t, e, tok, to, tc.file, tc.data)
		if code != 400 || !strings.Contains(out.Error, tc.want) {
			t.Errorf("%s: %d %q", name, code, out.Error)
		}
	}

	// WAHA menolak: alasan jelas, tidak tercatat terkirim, jeda tidak terpakai.
	e.waha.failMedia = true
	_, prev := upload(t, e, tok, to, "a.pdf", pdfData)
	var out struct{ Error string }
	if code := call("POST", "/api/messages/confirm", map[string]string{"confirm_code": prev.ConfirmCode}, &out); code != 400 || !strings.Contains(out.Error, "nomor pengirim") {
		t.Fatalf("gagal kirim: %d %q", code, out.Error)
	}
	if len(e.mediaFiles(t, "pending")) != 0 || len(e.mediaFiles(t, "")) != 0 {
		t.Fatal("file gagal tidak boleh tersimpan")
	}
	e.waha.failMedia = false
	if code, p := upload(t, e, tok, to, "a.pdf", pdfData); code != 200 {
		t.Fatalf("coba lagi setelah gagal harus bisa: %d %s", code, p.Error)
	}
}
