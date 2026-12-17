# waha-leads

Backend Go untuk mengelola leads WhatsApp Siap Digital lewat [WAHA](https://waha.devlike.pro), dengan MCP supaya Claude bisa membaca chat, mencari yang belum dibalas, dan membantu follow up.

```
WhatsApp ──► WAHA (beberapa server, beberapa nomor) ──webhook──► waha-leads (Go + SQLite)
                                                                   │
                                     Claude ◄── MCP ───────────────┤
                         Aplikasi desktop admin ◄── API admin ─────┘
```

## Tools MCP

| Endpoint | Token | Tools |
| --- | --- | --- |
| `/mcp` | `MCP_TOKEN` | 10 tools harian |
| `/mcp/admin` | `MCP_ADMIN_TOKEN` atau token login admin | 10 tools harian + 4 tools admin |

Harian:

1. `list_accounts`: server dan nomor beserta statusnya
2. `list_chats`: chat terbaru di satu nomor
3. `read_chat`: isi percakapan dengan satu kontak
4. `find_unreplied`: chat yang belum dibalas lebih dari N jam, di semua nomor
5. `check_number`: cek nomor terdaftar di WhatsApp
6. `send_message`: kirim teks, dua langkah (pratinjau + `confirm_code`), ada jeda untuk kontak yang belum pernah membalas
7. `import_leads`: impor CSV (nama, nomor, kategori, alamat, sumber)
8. `get_lead`: detail leads + riwayat chat
9. `list_followups`: leads yang jadwal follow up-nya hari ini atau lewat
10. `update_lead`: ubah status, catatan, jadwal follow up

Admin: `create_session` (buat nomor baru + QR), `get_qr`, `restart_session`, `stop_session` (wajib `confirm=true`).

Status leads: `belum_dichat`, `sudah_dichat`, `membalas`, `minat`, `tidak_minat`, `deal`. Webhook otomatis menaikkan status jadi `sudah_dichat` saat kamu mengirim, dan `membalas` saat leads membalas. Nomor asing yang mengirim pesan otomatis jadi leads baru dengan sumber `whatsapp_masuk`.

## Menjalankan

```bash
cp config.example.yaml config.yaml
cp .env.example .env
go run ./cmd/hashpw          # isi hasilnya ke ADMIN_PASSWORD_HASH
openssl rand -hex 32         # untuk MCP_TOKEN, MCP_ADMIN_TOKEN, WEBHOOK_SECRET, ENCRYPTION_KEY, WAHA_KEY_VPS1
docker compose up -d --build
```

Lalu pasang HTTPS di depan port 8080 dan isi `PUBLIC_URL`.

Setelah itu buka aplikasi desktop, login, dan tambahkan server WAHA di menu **Server WAHA** (untuk docker-compose ini alamatnya `http://waha:3000`, API key-nya isi `WAHA_KEY_VPS1`). Koneksinya dites dulu sebelum disimpan. Server bisa lebih dari satu dan bisa ditambah kapan saja tanpa restart. API key disimpan terenkripsi (AES-256-GCM dengan `ENCRYPTION_KEY`) dan tidak pernah dikirim balik ke aplikasi, hanya 4 karakter terakhirnya.

Sambungkan Claude ke `https://<PUBLIC_URL>/mcp` sebagai connector dengan header `Authorization: Bearer <MCP_TOKEN>`.

Untuk nomor yang sudah ada di WAHA sebelum sistem ini, pasang webhook manual ke:

```
<PUBLIC_URL>/webhook/waha/<nama-server>?secret=<WEBHOOK_SECRET>
```

dengan event `message.any`.

## API admin (untuk aplikasi desktop)

- `POST /api/admin/login` `{"username","password"}` → `{"token","expires_at"}`
- `POST /api/admin/logout`
- `GET /api/servers`, `POST /api/servers` `{"name","url","api_key","force"}`, `PUT /api/servers/{name}` `{"url","api_key"?,"force"}`, `DELETE /api/servers/{name}`
- `GET /api/accounts`
- `GET /api/leads?status=&q=`, `GET /api/leads/counts`, `GET /api/leads/{id}`
- `PATCH /api/leads/{id}` `{"status","next_followup","note","name"}`
- `POST /api/leads/import` `{"csv","source"}`
- `GET /api/followups?until=YYYY-MM-DD`
- `POST /api/sessions` `{"server","session"}`, `GET /api/sessions/{server}/{session}/qr`
- `POST /api/sessions/{server}/{session}/{start|restart|stop|logout}`

Semua kecuali login memakai header `Authorization: Bearer <token>`.

## Kecocokan dengan WAHA

Semua endpoint di `internal/waha/client.go` sudah dicocokkan ke kode sumber WAHA dan diuji ke WAHA asli versi 2026.11.1 (Core, engine NOWEB): header `X-Api-Key`, env `WAHA_API_KEY`, daftar dan buat sesi dengan webhook, start/stop/restart/logout, QR (`Accept: application/json`), chats overview, messages, sendText, check-exists, dan penerjemah `@lid` ke nomor.

Pengirim yang tampil sebagai `@lid` diterjemahkan ke nomor lewat `GET /api/{session}/lids/{lid}` supaya tetap cocok ke leads. Kalau WAHA belum tahu nomornya, pesan tetap dicatat tapi tidak jadi leads.

## Tes

```bash
go test ./...
```

Tes ujung ke ujung ke backend yang sedang jalan (WAHA asli, klien MCP asli). Tes ini membuat server `e2e` dan sesi `e2e1` lalu menghapusnya, tanpa mengirim pesan WhatsApp:

```bash
E2E_BASE_URL=https://leads.siapdigital.id E2E_ADMIN_PASS=... \
E2E_MCP_TOKEN=... E2E_MCP_ADMIN_TOKEN=... \
E2E_WAHA_URL=http://waha:3000 E2E_WAHA_KEY=... \
go test -tags e2e -v ./e2e
```

Tes memakai WAHA palsu dan menguji: token harian tidak bisa membuka admin, login admin, alur kirim dua langkah, jeda kontak dingin, find_unreplied, impor CSV, webhook, follow up, API admin, tambah/ubah/hapus server dengan tes koneksi, dan enkripsi API key di database.

## Aplikasi desktop

Ada di folder `desktop/`, lihat [desktop/README.md](desktop/README.md).
