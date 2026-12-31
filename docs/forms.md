# Formulir dan pengaturan umum

Satu instalasi memakai satu brand, dan bisa punya banyak formulir untuk produk atau campaign apa saja. Cerita pemakaiannya ada di [user-stories.md](user-stories.md), parameter dan contoh hasil tools MCP di [forms-mcp.md](forms-mcp.md).

## Letak kode

| Bagian | Isi |
| --- | --- |
| `internal/forms` | Definisi formulir, validasi jawaban, logika, workflow, template. Tidak menyentuh database |
| `internal/store/{forms,form_responses,form_stats}.go` | Tabel dan kueri |
| `internal/app/{branding,forms,form_public,form_worker,form_export}.go` | Aturan bisnis: terbit, kirim jawaban, antrean workflow dan AI, ekspor |
| `internal/publicweb` | Halaman publik: HTML, CSS, dan JavaScript tanpa library |
| `internal/httpapi/{branding,forms,publicform}.go` | Endpoint |
| `internal/mcptools/forms.go` | Tools MCP |
| `desktop/frontend/src/pages/{forms,settings}.tsx`, `src/components/forms` | Dashboard |

## Cara kerja

- **Draft dan versi.** Mengubah pertanyaan hanya mengubah draft. **Terbitkan** menyimpan draft sebagai versi baru yang tidak bisa diubah. Tiap jawaban menunjuk ke versi yang diisi, jadi jawaban lama tetap terbaca walau pertanyaannya diganti. Mengembalikan versi lama mengisi draft; yang tayang baru berubah setelah diterbitkan.
- **Yang langsung berlaku tanpa terbit:** alamat, pengaturan penerimaan jawaban, dan workflow. Tampilan (kemajuan, nomor bagian, pesan selesai) ikut versi.
- **Logika** dihitung di browser dan dihitung ulang di server. Jawaban untuk pertanyaan yang tersembunyi dibuang.
- **Formulir baru hanya menyimpan jawaban.** Leads, tag, webhook, dan lainnya baru jalan kalau diatur di tab Workflow. Workflow tidak punya tindakan yang mengirim WhatsApp.
- **Hubungan ke leads.** Jawaban dari link personal terhubung ke leads-nya. Jawaban dari link umum tidak terhubung, kecuali workflow memakai Hubungkan ke leads atau Buat leads. Formulir anonim tidak pernah dihubungkan.
- **Data leads tidak ditimpa.** Data kosong boleh diisi lewat Perbarui data leads. Data yang berbeda menjadi usulan yang harus disetujui di halaman jawaban. Nomor baru yang disetujui disimpan sebagai nomor lain; nomor utama tetap.
- **Menghapus formulir** menyembunyikannya, datanya tetap di database. Menghapus satu jawaban, dan masa simpan jawaban, menghapus permanen.

### Workflow

Pemicu: jawaban masuk, jawaban diubah, jawaban cocok dengan syarat, atau jawaban ditinjau. Tindakan: hubungkan atau buat leads, perbarui data, tambah atau hapus tag, ubah status, serahkan ke CS, tandai perlu perhatian, minta CS mengambil alih, jeda auto balas, analisis AI, dan webhook.

Jawaban disimpan dulu, lalu tindakan diantrekan. Tiap tindakan punya kunci unik, jadi tidak jalan dua kali walau server mulai ulang. Yang gagal dicoba sampai 5 kali (jeda 1 menit, 5 menit, 30 menit, 2 jam), lalu bisa diulang dari dashboard.

Webhook hanya ke alamat `https` publik. Header `X-Form-Signature: sha256=<HMAC-SHA256 isi>` memakai rahasia di tab Workflow, dan `Idempotency-Key` sama untuk pengulangan yang sama.

### Analisis AI

Memakai penyedia dan model AI utama yang sudah dipilih. Bawaannya mati per formulir; bisa juga dijalankan manual per jawaban. Isian nomor, email, alamat, dan file tidak dikirim ke AI. Hasilnya memisahkan fakta dari rekomendasi, dan tidak mengubah leads.

## Keamanan

- Halaman publik hanya memuat pertanyaan dan brand. Pengaturan internal, workflow, dan data CRM tidak ikut terkirim.
- Token link personal acak, disimpan sebagai hash (dan versi terenkripsi supaya link-nya bisa disalin lagi). Bisa kedaluwarsa dan dimatikan. Data leads tampil tersamar.
- Mengirim link lewat WhatsApp memakai jalur `send_message` yang sudah ada: pratinjau, konfirmasi, jeda kontak baru, dan kontak STOP ditolak.
- Mengisi formulir tidak dianggap setuju menerima promosi, dan tidak membatalkan STOP.
- Kiriman ganda dikenali dari kunci kiriman. Batas per IP per menit: 240 buka, 30 kirim, 20 unggah. Ada jebakan robot tanpa CAPTCHA.
- File pengisi: JPG, PNG, PDF; jenisnya diperiksa dari isi, disimpan di luar folder publik, dan hanya bisa diunduh admin. File yang tidak jadi dikirim dibuang setelah 24 jam. Unggahan ditolak sementara kalau yang belum dikirim mencapai 300 file per formulir atau 1 GB untuk semua formulir, atau sisa disk kurang dari 512 MB, supaya database tidak kehabisan ruang.
- Gambar brand: JPG atau PNG sampai 2 MB. SVG ditolak.
- Ekspor CSV dan Excel menetralkan isian yang diawali `=`, `+`, `-`, atau `@`.

