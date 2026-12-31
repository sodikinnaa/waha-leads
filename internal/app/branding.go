package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // zona waktu tetap dikenal di image tanpa tzdata
	"unicode/utf8"

	"github.com/sodikinnaa/waha-leads/internal/phone"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Branding global: satu sumber untuk dashboard, halaman publik, dan MCP. Semua
// kolom teks; gambar berisi ID brand_assets. Kolom kosong memakai nilai cadangan
// di View, jadi pemasangan baru langsung bisa dipakai.
type Branding struct {
	BrandName       string `json:"brand_name"`
	AppName         string `json:"app_name"`
	Tagline         string `json:"tagline"`
	Description     string `json:"description"`
	Logo            string `json:"logo"`
	LogoDark        string `json:"logo_dark"`
	Favicon         string `json:"favicon"`
	OGImage         string `json:"og_image"`
	PrimaryColor    string `json:"primary_color"`
	SecondaryColor  string `json:"secondary_color"`
	Footer          string `json:"footer_text"`
	Copyright       string `json:"copyright_text"`
	BaseURL         string `json:"public_base_url"`
	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`
	Language        string `json:"language"`
	Timezone        string `json:"timezone"`
	SupportEmail    string `json:"support_email"`
	SupportWhatsApp string `json:"support_whatsapp"`
	PrivacyURL      string `json:"privacy_url"`
	PrivacyText     string `json:"privacy_text"`
	TermsURL        string `json:"terms_url"`
	TermsText       string `json:"terms_text"`
}

const (
	brandSetting    = "branding"
	installSetting  = "install_id"
	fallbackBrand   = "WAHA Leads"
	fallbackColor   = "#0f5c4c"
	maxBrandAsset   = 2 << 20
	maxBrandPixels  = 4096
	maxBrandUnused  = 50
	maxLegalText    = 50_000
	fallbackAppName = "Admin leads"
)

// AssetKinds: tempat gambar brand dipakai.
var AssetKinds = []string{"logo", "logo_dark", "favicon", "og_image"}

func (b *Branding) asset(kind string) *string {
	switch kind {
	case "logo":
		return &b.Logo
	case "logo_dark":
		return &b.LogoDark
	case "favicon":
		return &b.Favicon
	case "og_image":
		return &b.OGImage
	}
	return nil
}

// brandState: pengaturan yang sedang berlaku, dibaca sekali dari database.
type brandState struct {
	mu      sync.Mutex
	loaded  bool
	value   Branding
	install string
}

// Branding mengembalikan pengaturan yang tersimpan, tanpa nilai cadangan.
func (a *App) Branding(ctx context.Context) (Branding, error) {
	a.brand.mu.Lock()
	defer a.brand.mu.Unlock()
	return a.loadBrand(ctx)
}

func (a *App) loadBrand(ctx context.Context) (Branding, error) {
	if a.brand.loaded {
		return a.brand.value, nil
	}
	var b Branding
	if _, err := a.Store.GetSetting(ctx, brandSetting, &b); err != nil {
		return b, err
	}
	if ok, err := a.Store.GetSetting(ctx, installSetting, &a.brand.install); err != nil {
		return b, err
	} else if !ok {
		a.brand.install = rand.Text()
		if err := a.Store.SetSetting(ctx, installSetting, a.brand.install); err != nil {
			return b, err
		}
	}
	a.brand.value, a.brand.loaded = b, true
	return b, nil
}

// InstallID mengenali pemasangan ini saat domain publik diperiksa.
func (a *App) InstallID(ctx context.Context) string {
	_, _ = a.Branding(ctx)
	a.brand.mu.Lock()
	defer a.brand.mu.Unlock()
	return a.brand.install
}

// BrandView aman ditampilkan ke siapa saja: sudah memakai nilai cadangan dan
// tidak memuat apa pun selain tampilan.
type BrandView struct {
	BrandName       string `json:"brand_name"`
	AppName         string `json:"app_name"`
	Tagline         string `json:"tagline"`
	Description     string `json:"description"`
	Logo            string `json:"logo_url"`
	LogoDark        string `json:"logo_dark_url"`
	Favicon         string `json:"favicon_url"`
	OGImage         string `json:"og_image_url"`
	Primary         string `json:"primary"`
	PrimaryHover    string `json:"primary_hover"`
	PrimarySoft     string `json:"primary_soft"`
	Secondary       string `json:"secondary"`
	Footer          string `json:"footer_text"`
	Copyright       string `json:"copyright_text"`
	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`
	Language        string `json:"language"`
	Timezone        string `json:"timezone"`
	SupportEmail    string `json:"support_email"`
	SupportWhatsApp string `json:"support_whatsapp"`
	PrivacyURL      string `json:"privacy_url"`
	TermsURL        string `json:"terms_url"`
}

