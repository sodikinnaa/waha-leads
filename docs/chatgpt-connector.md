# Connector ChatGPT (MCP + OAuth 2.1)

ChatGPT menyambung ke waha-leads lewat MCP jarak jauh dengan login OAuth. Pemilik memasukkan satu URL di ChatGPT
(`https://<domain>/mcp/chatgpt`), login dengan akun admin yang sudah ada, lalu mengizinkan.

Status: selesai dan menyala secara bawaan (`CHATGPT_ENABLED=false` mematikannya). Bagian "Paket kerja" dan "Integrasi"
disimpan sebagai catatan rancangan tiap paket. Endpoint MCP lama (`/mcp`, `/mcp/admin`, `/mcp/k/...`) dan
`send_message` dua langkah (`confirm_code`) tidak berubah.

## Arsitektur

Kode ada di `internal/chatgpt` dan dirancang supaya bisa dipindah ke repo sendiri.

```
host (cmd/server, internal/httpapi, internal/store)
   │  Options: Getenv, PublicURL, *sql.DB, UserAuthenticator, handler MCP, slog
   ▼
internal/chatgpt            Setup / Mount / Run, LoadConfig
   ├── core                 tipe, interface, error, path (kontrak bersama)
   ├── sqlitestore          core.Store
   ├── policy               core.Secrets, core.Policy
   ├── clients              registrasi + autentikasi klien
   ├── authorize            endpoint otorisasi
   ├── pages                HTML + CSRF
   ├── tokens               token, revoke, verifikasi access token
   ├── resource             metadata + penjaga endpoint MCP
   ├── ratelimit            core.RateLimiter
   └── clientip             core.ClientIPResolver
```

Aturan impor, diuji di `internal/chatgpt/imports_test.go`:

- tidak ada yang mengimpor paket host lain di repo ini;
- sub-paket hanya mengimpor `core` dan pustaka standar, tidak saling mengimpor. Hanya paket akar yang merangkai semuanya;
- tidak ada pustaka pihak ketiga, kecuali `modernc.org/sqlite` di file `_test.go`.

Komentar di `core/interfaces.go` adalah kontrak resmi tiap method. Bila berbeda dengan dokumen ini, komentar itu yang berlaku.

## Endpoint

Semua path dipasang **tepat, tanpa method dan tanpa subtree**. Pola seperti `GET /mcp/` akan membuat `ServeMux` panik karena
bentrok dengan `/mcp/k/{token}`. Method diperiksa handler; method lain dijawab 405 + `Allow` (`core.WriteMethodNotAllowed`).

| Path | Method | Isi |
|---|---|---|
| `/mcp/chatgpt` | POST | MCP Streamable HTTP, wajib Bearer token |
| `/mcp/oauth/register` | POST | Registrasi klien dinamis (RFC 7591) |
| `/mcp/oauth/authorize` | GET, HEAD, POST | Halaman login + persetujuan |
| `/mcp/oauth/token` | POST | Tukar kode, putar refresh token |
| `/mcp/oauth/revoke` | POST | Cabut token (RFC 7009) |
| `/.well-known/oauth-protected-resource` dan `.../mcp/chatgpt` | GET, HEAD | RFC 9728 |
| `/.well-known/oauth-authorization-server` dan `.../mcp/chatgpt` | GET, HEAD | RFC 8414 |

`/.well-known/openid-configuration` tidak disediakan (404): layanan ini bukan OpenID Provider.

## Alur

1. ChatGPT memanggil `/mcp/chatgpt` tanpa token → 401 dengan `WWW-Authenticate: Bearer resource_metadata="..."`.
2. ChatGPT membaca kedua metadata, lalu mendaftar di `/register` dan mendapat `client_id`.
3. Browser pemilik membuka `/authorize` dengan PKCE S256. Server memvalidasi semuanya, lalu menampilkan **satu halaman**:
   nama aplikasi, host tujuan, daftar izin, isian username + password, tombol **Izinkan** dan **Tolak**.
4. Izinkan + password benar → grant dan kode dibuat → 303 ke `redirect_uri` dengan `code`, `state`, `iss`.
5. ChatGPT menukar kode di `/token` → access token (1 jam) + refresh token (30 hari).
6. Setiap panggilan MCP memeriksa token **dan** akun, lalu diteruskan ke server MCP ChatGPT (`mcptools.NewChatGPTServer`: tools harian, kelola nomor, AI, template, hapus leads, dan formulir; tanpa `set_webhook` dan `stop_session`).

