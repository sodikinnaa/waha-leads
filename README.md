# waha-leads

Backend Go untuk mengelola leads WhatsApp lewat [WAHA](https://waha.devlike.pro), dengan MCP supaya Claude bisa membaca chat, mencari yang belum dibalas, dan membantu follow up.

```
WhatsApp ──► WAHA (beberapa server, beberapa nomor) ──webhook──► waha-leads (Go + SQLite)
                                                                   │
                                     Claude ◄── MCP ───────────────┤
                         Aplikasi desktop admin ◄── API admin ─────┘
```

## Tools MCP

| Endpoint | Token | Tools |
| --- | --- | --- |
| `/mcp` | `MCP_TOKEN` | 20 tools harian |
| `/mcp/admin` | `MCP_ADMIN_TOKEN` atau token login admin | 20 tools harian + 5 tools admin |

Harian:

1. `list_accounts`: server dan nomor beserta statusnya
2. `list_chats`: chat terbaru di satu nomor
3. `read_chat`: isi percakapan dengan satu kontak
4. `find_unreplied`: chat yang belum dibalas lebih dari N jam, di semua nomor
5. `check_number`: cek nomor terdaftar di WhatsApp
6. `send_message`: kirim teks atau file siap kirim (`file_id` dari `list_files`), dua langkah (pratinjau + `confirm_code`), ada jeda untuk kontak yang belum pernah membalas. Tujuan bisa `to` (nomor) atau `lead_id` (dari `list_leads`/`list_followups`). Tanpa `session`, dikirim dari nomor yang memegang leads tujuan. Pesan yang sama juga bisa dikirim dari dashboard: panel leads → Kirim WhatsApp (pratinjau dulu, lalu Kirim sekarang)
7. `import_leads`: impor CSV (nama, nomor, kategori, alamat, sumber)
8. `get_lead`: detail leads + riwayat chat
9. `list_followups`: leads yang jadwal follow up-nya hari ini atau lewat, bisa difilter per nomor WA
10. `update_lead`: ubah status, catatan, jadwal follow up, dan nomor WA pemegang
11. `list_leads`: daftar leads dengan filter status, kata kunci, dan nomor WA, plus jumlah leads per nomor

Admin: `create_session` (buat nomor baru + QR), `get_qr`, `restart_session`, `set_webhook` dan `stop_session` (keduanya wajib `confirm=true`).

Juga `list_templates`, `render_template`, `autosend_status`, `stats`, `check_numbers`, `list_files`, `upload_file`, `recap`, dan `recap_history` (dijelaskan di bawah).

**Automation di MCP hanya-baca.** Lewat MCP hanya bisa melihat: `list_templates`, `render_template`, `autosend_status` (nomor pengirim, jeda, jam aktif, antrian, log), `stats` (ringkasan monitoring harian), dan `list_leads ada_pesan=true` (leads yang sudah dipasangi pesan). Mengubah template, memasang pesan ke leads, dan menyalakan/mematikan rotator hanya dari dashboard. `update_lead` tidak menerima `draft`, dan kolom `pesan`/`template` di `import_leads` lewat MCP diabaikan.

**Connector claude.ai.** Connector claude.ai (Settings → Connectors) tidak bisa mengirim header `Authorization`, jadi tersedia URL dengan token di path: `/mcp/k/<MCP_TOKEN>` dan `/mcp/admin/k/<MCP_ADMIN_TOKEN>` (token salah = 404). URL lengkapnya ada di halaman Akses MCP. Perlakukan URL ini seperti password.

**Link ruang chat per leads.** `https://<DOMAIN>/dashboard/#chat/<id leads>` langsung membuka chat leads itu lewat nomor yang memegangnya (login dulu kalau belum). Tombol **Salin link** ada di kepala ruang chat. MCP memberikannya sebagai `chat_link` (`get_lead`, `recap`) atau `chat_link_pola` (`list_leads`, `list_followups`), diambil dari `PUBLIC_URL`. Ruang chat juga menampilkan balasan yang tercatat lewat ID `@lid`.

**Balasan cepat.** Ketik `/` di awal kotak ketik halaman Chat untuk memilih kalimat tersimpan (saring dengan mengetik shortcut-nya, ↑↓ lalu Enter/Tab atau klik; Esc menutup). Memilih hanya mengisi kotak ketik, tidak pernah mengirim. `{nama}`, `{kategori}`, `{alamat}`, `{nomor}` diisi dari leads yang sedang dibuka; yang kosong dihapus. Tambah/ubah/hapus lewat tombol **Tambah** / **Kelola** di daftar itu (terpisah dari template auto kirim; API: `/api/quick-replies`, khusus admin).

**`list_leads` ringkas.** Default berisi kolom ringkas (id, nama, nomor, label, status, wa_check, pemegang, ada_pesan, follow_up), 100 baris per halaman (maks 500) dengan `total` dan `next_offset`; `detail=true` untuk semua kolom (maks 100). Setelah tools berubah (rilis baru), klien MCP perlu menyambung ulang supaya daftar tools-nya diperbarui.

**Label & pesan per leads dari CSV.** Impor CSV dari dashboard mengenali kolom `nama`, `nomor` (wajib), `label` (atau `kategori`: bimbel, laundry, ...), `alamat`, `sumber`, `pesan` (teks pesan auto kirim, boleh `{nama}` dst.), dan `template` (nama template tersimpan, dipakai kalau `pesan` kosong). Pesan disimpan di baris leads yang sama dan itulah yang dikirim rotator. Nomor yang sudah ada tidak ditimpa; hanya label dan pesan yang masih kosong yang diisi. Label bisa diubah di panel leads, difilter di tabel (`GET /api/leads?label=`, `"-"` = belum berlabel), dihitung per label (`GET /api/leads/labels`), dan dipakai untuk isi pesan massal. MCP: `list_leads` (`label`, `per_label`, `ada_pesan`), `update_lead` (`label`), `import_leads` (tanpa kolom `pesan`/`template`).

**Template, auto kirim (rotator), cek nomor.**
- *Template pesan* (menu Template pesan, MCP hanya baca: `list_templates`/`render_template`): isian `{nama}`, `{kategori}`, `{alamat}`, `{nomor}` diisi dari data leads; isian kosong dihapus rapi.
- *Pesan auto kirim per leads*: hanya calon leads (status `belum_dichat`, belum pernah dikirimi). Diisi per leads di panel leads, massal di menu Auto kirim, atau kolom CSV saat impor dari dashboard. Tabel leads bisa disaring ke yang **belum punya pesan** (dropdown "Semua pesan / Sudah ada pesan / Belum ada pesan", juga `GET /api/leads?has_draft=true|false` dan MCP `list_leads` dengan `ada_pesan`), supaya kelihatan mana yang masih perlu dipasangi template.
- *Tindakan massal dari tabel leads*: centang baris di tabel Leads (ada "pilih semua" di kepala kolom, mengikuti filter yang sedang aktif), lalu pilih tindakan di bilah yang muncul. **Isi pesan dari template** menampilkan contoh hasil untuk leads pertama dan berapa yang akan dilewati; hanya calon leads yang terisi. **Pindahkan ke nomor** menetapkan nomor pemegang untuk banyak leads sekaligus, atau melepaskannya supaya rotator bebas memilih (`POST /api/leads/assign` dengan `lead_ids` dan `server`/`session`; keduanya kosong = lepas). Leads yang sudah ada percakapannya tidak ikut dipindah, karena di situ nomor pemegang adalah catatan siapa yang benar-benar mengirim, bukan pilihan.
- *Isi pesan massal* (kartu "Isi pesan ke calon leads" di menu Auto kirim): pilih template, lalu saring calon leads per nomor pemegang, kategori (label), dan status cek nomor WA (valid / tidak valid / belum dicek), dengan pilihan jangan menimpa leads yang sudah punya pesan. Jumlah yang cocok ditampilkan sebelum diisi. Bisa langsung **Isi pesan ke semua**, atau **Pilih sendiri…** untuk meninjau daftarnya dan mencentang satu per satu (ada "Pilih semua"). Daftar calon: `GET /api/leads/candidates?server=&session=&label=&wa_check=&only_empty=`; pengisiannya `POST /api/leads/drafts` dengan filter yang sama plus `lead_ids` opsional untuk membatasi ke yang dipilih.
- *Rotator* (diatur di menu Auto kirim; MCP `autosend_status` hanya baca): default **mati**. Saat menyala, tiap menit server mengecek; setiap nomor terpilih paling cepat satu pesan per jeda, hanya di jam aktif WIB, giliran nomor pertama bergeser tiap putaran. Jedanya **rentang**, bukan satu angka: `interval_minutes` (minimal 60, tidak pernah lebih cepat dari `COLD_SEND_INTERVAL`) sampai `interval_max_minutes` (default 90; isi 0 atau sama dengan min untuk jeda tetap). Tiap kiriman memakai jeda acak di rentang itu, karena jarak yang presisi 60 menit terus-menerus adalah pola yang mudah dikenali sebagai bot. Angka acaknya diturunkan dari nomor + waktu kirim terakhir, bukan diundi tiap pengecekan, supaya jadwal "boleh kirim lagi" di dashboard tidak berubah-ubah tiap menit dan jeda yang benar-benar terpakai tidak bias ke batas bawah.

  **Per nomor.** Jeda dan jam aktif di atas adalah *pengaturan umum*. Tiap nomor boleh menimpanya sendiri lewat tabel "Pengaturan per nomor": nomor 1 bisa tiap 60–90 menit jam 08–20, nomor 2 tiap 120–180 menit jam 10–22. Kolom yang dikosongkan ikut pengaturan umum, jadi konfigurasi lama yang hanya berisi server & sesi tetap terbaca apa adanya tanpa migrasi. Tombol **Salin ke lainnya** menyalin jeda dan jam sebuah nomor ke semua nomor terpilih lainnya. Jam aktif dicek per nomor saat mengirim, dan lampu "Berjalan" di header menyala kalau ada satu saja nomor yang sedang di jam aktifnya. Aturan validasinya sama di kedua tempat: minimal 60 menit, maks tidak boleh lebih kecil dari min, maks paling lama 1440 menit, dan jam mulai harus lebih kecil dari jam selesai. Perkiraan pesan per hari dijumlahkan per nomor, bukan dikali jumlah nomor. Leads diambil berurutan; yang sudah dipegang nomor lain tidak diambil. Setelah terkirim: status `sudah_dichat`, dipegang nomor pengirim, dicatat di catatan. Nomor tidak terdaftar di WA ditandai dan dilewati; masalah di nomor pengirim (sesi mati, jaringan) membuat nomor itu menunggu putaran berikutnya. Kalau WAHA tidak menjawab saat mengirim (pesan mungkin sudah sampai), leads itu ditahan dan tidak dikirimi ulang otomatis: cek chatnya, lalu simpan ulang pesannya kalau memang belum terkirim.
- *Cek nomor WhatsApp* (menu Auto kirim, panel leads, MCP `check_numbers`): maks 30 nomor per cek, dijeda ±0,7 detik per nomor; hasil disimpan di leads (`wa_check`: ok/invalid). Kolom **Status WA** di tabel leads (Valid / Tidak valid / Belum dicek) bisa difilter, juga lewat `GET /api/leads?wa_check=ok|invalid|none` dan MCP `list_leads` (`wa_check`).

**Webhook per nomor.** Nomor yang dibuat dari sistem langsung dipasangi webhook. Untuk nomor yang sudah ada di WAHA, pasang dari dashboard (Nomor WhatsApp → kolom Webhook leads → Pasang) atau `set_webhook`, memakai API key WAHA yang tersimpan. Sistem hanya menambah/melepas webhook miliknya; webhook aplikasi lain dan config lain di sesi itu dibiarkan. Statusnya: terpasang, belum, atau perlu diperbarui (alamat/rahasia lama). WAHA me-restart sesi saat config berubah. Server WAHA bisa dipakai bersama aplikasi lain, jadi pasang hanya di nomor untuk leads.

**Beberapa nomor WA.** Tiap leads mencatat nomor WA kita yang memegangnya (`wa_server`/`wa_session`): otomatis nomor yang terakhir chat dengannya (masuk maupun keluar), atau diatur manual dari dashboard / `update_lead` untuk membagi leads. Daftar leads dan follow up bisa difilter per nomor.

Status leads: `belum_dichat`, `sudah_dichat`, `membalas`, `minat`, `tidak_minat`, `deal`. Webhook otomatis menaikkan status jadi `sudah_dichat` saat kamu mengirim, dan `membalas` saat leads membalas. Nomor asing yang mengirim pesan otomatis jadi leads baru dengan sumber `whatsapp_masuk`.

## Kirim file

Di dashboard, halaman Chat: tombol lampiran, tarik-lepas, atau tempel. JPG, PNG, atau PDF, maksimal 16 MB, satu file per pesan. Ada pratinjau sebelum terkirim, dan jeda kontak baru berlaku sama seperti teks. File yang terkirim disimpan di `media/` di sebelah database (ikut dibackup bersama folder `data/`) dan tidak dihapus otomatis. Auto kirim belum bisa mengirim file.

**File siap kirim.** Menu *File siap kirim* menyimpan file yang sering dipakai (brosur, price list). Pilih dari Chat lewat tombol *File tersimpan*, atau lewat MCP: `list_files`, lalu `send_message` dengan `file_id` (`text` jadi caption), pratinjau dulu dan kirim dengan `confirm_code`. Lewat MCP juga bisa menambah file dengan `upload_file` (`label`, lalu `url` atau `data_base64`): server mengunduh dari link `https` publik, termasuk link Google Drive yang aksesnya "siapa saja yang memiliki link". Alamat internal ditolak. `upload_file` juga menerima `data_base64` (base64 polos atau data URI, misalnya keluaran perintah `base64 gambar.png`) sebagai pengganti `url`; file yang rusak atau terpotong ditolak. Base64 diketik ke dalam pemanggilan tool oleh klien MCP, jadi praktis untuk skrip atau otomasi dan file kecil; gambar yang hanya dilampirkan di chat Claude tidak otomatis menjadi base64. Menghapus file hanya dari dashboard.

## Rekap leads otomatis ke grup

Tiap jam, di jam aktif WIB, server mengirim satu pesan rekap lewat WAHA ke grup-grup WhatsApp internal yang dipilih. **Bawaannya mati**; nyalakan dari dashboard, menu *Rekap grup* (ada pratinjau yang tidak mengirim apa pun).

- **Isi**: judul tanggal dan jam; satu baris per nomor kita (nomor HP, terkirim, gagal, balasan, STOP hari ini); total, minat/tidak minat, antrian, status auto kirim; lalu **Perlu di-follow up**.
- **Leads terbuka** = status `membalas` atau `minat`, ditambah yang jadwal follow up-nya jatuh tempo (kecuali `deal`/`tidak_minat`). Kontak yang pernah membalas STOP dan nomor kita sendiri tidak ikut. Urut dari yang paling lama tidak ada pesan; "topik" adalah potongan pesan terakhir di chat itu. Balasan otomatis ikut terhitung sebagai balasan, jadi tandai `tidak_minat` leads yang sudah selesai supaya daftarnya tetap pendek.
- **Pengaturan**: grup tujuan, boleh lebih dari satu, dicentang dari daftar grup yang dibaca dari WAHA (bawaan "All Sodikin Nomor"), jam aktif (bawaan 05–21), nomor pengirim (bawaan `sodikin-leads-4`) dan cadangan berurutan (bawaan `sodikin-leads-4-realme-2`, `sodikin-leads-2`). Nomor yang mengirim harus anggota grupnya; tiap grup dicoba sendiri-sendiri, dan coba ulang hanya untuk grup yang belum menerima. Daftar grup dibaca dari nomor yang webhook-nya terpasang serta nomor pengirim dan cadangan. Cadangan dipakai kalau sesi utama tidak `WORKING` atau WAHA menolak kirim. Kalau koneksi ke WAHA putus di tengah kirim, tidak dikirim ulang supaya grup tidak dapat dobel. Kalau pasti tidak terkirim, dicoba lagi tiap 10 menit, paling banyak 3 kali per jam.
- **Log**: tiap percobaan dicatat (disimpan 120 hari). Kiriman rekap tidak masuk statistik kirim dan tidak kena jeda kontak baru.
- **MCP** (hanya baca): `recap` (semua nomor, atau satu lewat `session`/`phone`) dan `recap_history`.

## Menjalankan di server (production)

Di VPS Ubuntu, arahkan dulu domain (A record) ke IP VPS, lalu:

```bash
git clone https://github.com/sodikinnaa/waha-leads.git
cd waha-leads
DOMAIN=leads.example.com bash deploy/install.sh
```

Skrip itu memasang Docker kalau belum ada, membuat `.env` berisi rahasia acak, menanyakan password admin, membuka port 80 dan 443 di ufw, lalu menjalankan WAHA, backend, dan Caddy. Caddy mengambil sertifikat HTTPS sendiri dari Let's Encrypt. Server WAHA di compose ini otomatis terdaftar dengan nama `vps-yt` (ganti dengan `SERVER_NAME=nama-lain`).

Skrip ini aman dijalankan ulang: `.env`, `config.yaml`, dan data yang sudah ada tidak ditimpa. Untuk memperbarui kode nanti, jalankan ulang perintah yang sama.

Setelah selesai:

- **Aplikasi desktop**: alamat server `https://<DOMAIN>`, username `admin`, password yang tadi dibuat.
- **Connector Claude**: `https://<DOMAIN>/mcp` dengan header `Authorization: Bearer <MCP_TOKEN>`. Token ada di `.env`.
- **Nomor WhatsApp**: tambahkan dari aplikasi desktop, menu Nomor WhatsApp, lalu scan QR.

Webhook tidak lewat internet: WAHA mengirimnya ke `http://app:8080` di jaringan Docker, dan Caddy menolak `/webhook/*` dari luar.

### Menjalankan untuk mencoba-coba (tanpa domain)

```bash
cp config.example.yaml config.yaml
cp .env.example .env
go run ./cmd/server -hash-password    # isi hasilnya ke ADMIN_PASSWORD_HASH
openssl rand -hex 32                  # untuk tiap token di .env
docker compose up -d --build
```

Tanpa `PUBLIC_URL`, sesi baru tidak dipasangi webhook, jadi chat masuk tidak tercatat.

Nama usaha tidak ditulis di kode. Isi `BRAND_NAME` di `.env` supaya muncul di petunjuk MCP, dan `VITE_BRAND_NAME` saat build frontend supaya muncul di dashboard/aplikasi desktop (default `WAHA Leads`). Untuk cek otomatis setelah deploy, isi variable `PUBLIC_URL` di environment `production` GitHub.

## API admin (untuk aplikasi desktop)

- `POST /api/admin/login` `{"username","password"}` → `{"token","expires_at"}`
- `POST /api/admin/logout`
- `GET /api/servers`, `POST /api/servers` `{"name","url","api_key","force"}`, `PUT /api/servers/{name}` `{"url","api_key"?,"force"}`, `DELETE /api/servers/{name}`
- `GET /api/accounts`
- `POST /api/files/prepare` (multipart: `file`, `to`, `caption`, `server`, `session`) → pratinjau, lalu `POST /api/messages/confirm` atau `/api/messages/cancel` `{"confirm_code"}`
- `GET /api/files/{id}`: unduh file terkirim atau file siap kirim
- `GET /api/library`, `POST /api/library` (multipart: `label`, `file`), `DELETE /api/library/{id}`; kirimnya lewat `/api/files/prepare` dengan `library_id`
- `GET /api/leads?status=&q=`, `GET /api/leads/counts`, `GET /api/leads/{id}`
- `PATCH /api/leads/{id}` `{"status","next_followup","note","name"}`
- `POST /api/leads/import` `{"csv","source"}`
- `GET /api/followups?until=YYYY-MM-DD`
- `POST /api/sessions` `{"server","session"}`, `GET /api/sessions/{server}/{session}/qr`
- `POST /api/sessions/{server}/{session}/{start|restart|stop|logout}`
- `GET /api/inbox/accounts`, `GET /api/inbox/chats?server=&session=&limit=`, `GET /api/inbox/messages?server=&session=&chat=&limit=` (halaman Chat; nomor tanpa webhook sistem ini → 403)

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
E2E_BASE_URL=https://leads.example.com E2E_ADMIN_PASS=... \
E2E_MCP_TOKEN=... E2E_MCP_ADMIN_TOKEN=... \
E2E_WAHA_URL=http://waha:3000 E2E_WAHA_KEY=... \
go test -tags e2e -v ./e2e
```

Tes memakai WAHA palsu dan menguji: token harian tidak bisa membuka admin, login admin, alur kirim dua langkah, jeda kontak dingin, find_unreplied, impor CSV, webhook, follow up, API admin, tambah/ubah/hapus server dengan tes koneksi, dan enkripsi API key di database.

## Ringkasan monitoring

Halaman **Ringkasan** menjawab "hari ini jalan atau macet" dalam satu layar: pesan auto kirim yang terkirim (beserta kapasitas per hari), yang gagal, balasan masuk, kiriman manual, leads baru, dan perubahan status jadi minat/deal/tidak minat. Di bawahnya: hasil per nomor WhatsApp hari itu (terkirim, gagal, leads membalas, pesan balasan, terakhir kirim, error terakhir) untuk memantau kesehatan tiap nomor, tren 7/14/30 hari terkirim vs balasan, corong leads (semua → sudah dichat → membalas → minat → deal) dengan persentase tiap tahap, dan daftar kegagalan terakhir beserta alasannya. Tanggalnya bisa dimundurkan untuk melihat hari sebelumnya.

**Balasan dihitung dua cara**, karena satu leads bisa mengirim beberapa pesan: *pesan balasan* adalah jumlah pesannya, *leads membalas* adalah jumlah orangnya. Di atas grafik tren ada ringkasan sepanjang rentang: total terkirim, leads membalas, total pesan balasan, dan berapa persen dari yang dikirim akhirnya membalas. Angka "leads membalas" sepanjang rentang dihitung unik di server, jadi sengaja bukan hasil penjumlahan kolom hariannya — orang yang sama membalas di dua hari hanya dihitung sekali.

**Penyaring nomor** di kanan atas membatasi seluruh halaman ke satu nomor WhatsApp, termasuk corongnya (leads yang dipegang nomor itu). Tabel per nomor sengaja tidak ikut disaring, karena justru dipakai untuk membandingkan antar nomor; mengklik barisnya menyalakan atau mematikan penyaring.

Semua angka dihitung dalam WIB. Agar riwayat tidak hilang saat server restart, tiap percobaan kirim (berhasil maupun gagal beserta alasannya) dan tiap perubahan status dicatat permanen di tabel `events`; balasan dihitung dari tabel `messages` dan leads baru dari `leads.created_at`. Riwayat lebih tua dari 120 hari dibuang otomatis sekali sehari.

API: `GET /api/stats?day=YYYY-MM-DD&days=N&server=&session=` (semuanya opsional; default hari ini, 14 hari, semua nomor). Lewat MCP tersedia hanya-baca sebagai tool `stats`, dengan parameter `day`, `days`, `session`, dan `server`.

## Dashboard web

Dashboard admin yang sama dengan aplikasi desktop juga tersedia di browser: `https://<DOMAIN>/dashboard/`, login dengan username dan password admin.

Tampilannya diambil dari `desktop/frontend` dan ditanam ke binary backend (`internal/webui`). CI menjalankan `npm run build:web` sebelum `go build`, jadi server tetap cukup satu binary. Untuk build manual:

```bash
cd desktop/frontend && npm ci && npm run build:web   # hasil ke internal/webui/dist
go build ./cmd/server
```

## Halaman Chat

Menu **Chat** di dashboard menampilkan percakapan WhatsApp ala WhatsApp Web: daftar chat di kiri, isi percakapan di tengah, panel leads (status, label, catatan, follow up) di kanan.

- **Nomor yang tampil:** hanya nomor yang webhook sistem ini terpasang (status `on` di halaman Nomor WhatsApp). Sesi lain di server WAHA yang sama, misalnya milik bisnis lain, tidak tampil dan dijawab 403 kalau diminta langsung lewat API. Daftar nomor disimpan 30 detik dan langsung diperbarui saat webhook dipasang atau dilepas.
- **Filter:** semua nomor atau per nomor; tab Semua, Belum dibalas (pesan terakhir dari kontak), Leads, Bukan leads; cari nama, label, atau nomor (boleh `08…`).
- **Isi chat** dibaca langsung dari WAHA (100 pesan terakhir) dan hanya membaca: status leads tidak berubah karena membuka chat. Grup, saluran, dan status tidak ditampilkan. Kontak `@lid` dicocokkan ke leads lewat nomor yang ditanyakan ke WAHA.
- **Kirim:** Enter mengirim, Shift+Enter baris baru. Memakai alur kirim yang sama dengan panel leads (`/api/messages/prepare` + `confirm`): kontak yang sudah pernah membalas langsung terkirim; kontak baru minta konfirmasi dulu karena memicu jeda nomor (`COLD_SEND_INTERVAL`).
- **Pembaruan:** daftar chat tiap 30 detik, chat yang dibuka tiap 10 detik, berhenti saat tab tidak terlihat.

Pembagian komponen tata letaknya mengikuti [yuvraj24/WhatsApp-Clone](https://github.com/yuvraj24/WhatsApp-Clone) (MIT, © 2020 Yuvraj Pandey), ditulis ulang dari nol dengan React 19 + Tailwind; kode repo itu tidak disalin, begitu juga gambar dan merek WhatsApp.

## Aplikasi desktop

Ada di folder `desktop/`, lihat [desktop/README.md](desktop/README.md).