func or(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// AssetURL memuat ID acak, jadi gambar yang diganti langsung tampil tanpa
// menunggu cache.
func AssetURL(id string) string {
	if id == "" {
		return ""
	}
	return "/brand/asset/" + id
}

func (b Branding) View() BrandView {
	primary := legible(or(b.PrimaryColor, fallbackColor))
	name := or(b.BrandName, b.AppName, fallbackBrand)
	v := BrandView{
		BrandName: name, AppName: or(b.AppName, fallbackAppName), Tagline: b.Tagline, Description: b.Description,
		Logo: AssetURL(b.Logo), LogoDark: AssetURL(or(b.LogoDark, b.Logo)), Favicon: AssetURL(b.Favicon), OGImage: AssetURL(b.OGImage),
		Primary: primary, PrimaryHover: mix(primary, "#000000", 0.2), PrimarySoft: mix(primary, "#ffffff", 0.88), Secondary: legible(or(b.SecondaryColor, primary)),
		Footer: b.Footer, Copyright: b.Copyright, MetaTitle: or(b.MetaTitle, name), MetaDescription: or(b.MetaDescription, b.Description, b.Tagline),
		Language: or(b.Language, "id"), Timezone: or(b.Timezone, "Asia/Jakarta"), SupportEmail: b.SupportEmail, SupportWhatsApp: b.SupportWhatsApp,
		PrivacyURL: b.PrivacyURL, TermsURL: b.TermsURL,
	}
	if v.PrivacyURL == "" && b.PrivacyText != "" {
		v.PrivacyURL = "/kebijakan-privasi"
	}
	if v.TermsURL == "" && b.TermsText != "" {
		v.TermsURL = "/ketentuan"
	}
	return v
}

// BrandView tidak pernah gagal: kalau pengaturan tidak terbaca, tampilan
// memakai nilai cadangan.
func (a *App) BrandView(ctx context.Context) BrandView {
	b, _ := a.Branding(ctx)
	return b.View()
}

// PublicBase: alamat dasar link publik; kosong kalau belum diatur.
func (a *App) PublicBase(ctx context.Context) string {
	b, _ := a.Branding(ctx)
	return strings.TrimRight(or(b.BaseURL, a.Cfg.PublicURL), "/")
}

func rgb(hex string) [3]float64 {
	var r, g, b int
	fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	return [3]float64{float64(r), float64(g), float64(b)}
}

func mix(a, b string, t float64) string {
	x, y := rgb(a), rgb(b)
	var o [3]int
	for i := range o {
		o[i] = int(math.Round(x[i]*(1-t) + y[i]*t))
	}
	return fmt.Sprintf("#%02x%02x%02x", o[0], o[1], o[2])
}

func whiteContrast(hex string) float64 {
	c := rgb(hex)
	l := 0.0
	for i, w := range []float64{0.2126, 0.7152, 0.0722} {
		v := c[i] / 255
		if v <= 0.03928 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		l += w * v
	}
	return 1.05 / (l + 0.05)
}

// legible menggelapkan warna sampai teks putih di atasnya terbaca (4,5:1).
func legible(hex string) string {
	for whiteContrast(hex) < 4.5 {
		hex = mix(hex, "#000000", 0.06)
	}
	return hex
}

// BrandChange: satu kolom yang akan berubah.
type BrandChange struct {
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

var colorRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)
var langRe = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)