Login dan persetujuan digabung karena akunnya hanya satu. Tidak ada sesi login browser, jadi tidak ada sesi yang bisa
dicuri, dan setiap sambungan baru selalu butuh password. Ini berbeda dari acuan PHP yang memakai sesi terpisah.

## Model data

Tabel dibuat `sqlitestore.New`. Waktu disimpan sebagai detik Unix (`INTEGER`), waktu nol = `0`.

| Tabel | Kolom |
|---|---|
| `chatgpt_oauth_clients` | `id` PK, `secret_hash`, `name`, `redirect_uris` (JSON), `auth_method`, `registered_ip`, `created_at`, `last_used_at` |
| `chatgpt_oauth_grants` | `id` PK, `client_id`, `user_id`, `user_version`, `scope`, `resource`, `created_at`, `last_used_at`, `revoked_at`, `revoked_reason` |
| `chatgpt_oauth_codes` | `hash` PK, `grant_id`, `redirect_uri`, `code_challenge`, `created_at`, `expires_at`, `used_at` |
| `chatgpt_oauth_tokens` | `refresh_hash` PK, `access_hash` UNIQUE, `grant_id`, `created_at`, `access_expires_at`, `refresh_expires_at`, `rotated_at` |

**Grant = satu persetujuan = satu "family".** Kode dan semua token turunannya menunjuk ke grant. Mencabut grant mematikan
semuanya dengan satu UPDATE, termasuk token yang sedang diterbitkan bersamaan (`CreateTokens` menolak grant yang dicabut).

## Keputusan keamanan

- **Issuer** hanya dari `PUBLIC_URL`, tidak pernah dari header `Host`.
- **PKCE S256 wajib.** `plain` atau tanpa `code_challenge` ditolak.
- **redirect_uri** dicocokkan persis (string) dengan yang terdaftar, dan diperiksa ulang terhadap allowlist saat otorisasi, jadi
  mempersempit allowlist langsung berlaku. Selama klien dan redirect_uri belum lolos, error tampil di halaman, tidak pernah redirect.
- **Kode** sekali pakai, 5 menit, ditandai terpakai secara atomik *sebelum* PKCE dan redirect_uri dicek: tebakan yang salah
  menghanguskan kode. Kode dipakai ulang → grant dicabut.
- **Refresh token** diputar setiap dipakai; masa berlakunya dihitung ulang (30 hari sejak pemakaian terakhir). Refresh token lama
  dipakai lagi → grant dicabut. Pengecualian: dalam 10 detik setelah diputar (`core.RefreshReuseGrace`) token lama hanya ditolak
  `invalid_grant` tanpa mencabut grant, supaya dua refresh bersamaan tidak memutus sambungan.
  Access token lama ikut mati saat diputar.
- **Rahasia** hanya disimpan sebagai SHA-256. Nilainya acak 256 bit, jadi tidak butuh salt atau bcrypt.
- **resource** (RFC 8707): kosong dianggap resource ini; grant selalu menyimpan `Config.ResourceURL()` dan dicek di setiap panggilan.
- **iss** (RFC 9207) dikirim di setiap redirect, sukses maupun error.
- **Akun dicek ulang** saat tukar kode, refresh, dan setiap panggilan MCP lewat `CheckUser(userID, version)`. `version` turunan dari
  username + hash password, jadi mengganti `ADMIN_USERNAME` atau `ADMIN_PASSWORD_HASH` langsung mematikan semua sambungan.
  Grant-nya sekaligus dicabut (`user_invalid`), sehingga mengembalikan password lama tidak menghidupkannya lagi. Jawabannya 401
  (acuan PHP: 403), karena menyambung ulang memang menyelesaikan masalahnya.
- **Klien rahasia** (`client_secret_post`, `client_secret_basic`) didukung bila diminta saat registrasi, seperti acuan. PKCE tetap wajib.
- **CSRF**: cookie acak + HMAC yang diikat ke parameter permintaan. Rinciannya di paket 5.
- **CSP `form-action`** berlaku juga untuk redirect setelah POST di Chrome, jadi origin `redirect_uri` harus ada di sana.
- **IP klien**: `X-Forwarded-For` hanya dibaca bila koneksi datang dari proxy tepercaya.
- **Origin** di `/mcp/chatgpt`: bila ada, host-nya harus host issuer atau `RedirectHosts` (cegah DNS rebinding).
- Header `Authorization` dibuang sebelum request diteruskan ke server MCP host.
- **Registrasi terbuka untuk umum** (syarat ChatGPT), maksimal 500 klien. Klien yang tidak pernah dipakai dihapus setelah 24 jam. Bila
  penuh, pendaftaran baru menggusur satu klien yang belum pernah dipakai dan tidak punya grant: yang tertua dari jaringan (IPv4, atau
  IPv6 /64) dengan klien seperti itu terbanyak, supaya pendaftaran anonim tidak memblokir pemilik. Klien yang pernah dipakai tidak pernah digusur.
