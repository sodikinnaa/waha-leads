package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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

// File siap kirim: disimpan sekali dari dashboard, dipilih dan dikirim lewat
// MCP dengan pratinjau dulu, dan tetap ada di riwayat walau dihapus dari daftar.
func TestFileSiapKirimLewatMCP(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok := adminToken(t, e)
	call := adminLogin(t, e)
	e.app.Store.ImportLeads(ctx, []store.Lead{{Phone: "6282222222222", Name: "Bimbel A"}, {Phone: "6283333333333", Name: "Kursus B"}})
	lead, _ := e.app.Store.GetLeadByPhone(ctx, "6282222222222")
	e.app.Store.UpdateLead(ctx, lead.ID, store.LeadUpdate{Account: &[2]string{"vps1", "nomor1"}})

	save := func(token, label string, data []byte) (int, store.SavedFile, string) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("label", label)
		fw, _ := mw.CreateFormFile("file", "harga.pdf")
		fw.Write(data)
		mw.Close()
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/library", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var out struct {
			store.SavedFile
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &out)
		return resp.StatusCode, out.SavedFile, out.Error
	}
	// Token MCP tidak bisa menambah file.
	if code, _, _ := save("token-admin", "Price list", pdfData); code != 401 {
		t.Fatalf("token MCP tidak boleh unggah: %d", code)
	}
	code, saved, msg := save(tok, " Price list ", pdfData)
	if code != 200 || saved.ID == "" || saved.Label != "Price list" || saved.Filename != "harga.pdf" {
		t.Fatalf("simpan: %d %+v %s", code, saved, msg)
	}
	if code, _, msg := save(tok, "price LIST", pdfData); code != 400 || !strings.Contains(msg, "sudah ada") {
		t.Fatalf("nama dobel: %d %s", code, msg)
	}
	if code, _, _ := save(tok, "Teks", []byte("halo")); code != 400 {
		t.Fatalf("format salah harus ditolak: %d", code)
	}
	if got := e.mediaFiles(t, "library"); len(got) != 1 {
		t.Fatalf("harus 1 file di library: %v", got)
	}

	tool := func(name string, args map[string]any) (string, bool) {
		_, out := e.callTool(t, "/mcp", "token-harian", name, args)
		return resultText(t, out)
	}
	if text, isErr := tool("list_files", nil); isErr || !strings.Contains(text, saved.ID) || !strings.Contains(text, "Price list") {
		t.Fatalf("list_files: %s", text)
	}
	if text, isErr := tool("send_message", map[string]any{"lead_id": lead.ID, "file_id": "tidakada"}); !isErr || !strings.Contains(text, "tidak ditemukan") {
		t.Fatalf("file_id salah: %s", text)
	}
	// Langkah 1: tanpa text pun boleh, belum ada yang terkirim.
	text, isErr := tool("send_message", map[string]any{"lead_id": lead.ID, "file_id": saved.ID, "text": "Ini harganya kak"})
	var step1 struct {
		Sent    bool
		Preview struct {
			ConfirmCode string `json:"confirm_code"`
			Session     string
			Cold        bool
			File        *app.FileInfo
		}
	}
	if err := json.Unmarshal([]byte(text), &step1); err != nil || isErr {
		t.Fatalf("pratinjau: %s", text)
	}
	if step1.Sent || step1.Preview.ConfirmCode == "" || step1.Preview.Session != "nomor1" || step1.Preview.File == nil || !step1.Preview.Cold {
		t.Fatalf("pratinjau salah: %s", text)
	}
	if len(e.waha.media) != 0 {
		t.Fatal("pratinjau tidak boleh mengirim")
	}
	if text, isErr := tool("send_message", map[string]any{"confirm_code": step1.Preview.ConfirmCode}); isErr || !strings.Contains(text, "harga.pdf") {
		t.Fatalf("konfirmasi: %s", text)
	}
	if len(e.waha.media) != 1 || e.waha.media[0]["caption"] != "Ini harganya kak" || e.waha.media[0]["session"] != "nomor1" {
		t.Fatalf("kiriman: %v", e.waha.media)
	}
	// Jeda kontak baru tetap berlaku lewat MCP.
	if text, isErr := tool("send_message", map[string]any{"to": "6283333333333", "session": "nomor1", "file_id": saved.ID}); !isErr || !strings.Contains(text, "tunggu") {
		t.Fatalf("jeda: %s", text)
	}

	// Hapus dari daftar: riwayat tetap bisa membuka file-nya.
	if code := call("DELETE", "/api/library/"+saved.ID, nil, nil); code != 204 {
		t.Fatalf("hapus: %d", code)
	}
	msgs, _ := e.app.Store.LeadMessages(ctx, lead.ID, 10)
	if len(msgs) != 1 || msgs[0].File == nil {
		t.Fatalf("riwayat: %+v", msgs)
	}
	att, f, err := e.app.OpenAttachment(ctx, msgs[0].File.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got, _ := io.ReadAll(f); !bytes.Equal(got, pdfData) || att.Filename != "harga.pdf" {
		t.Fatalf("isi file riwayat berubah")
	}
	if text, isErr := tool("list_files", nil); isErr || strings.Contains(text, saved.ID) {
		t.Fatalf("setelah dihapus: %s", text)
	}
}

