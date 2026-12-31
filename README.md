# waha-leads

Backend Go untuk mengelola leads WhatsApp Contoh Usaha lewat [WAHA](https://waha.devlike.pro), dengan MCP supaya Claude bisa membaca chat, mencari yang belum dibalas, dan membantu follow up.

```
WhatsApp ──► WAHA (beberapa server, beberapa nomor) ──webhook──► waha-leads (Go + SQLite)
                                                                   │
                                     Claude ◄── MCP ───────────────┤
                         Aplikasi desktop admin ◄── API admin ─────┘
```

## Tools MCP

| Endpoint | Token | Tools |
| --- | --- | --- |
| `/mcp` | `MCP_TOKEN` | 51 tools harian |
| `/mcp/admin` | `MCP_ADMIN_TOKEN` atau token login admin | 51 tools harian + 50 tools admin |
| `/mcp/chatgpt` | Login OAuth dengan akun admin | 99 tools: harian, kelola nomor, AI, template, hapus leads, dan formulir |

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
10. `update_lead`: ubah nama, label, status, catatan, jadwal follow up, dan nomor WA pemegang
11. `list_leads`: daftar leads dengan filter status, kata kunci, dan nomor WA, plus jumlah leads per nomor

Admin: `create_session` (buat nomor baru + QR), `get_qr`, `start_session`, `restart_session`, `set_chat_store`, `set_webhook`, `stop_session`, dan `delete_session`. `set_chat_store`, `set_webhook`, dan `stop_session` wajib `confirm=true`; `delete_session` dua langkah seperti `send_message`: panggilan pertama hanya pratinjau + `confirm_code` (10 menit, sekali pakai, hanya untuk sesi itu). Sesi yang QR-nya tidak sempat di-scan berstatus `FAILED` dan dipulihkan dengan `restart_session`. Di ChatGPT, `get_qr` bernama `get_session_qr`; `set_webhook` dan `stop_session` tidak ada.

Juga `list_templates`, `render_template`, `autosend_status`, `stats`, `check_numbers`, `list_files`, `upload_file`, `recap`, dan `recap_history` (dijelaskan di bawah).

**AI di MCP.** Semua endpoint: `list_ai_providers`, `check_ai_health` (mengetes tiap penyedia dengan modelnya), `list_ai_models`, `list_personas`, dan `followup_status`. Hanya di ChatGPT dan admin: `select_ai` (pilih penyedia dan model; dites dulu, dan tidak berubah kalau gagal) dan `save_persona` (mengganti persona lama perlu `confirm=true`). API key hanya diisi dari dashboard.

**Auto balas di MCP.** Semua endpoint: `auto_reply_status` dan `auto_reply_history`. Hanya di ChatGPT dan admin: `configure_auto_reply`, `toggle_auto_reply`, `test_auto_reply` (simulasi, tidak mengirim), dan `pause_auto_reply`. Perubahan yang membuat pesan terkirim tanpa ditinjau memakai dua langkah: panggilan pertama hanya menampilkan akibatnya dan `confirm_code` (10 menit, sekali pakai, hanya untuk perubahan itu). Mematikan, menjeda, dan kembali ke draft langsung berlaku. Di nomor yang sudah otomatis, mengganti persona, memperluas audience, dan memperpanjang jam aktif juga perlu persetujuan.

**Mencoba dan memperbaiki auto balas di MCP.** `configure_auto_reply` punya `test_mode` dan `test_phones` (juga di dashboard, bagian Mode testing): hanya nomor itu yang dibalas, walau bukan leads; STOP, jeda, dan semua batas tetap berlaku. `reset_test_context` membuat AI menganggap percakapan dengan satu nomor testing baru dimulai, tanpa menghapus riwayat, STOP, atau hitungan batas. `retry_auto_reply` mencoba lagi balasan yang gagal: panggilan pertama menunjukkan teks barunya, panggilan kedua dengan `confirm_code` mengirim teks itu persis, sekali. Dengan `lead_id` sebagai ganti `reply_id`, AI menjawab semua pesan leads itu yang belum dijawab. `auto_reply_history` menampilkan tahapan tiap balasan (`trace`).

**Monitoring AI di MCP.** Semua endpoint, hanya baca: `system_status` (semua komponen sekaligus beserta masalah dan cara memperbaikinya), `webhook_status` (webhook dan pesan pelanggan terakhir per nomor), `queue_status` (isi antrean dan alasan tidak terkirim), `ai_usage_stats` (token, biaya, latency, error), dan `get_lead_ai_status` (kenapa AI tidak membalas satu orang). Tiap komponen punya `state`: `disabled`, `paused`, `error`, `enabled` (menyala tapi sedang tidak bekerja), `running` (berjalan, belum terbukti berhasil), atau `healthy`. API key, URL webhook, dan rahasia lain tidak pernah ditampilkan.

**Persona yang sedang dipakai.** `save_persona` untuk persona yang dipakai mode kirim otomatis (auto balas atau auto follow up) juga butuh `confirm_code`, karena isi barunya langsung terkirim ke pelanggan.

**Auto follow up di MCP.** Hanya di ChatGPT dan admin: `configure_followup`, `toggle_followup`, dan `test_followup` (simulasi, tidak mengirim). Selama mode otomatis menyala, tiap perubahan memakai `confirm_code` seperti auto balas, kecuali mematikan; begitu juga menyalakan saat masih ada draft yang sudah disetujui. `dry_run=true` di tool pengaturan auto balas dan auto follow up menampilkan sebelum dan sesudahnya tanpa mengubah apa pun. Menyetujui draft tetap di dashboard.

**Intelijen leads di MCP.** Semua endpoint: `list_hot_leads` (skor dan alasannya, intent, saran), `get_lead_insight`, dan `ai_usage`. Hanya di ChatGPT dan admin: `analyze_lead`, `save_lead_memory`, dan `resolve_handover`. Hanya di admin: `audit_log`.

**Automation di MCP hanya-baca.** Lewat MCP hanya bisa melihat: `list_templates`, `render_template`, `autosend_status` (nomor pengirim, jeda, jam aktif, antrian, log), `stats` (ringkasan monitoring harian), dan `list_leads ada_pesan=true` (leads yang sudah dipasangi pesan). Memasang pesan ke leads dan menyalakan/mematikan rotator hanya dari dashboard. Pengecualian: `save_template` (hanya di ChatGPT dan admin) membuat template, atau menggantinya dengan `confirm=true` setelah isi lamanya ditampilkan; tidak mengirim apa pun. `update_lead` tidak menerima `draft`, dan kolom `pesan`/`template` di `import_leads` lewat MCP diabaikan.

**Formulir dan pengaturan umum di MCP.** 16 tools membaca di semua endpoint, 25 tools mengubah hanya di ChatGPT dan admin. Mengubah brand, menerbitkan formulir, mengatur workflow, dan mengirim link memakai dua langkah. Daftar, parameter, dan contoh hasilnya di [docs/forms-mcp.md](docs/forms-mcp.md).

**Connector claude.ai.** Connector claude.ai (Settings → Connectors) tidak bisa mengirim header `Authorization`, jadi tersedia URL dengan token di path: `/mcp/k/<MCP_TOKEN>` dan `/mcp/admin/k/<MCP_ADMIN_TOKEN>` (token salah = 404). URL lengkapnya ada di halaman Akses MCP. Perlakukan URL ini seperti password.

**Connector ChatGPT.** Menyala secara bawaan begitu backend berjalan dengan `PUBLIC_URL` berupa `https`; `CHATGPT_ENABLED=false` di `.env` (lalu buat ulang container) mematikannya. Cara menyambungkan:

1. Di ChatGPT buka Settings → Apps & Connectors, nyalakan Developer mode di bagian Advanced settings.
2. Pilih Create, isi URL `https://<DOMAIN>/mcp/chatgpt`, autentikasi **OAuth**.
3. Halaman login waha-leads terbuka. Masuk dengan username dan password admin dashboard, periksa izinnya, lalu klik **Izinkan**.

Yang terbuka: tools harian, tools AI, template, hapus leads, dan formulir, ditambah `create_session`, `get_session_qr`, `start_session`, `restart_session`, `set_chat_store`, dan `delete_session`. `set_chat_store` menyalakan atau mematikan penyimpanan chat (NOWEB store) dan full sync. `get_session_qr` menampilkan QR sebagai widget yang memperbarui diri (MCP Apps), dengan bantuan `get_session_status` yang khusus widget. Setelah tools berubah, muat ulang plugin di chatgpt.com/plugins. Semua sambungan putus bila username atau password admin diganti. Reverse proxy harus meneruskan `/.well-known/oauth-*` dan mengirim `X-Forwarded-For`. Tanpa `PUBLIC_URL` https, path connector dijawab 503 dan layanan lain tetap jalan. Rancangan, keamanan, dan semua pengaturan: [docs/chatgpt-connector.md](docs/chatgpt-connector.md).

**Link ruang chat per leads.** `https://<DOMAIN>/dashboard/#chat/<id leads>` langsung membuka chat leads itu lewat nomor yang memegangnya (login dulu kalau belum). Tombol **Salin link** ada di kepala ruang chat. MCP memberikannya sebagai `chat_link` (`get_lead`, `recap`) atau `chat_link_pola` (`list_leads`, `list_followups`), diambil dari `PUBLIC_URL`. Ruang chat juga menampilkan balasan yang tercatat lewat ID `@lid`.

**Balasan cepat.** Ketik `/` di awal kotak ketik halaman Chat untuk memilih kalimat tersimpan (saring dengan mengetik shortcut-nya, ↑↓ lalu Enter/Tab atau klik; Esc menutup). Memilih hanya mengisi kotak ketik, tidak pernah mengirim. `{nama}`, `{kategori}`, `{alamat}`, `{nomor}` diisi dari leads yang sedang dibuka; yang kosong dihapus. Tambah/ubah/hapus lewat tombol **Tambah** / **Kelola** di daftar itu (terpisah dari template auto kirim; API: `/api/quick-replies`, khusus admin).

**`list_leads` ringkas.** Default berisi kolom ringkas (id, nama, nomor, label, status, wa_check, pemegang, ada_pesan, follow_up), 100 baris per halaman (maks 500) dengan `total` dan `next_offset`; `detail=true` untuk semua kolom (maks 100). Setelah tools berubah (rilis baru), klien MCP perlu menyambung ulang supaya daftar tools-nya diperbarui.

**Label & pesan per leads dari CSV.** Impor CSV dari dashboard mengenali kolom `nama`, `nomor` (wajib), `label` (atau `kategori`: orang tua, siswa, ...), `alamat`, `sumber`, `pesan` (teks pesan auto kirim, boleh `{nama}` dst.), dan `template` (nama template tersimpan, dipakai kalau `pesan` kosong). Pesan disimpan di baris leads yang sama dan itulah yang dikirim rotator. Nomor yang sudah ada tidak ditimpa; hanya label dan pesan yang masih kosong yang diisi. Label bisa diubah di panel leads, difilter di tabel (`GET /api/leads?label=`, `"-"` = belum berlabel), dihitung per label (`GET /api/leads/labels`), dan dipakai untuk isi pesan massal. MCP: `list_leads` (`label`, `per_label`, `ada_pesan`), `update_lead` (`label`), `import_leads` (tanpa kolom `pesan`/`template`).

**Template, auto kirim (rotator), cek nomor.**
- *Template pesan* (menu Template pesan, MCP: `list_templates`/`render_template`, dan `save_template` di ChatGPT dan admin): isian `{nama}`, `{kategori}`, `{alamat}`, `{nomor}` diisi dari data leads; isian kosong dihapus rapi.
- *Pesan auto kirim per leads*: hanya calon leads (status `belum_dichat`, belum pernah dikirimi). Diisi per leads di panel leads, massal di menu Auto kirim, atau kolom CSV saat impor dari dashboard. Tabel leads bisa disaring ke yang **belum punya pesan** (dropdown "Semua pesan / Sudah ada pesan / Belum ada pesan", juga `GET /api/leads?has_draft=true|false` dan MCP `list_leads` dengan `ada_pesan`), supaya kelihatan mana yang masih perlu dipasangi template.
- *Tindakan massal dari tabel leads*: centang baris di tabel Leads (ada "pilih semua" di kepala kolom, mengikuti filter yang sedang aktif), lalu pilih tindakan di bilah yang muncul. **Isi pesan dari template** menampilkan contoh hasil untuk leads pertama dan berapa yang akan dilewati; hanya calon leads yang terisi. **Pindahkan ke nomor** menetapkan nomor pemegang untuk banyak leads sekaligus, atau melepaskannya supaya rotator bebas memilih (`POST /api/leads/assign` dengan `lead_ids` dan `server`/`session`; keduanya kosong = lepas). Leads yang sudah ada percakapannya tidak ikut dipindah, karena di situ nomor pemegang adalah catatan siapa yang benar-benar mengirim, bukan pilihan.
- *Isi pesan massal* (kartu "Isi pesan ke calon leads" di menu Auto kirim): pilih template, lalu saring calon leads per nomor pemegang, kategori (label), dan status cek nomor WA (valid / tidak valid / belum dicek), dengan pilihan jangan menimpa leads yang sudah punya pesan. Jumlah yang cocok ditampilkan sebelum diisi. Bisa langsung **Isi pesan ke semua**, atau **Pilih sendiri…** untuk meninjau daftarnya dan mencentang satu per satu (ada "Pilih semua"). Daftar calon: `GET /api/leads/candidates?server=&session=&label=&wa_check=&only_empty=`; pengisiannya `POST /api/leads/drafts` dengan filter yang sama plus `lead_ids` opsional untuk membatasi ke yang dipilih.
- *Rotator* (diatur di menu Auto kirim; MCP `autosend_status` hanya baca): default **mati**. Saat menyala, tiap menit server mengecek; setiap nomor terpilih paling cepat satu pesan per jeda, hanya di jam aktif WIB, giliran nomor pertama bergeser tiap putaran. Jedanya **rentang**, bukan satu angka: `interval_minutes` (minimal 60, tidak pernah lebih cepat dari `cold_send_interval` di config.yaml) sampai `interval_max_minutes` (default 90; isi 0 atau sama dengan min untuk jeda tetap). Tiap kiriman memakai jeda acak di rentang itu, karena jarak yang presisi 60 menit terus-menerus adalah pola yang mudah dikenali sebagai bot. Angka acaknya diturunkan dari nomor + waktu kirim terakhir, bukan diundi tiap pengecekan, supaya jadwal "boleh kirim lagi" di dashboard tidak berubah-ubah tiap menit dan jeda yang benar-benar terpakai tidak bias ke batas bawah.

  **Per nomor.** Jeda dan jam aktif di atas adalah *pengaturan umum*. Tiap nomor boleh menimpanya sendiri lewat tabel "Pengaturan per nomor": nomor 1 bisa tiap 60–90 menit jam 08–20, nomor 2 tiap 120–180 menit jam 10–22. Kolom yang dikosongkan ikut pengaturan umum, jadi konfigurasi lama yang hanya berisi server & sesi tetap terbaca apa adanya tanpa migrasi. Tombol **Salin ke lainnya** menyalin jeda dan jam sebuah nomor ke semua nomor terpilih lainnya. Jam aktif dicek per nomor saat mengirim, dan lampu "Berjalan" di header menyala kalau ada satu saja nomor yang sedang di jam aktifnya. Aturan validasinya sama di kedua tempat: minimal 60 menit, maks tidak boleh lebih kecil dari min, maks paling lama 1440 menit, dan jam mulai harus lebih kecil dari jam selesai. Perkiraan pesan per hari dijumlahkan per nomor, bukan dikali jumlah nomor. Leads diambil berurutan; yang sudah dipegang nomor lain tidak diambil. Setelah terkirim: status `sudah_dichat`, dipegang nomor pengirim, dicatat di catatan. Nomor tidak terdaftar di WA ditandai dan dilewati; masalah di nomor pengirim (sesi mati, jaringan) membuat nomor itu menunggu putaran berikutnya. Kalau WAHA tidak menjawab saat mengirim (pesan mungkin sudah sampai), leads itu ditahan dan tidak dikirimi ulang otomatis: cek chatnya, lalu simpan ulang pesannya kalau memang belum terkirim.
- *Cek nomor WhatsApp* (menu Auto kirim, panel leads, MCP `check_numbers`): maks 30 nomor per cek, dijeda ±0,7 detik per nomor; hasil disimpan di leads (`wa_check`: ok/invalid). Kolom **Status WA** di tabel leads (Valid / Tidak valid / Belum dicek) bisa difilter, juga lewat `GET /api/leads?wa_check=ok|invalid|none` dan MCP `list_leads` (`wa_check`).

**Webhook per nomor.** Nomor yang dibuat dari sistem langsung dipasangi webhook. Untuk nomor yang sudah ada di WAHA, pasang dari dashboard (Nomor WhatsApp → kolom Webhook leads → Pasang) atau `set_webhook`, memakai API key WAHA yang tersimpan. Sistem hanya menambah/melepas webhook miliknya; webhook aplikasi lain dan config lain di sesi itu dibiarkan. Statusnya: terpasang, belum, atau perlu diperbarui (alamat/rahasia lama). WAHA me-restart sesi saat config berubah. Server WAHA bisa dipakai bersama aplikasi lain, jadi pasang hanya di nomor untuk leads.

**Penyimpanan chat (NOWEB store) dan full sync.** Tanpa store, engine NOWEB tidak menyimpan chat dan halaman Chat kosong. Nomor yang dibuat dari sistem (dashboard maupun MCP) langsung memakai store dan full sync; `WAHA_NOWEB_FULL_SYNC=false` di `.env` membuat nomor baru tanpa full sync. Untuk nomor yang sudah ada, buka **Server WAHA** → kolom Penyimpanan chat → **Aktifkan** atau **Aktifkan full sync**; config lain di sesi itu dibiarkan dan WAHA me-restart sesinya. WAHA menarik riwayat saat QR di-scan, jadi untuk nomor yang sudah tersambung riwayat lama mungkin baru muncul setelah logout lalu scan QR ulang. Full sync memakai disk lebih banyak.

**Beberapa nomor WA.** Tiap leads mencatat nomor WA kita yang memegangnya (`wa_server`/`wa_session`): otomatis nomor yang terakhir chat dengannya (masuk maupun keluar), atau diatur manual dari dashboard / `update_lead` untuk membagi leads. Daftar leads dan follow up bisa difilter per nomor.

Status leads: `belum_dichat`, `sudah_dichat`, `membalas`, `minat`, `tidak_minat`, `deal` (tampil sebagai **Closing** di dashboard). Webhook otomatis menaikkan status jadi `sudah_dichat` saat kamu mengirim, dan `membalas` saat leads membalas. Nomor asing yang mengirim pesan otomatis jadi leads baru dengan sumber `whatsapp_masuk`.

## Kirim file

Di dashboard, halaman Chat: tombol lampiran, tarik-lepas, atau tempel. JPG, PNG, atau PDF, maksimal 16 MB, satu file per pesan. Ada pratinjau sebelum terkirim, dan jeda kontak baru berlaku sama seperti teks. File yang terkirim disimpan di `media/` di sebelah database (ikut dibackup bersama folder `data/`) dan tidak dihapus otomatis. Auto kirim belum bisa mengirim file.

**Media di chat.** Gambar dan stiker tampil langsung dan bisa diperbesar; video dan pesan suara diputar saat diklik; dokumen diunduh. Isinya diambil WAHA dari WhatsApp saat dibuka dan tidak disimpan di sistem ini, jadi media lama yang sudah dihapus WhatsApp hanya bisa dilihat di HP. Maksimal 100 MB. API: `GET /api/inbox/media?server=&session=&chat=&id=`.

**Salin chat untuk AI.** Ikon papan klip di kepala ruang chat menyalin isi chat sebagai Markdown, siap ditempel ke ChatGPT atau Claude: sampai 100 pesan terakhir, dengan ID leads, status, label, dan catatan. Nomor HP kontak tidak disertakan, tetapi nomor yang ditulis di dalam pesan atau catatan tetap ada. Lampiran hanya disebut jenisnya.

**Hapus chat dan leads.** Ikon tempat sampah di kepala ruang chat menghapus chat dari dashboard: riwayat tercatatnya dihapus dan chat muncul lagi hanya kalau ada pesan baru. Chat di WhatsApp tidak dihapus, karena engine NOWEB di WAHA tidak mendukungnya, jadi MCP `list_chats`/`read_chat` masih bisa membacanya. Leads dihapus dari panel leads, atau massal dengan mencentang tabel Leads; catatan dan riwayat chat tercatatnya ikut terhapus permanen. Kontak yang pernah membalas STOP tetap diingat: kalau nomornya diimpor lagi, ia tidak masuk antrian auto kirim. API: `DELETE /api/inbox/chats?server=&session=&chat=` dan `POST /api/leads/delete` `{"lead_ids"}`.

**Hapus leads sesuai filter.** Di halaman Leads, atur filternya (misalnya *Belum dichat* dan *WA tidak valid*), lalu tekan **Hapus sesuai filter**. Lewat MCP admin dan ChatGPT: `delete_leads` dengan `lead_ids`, `status`, `wa_check`, `label`, atau nomor pemegang. Keduanya menunjukkan jumlah dan ID-nya dulu; yang dihapus hanya ID di pratinjau itu, setelah disetujui dengan `confirm_code` (10 menit, sekali pakai). Selalu dilindungi: nomor valid, leads yang punya percakapan, dan kontak STOP. Nomor yang belum dicek hanya ikut kalau filternya *WA belum dicek* (`wa_check=none`). Paling banyak 1.000 per sekali hapus, dan jumlah serta ID-nya tercatat di audit log.

**File siap kirim.** Menu *File siap kirim* menyimpan file yang sering dipakai (brosur, price list). Pilih dari Chat lewat tombol *File tersimpan*, atau lewat MCP: `list_files`, lalu `send_message` dengan `file_id` (`text` jadi caption), pratinjau dulu dan kirim dengan `confirm_code`. Lewat MCP juga bisa menambah file dengan `upload_file` (`label`, lalu `url` atau `data_base64`): server mengunduh dari link `https` publik, termasuk link Google Drive yang aksesnya "siapa saja yang memiliki link". Alamat internal ditolak. `upload_file` juga menerima `data_base64` (base64 polos atau data URI, misalnya keluaran perintah `base64 gambar.png`) sebagai pengganti `url`; file yang rusak atau terpotong ditolak. Base64 diketik ke dalam pemanggilan tool oleh klien MCP, jadi praktis untuk skrip atau otomasi dan file kecil; gambar yang hanya dilampirkan di chat Claude tidak otomatis menjadi base64. Menghapus file hanya dari dashboard.

## Kontak STOP

- **Jelas minta berhenti** (seluruh pesannya, misalnya `STOP`, `stop ya kak`, `jangan hubungi saya lagi`, `hapus nomor saya`): nomornya tidak dikirimi auto kirim, auto follow up, atau auto balas lagi, juga setelah chat atau leads-nya dihapus.
- **Belum pasti** (kata-katanya mirip, tapi ada isi lain, misalnya `gak usah kirim brosur lagi, saya mau daftar`): kiriman otomatis ditahan dan kontaknya masuk **Perlu diputuskan** di menu *Kontak STOP*. Kalau auto balas menyala, pesannya juga masuk *Perlu dijawab CS*. Leads-nya tetap ikut rekap.
- **Batalkan** dari menu itu atau dari panel leads. Pesan lama tidak dihitung lagi; STOP yang baru tetap berlaku. Tercatat di audit log.
- Saat pertama kali dibuka, nomor yang diblokir versi lama dinilai ulang dari pesannya. Yang belum pasti pindah ke *Perlu diputuskan*, bukan langsung dibuka.

API (admin): `GET /api/opt-outs`, `POST /api/opt-outs/{phone}/allow` dan `/confirm`.

## Intelijen leads

AI membaca maksud balasan leads, dan sistem menghitung skor 0-100 beserta alasannya. **Bawaannya mati**; nyalakan di menu *Intelijen leads*, atau analisis satu leads dari panelnya. Rancangan, daftar intent, poin skor, dan tahap berikutnya: [docs/ai-sales-engine.md](docs/ai-sales-engine.md).

- Skor dihitung dengan aturan tetap; AI hanya membaca maksudnya. Jumlah poin alasan selalu sama dengan skornya.
- Analisis tidak mengirim pesan dan tidak mengubah status leads. Satu-satunya tindakan otomatis: kontak yang jelas minta tidak dihubungi lagi dicatat STOP sampai dibatalkan di menu *Kontak STOP*. Kalau AI tidak yakin, leads itu masuk daftar **Perlu ditangani**.
- Ingatan tentang kontak (ringkasan dan fakta) diperbarui tiap analisis, bisa diedit, dan dipakai saat menulis follow up.
- Orang yang chat duluan tanpa pernah diimpor dilewati, karena bisa jadi chat pribadi.
- Menu *Biaya AI & audit*: token, biaya, waktu, dan error tiap model, serta siapa mengubah apa. Biaya baru terhitung setelah harga token diisi di *Penyedia AI*. Catatan disimpan satu tahun; isi pesan dan API key tidak dicatat.

## Auto balas dengan AI

AI menjawab pesan pelanggan yang baru masuk lewat webhook, terpisah dari auto follow up. **Bawaannya mati**, secara umum dan per nomor.

1. Siapkan *Penyedia AI* dan *Persona*. Tulis harga, jadwal, dan alamat di kolom fakta: hanya itu yang boleh disebut AI.
2. Di menu *Auto balas*, tekan **Atur** di nomornya: pilih persona, mode, siapa yang dibalas, jeda, dan jam aktif. Tiap nomor punya pengaturannya sendiri.
3. Nyalakan nomornya, lalu nyalakan auto balas.

**Siapa yang memegang.** Halaman Chat (daftar dan kepala ruang chat) dan Leads (kolom *Dipegang* dan panel) menunjukkan **AI**, **CS**, atau **Perlu CS** (AI meminta CS menjawab pesan terakhirnya). Pilih AI atau CS untuk memindahkannya; di Leads bisa banyak sekaligus lewat **Serahkan ke AI** dan **Pegang CS**. CS memegang sampai diserahkan lagi, dan AI mulai menjawab dari pesan pelanggan berikutnya. Kalau auto balas mati, kontaknya STOP, atau bukan yang dibalas nomor itu, pemegangnya selalu CS.

| Pengaturan | Bawaan | Arti |
| --- | --- | --- |
| Mode | Tinjau dulu | *Kirim otomatis* harus disetujui di dialog (HTTP: `confirm_auto: true`, tanpa itu dijawab 409) |
| Yang dibalas | Hanya leads | Leads impor, atau berstatus Minat/Closing. *Semua orang* ikut mengirim chat pribadi di nomor itu ke penyedia AI |
| Jeda / paling lama menunggu | 20 / 90 detik | Pesan beruntun digabung jadi satu balasan; tiap pesan mengulang jeda sampai batas tunggunya |
| Jam aktif | Sepanjang hari | Di luar jam ini pesannya masuk daftar *Perlu dijawab CS* |
| Diam setelah CS membalas | 12 jam | Berlaku untuk pesan yang ditulis orang dari HP, dashboard, atau MCP. Isi template tersimpan, auto kirim, dan auto follow up tidak dihitung, jadi leads yang membalasnya tetap dijawab. Kalau pengirimnya tidak diketahui, balasan berikutnya ditinjau dulu |
| Batas per kontak | 10 per jam, 30 per hari | Lewat dari ini dianggap bot: dijeda dan diserahkan ke CS |
| Batas permintaan AI | 300 per hari | Untuk semua nomor |

- **Tidak dibalas:** grup, status, saluran, pesan lebih lama dari 5 menit (riwayat setelah scan QR), balasan otomatis bot lain, nomor kita sendiri, dan kontak yang minta berhenti.
- **Diserahkan ke CS, tidak dikirim:** AI gagal, tidak tahu jawabannya, diminta bicara dengan orang, hanya ada lampiran, atau tulisannya memuat angka atau link yang tidak ada di fakta. Alasannya tampil di *Perlu dijawab CS* dan hilang sendiri setelah CS membalas.
- **Mode testing:** hanya nomor yang didaftarkan yang dibalas, untuk mencoba tanpa menyentuh pelanggan lain.
- **Balas dengan AI:** kalau pesan terakhir di ruang chat dari pelanggan, tombol ini menyuruh AI menulis draft untuk semua pesan yang belum dibalas, termasuk yang masuk selagi chatnya dipegang CS. Draftnya bisa disalin, diubah, ditulis ulang, atau ditaruh di kotak ketik; tidak ada yang terkirim sebelum disetujui. Pesan otomatis, lampiran, dan chat yang dipegang CS tetap mendapat draft, dengan keterangan kenapa tidak dikirim otomatis. Berlaku sampai 7 hari ke belakang dan di luar jam aktif; STOP, jeda, dan semua batas tetap berlaku untuk pengirimannya.
- **Jenis pesan:** AI menggolongkan pesan terakhir sebagai orang, campuran, sapaan, formulir, menu, atau pesan di luar jam yang otomatis, pengalihan ke kontak lain, minta berhenti, atau tidak jelas. Yang dijawab otomatis hanya orang dan campuran; begitu orangnya menulis, percakapannya dinilai ulang. Jenis, alasan, status draft, dan sumber penghalangnya (persona, aturan sistem, jenis pesan, pemeriksaan jawaban, atau aturan pengiriman) tercatat di jejak keputusan.
- **Lampiran:** AI hanya membaca teks. Ia diberi tahu jenis lampirannya (gambar, PDF, video, pesan suara, stiker), bukan isinya, dan isinya tidak dikirim ke penyedia AI. Kalau isinya penting, draftnya menunggu CS; pesan suara dan lampiran tanpa teks tidak pernah dijawab otomatis.
- **Coba lagi:** balasan yang gagal atau dilewati bisa ditulis ulang AI, ditunjukkan, lalu dikirim setelah disetujui. Paling lama 12 jam sejak pesannya, dan hanya kalau belum ada pesan yang lebih baru.
- **Mengutip:** balasannya tampil di WhatsApp sebagai balasan atas pesan pelanggan (yang terakhir, kalau beberapa pesan dijawab sekaligus). Kalau WAHA tidak mengenali pesannya lagi, balasannya tetap dikirim tanpa kutipan. Kutipan juga tampil di halaman Chat.
- **Tidak dobel:** satu rombongan pesan dijawab sekali walau webhook-nya berulang atau server mulai ulang. Kiriman yang hasilnya tidak pasti tidak diulang.
- Semua syarat dicek lagi tepat sebelum kirim. Draft kedaluwarsa setelah 12 jam.
- Riwayat mencatat pesan, balasan, token, biaya, latency, dan error. Kotak **Coba** menunjukkan hasilnya tanpa mengirim apa pun.
- Di halaman Chat dan Leads, pilihan AI atau CS menentukan siapa yang memegang percakapan. Memilih CS menghentikan auto balas untuk kontak itu.

## Auto follow up dengan AI

AI menulis pesan lanjutan untuk leads yang belum membalas pesan terakhir kita. **Bawaannya mati.** Urutan menyiapkannya di dashboard:

1. **Penyedia AI**: tambah penyedia (Gemini, OpenAI, Claude, OpenRouter, DeepSeek, atau Custom berformat OpenAI), isi API key, lalu pilih model. Yang bertanda **Utama** dipakai menulis. API key disimpan terenkripsi; alamat harus https publik.
2. **Persona**: gaya bicara dan fakta yang boleh disebut. Bisa dicoba tanpa mengirim apa pun.
3. **Auto follow up**: pilih persona, mode, leads, dan hari, lalu nyalakan.

- **Siapa**: leads yang pesan terakhirnya dari kita, berstatus `sudah_dichat` atau `membalas` ("belum balas") dan/atau `minat`. Tidak ikut: orang yang chat duluan tanpa pernah diimpor (bisa jadi chat pribadi; ikut kalau ditandai `minat` atau pilihannya dicentang), leads di nomor yang mati atau tanpa webhook (balasannya tidak tercatat), yang pernah STOP, obrolan yang lebih lama dari 30 hari, nomor yang tidak terdaftar di WhatsApp, dan leads yang jadwal follow up-nya diisi manual ke tanggal mendatang.
- **Kapan**: hari ke-2, 4, dan 7 sejak pesan terakhir kita (bisa diubah, maks 5 kali), hanya di jam aktif WIB. Seri berhenti saat kontak membalas. Draft yang dibuang tidak ditulis ulang sampai ada pesan baru dari kita.
- **Mode**: *Tinjau dulu* (bawaan) menunggu persetujuan tiap draft. *Kirim otomatis* langsung mengantre, kecuali draft yang memuat angka, link (juga tanpa `https://`, misalnya `bit.ly/promo`), atau isian kosong di luar daftar fakta. Kalau dipindah ke *Tinjau dulu*, draft yang disetujui otomatis dan belum terkirim kembali menunggu ditinjau; yang disetujui admin tetap dikirim.
- **Kirim**: riwayat chat dibaca ulang dari WAHA tepat sebelum kirim; kalau kontak sudah membalas atau pesan terakhir kita sudah lebih dari 30 hari, draft dibuang, juga yang sudah disetujui. Kalau riwayat tidak bisa dibaca (sesi mati, penyimpanan chat mati), tidak dikirim. Jeda per nomor dihitung bersama Auto kirim, dan follow up didahulukan.
- **Data yang dikirim ke penyedia**: persona, nama dan label leads, serta 20 pesan terakhir. Nomor telepon tidak dikirim, kecuali tertulis di dalam chat.
- **Batas**: `100` draft per hari (bisa diubah). Kalau penyedia gagal, penulisan dicoba lagi 10 menit kemudian dan alasannya tampil di dashboard.

API (admin): `/api/ai/providers`, `/api/ai/models`, `/api/personas`, `/api/persona-preview`, `/api/followup`, `/api/followup/drafts/{id}/approve` dan `/discard`.

## Formulir dan brand

Menu **Formulir** membuat formulir apa saja (pendaftaran, survei, kebutuhan pelanggan, dan lainnya) dengan link umum atau link personal per leads, logika, workflow, ekspor, dan analisis. Formulir baru hanya menyimpan jawaban; tidak ada yang mengirim WhatsApp otomatis. Menu **Pengaturan umum** mengatur nama, logo, favicon, warna, kontak, dan teks kebijakan untuk dashboard dan semua halaman publik, langsung berlaku tanpa build ulang.

Cara kerja, endpoint, tabel, cara pasang, dan cara kembali ke versi lama: [docs/forms.md](docs/forms.md). User story semua fitur: [docs/user-stories.md](docs/user-stories.md).

## Rekap leads otomatis ke grup

Tiap jam, di jam aktif WIB, server mengirim satu pesan rekap lewat WAHA ke grup-grup WhatsApp internal yang dipilih. **Bawaannya mati**; nyalakan dari dashboard, menu *Rekap grup* (ada pratinjau yang tidak mengirim apa pun).

- **Isi**: judul tanggal dan jam; satu baris per nomor kita (nomor HP, terkirim, gagal, balasan, STOP hari ini); total, minat/tidak minat, antrian, status auto kirim; lalu **Perlu di-follow up**.
- **Leads terbuka** = status `membalas` atau `minat`, ditambah yang jadwal follow up-nya jatuh tempo (kecuali `deal`/`tidak_minat`). Kontak yang pernah membalas STOP (diingat per nomor, juga setelah chat atau leads-nya dihapus) dan nomor kita sendiri tidak ikut. Urut dari yang paling lama tidak ada pesan; "topik" adalah potongan pesan terakhir di chat itu. Balasan otomatis ikut terhitung sebagai balasan, jadi tandai `tidak_minat` leads yang sudah selesai supaya daftarnya tetap pendek.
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

## API admin (untuk aplikasi desktop)

- `POST /api/admin/login` `{"username","password"}` → `{"token","expires_at"}`
- `POST /api/admin/logout`
- `GET /api/servers`, `POST /api/servers` `{"name","url","api_key","force"}`, `PUT /api/servers/{name}` `{"url","api_key"?,"force"}`, `DELETE /api/servers/{name}`
- `GET /api/accounts`
- `POST /api/files/prepare` (multipart: `file`, `to`, `caption`, `server`, `session`) → pratinjau, lalu `POST /api/messages/confirm` atau `/api/messages/cancel` `{"confirm_code"}`
- `GET /api/files/{id}`: unduh file terkirim atau file siap kirim
- `GET /api/library`, `POST /api/library` (multipart: `label`, `file`), `DELETE /api/library/{id}`; kirimnya lewat `/api/files/prepare` dengan `library_id`
- `GET /api/leads?status=&q=`, `GET /api/leads/counts`, `GET /api/leads/{id}`
- `PATCH /api/leads/{id}` `{"status","next_followup","note","name","label"}`, juga nomor pemegang dan pesan auto kirim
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
- **Isi chat** dibaca langsung dari WAHA (100 pesan terakhir) dan hanya membaca: status leads tidak berubah karena membuka chat. Saluran dan status tidak ditampilkan. Kontak `@lid` dicocokkan ke leads lewat nomor yang ditanyakan ke WAHA.
- **Grup:** tab Grup menampilkan grup yang diikuti nomor-nomor itu, lengkap dengan pengirim tiap pesan (nama profil WhatsApp, nama leads, nomor, atau "Anggota grup" kalau nomornya disembunyikan). Grup hanya bisa dibaca: tidak bisa dibalas dari dashboard (server juga menolak), tidak dihitung di tab lain, dan tidak pernah dicatat sebagai leads atau pesan.
- **Kirim:** Enter mengirim, Shift+Enter baris baru. Memakai alur kirim yang sama dengan panel leads (`/api/messages/prepare` + `confirm`): kontak yang sudah pernah membalas langsung terkirim; kontak baru minta konfirmasi dulu karena memicu jeda nomor (`cold_send_interval` di config.yaml).
- **Pembaruan:** daftar chat tiap 30 detik, chat yang dibuka tiap 10 detik, berhenti saat tab tidak terlihat.

Pembagian komponen tata letaknya mengikuti [yuvraj24/WhatsApp-Clone](https://github.com/yuvraj24/WhatsApp-Clone) (MIT, © 2020 Yuvraj Pandey), ditulis ulang dari nol dengan React 19 + Tailwind; kode repo itu tidak disalin, begitu juga gambar dan merek WhatsApp.

## Aplikasi desktop

Ada di folder `desktop/`, lihat [desktop/README.md](desktop/README.md).