- **Log** hanya boleh memuat: nama peristiwa, `client_id`, `grant_id`, IP, alasan, dan error internal. Dilarang: token, kode, password,
  username yang diketik, verifier, challenge, `state`, cookie, token CSRF, query string, dan badan request.

## Menu ChatGPT di dashboard

Menampilkan URL, cara menyambungkan, dan sambungan aktif dengan tombol **Putuskan**. Hanya untuk sesi login admin.

| Endpoint | Isi |
|---|---|
| `GET /api/chatgpt` | `status`, `url`, `connections` (`id`, `name`, `created_at`, `last_used_at`; detik Unix, 0 = belum pernah) |
| `DELETE /api/chatgpt/connections/{id}` | Mencabut grant (`owner_revoked`); akses langsung berhenti |

## Widget QR login (MCP Apps)

`get_session_qr` di `/mcp/chatgpt` menampilkan QR sebagai widget interaktif. Kode: `internal/mcptools/qrwidget.go` dan
`internal/mcptools/ui/qr-login.html` (satu file, tanpa build dan tanpa aset luar).

| Bagian | Isi |
|---|---|
| Resource | `ui://gemarileads/qr-login.html`, `text/html;profile=mcp-app`, CSP tanpa domain apa pun |
| `get_session_qr` | `_meta.ui.resourceUri` ke resource itu. `content` tetap seperti semula; `structuredContent` berisi `server`, `session`, `status`, `generated_at`; QR untuk widget ada di `_meta.qr` |
| `get_session_status` | Tool baru, `_meta.ui.visibility: ["app"]`: hanya untuk widget, membaca status tanpa meminta QR |

- Komunikasi hanya lewat host bridge standar (JSON-RPC `postMessage`, versi `2026-01-26`): `ui/initialize`, `ui/notifications/initialized`,
  `tool-input`, `tool-result`, `size-changed`, `tools/call`, `ui/resource-teardown`.
- Status dicek tiap 4 detik dan QR diganti tiap 20 detik. Pengecekan berhenti saat `WORKING`, saat widget ditutup, atau setelah 10 menit.
- **Refresh QR Code** mengambil QR baru. Saat `FAILED` atau `STOPPED`, tombol itu memanggil `restart_session` atau `start_session`,
  karena sesi seperti itu tidak punya QR.
- QR tidak punya URL dan tidak ditulis ke log. Semua panggilan widget lewat ChatGPT dengan token OAuth yang sama.
- ChatGPT memakai URI resource sebagai kunci cache. Bila isi widget berubah besar, ganti URI-nya (mis. `qr-login-v2.html`).

## Konfigurasi

Dibaca `chatgpt.LoadConfig` lewat `Options.Getenv`; `internal/config` tidak perlu diubah.

| Env | Default | Aturan |
|---|---|---|
| `CHATGPT_ENABLED` | `true` | Kosong = menyala, jadi connector aktif begitu di-deploy. `false` mematikannya (`strconv.ParseBool`). Nilai yang tidak dikenal = dianggap mati, dicatat sebagai error |
| `CHATGPT_REDIRECT_HOSTS` | `chatgpt.com,chat.openai.com` | Dipisah koma. Nama host saja: tanpa scheme, port, path, atau `*` |
| `CHATGPT_ALLOW_LOCALHOST_REDIRECTS` | `false` | Hanya uji lokal. Juga mengizinkan `PUBLIC_URL` `http://localhost`, `127.0.0.1`, `[::1]` |
| `CHATGPT_ACCESS_TOKEN_TTL` | `1h` | Durasi Go, `1m` sampai `24h` |
| `CHATGPT_REFRESH_TOKEN_TTL` | `720h` | Durasi Go, lebih lama dari access token, maksimal `2160h` |
| `CHATGPT_TRUSTED_PROXIES` | loopback + jaringan privat | IP atau CIDR dipisah koma; `none` = tidak percaya proxy mana pun. Rentang `/0` ditolak karena membuat `X-Forwarded-For` bisa dipalsukan siapa saja |