// upload_file: MCP memberi link, server yang mengunduh dan menyimpannya.
func TestUploadFileLewatMCP(t *testing.T) {
	e := setup(t)
	src := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/unduh":
			w.Header().Set("Content-Disposition", `attachment; filename="Daftar Harga.pdf"`)
			w.Write(pdfData)
		case "/brosur.png":
			w.Write(pngData)
		case "/halaman":
			w.Write([]byte("<!DOCTYPE html><html>masuk dulu</html>"))
		case "/besar":
			w.Write(append(append([]byte{}, pdfData...), make([]byte, app.MaxFileSize)...))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer src.Close()
	e.app.Fetcher = src.Client()

	upload := func(args map[string]any) (string, bool) {
		_, out := e.callTool(t, "/mcp", "token-harian", "upload_file", args)
		return resultText(t, out)
	}
	for path, name := range map[string]string{"/unduh": "Daftar Harga.pdf", "/brosur.png": "brosur.png"} {
		text, isErr := upload(map[string]any{"label": "Lewat link " + name, "url": src.URL + path})
		if isErr || !strings.Contains(text, `"saved": true`) || !strings.Contains(text, `"name": "`+name+`"`) {
			t.Fatalf("%s: %s", path, text)
		}
	}
	for path, want := range map[string]string{"/halaman": "halaman web", "/besar": "terlalu besar", "/hilang": "HTTP 404"} {
		if text, isErr := upload(map[string]any{"label": path, "url": src.URL + path}); !isErr || !strings.Contains(text, want) {
			t.Fatalf("%s harus ditolak (%s): %s", path, want, text)
		}
	}
	if text, isErr := upload(map[string]any{"label": "Lewat link brosur.png", "url": src.URL + "/brosur.png"}); !isErr || !strings.Contains(text, "sudah ada") {
		t.Fatalf("nama dobel: %s", text)
	}
	if got := e.mediaFiles(t, "library"); len(got) != 2 {
		t.Fatalf("hanya 2 file yang boleh tersimpan: %v", got)
	}
	_, out := e.callTool(t, "/mcp", "token-harian", "list_files", nil)
	if text, _ := resultText(t, out); !strings.Contains(text, "Daftar Harga.pdf") || !strings.Contains(text, "brosur.png") {
		t.Fatalf("list_files: %s", text)
	}
	if len(e.waha.media) != 0 {
		t.Fatal("upload tidak boleh mengirim apa pun")
	}
}

// upload_file dengan base64: utuh diterima, rusak atau terpotong ditolak.
func TestUploadFileBase64(t *testing.T) {
	e := setup(t)
	// Derau supaya PNG-nya besar (tidak mengecil saat dikompres), melewati
	// batas bawaan request MCP 4 MB.
	img := image.NewRGBA(image.Rect(0, 0, 1100, 1100))
	rand.New(rand.NewSource(1)).Read(img.Pix)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	big := buf.Bytes()
	if len(big) < 4<<20 {
		t.Fatalf("gambar uji terlalu kecil: %d", len(big))
	}
	b64 := base64.StdEncoding.EncodeToString
	upload := func(args map[string]any) (string, bool) {
		_, out := e.callTool(t, "/mcp", "token-harian", "upload_file", args)
		return resultText(t, out)
	}

	// Baris 76 huruf seperti keluaran perintah base64.
	var wrapped strings.Builder
	for s := b64(big); len(s) > 0; {
		n := min(76, len(s))
		wrapped.WriteString(s[:n] + "\n")
		s = s[n:]
	}
	text, isErr := upload(map[string]any{"label": "Foto besar", "data_base64": wrapped.String()})
	if isErr || !strings.Contains(text, `"name": "Foto besar.png"`) || !strings.Contains(text, fmt.Sprintf(`"size": %d`, len(big))) {
		t.Fatalf("gambar besar: %.300s", text)
	}
	small := image.NewRGBA(image.Rect(0, 0, 8, 8))
	buf.Reset()
	png.Encode(&buf, small)
	tiny := append([]byte{}, buf.Bytes()...)
	if text, isErr := upload(map[string]any{"label": "Data URI", "data_base64": "data:image/png;base64," + b64(tiny), "filename": "logo.png"}); isErr || !strings.Contains(text, `"name": "logo.png"`) {
		t.Fatalf("data URI: %s", text)
	}
	if text, isErr := upload(map[string]any{"label": "PDF", "data_base64": strings.TrimRight(b64(pdfData), "=")}); isErr || !strings.Contains(text, `"name": "PDF.pdf"`) {
		t.Fatalf("pdf tanpa padding: %s", text)
	}

	bad := map[string]map[string]any{
		"rusak atau terpotong": {"data_base64": b64(tiny[:len(tiny)-20])},
		"rusak":                {"data_base64": "bukan!!base64"},
		"terpotong":            {"data_base64": b64(pdfData[:12])},
		"format file":          {"data_base64": b64([]byte("halo"))},
		"salah satu":           {},
		"salah satu saja":      {"data_base64": b64(tiny), "url": "https://example.com/a.png"},
		"data URI":             {"data_base64": "data:image/png,abc"},
		"terlalu besar":        {"data_base64": strings.Repeat("A", app.MaxFileSize*4/3+8)},
	}
	for want, args := range bad {
		args["label"] = "Gagal " + want
		if text, isErr := upload(args); !isErr || !strings.Contains(text, want) {
			t.Fatalf("harus ditolak %q: %.200s", want, text)
		}
	}
	if got := e.mediaFiles(t, "library"); len(got) != 3 {
		t.Fatalf("hanya 3 file yang boleh tersimpan: %v", got)
	}
}