func (b Branding) fields() map[string]string {
	raw, _ := json.Marshal(b)
	out := map[string]string{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// PlanBranding menerapkan sebagian kolom ke pengaturan sekarang dan memeriksa
// hasilnya, tanpa menyimpan.
func (a *App) PlanBranding(ctx context.Context, changes map[string]string) (Branding, []BrandChange, error) {
	old, err := a.Branding(ctx)
	if err != nil {
		return old, nil, err
	}
	m := old.fields()
	for k, v := range changes {
		if _, ok := m[k]; !ok {
			return old, nil, fmt.Errorf("pengaturan %q tidak dikenal", k)
		}
		m[k] = strings.TrimSpace(v)
	}
	raw, _ := json.Marshal(m)
	var next Branding
	if err := json.Unmarshal(raw, &next); err != nil {
		return old, nil, err
	}
	if err := a.checkBranding(ctx, old, &next); err != nil {
		return old, nil, err
	}
	diff := []BrandChange{}
	was := old.fields()
	for k, v := range next.fields() {
		if was[k] != v {
			diff = append(diff, BrandChange{k, was[k], v})
		}
	}
	slices.SortFunc(diff, func(x, y BrandChange) int { return strings.Compare(x.Field, y.Field) })
	return next, diff, nil
}

func (a *App) checkBranding(ctx context.Context, old Branding, b *Branding) error {
	for _, x := range []struct {
		v     string
		limit int
		what  string
	}{{b.BrandName, 60, "nama brand"}, {b.AppName, 60, "nama aplikasi"}, {b.Tagline, 150, "tagline"}, {b.Description, 1000, "deskripsi brand"},
		{b.Footer, 500, "teks footer"}, {b.Copyright, 200, "teks hak cipta"}, {b.MetaTitle, 100, "judul meta"}, {b.MetaDescription, 300, "deskripsi meta"},
		{b.PrivacyText, maxLegalText, "kebijakan privasi"}, {b.TermsText, maxLegalText, "ketentuan"}} {
		if utf8.RuneCountInString(x.v) > x.limit {
			return fmt.Errorf("%s terlalu panjang (maksimal %d huruf)", x.what, x.limit)
		}
	}
	for _, c := range []*string{&b.PrimaryColor, &b.SecondaryColor} {
		if *c = strings.ToLower(*c); *c != "" && !colorRe.MatchString(*c) {
			return errors.New("warna harus format #rrggbb, mis. #0f5c4c")
		}
	}
	if b.Language != "" && !langRe.MatchString(b.Language) {
		return errors.New("kode bahasa harus seperti id atau en-US")
	}
	if b.Timezone != "" {
		if _, err := time.LoadLocation(b.Timezone); err != nil || b.Timezone == "Local" {
			return errors.New("zona waktu tidak dikenal, mis. Asia/Jakarta")
		}
	}
	if b.SupportEmail != "" {
		if m, err := mail.ParseAddress(b.SupportEmail); err != nil || m.Address != b.SupportEmail {
			return errors.New("email bantuan tidak valid")
		}
	}
	if b.SupportWhatsApp != "" {
		p, err := phone.Normalize(b.SupportWhatsApp)
		if err != nil {
			return errors.New("nomor WhatsApp bantuan tidak valid")
		}
		b.SupportWhatsApp = p
	}
	for _, l := range []string{b.PrivacyURL, b.TermsURL} {
		if l == "" {
			continue
		}
		if u, err := url.Parse(l); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return errors.New("alamat kebijakan dan ketentuan harus diawali https://")
		}
	}
	for _, k := range AssetKinds {
		id := *b.asset(k)
		if id == "" || id == *old.asset(k) {
			continue
		}
		if _, err := a.Store.GetBrandAsset(ctx, id); errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("gambar untuk %s tidak ditemukan; unggah dulu", k)
		} else if err != nil {
			return err
		}
	}
	if b.BaseURL = strings.TrimRight(b.BaseURL, "/"); b.BaseURL != "" && b.BaseURL != old.BaseURL {
		return a.checkBaseURL(ctx, b.BaseURL)
	}
	return nil
}