Default proxy: `127.0.0.0/8`, `::1/128`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`. Di production, nginx/Caddy
terlihat dari container sebagai gateway Docker (`172.x`), dan port aplikasi tidak dibuka ke internet.

`PUBLIC_URL` wajib berupa origin `https` tanpa path, query, fragment, atau userinfo.

| Keadaan | Status | Perilaku |
|---|---|---|
| `CHATGPT_ENABLED=false` | `disabled` | Tidak ada route dan tabel; semua path 404 |
| Menyala, tapi config salah, `Options` kurang (termasuk `Title` atau `Permissions` kosong), atau tabel gagal dibuat | `unavailable` | Semua path connector 503 `temporarily_unavailable`; sebabnya di log (`slog.Error`). Bagian lain layanan tetap jalan |
| Menyala dan benar | `ready` | Berfungsi |

## Perilaku error

**JSON** (`/register`, `/token`, `/revoke`) ditulis `core.WriteOAuthError`: `{"error","error_description"}`, `no-store`.

| Keadaan | Status | `error` |
|---|---|---|
| Metadata klien salah | 400 | `invalid_client_metadata` |
| redirect_uri di luar kebijakan | 400 | `invalid_redirect_uri` |
| Jumlah klien penuh dan tidak ada yang bisa digusur | 503 | `temporarily_unavailable` |
| Klien tidak dikenal atau secret salah | 401 + `WWW-Authenticate: Basic` | `invalid_client` |
| Parameter wajib kosong, format salah, atau dikirim lebih dari sekali | 400 | `invalid_request` |
| grant_type lain | 400 | `unsupported_grant_type` |
| Kode/refresh salah, kedaluwarsa, dipakai ulang, milik klien lain; redirect_uri atau PKCE tidak cocok; akun tidak berlaku | 400 | `invalid_grant` |
| scope lain | 400 | `invalid_scope` |
| resource lain | 400 | `invalid_target` |
| Kena batas laju | 429 + `Retry-After` | `temporarily_unavailable` |
| Gangguan internal | 500 | `server_error` |

**`/authorize`**, diperiksa berurutan:

| Keadaan | Jawaban |
|---|---|
| Method selain GET, HEAD, POST | 405 |
| Badan POST > 16 KB atau bukan `application/x-www-form-urlencoded` | Halaman error 400 |
| `client_id` kosong/dobel/tidak dikenal | Halaman error 400 |
| `redirect_uri` dobel, tidak terdaftar, atau ditolak kebijakan; kosong padahal klien punya lebih dari satu | Halaman error 400 |
| `state` dobel, > 2048 byte, memuat karakter kontrol, atau bukan UTF-8 yang sah | Redirect `invalid_request` tanpa `state` |
| Parameter OAuth lain dobel | Redirect `invalid_request` |
| `response_type` bukan `code` | Redirect `unsupported_response_type` (kosong: `invalid_request`) |
| `code_challenge` tidak valid atau method bukan `S256` | Redirect `invalid_request` |
| scope lain / resource lain | Redirect `invalid_scope` / `invalid_target` |
| GET valid | Halaman 200 |
| POST, CSRF tidak valid | Halaman yang sama 403 dengan token baru dan pesan "Formulir kedaluwarsa. Silakan ulangi." |
| POST `decision=deny` | Redirect `access_denied` (tanpa password) |
| POST `decision` lain selain `approve` | Halaman yang sama 400 |
| POST, batas login terlampaui | Halaman yang sama 429 + `Retry-After` |
| POST, username/password salah | Halaman yang sama 422, "Username atau password salah." |
| POST berhasil | 303 dengan `code`, `state` (bila ada), `iss` |
| Gangguan internal | Halaman error 500, tanpa redirect |

Redirect selalu 303 dengan `Cache-Control: no-store` dan `Referrer-Policy: no-referrer`; query yang sudah ada di `redirect_uri` dipertahankan.

**`/mcp/chatgpt`**, diperiksa berurutan:

| Keadaan | Jawaban |
|---|---|
| Origin asing | 403 `{"error":"forbidden_origin"}` |
| Tanpa token (termasuk GET/DELETE) | 401, `WWW-Authenticate: Bearer resource_metadata="<URL>"` |
| Token tidak berlaku | 401, header yang sama ditambah `, error="invalid_token", error_description="..."` |
| Pemeriksaan token gagal karena gangguan | 503 `temporarily_unavailable` |
| Scope bukan `Config.Scope` | 403, `WWW-Authenticate: Bearer error="insufficient_scope", resource_metadata="<URL>"` |
| Kena batas laju | 429 + `Retry-After` |
| Token sah, method bukan POST | 405 `Allow: POST` |
| Selain itu | Diteruskan ke handler MCP host |

401 dari endpoint ini **tidak** memakai `core.WriteOAuthError`, karena fungsi itu mengirim tantangan `Basic`.

## Paket kerja

Aturan untuk semua paket:

- Hanya sentuh file di daftarmu. `core/*`, semua `contract.go`, `contract_test.go`, dan `imports_test.go` milik fondasi. Bila kontrak
  kurang, laporkan ke koordinator; jangan mengubahnya.
- Tanda tangan konstruktor dan method di kerangka tetap. Boleh menambah tipe dan fungsi tak diekspor.
- Tes memakai tiruan (fake) buatan sendiri di `_test.go` paket itu, tidak mengimpor paket kerja lain.
- `Deps` selalu terisi lengkap oleh paket akar; tidak perlu memeriksa nil. Waktu selalu dari `Now`, bukan `time.Now`.
- Komentar dan pesan ke pengguna berbahasa Indonesia. `error_description` hanya ASCII tanpa `"` dan `\`, dan tidak mengulang input klien.
- Selesai = `gofmt -l internal/chatgpt` kosong, `go vet ./...`, dan `go test -race ./internal/chatgpt/<paket>/...` lolos. Commit hanya file sendiri.

### 1. Penyimpanan SQLite

File: `internal/chatgpt/sqlitestore/store.go`, `schema.go`, `clients.go`, `grants.go`, `cleanup.go`, `store_test.go`.
Kontrak: `core.Store` (`ClientStore`, `GrantStore`, `Cleanup`), `sqlitestore.New`.

- Host memakai `SetMaxOpenConns(1)`: di dalam transaksi hanya boleh memakai `tx`, dan `rows` harus ditutup sebelum query berikutnya.
  Memakai `db` saat transaksi terbuka = deadlock.
- `ErrReused` harus **commit** dulu. Klaim memakai `UPDATE ... WHERE used_at = 0` / `rotated_at = 0` dan memeriksa `RowsAffected`.
- Jangan bergantung pada `foreign_keys`; `Cleanup` menghapus kode dan token dulu, baru grant, baru klien.
- `New` boleh dipanggil berkali-kali pada database yang sama.

Tes (SQLite di `t.TempDir()`, `MaxOpenConns(1)`): simpan-baca semua kolom termasuk waktu nol; setiap cabang `ConsumeCode` dan
`RotateRefresh`; pemakaian ulang mencabut grant dan tetap tersimpan; 20 goroutine menukar kode/refresh yang sama → tepat satu berhasil;
`CreateTokens` setelah grant dicabut; klien lain tidak mengubah apa pun; `RevokeToken` dengan access dan refresh; `TouchGrant` sekali per
menit; batas jumlah klien; `Cleanup` menyimpan kode terpakai < 24 jam, refresh lama yang belum kedaluwarsa, dan klien yang pernah dipakai.

### 2. Rahasia dan kebijakan

File: `internal/chatgpt/policy/secrets.go`, `policy.go`, `secrets_test.go`, `policy_test.go`.
Kontrak: `core.Secrets`, `core.Policy`, `policy.NewSecrets`, `policy.New`.

- URI ditolak bila > `MaxRedirectURILen`, memuat spasi, karakter kontrol, non-ASCII, atau `\`, atau punya `#` (termasuk fragment kosong) atau `@` userinfo.
- `RedirectOrigin` mengembalikan huruf kecil. IPv6 tetap memakai kurung siku.
- `ResolveResource` menolak query, fragment, userinfo, dan path yang berbeda huruf besarnya.

Tes: vektor PKCE RFC 7636 lampiran B; panjang verifier 42/43/128/129; tabel redirect dengan `https://chatgpt.com.evil.com`,
`https://evil.com/chatgpt.com`, `https://chatgpt.com@evil.com`, `https://chatgpt.com:8443`, `http://chatgpt.com`, `https://chatgpt.com.`,
`javascript:`, subdomain, dan localhost dengan flag mati/menyala; scope dan resource, termasuk `offline_access`.

### 3. Registrasi klien

File: `internal/chatgpt/clients/service.go`, `register.go`, `authenticate.go`, `register_test.go`, `authenticate_test.go`.
Kontrak: `clients.Service` (`RegisterHandler`, `core.ClientAuthenticator`).

- Urutan register: method, `BucketRegister` per IP, `Content-Type: application/json`, badan maks 64 KB, lalu validasi.
- `redirect_uris` wajib 1 sampai 5, semuanya lolos `Policy.AllowsRedirect`, duplikat dibuang. `token_endpoint_auth_method` kosong = `none`.
  `grant_types` dan `response_types` bila ada harus bagian dari yang didukung. Field lain diabaikan.
- `client_name`: buang tag HTML, karakter kontrol, dan karakter pengatur arah teks (bidi); rapikan spasi; maks 120 karakter.
- Jawaban 201: `client_id`, `client_id_issued_at`, `client_name` (bila ada), `redirect_uris`, `grant_types`, `response_types`,
  `token_endpoint_auth_method`; klien rahasia juga `client_secret` dan `client_secret_expires_at: 0`.
- Autentikasi: header Basic di-decode lalu di-unescape form (RFC 6749 §2.3.1). Klien harus memakai metode yang didaftarkannya. Header Basic
  bersama `client_id` lain di badan, `client_id` > `MaxClientIDLen`, atau klien tidak dikenal = `ErrInvalidClient`.

Tes: klien publik ala ChatGPT; ketiga metode, secret salah/hilang/metode tertukar; redirect di luar allowlist; metadata salah tipe; badan terlalu
besar; `ErrClientLimit` → 503; 429; secret tidak tersimpan polos dan tidak masuk log.

### 4. Alur otorisasi

File: `internal/chatgpt/authorize/handler.go`, `request.go`, `redirect.go`, `handler_test.go`, `request_test.go`.
Kontrak: `authorize.New`. Memakai `PageRenderer` dan `CSRF` lewat interface.

- Ikuti tabel `/authorize` di atas persis urutannya. GET membaca query; POST hanya `r.PostForm`, dan **semua** parameter divalidasi ulang.
- `redirect_uri` boleh kosong bila klien hanya punya satu. `AuthCode.RedirectURI` selalu berisi URI yang dipakai.
- Batas login: `BucketLogin` (IP), sebelum `Authenticate`. Sengaja tidak ada batas untuk semua IP: orang luar bisa memakainya untuk
  mengunci pemilik. Berhasil → `Reset(BucketLogin, ip)`.
- `Issue` dipanggil sebelum setiap `Pages.Authorize`. HEAD diperlakukan seperti GET.
- Log: persetujuan, penolakan, dan login gagal, tanpa username yang diketik.

Tes: setiap baris tabel; tidak pernah redirect ke URI tak terdaftar; parameter tersembunyi yang diubah saat POST; `state` dengan karakter khusus
kembali utuh; `iss` di sukses dan error; kode disimpan sebagai hash dengan challenge, resource, dan versi akun yang benar; login gagal tidak membuat grant.

### 5. Halaman dan CSRF

File: `internal/chatgpt/pages/renderer.go`, `csrf.go`, `authorize.html`, `renderer_test.go`, `csrf_test.go` (template lewat `embed`).
Kontrak: `core.PageRenderer`, `core.CSRF`, `pages.NewRenderer`, `pages.NewCSRF`.

- `html/template`, Bahasa Indonesia, tanpa JavaScript dan aset luar, layak di layar HP. Tampilkan `Config.Title`, nama klien (kosong =
  "Aplikasi tanpa nama"), "Kembali ke: `RedirectHost`", `Config.Permissions`, dan error. Nama klien adalah klaim pendaftar: jangan disebut terverifikasi.
- Form `POST` ke `core.PathAuthorize` tanpa query, berisi `FormParams()`, `FieldCSRF`, username, password, dan dua tombol
  `name=decision`. Izinkan adalah tombol submit pertama (Enter = izinkan); Tolak memakai `formnovalidate`.
- Header: `Content-Security-Policy: default-src 'none'; style-src 'nonce-...'; form-action 'self' <origin>; base-uri 'none'; frame-ancestors 'none'`,
  dengan `<origin>` = `RedirectOrigin` + `https://` tiap `RedirectHosts` (redirect lanjutan di sisi ChatGPT juga kena `form-action`).
  Halaman error: `form-action 'none'`. Selain itu `X-Frame-Options: DENY`, `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
  `X-Content-Type-Options: nosniff`, `X-Robots-Tag: noindex`.
- Cookie `__Host-chatgpt_csrf` (`Secure`, `HttpOnly`, `SameSite=Lax`, `Path=/`), acak 32 byte, dipakai lagi bila sudah ada dan formatnya benar
  supaya beberapa tab tetap jalan. Issuer `http` (lokal): nama `chatgpt_csrf` tanpa `Secure`.
- Token = `<unix>.<HMAC-SHA256(Key, unix, cookie, binding)>`, berlaku `Config.FormTTL`, dibandingkan waktu konstan.
- `Verify` juga menolak `Sec-Fetch-Site` yang ada dan bukan `same-origin`, serta `Origin` yang ada, bukan `null`, dan bukan issuer.
  `Origin: null` diterima karena `Referrer-Policy: no-referrer` membuat browser mengirimnya.

Tes: nama klien berisi HTML di-escape; semua header; password tidak pernah ada di HTML; token salah, kedaluwarsa, dari binding lain, tanpa cookie,
cookie lain, dan asal lintas situs ditolak; dua tab sama-sama lolos; mode `http` lokal.

### 6. Token

File: `internal/chatgpt/tokens/service.go`, `exchange.go`, `refresh.go`, `revoke.go`, `verify.go`, `token_test.go`, `revoke_test.go`, `verify_test.go`.
Kontrak: `tokens.Service` (`TokenHandler`, `RevokeHandler`, `core.AccessVerifier`).

- Urutan handler: method, `BucketToken` per IP, form (maks 16 KB, tanpa parameter dobel, query diabaikan), `AuthenticateClient`, `grant_type`.
- Tukar kode: periksa format `code` dan `code_verifier` → `ConsumeCode` → kedaluwarsa → `redirect_uri` → PKCE → resource → `CheckUser` →
  `CreateTokens` → `TouchClient`. `redirect_uri` wajib dan harus sama persis.
- Refresh: `FindRefresh` → klien → dicabut → sudah diputar (`RevokeGrant` `RevokedRefreshReused`) → kedaluwarsa → scope → resource → `CheckUser` →
  `RotateRefresh` → `TouchClient`. Kesalahan scope atau resource tidak menghanguskan refresh token.
- `CheckUser` = `ErrUserInvalid` → `RevokeGrant(RevokedUserInvalid)` lalu `invalid_grant`. Error lain → 500, grant tidak dicabut.
- Jawaban: `access_token`, `token_type: Bearer`, `expires_in`, `refresh_token`, `scope`.
- Revoke: `token` kosong = `invalid_request`; tidak dikenal atau milik klien lain = 200 `{}`; `token_type_hint` diabaikan.
- `VerifyAccess`: panjang > `MaxSecretLen` ditolak → `FindAccess` → `Grant.Resource` = `Config.ResourceURL()` → `CheckUser` → `TouchGrant`
  (gagal mencatat tidak menggagalkan request).

Tes: alur lengkap kode → refresh → revoke; setiap baris `invalid_grant`; pemakaian ulang kode dan refresh; `ErrReused` saat balapan;
`CreateTokens` = `ErrRevoked`; akun berubah di ketiga titik; issuer berubah; gangguan store = 500 tanpa rincian; log bersih dari rahasia.

### 7. Metadata dan penjaga MCP

File: `internal/chatgpt/resource/metadata.go`, `guard.go`, `metadata_test.go`, `guard_test.go`.
Kontrak: `resource.NewResourceMetadata`, `NewServerMetadata`, `NewGuard`.

- Protected resource: `resource`, `authorization_servers: [issuer]`, `scopes_supported`, `bearer_methods_supported: ["header"]`, `resource_name`.
- Authorization server: `issuer`, keempat endpoint, `scopes_supported`, `response_types_supported: ["code"]`, `response_modes_supported: ["query"]`,
  `grant_types_supported`, `code_challenge_methods_supported: ["S256"]`, `token_endpoint_auth_methods_supported`,
  `revocation_endpoint_auth_methods_supported`, `authorization_response_iss_parameter_supported: true`.
- Metadata memakai `Cache-Control: public, max-age=300`. Isinya sama untuk kedua varian path dan tidak terpengaruh header `Host`.
- Penjaga mengikuti tabel `/mcp/chatgpt`. Token hanya dari header `Authorization` (skema tanpa beda huruf besar), tidak pernah dari query.
  Teruskan salinan request tanpa header `Authorization` dan dengan `core.WithPrincipal`. Badan tidak dibaca di sini; batas ukurannya milik handler
  host. `ResponseWriter` diteruskan apa adanya supaya `Flush` (streaming) tetap jalan.

Tes: isi JSON persis; header `Host` palsu; setiap baris tabel; `Next` tidak terpanggil bila ditolak; `Authorization` tidak bocor ke `Next`; streaming.

### 8. Batas laju, IP, config, perakitan

File: `internal/chatgpt/ratelimit/ratelimit.go`, `ratelimit/ratelimit_test.go`, `clientip/clientip.go`, `clientip/clientip_test.go`,
`config.go`, `config_test.go`, `module.go`, `module_test.go` (semua di bawah `internal/chatgpt/`).
Kontrak: `core.RateLimiter`, `core.ClientIPResolver`, `chatgpt.LoadConfig`, `Setup`, `Module`.

- Limiter: di memori, aman untuk goroutine, jumlah kunci dibatasi dan kunci lama dibuang. Kunci IPv6 digabung per /64.
- IP: bila `RemoteAddr` tepercaya, telusuri semua `X-Forwarded-For` dari kanan, lewati proxy tepercaya, ambil yang pertama tidak tepercaya.
  Entri rusak = berhenti dan pakai alamat valid terakhir. `X-Real-IP` dan `Forwarded` diabaikan. IPv4-mapped IPv6 di-`Unmap`.
- `LoadConfig` mengisi nilai lain dari konstanta `core.Default*` dan `Options.Title/Permissions`.
- `Setup` merangkai seperti `contract_test.go`, dengan kunci CSRF acak 32 byte. `Mount` memasang `core.Paths()`. `Run` membersihkan sekali
  saat mulai lalu tiap jam; error hanya dicatat.

Tes: batas, pemulihan, `Reset`, `-race`; XFF palsu dari internet, rantai proxy, `none`; setiap aturan tabel config; tiga status modul,
503 di semua path, dan `Mount` pada mux yang sudah berisi pola host. `module_test.go` harus lolos walaupun paket lain masih kerangka, jadi jangan
menguji alur OAuth di sana.

## Integrasi (sub-agen 10, setelah paket 1 sampai 8)

File: `internal/store/store.go` (accessor `DB() *sql.DB`), `internal/httpapi/chatgpt.go` + `chatgpt_test.go`, `internal/httpapi/http.go`,
`cmd/server/main.go`, `.env.example`, `README.md`, `internal/chatgpt/flow_test.go`, dan menghapus `internal/chatgpt/core/stub.go` + `ErrNotImplemented`.

- `UserAuthenticator` di host: aturan sama dengan `POST /api/admin/login` (bandingkan waktu konstan, bcrypt selalu dijalankan). `ID` = `"admin"`,
  `Version` = SHA-256 dari username + hash password dengan pemisah yang jelas. `CheckUser` hanya membandingkan ID dan versi.
- Handler MCP: `mcptools.NewChatGPTServer(a)` dengan opsi yang sama seperti `/mcp` (batas badan, `WithAllowedHosts`, stateless).
- `httpapi.Handler` memasang modul (`Mount`), dan `main` menjalankan `go modul.Run(ctx)` dengan context yang selesai saat berhenti.
- `Permissions` harus jujur: membaca chat dan leads, mengubah leads dan menambah file, mengirim pesan WhatsApp. `confirm_code` diberikan
  ke model, jadi server tidak bisa memastikan pemilik sudah melihat pratinjau; halaman persetujuan harus mengatakannya. Menambah dan menghapus nomor WhatsApp juga disebut;
  `delete_session` memakai pola `confirm_code` yang sama, terikat ke server + sesi.
- `flow_test.go`: alur penuh lewat HTTP dengan SQLite asli: 401 → metadata → register → authorize → token → MCP → refresh → pemakaian ulang →
  ganti password → 401. Pastikan `/mcp`, `/mcp/admin`, dan `/mcp/k/{token}` tidak berubah.
- Yang perlu dicek di server **sebelum merge** (connector langsung aktif setelah deploy): nginx meneruskan `/.well-known/oauth-*` ke aplikasi (sebagian konfigurasi mencegat
  `/.well-known/` atau path berawalan titik) dan mengirim `X-Forwarded-For`. Bila ada CDN di depannya, tambahkan alamatnya ke `CHATGPT_TRUSTED_PROXIES`;
  tanpa itu batas laju berlaku per alamat CDN.

## Belum termasuk

- Lebih dari satu instance server: batas laju dan kunci CSRF ada di memori proses.