## Endpoint

Semua `/api/...` memakai login admin.

| Endpoint | Guna |
| --- | --- |
| `GET`, `PUT /api/branding`; `POST /api/branding/preview` | Baca, simpan, dan cek perubahan pengaturan umum |
| `POST /api/branding/assets`; `DELETE /api/branding/assets/{id}` | Unggah dan hapus gambar brand |
| `GET`, `POST /api/forms`; `GET`, `PUT`, `DELETE /api/forms/{id}` | Daftar, buat, baca, simpan, hapus. `PUT` memakai `rev`; kalau sudah diubah orang lain, ditolak |
| `GET /api/forms/meta`, `/attention`, `/analytics`, `/webhook-secret` | Jenis isian dan template, jumlah perlu perhatian, analitik semua formulir, rahasia webhook |
| `POST /api/forms/{id}/publish`, `/close`, `/reopen`, `/archive`, `/unarchive`, `/duplicate`, `/preview`, `/restore`, `/test-workflow` | Tindakan pada formulir |
| `GET /api/forms/{id}/versions`, `/analytics`, `/export`, `/runs`; `POST /api/form-runs/{id}/retry` | Riwayat, analitik, ekspor (`format=csv` atau `xlsx`), catatan workflow |
| `GET`, `POST /api/forms/{id}/links`; `POST /api/form-links/{id}/revoke`, `/prepare`; `POST /api/form-links/confirm` | Link personal; `prepare` lalu `confirm` untuk mengirim |
| `GET /api/form-responses`; `GET`, `PATCH`, `DELETE /api/form-responses/{id}` | Jawaban dan tinjauannya |
| `POST /api/form-responses/{id}/analyze`; `GET /api/form-responses/{id}/files/{file}` | Analisis AI dan unduh file |
| `GET /api/leads/{id}/forms` | Bagian Formulir di panel leads |

Tanpa login: `GET` dan `POST /f/{slug}` dan `/f/{slug}/{token}` (beserta `/upload` dan `/seen`), `/f/preview/{token}`, `/f/assets/{name}`, `/brand.json`, `/brand/asset/{id}`, `/kebijakan-privasi`, `/ketentuan`.

## Database

Semua tabel baru, dibuat otomatis saat server menyala (`CREATE TABLE IF NOT EXISTS`). Tabel dan kolom lama tidak diubah.

| Tabel | Isi |
| --- | --- |
| `forms` | Draft, pengaturan, workflow (JSON), status, `rev`, versi yang tayang |
| `form_slugs` | Semua alamat yang pernah dipakai, supaya link lama tetap terbuka |
| `form_versions` | Isi tiap versi terbit |
| `form_links` | Link personal: hash token, masa berlaku, kapan dikirim, dibuka, diisi |
| `form_responses`, `form_answers`, `form_files` | Jawaban, satu baris per pertanyaan, dan file |
| `form_workflow_runs` | Antrean dan catatan tindakan; `run_key` unik |
| `form_events`, `form_views` | Riwayat, dan hitungan kunjungan per hari |
| `form_ai_analyses` | Status dan hasil analisis AI |
| `lead_tags`, `lead_fields` | Tag dan data tambahan leads |
| `brand_assets` | Keterangan gambar brand; pengaturannya di tabel `settings` |

File ada di folder data yang sama dengan database (`media/forms` dan `media/brand`): `/opt/waha-leads/data` di pemasangan systemd, volume `app-data` di Docker.

## Pasang

Tidak ada variabel lingkungan baru dan tidak ada langkah migrasi.

1. Cadangkan folder data (database dan `media`).
2. Merge ke `main`. GitHub Actions menguji, membangun binary, lalu memasangnya; kalau pemeriksaan kesehatan gagal, binary sebelumnya dipasang lagi. Pemasangan Docker: jalankan ulang `deploy/install.sh`.
3. Buka **Pengaturan umum**, isi nama dan logo. Selama kosong, tampilan memakai nama bawaan. Isi alamat publik hanya kalau formulir memakai domain lain; domain itu harus sudah mengarah ke aplikasi ini.
4. Buat satu formulir percobaan, terbitkan, isi sendiri, lalu tutup.

Nama brand di petunjuk MCP dan ChatGPT dibaca saat server menyala, jadi perubahannya terlihat di sana setelah mulai ulang.

## Kembali ke versi lama

Di server, pasang lagi binary sebelumnya (disimpan tiap deploy sebagai `server.prev`):

```bash
cd /opt/waha-leads && cp -f server.prev server.new && mv -f server.new server && sudo systemctl restart waha-leads
```

Lalu revert merge-nya di GitHub supaya deploy berikutnya tidak memasangnya lagi. Database tidak perlu dikembalikan: versi lama mengabaikan tabel baru, dan isinya tetap ada kalau fitur ini dipasang lagi. Selama versi lama berjalan, semua link `/f/...` tidak bisa dibuka.

## Batas yang diketahui

- Bahasa di Pengaturan umum hanya memberi tahu browser bahasa halamannya; teks tetap Indonesia. Zona waktu dipakai di ekspor.
- Di aplikasi desktop, pratinjau dibuka di browser.
- Workflow atau logika yang belum lengkap belum tersimpan; alasannya tampil di samping judul.
- Belum ada: formulir tertanam di situs lain, domain sendiri per formulir, integrasi langsung ke layanan luar selain webhook, laporan lanjutan, template analisis AI yang bisa dipakai ulang.