// checkBaseURL memastikan domainnya benar-benar sampai ke pemasangan ini,
// supaya link formulir yang dibagikan tidak mati.
func (a *App) checkBaseURL(ctx context.Context, base string) error {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
		return errors.New("alamat publik harus https:// dan nama domain saja, mis. https://form.contoh.com")
	}
	if base == strings.TrimRight(a.Cfg.PublicURL, "/") {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/brand.json", nil)
	if err != nil {
		return err
	}
	bad := fmt.Errorf("%s belum mengarah ke aplikasi ini. Arahkan domain dan proxy-nya dulu, lalu simpan lagi", base)
	resp, err := a.Fetcher.Do(req)
	if err != nil {
		return bad
	}
	defer resp.Body.Close()
	var got struct {
		Install string `json:"install_id"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&got) != nil || got.Install != a.InstallID(ctx) {
		return bad
	}
	return nil
}

// SaveBranding menyimpan perubahan dan langsung berlaku tanpa menyalakan ulang.
func (a *App) SaveBranding(ctx context.Context, changes map[string]string) (Branding, []BrandChange, error) {
	next, diff, err := a.PlanBranding(ctx, changes)
	if err != nil || len(diff) == 0 {
		return next, diff, err
	}
	a.brand.mu.Lock()
	defer a.brand.mu.Unlock()
	if err := a.Store.SetSetting(ctx, brandSetting, next); err != nil {
		return next, nil, err
	}
	a.brand.value, a.brand.loaded = next, true
	return next, diff, nil
}

// ---- Gambar brand ----

func (a *App) brandDir() string { return filepath.Join(a.mediaDir(), "brand") }

// AddBrandAsset menyimpan gambar brand. Gambar belum dipakai sampai dipasang
// lewat SaveBranding. Isinya dibaca dan ditulis ulang, jadi data tambahan yang
// diselipkan di dalam file ikut hilang. SVG ditolak karena bisa memuat skrip.
func (a *App) AddBrandAsset(ctx context.Context, kind, filename string, data []byte) (*store.BrandAsset, error) {
	if !slices.Contains(AssetKinds, kind) {
		return nil, fmt.Errorf("jenis gambar harus salah satu dari: %s", strings.Join(AssetKinds, ", "))
	}
	if len(data) > maxBrandAsset {
		return nil, errors.New("gambar terlalu besar (maksimal 2 MB)")
	}
	mimetype, err := checkFile(data)
	if err != nil || !strings.HasPrefix(mimetype, "image/") {
		return nil, errors.New("gambar harus JPG atau PNG (SVG tidak didukung)")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("gambar rusak atau tidak terbaca")
	}
	if cfg.Width > maxBrandPixels || cfg.Height > maxBrandPixels {
		return nil, fmt.Errorf("gambar terlalu lebar atau tinggi (maksimal %d piksel)", maxBrandPixels)
	}
	if kind == "favicon" && (cfg.Width != cfg.Height || cfg.Width < 32) {
		return nil, errors.New("favicon harus persegi, minimal 32 x 32 piksel")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("gambar rusak atau tidak terbaca")
	}
	var clean bytes.Buffer
	if mimetype == "image/png" {
		err = png.Encode(&clean, img)
	} else {
		err = jpeg.Encode(&clean, img, &jpeg.Options{Quality: 90})
	}
	if err != nil {
		return nil, err
	}
	list, err := a.Store.ListBrandAssets(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) >= maxBrandUnused {
		return nil, errors.New("gambar tersimpan sudah terlalu banyak; hapus yang tidak dipakai dulu")
	}
	as := store.BrandAsset{ID: rand.Text(), Kind: kind, Filename: cleanFilename(filename, mimetype), Mimetype: mimetype, Size: int64(clean.Len()), Width: cfg.Width, Height: cfg.Height, CreatedAt: a.now().Unix()}
	if err := os.MkdirAll(a.brandDir(), 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(a.brandDir(), as.ID)
	if err := os.WriteFile(path, clean.Bytes(), 0o600); err != nil {
		return nil, fmt.Errorf("gagal menyimpan gambar: %w", err)
	}
	if err := a.Store.AddBrandAsset(ctx, as); err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return &as, nil
}

// AddBrandAssetFrom menerima gambar dari base64 atau link https (MCP).
func (a *App) AddBrandAssetFrom(ctx context.Context, kind, filename, data64, link string) (*store.BrandAsset, error) {
	if (data64 == "") == (link == "") {
		return nil, errors.New("isi data_base64 atau url, salah satu saja")
	}
	if data64 != "" {
		data, err := decodeBase64(data64)
		if err != nil {
			return nil, err
		}
		return a.AddBrandAsset(ctx, kind, filename, data)
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, errors.New("link harus diawali https://")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, driveDirect(u).String(), nil)
	if err != nil {
		return nil, errors.New("link tidak valid")
	}
	resp, err := a.Fetcher.Do(req)
	if err != nil {
		return nil, errors.New("link tidak bisa diunduh")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("link tidak bisa diunduh (HTTP %d)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBrandAsset+1))
	if err != nil {
		return nil, errors.New("unduhan terputus, coba lagi")
	}
	return a.AddBrandAsset(ctx, kind, or(filename, filepath.Base(u.Path)), data)
}

type BrandAssetInfo struct {
	*store.BrandAsset
	URL    string   `json:"url"`
	UsedAs []string `json:"used_as"`
}

func (a *App) BrandAssets(ctx context.Context) ([]BrandAssetInfo, error) {
	b, err := a.Branding(ctx)
	if err != nil {
		return nil, err
	}
	list, err := a.Store.ListBrandAssets(ctx)
	if err != nil {
		return nil, err
	}
	out := []BrandAssetInfo{}
	for _, x := range list {
		i := BrandAssetInfo{BrandAsset: x, URL: AssetURL(x.ID), UsedAs: []string{}}
		for _, k := range AssetKinds {
			if *b.asset(k) == x.ID {
				i.UsedAs = append(i.UsedAs, k)
			}
		}
		out = append(out, i)
	}
	return out, nil
}

// BrandFile: lokasi isi gambar di disk.
func (a *App) BrandFile(ctx context.Context, id string) (*store.BrandAsset, string, error) {
	x, err := a.Store.GetBrandAsset(ctx, id)
	if err != nil {
		return nil, "", err
	}
	return x, filepath.Join(a.brandDir(), x.ID), nil
}

// RemoveBrandAsset menghapus gambar dan melepasnya dari pengaturan yang memakai.
func (a *App) RemoveBrandAsset(ctx context.Context, id string) error {
	x, path, err := a.BrandFile(ctx, id)
	if err != nil {
		return err
	}
	b, err := a.Branding(ctx)
	if err != nil {
		return err
	}
	drop := map[string]string{}
	for _, k := range AssetKinds {
		if *b.asset(k) == x.ID {
			drop[k] = ""
		}
	}
	if _, _, err := a.SaveBranding(ctx, drop); err != nil {
		return err
	}
	if err := a.Store.DeleteBrandAsset(ctx, x.ID); err != nil {
		return err
	}
	_ = os.Remove(path)
	return nil
}

// ---- Kode konfirmasi umum ----

// codeBox menyimpan kode konfirmasi sekali pakai yang terikat ke satu
// permintaan persis (key), berlaku 10 menit.
type codeBox struct {
	mu    sync.Mutex
	codes map[string]pendingCode
}

type pendingCode struct {
	key string
	exp time.Time
}

// AskCode membuat kode untuk permintaan key.
func (a *App) AskCode(key string) (string, error) {
	code, err := randomCode()
	if err != nil {
		return "", err
	}
	a.codes.mu.Lock()
	defer a.codes.mu.Unlock()
	for k, p := range a.codes.codes {
		if a.now().After(p.exp) {
			delete(a.codes.codes, k)
		}
	}
	if a.codes.codes == nil {
		a.codes.codes = map[string]pendingCode{}
	}
	a.codes.codes[code] = pendingCode{key, a.now().Add(10 * time.Minute)}
	return code, nil
}

// UseCode memakai kode; gagal kalau permintaannya berbeda dari yang disetujui.
func (a *App) UseCode(code, key string) error {
	a.codes.mu.Lock()
	defer a.codes.mu.Unlock()
	p, ok := a.codes.codes[code]
	if !ok || a.now().After(p.exp) {
		return errors.New("kode konfirmasi tidak dikenal atau kedaluwarsa; buat pratinjau lagi")
	}
	if p.key != key {
		return errors.New("isinya berbeda dari yang disetujui, atau datanya sudah berubah; buat pratinjau lagi")
	}
	delete(a.codes.codes, code)
	return nil
}
