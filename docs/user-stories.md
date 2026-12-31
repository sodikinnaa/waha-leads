# User story waha-leads

Dokumen ini mencatat semua fitur yang ada. Sumbernya kode, bukan rencana.

**Siapa saja**

- **Admin**: pemilik atau tim yang mengatur sistem lewat dashboard.
- **CS**: orang yang membalas pelanggan. Belum ada akun terpisah; CS masuk dengan akun admin yang sama.
- **Pemilik lewat Claude/ChatGPT**: memakai tool MCP dari obrolan AI.
- **Kontak**: calon leads, leads, atau pelanggan di WhatsApp.
- **Pengisi**: orang yang mengisi formulir lewat link, tanpa login.

**Arti centang**: `[x]` kodenya ada, `[ ]` belum ada. Centang tidak berarti sudah diuji dengan nomor WhatsApp asli.

**Istilah yang berulang**

- **Dua langkah**: langkah pertama hanya menampilkan pratinjau dan kode konfirmasi (`confirm_code`). Langkah kedua menjalankannya. Kode berlaku 10 menit, sekali pakai, dan hanya untuk hal yang ditampilkan.
- **Harian / admin / ChatGPT**: tiga server MCP. Tool tanpa keterangan ada di ketiganya; "admin dan ChatGPT" berarti tidak ada di server harian.
- Semua tanggal dan jam memakai WIB, kecuali ekspor jawaban formulir (PU-01).

| Kelompok | Kode | Status |
| --- | --- | --- |
| Kirim file | KF-01 sampai KF-08 | Selesai di kode; belum diuji dengan nomor WhatsApp asli |
| Kolom Dibuat di tabel leads | US-01 | Belum dikerjakan |
| Leads | US-02 sampai US-07, LD-01 sampai LD-03 | Ada di kode |
| Chat dan follow up terjadwal | US-08 sampai US-10, CH-01 sampai CH-09 | Ada di kode |
| Kontak STOP | ST-01 sampai ST-03 | Ada di kode |
| Template, auto kirim, cek nomor | US-11 sampai US-14, AK-01 | Ada di kode |
| Ringkasan | US-15 | Ada di kode |
| Nomor dan server WAHA | US-16, US-17, NW-01 sampai NW-03 | Ada di kode |
| Penyedia AI | AI-01 sampai AI-03 | Ada di kode |
| Persona | PS-01, PS-02 | Ada di kode |
| Auto balas | AB-01 sampai AB-12 | Ada di kode |
| Auto follow up | AF-01 sampai AF-05 | Ada di kode |
| Rekap grup | US-20 sampai US-22 | Ada di kode |
| Intelijen leads | IL-01 sampai IL-04 | Ada di kode |
| Formulir | FR-01 sampai FR-27 | Ada di kode |
| Biaya AI, audit, pemantauan | BA-01, BA-02, MN-01 sampai MN-03 | Ada di kode |
| Claude dan ChatGPT (MCP) | US-18, US-19, MC-01, CG-01 sampai CG-03 | Ada di kode |
| Pengaturan umum | PU-01 sampai PU-06 | Ada di kode |
| Login, aplikasi, pemasangan | SY-01 sampai SY-03 | Ada di kode |

Pencarian cepat: [halaman dashboard → story](#halaman-dashboard-ke-story) dan [tool MCP → story](#tool-mcp-ke-story).

## Kirim file

### KF-01: Kirim file dari halaman Chat

Sebagai CS, saya ingin melampirkan gambar atau PDF di chat, supaya bisa mengirim brosur, price list, atau invoice tanpa membuka HP.

- [x] Ada tombol lampiran di samping kotak pesan. File juga bisa ditarik ke chat atau ditempel (paste).
- [x] Format: JPG, PNG, dan PDF, satu file per kiriman, maksimal 16 MB. Jenisnya dikenali dari isi file, bukan dari namanya.
- [x] Gambar dikirim sebagai foto, dan PDF sebagai dokumen dengan nama file aslinya.

### KF-02: Pratinjau sebelum kirim

Sebagai CS, saya ingin melihat file, caption, dan tujuannya sebelum terkirim, supaya tidak salah file atau salah orang.

- [x] Pratinjau menampilkan gambar atau nama file, ukuran, nama leads, dan nomor pengirim.
- [x] Caption boleh kosong.
- [x] File baru terkirim setelah menekan **Kirim**, dan bisa dibatalkan. File yang batal dibuang dari server.

### KF-03: Status dan kegagalan jelas

Sebagai CS, saya ingin tahu file terkirim atau gagal, supaya tidak mengirim dua kali.

- [x] Selama proses kirim, tombol kirim terkunci.
- [x] Kalau gagal, alasannya tampil: file terlalu besar, format tidak didukung, atau nomor terputus.
- [x] Setelah gagal, file dan caption tetap ada untuk dicoba lagi.
- [x] Kalau WAHA tidak menjawab tepat waktu, sistem bilang filenya mungkin sudah terkirim dan perlu dicek dulu.

### KF-04: Tercatat di riwayat chat

Sebagai CS, saya ingin file yang saya kirim muncul di riwayat chat, supaya tahu apa yang sudah diterima leads.

- [x] Riwayat menampilkan nama file, caption, dan waktu kirim.
- [x] File yang sudah dikirim bisa dibuka lagi dari riwayat.
- [x] Status leads yang belum dichat naik jadi **Sudah dichat**, sama seperti kirim teks.

### KF-05: Aturan aman tetap berlaku

Sebagai admin, saya ingin kirim file mengikuti jeda yang sama dengan teks, supaya nomor tidak mudah diblokir.

- [x] Jeda untuk kontak yang belum pernah membalas (US-08) juga berlaku untuk file.

### KF-06: File siap pakai

Sebagai admin, saya ingin menyimpan file yang sering dikirim, supaya tidak mengunggah brosur yang sama berulang kali.

- [x] Menu **File siap kirim** menyimpan file dengan nama unik, maksimal 60 huruf. Format dan ukurannya sama dengan KF-01.
- [x] Di Chat, tombol **File tersimpan** memilih file itu, lalu pratinjau seperti KF-02 muncul.
- [x] Menghapus file hanya bisa dari dashboard. File yang pernah dikirim tetap bisa dibuka di riwayat chat.

### KF-07: Kirim file lewat Claude

Sebagai pemilik, saya ingin meminta Claude mengirim file yang sudah tersimpan, supaya follow up lebih cepat.

- [x] `list_files` menampilkan file siap kirim. `send_message` dengan `file_id` mengirimnya; `text` menjadi caption.
- [x] Dua langkah, dan jeda kontak baru tetap berlaku.

### KF-08: Tambah file lewat Claude

Sebagai pemilik, saya ingin memberi Claude link file lalu memintanya disimpan, supaya tidak perlu membuka dashboard.

- [x] `upload_file` menerima nama dan link `https`; link Google Drive yang dibagikan publik ikut didukung.
- [x] `upload_file` juga menerima isi file sebagai base64; file rusak atau terpotong ditolak.
- [x] Format dan batas ukuran sama seperti unggah dari dashboard.
- [x] Menyimpan file tidak mengirim apa pun.
- [x] Link ke alamat internal dan link yang isinya halaman web ditolak.

### Di luar cakupan

Mengirim file lewat auto kirim, serta mengirim voice note dan video. Membuka file yang dikirim leads sudah ada, lihat CH-02.

## Leads

### US-01: Kolom Dibuat

Sebagai admin, saya ingin melihat kapan leads dibuat di tabel Leads, supaya tahu mana yang baru dan mana yang sudah lama.

- [ ] Ada kolom **Dibuat** berisi tanggal dan jam WIB, contoh: `22 Des 2026, 14:30`.
- [ ] Leads dari CSV memakai waktu impor. Leads dari WhatsApp memakai waktu pertama kali tercatat di sistem.
- [ ] Leads lama juga tampil tanggalnya.
- [ ] Tanggal tidak berubah saat leads diedit, dipindah nomor, atau membalas.

Waktunya sudah tersimpan di database, tetapi belum dikirim ke dashboard dan belum ditampilkan. Belum diputuskan: apakah tabel juga perlu bisa diurutkan dari yang terbaru dibuat. Sekarang urutannya berdasarkan leads yang terakhir diperbarui.

### US-02: Impor leads dari CSV

Sebagai admin, saya ingin mengimpor leads dari CSV, supaya tidak mengetik satu per satu.

- [x] Hanya kolom nomor yang wajib. Kolom lain: nama, label (atau kategori), alamat, sumber, pesan, dan template. Pemisahnya koma.
- [x] Baris dengan nomor tidak valid dilewati dan disebutkan; baris lain tetap masuk.
- [x] Nomor yang sudah ada tidak ditimpa. Hanya label dan pesan yang masih kosong yang diisi.
- [x] Hasilnya tampil: jumlah leads baru, nomor yang sudah ada, dan baris yang dilewati.
- [x] Kolom pesan (atau nama template) langsung mengisi pesan auto kirim. Nama template yang tidak ditemukan diberi peringatan.
- [x] Lewat `import_leads`, kolom pesan dan template diabaikan, supaya AI tidak bisa mengisi antrian auto kirim.
- [x] Kontak STOP tetap bisa diimpor, tetapi tanpa pesan auto kirim.
- [x] Nomor yang chatnya sudah pernah tercatat langsung tersambung ke riwayatnya dan tidak masuk antrian.

### US-03: Nomor baru otomatis jadi leads

Sebagai admin, saya ingin nomor baru yang mengirim WhatsApp otomatis jadi leads, supaya tidak ada yang terlewat.

- [x] Berlaku di nomor yang webhook-nya terpasang. Leads baru bersumber `whatsapp_masuk` dan berstatus **Membalas**.
- [x] Grup, status, dan saluran diabaikan.
- [x] Pesan kita ke nomor yang bukan leads tidak membuat leads baru.
- [x] Kontak dengan nomor tersembunyi (`@lid`) dicocokkan lewat WAHA. Kalau nomornya belum diketahui, pesannya tetap dicatat tetapi belum jadi leads.

### US-04: Cari dan saring leads

Sebagai admin, saya ingin mencari dan menyaring leads, supaya cepat menemukan yang perlu ditangani.

- [x] Tab per status dengan jumlahnya: Belum dichat, Sudah dichat, Membalas, Minat, Tidak minat, Closing.
- [x] Pencarian nama atau nomor.
- [x] Saringan label (termasuk belum berlabel), status nomor WA (valid, tidak valid, belum dicek), sudah atau belum ada pesan auto kirim, dan nomor pemegang (termasuk belum dipegang). Semuanya bisa digabung.
- [x] Tabel menampilkan paling banyak 500 leads.
- [x] `list_leads` memakai saringan yang sama: 100 per halaman, maksimal 500 (100 untuk data lengkap), dengan jumlah total per nomor dan per label.

### US-05: Ubah data leads

Sebagai CS, saya ingin mengubah data leads dari panelnya, supaya sesuai kondisi terakhir.

- [x] Bisa mengubah status, label, jadwal follow up, dan nomor pemegang. Status yang tidak dikenal ditolak.
- [x] Catatan ditambahkan dengan tanggal, tidak menimpa yang lama, dan yang terbaru tampil di atas.
- [x] Panel juga menampilkan hasil cek nomor, status STOP, pemegang percakapan, skor AI, pesan auto kirim, dan riwayat chat.
- [x] Kalau riwayat dari WhatsApp gagal ditarik, panel tetap terbuka dan alasannya tampil.
- [x] Leads bisa dikirimi WhatsApp langsung dari panel: pilih nomor pengirim, lihat pratinjau, lalu **Kirim sekarang**.
- [x] `get_lead` membaca data yang sama. `update_lead` mengubah status, nama, label, catatan, jadwal, dan pemegang, tetapi tidak bisa mengisi pesan auto kirim.

### US-06: Status dan pemegang otomatis

Sebagai admin, saya ingin status berubah otomatis saat pesan terkirim atau dibalas, supaya tidak perlu memperbaruinya manual.

- [x] Pesan keluar pertama: Belum dichat → **Sudah dichat**. Kontak membalas: Belum/Sudah dichat → **Membalas**.
- [x] Minat, Tidak minat, dan Closing tidak pernah diturunkan otomatis.
- [x] Nomor pemegang mengikuti nomor kita yang terakhir chat dengan leads itu.
- [x] Pesan yang dikirim dari HP ikut dihitung, karena masuk lewat webhook.

### US-07: Tindakan massal

Sebagai admin, saya ingin mencentang banyak leads lalu menindaknya sekaligus, supaya hemat waktu.

- [x] **Isi pesan dari template**: menampilkan contoh hasil, bisa melewati leads yang sudah punya pesan, dan hanya mengisi leads yang belum dichat.
- [x] **Pindahkan ke nomor**: menetapkan atau melepas nomor pemegang. Leads yang sudah punya percakapan dilewati.
- [x] **Serahkan ke AI** dan **Pegang CS**: lihat CH-08.
- [x] **Hapus**: lihat LD-01.
- [x] Jumlah yang dilewati beserta alasannya selalu ditampilkan. Pilihan dikosongkan saat saringan berubah.

### LD-01: Hapus leads

Sebagai admin, saya ingin menghapus leads yang tidak dipakai, supaya daftar tetap bersih.

- [x] Bisa dari panel (satu leads) atau dengan mencentang tabel, dengan konfirmasi.
- [x] Catatan, jadwal, dan riwayat chat yang tercatat ikut terhapus permanen. Chat di WhatsApp tidak dihapus.
- [x] Permintaan STOP kontak itu tetap diingat.
- [x] Jumlah dan ID yang dihapus tercatat di audit log.

### LD-02: Hapus leads sesuai saringan

Sebagai admin, saya ingin menghapus semua leads yang cocok dengan saringan, misalnya nomor yang tidak terdaftar, supaya tidak mencentang satu per satu.

- [x] Dua langkah: jumlah, ID, dan yang dilindungi tampil dulu. Tombolnya mati kalau belum ada saringan.
- [x] Selalu dilindungi: nomor valid, leads yang punya percakapan, dan kontak STOP. Nomor yang belum dicek hanya ikut kalau saringannya **WA belum dicek**.
- [x] Maksimal 1.000 per sekali hapus; sisanya disebutkan.
- [x] Yang berubah sejak pratinjau dilewati, dan yang baru cocok setelahnya tidak ikut terhapus.

### LD-03: Hapus leads lewat Claude atau ChatGPT

Sebagai pemilik, saya ingin meminta AI membersihkan leads, supaya tidak perlu membuka dashboard.

- [x] `delete_leads` (admin dan ChatGPT) memilih lewat ID, status, hasil cek nomor, label, atau nomor pemegang.
- [x] Aturan dua langkah, perlindungan, dan batasnya sama dengan LD-02.

## Chat dan follow up terjadwal

### US-08: Baca dan balas chat

Sebagai CS, saya ingin membaca dan membalas chat dari dashboard, supaya tidak perlu membuka HP.

- [x] Hanya nomor yang webhook-nya terpasang yang tampil. Sesi lain di server WAHA yang sama tidak bisa dibuka.
- [x] Menampilkan 100 pesan terakhir, dan membukanya tidak mengubah status leads. Daftar chat diperbarui tiap 30 detik, chat yang dibuka tiap 10 detik.
- [x] Bisa mencari nama, label, atau nomor, dan menyaring per nomor kita.
- [x] Enter mengirim, Shift+Enter membuat baris baru.
- [x] Kontak yang pernah membalas langsung dikirimi. Kontak baru minta konfirmasi dulu, karena nomor itu lalu harus menunggu (bawaan 1 jam) sebelum chat kontak baru lagi. Di dalam jeda, kiriman ditolak dan sisa waktunya disebutkan.
- [x] Nomor yang tidak terdaftar di WhatsApp ditolak.
- [x] Nomor yang mati atau tidak terbaca disebutkan alasannya; nomor lain tetap tampil.

### US-09: Chat yang belum dibalas

Sebagai CS, saya ingin melihat chat yang belum dibalas, supaya leads tidak menunggu lama.

- [x] Di Chat ada tab Semua, Belum dibalas, Leads, Bukan leads, dan Grup, masing-masing dengan jumlahnya. Tab Belum dibalas berisi chat yang pesan terakhirnya dari kontak.
- [x] `find_unreplied` mencari di semua nomor aktif yang menunggu lebih dari N jam (bawaan 24), dari yang paling lama.

### US-10: Follow up terjadwal

Sebagai CS, saya ingin menjadwalkan follow up dan melihat yang jatuh tempo, supaya tidak lupa menghubungi.

- [x] Tanggal diatur di panel leads, dengan tombol cepat Besok, 3 hari, Minggu depan, dan Hapus jadwal.
- [x] Menu **Follow up hari ini** adalah halaman awal. Isinya jadwal hari ini dan yang telat (ditandai merah), dan jumlahnya tampil di menu.
- [x] Leads Closing dan Tidak minat tidak ikut.
- [x] Bisa disaring per nomor. `list_followups` menampilkan daftar yang sama.

### CH-01: Buka chat lewat link

Sebagai CS, saya ingin punya link untuk tiap percakapan, supaya bisa membagikannya ke rekan atau membukanya dari jawaban AI.

- [x] **Salin link** di kepala ruang chat menyalin `#chat/<id leads>`. Link itu membuka chat lewat nomor pemegangnya, setelah login.
- [x] Leads tanpa nomor pemegang, atau yang nomornya belum dipasangi webhook, diberi penjelasan.
- [x] Tool leads di MCP ikut memberikan link ini.

### CH-02: Lihat media di chat

Sebagai CS, saya ingin membuka gambar, video, suara, dan dokumen dari kontak, supaya tidak perlu mengambil HP.

- [x] Gambar tampil langsung dan bisa diperbesar. Video dan suara diputar saat diklik; dokumen diunduh.
- [x] Maksimal 100 MB. Isinya diambil saat dibuka dan tidak disimpan di sistem.
- [x] Kalau gagal, alasannya tampil dan bisa dicoba lagi.

### CH-03: Baca grup

Sebagai CS, saya ingin membaca grup WhatsApp di dashboard, supaya bisa mengikuti obrolan tanpa membuka HP.

- [x] Tab Grup menampilkan pesan beserta nama pengirimnya.
- [x] Hanya bisa dibaca; server juga menolak kiriman ke grup dari dashboard.
- [x] Isi grup tidak dicatat dan anggotanya tidak jadi leads.

### CH-04: Balasan cepat

Sebagai CS, saya ingin memanggil kalimat yang sering dipakai dengan `/`, supaya membalas lebih cepat.

- [x] Ketik `/` di awal kotak ketik, saring dengan nama singkatnya, lalu pilih dengan klik, Enter, atau Tab. Esc menutup.
- [x] Memilih hanya mengisi kotak ketik, tidak pernah mengirim. `{nama}`, `{kategori}`, `{alamat}`, dan `{nomor}` diisi dari leads yang dibuka.
- [x] Bisa ditambah, diubah, dan dihapus dari Chat. Nama singkat: huruf kecil, angka, tanda `-`, maksimal 32 huruf, dan tidak boleh kembar. Isi maksimal 4.000 karakter.

### CH-05: Lihat pesan yang dikutip

Sebagai CS, saya ingin melihat pesan mana yang dibalas, supaya tidak salah konteks.

- [x] Kutipan tampil di pesan kita dan pesan kontak.

### CH-06: Salin chat untuk AI

Sebagai CS, saya ingin menyalin isi chat sebagai Markdown, supaya bisa minta pendapat ChatGPT atau Claude.

- [x] Berisi pesan yang tampil (sampai 100), ID leads, status, label, jadwal, dan catatan.
- [x] Nomor HP kontak tidak disertakan, kecuali tertulis di dalam pesan atau catatan. Lampiran hanya disebut jenis dan namanya.

### CH-07: Hapus chat

Sebagai CS, saya ingin menghapus chat dari dashboard, supaya daftar tidak penuh.

- [x] Hanya dari dashboard, dengan konfirmasi, dan bukan untuk grup.
- [x] Riwayat yang tercatat dihapus. Leads dan permintaan STOP-nya tetap ada, begitu juga chat di WhatsApp.
- [x] Chat muncul lagi kalau ada pesan baru, berisi pesan baru saja.

### CH-08: Tahu siapa yang memegang percakapan

Sebagai CS, saya ingin melihat dan memindahkan pemegang percakapan antara AI dan CS, supaya tidak berebut membalas.

- [x] Daftar chat, kepala ruang chat, tabel leads, dan panel menampilkan **AI**, **CS**, atau **Perlu CS**, dengan penjelasannya.
- [x] Diserahkan ke CS: AI diam sampai diserahkan lagi. Diserahkan ke AI: AI mulai dari pesan kontak berikutnya. Memindahkan tidak mengirim pesan.
- [x] Bisa sekaligus sampai 1.000 leads.
- [x] Kalau auto balas tidak berlaku untuk kontak itu (mati, STOP, atau di luar sasaran), pemegangnya selalu CS dan tidak bisa diserahkan ke AI.

### CH-09: Balas dengan AI

Sebagai CS, saya ingin AI menulis draft untuk pesan yang belum dijawab, supaya tinggal memeriksa dan mengirim.

- [x] Tombolnya muncul kalau pesan terakhir dari kontak. AI menjawab semua pesan yang belum dijawab, paling lama 7 hari ke belakang, juga di luar jam aktif.
- [x] Draft bisa disalin, diubah, ditulis ulang, atau ditaruh di kotak ketik. Tidak ada yang terkirim tanpa disetujui.
- [x] Kalau tidak boleh dikirim lewat AI (misalnya chat dipegang CS, dijeda, atau kena batas), draftnya tetap ada beserta alasannya.
- [x] Kontak STOP, chat pribadi, dan kontak di luar nomor testing saat mode testing ditolak.
- [x] Kalau ada pesan baru sebelum dikirim, draftnya batal.

## Kontak STOP

### ST-01: Berhenti dihubungi

Sebagai kontak, saya ingin tidak menerima pesan otomatis lagi setelah memintanya, supaya tidak terganggu.

- [x] Pesan yang seluruhnya jelas meminta berhenti ("stop ya kak", "jangan hubungi saya lagi", "hapus nomor saya") langsung dicatat.
- [x] Setelah itu tidak ada auto kirim, auto follow up, atau auto balas dari nomor mana pun, juga setelah chat atau leads-nya dihapus.
- [x] CS tetap bisa membalas manual lewat Chat.

### ST-02: Putuskan permintaan yang belum pasti

Sebagai CS, saya ingin memutuskan sendiri kalimat yang mirip permintaan berhenti, supaya calon pembeli tidak terblokir karena salah baca.

- [x] Kalimat campuran ("gak usah kirim brosur lagi, saya mau daftar") menahan kiriman otomatis dan masuk **Perlu diputuskan**. Jumlahnya tampil di menu.
- [x] Pilihannya **Bukan, boleh dihubungi** atau **Ya, minta berhenti**, dari menu Kontak STOP atau panel leads.

### ST-03: Batalkan STOP

Sebagai CS, saya ingin membatalkan STOP kalau kontak berubah pikiran, supaya bisa dilayani lagi.

- [x] Ditanya sekali lagi sebelum dibatalkan, dan tercatat di audit log.
- [x] Pesan lama tidak dihitung lagi; permintaan STOP yang baru tetap berlaku.

## Template, auto kirim, dan cek nomor

### US-11: Template pesan

Sebagai admin, saya ingin membuat template dengan isian seperti `{nama}`, supaya pesan terasa personal.

- [x] Isian: `{nama}`, `{kategori}`, `{alamat}`, `{nomor}`. Yang kosong dihapus rapi.
- [x] Isi maksimal 4.000 karakter, dengan contoh hasil di layar.
- [x] Menghapus template tidak mengubah pesan yang sudah diisi ke leads.
- [x] `list_templates` dan `render_template` hanya membaca. `save_template` (admin dan ChatGPT) membuat template; mengganti yang ada perlu persetujuan setelah isi lamanya ditampilkan. Isian yang tidak dikenal ditolak.

### US-12: Auto kirim bergiliran

Sebagai admin, saya ingin pesan pertama terkirim otomatis dari beberapa nomor, supaya calon leads terhubungi tanpa kirim manual.

- [x] Bawaannya mati. Menyalakannya perlu minimal satu nomor dan konfirmasi yang menyebut jumlah antrian.
- [x] Hanya leads Belum dichat yang punya pesan. Leads yang dipegang nomor lain tidak diambil.
- [x] Nomor yang tidak terdaftar ditandai dan dilewati. Kalau nomor pengirim bermasalah, kiriman menunggu putaran berikutnya.
- [x] Kalau hasil kirim tidak pasti, leads ditahan dan tidak dikirimi ulang otomatis.
- [x] Halaman menampilkan antrian, kapan tiap nomor boleh kirim lagi, dan 30 kejadian terakhir sejak server dijalankan.
- [x] Lewat MCP hanya bisa dilihat (`autosend_status`). Menyalakan dan mengubahnya hanya dari dashboard.

### US-13: Jeda dan jam aktif per nomor

Sebagai admin, saya ingin mengatur jeda dan jam aktif tiap nomor, supaya risiko diblokir berkurang.

- [x] Jeda diacak dalam rentang, bawaan 60 sampai 90 menit. Paling cepat 60 menit, paling lama 1.440 menit.
- [x] Jam aktif bawaan 08.00 sampai 20.00.
- [x] Tiap nomor boleh punya pengaturan sendiri; yang kosong ikut pengaturan umum. Bisa disalin ke nomor lain.
- [x] Perkiraan pesan per jam dan per hari ditampilkan.

### US-14: Cek nomor terdaftar

Sebagai admin, saya ingin mengecek apakah nomor terdaftar di WhatsApp, supaya tidak mengirim ke nomor mati.

- [x] Maksimal 30 nomor per cek, dengan jeda antar nomor. Sisa yang belum dicek disebutkan.
- [x] Hasilnya disimpan dan tampil di tabel leads (Valid, Tidak valid, Belum dicek). Nomor yang gagal dicek disebutkan.
- [x] Bisa dari menu Auto kirim, panel leads, `check_number` (satu nomor), atau `check_numbers` (banyak).

### AK-01: Isi pesan ke banyak calon leads

Sebagai admin, saya ingin mengisi pesan auto kirim dari template ke banyak leads, supaya antrian cepat siap.

- [x] Di menu Auto kirim, calon leads disaring per pemegang, label, dan hasil cek nomor. Jumlah yang cocok tampil sebelum diisi.
- [x] Bisa ke semua, atau **Pilih sendiri** dari daftarnya. Bawaannya tidak menimpa pesan yang sudah ada.
- [x] Per leads, pesannya bisa ditulis, diubah, atau dikeluarkan dari antrian di panel leads.
- [x] Kontak STOP tidak bisa dipasangi pesan.

## Ringkasan

### US-15: Ringkasan harian

Sebagai admin, saya ingin melihat hasil hari ini, supaya tahu semuanya jalan atau macet.

- [x] Terkirim otomatis (dengan kapasitas per hari), gagal, balasan masuk, kirim manual, leads baru, dan perubahan status.
- [x] Tabel per nomor, tren 7, 14, atau 30 hari, corong leads, dan 20 kegagalan terakhir beserta alasannya.
- [x] Leads yang membalas dihitung per orang, terpisah dari jumlah pesan.
- [x] Bisa mundur ke hari sebelumnya dan disaring per nomor. Riwayat disimpan 120 hari.
- [x] `stats` memberikan angka yang sama, dengan tren sampai 90 hari.

## Nomor dan server WAHA

### US-16: Kelola nomor WhatsApp

Sebagai admin, saya ingin menambah nomor lewat scan QR dan mengatur sesinya, supaya tidak perlu masuk ke server.

- [x] Nama sesi: huruf kecil, angka, `-`, atau `_`, maksimal 40. Setelah dibuat, QR tampil dan diperbarui tiap 5 detik sampai tersambung.
- [x] Bisa dinyalakan, di-restart, dimatikan, atau di-logout. Mematikan dan logout minta konfirmasi.
- [x] Lewat MCP admin dan ChatGPT: `create_session`, `start_session`, `restart_session`. QR lewat `get_qr` (admin) atau `get_session_qr` (ChatGPT, lihat CG-03). `stop_session` hanya di admin dan perlu persetujuan.
- [x] `list_accounts` menampilkan semua nomor dan statusnya.

### US-17: Kelola server WAHA dan webhook

Sebagai admin, saya ingin mengelola server WAHA dan webhook tiap nomor, supaya chat masuk tercatat.

- [x] Server bisa ditambah, diubah alamat atau API key-nya, dan dihapus. Nama server tidak bisa diganti.
- [x] Koneksi dites sebelum disimpan; kalau gagal, bisa tetap disimpan tanpa tes. API key disimpan terenkripsi dan hanya 4 karakter terakhirnya yang tampil.
- [x] Menghapus server tidak mengubah WAHA, leads, atau riwayat chat.
- [x] Webhook dipasang, diperbarui, atau dilepas per nomor dengan konfirmasi. Webhook aplikasi lain tidak disentuh. Nomor baru langsung dipasangi.
- [x] Kalau alamat publik (`PUBLIC_URL`) kosong, webhook nomor baru tidak dipasang dan peringatannya tampil.
- [x] `set_webhook` hanya di admin dan perlu persetujuan.

### NW-01: Nyalakan penyimpanan chat

Sebagai admin, saya ingin menyalakan penyimpanan chat dan riwayat penuh di nomor lama, supaya percakapannya muncul di Chat.

- [x] Tombolnya ada di menu Server WAHA dan di Chat, dengan konfirmasi karena sesi di-restart.
- [x] Ada pemberitahuan bahwa riwayat lama mungkin baru muncul setelah logout dan scan QR ulang. Nomor baru langsung menyala.
- [x] `set_chat_store` (admin dan ChatGPT) menyalakan atau mematikannya dengan persetujuan.

### NW-02: Hapus sesi nomor

Sebagai pemilik, saya ingin menghapus sesi yang tidak dipakai lewat Claude atau ChatGPT, supaya daftar nomor rapi.

- [x] `delete_session` (admin dan ChatGPT) memakai dua langkah.
- [x] Kalau webhook sesi itu bukan milik sistem ini, ada peringatan karena mungkin dipakai aplikasi lain.
- [x] Dashboard hanya punya logout, tidak punya tombol hapus sesi.

### NW-03: Baca chat nomor mana pun lewat AI

Sebagai pemilik, saya ingin AI membaca chat di nomor yang saya sebut, supaya bisa merangkum atau mencari sesuatu.

- [x] `list_chats` menampilkan chat terbaru (bawaan 20, maksimal 100). `read_chat` menampilkan isi satu chat (bawaan 30, maksimal 200 pesan).

## Penyedia AI

### AI-01: Tambah penyedia AI

Sebagai admin, saya ingin memasang penyedia AI sendiri, supaya bebas memilih model dan biayanya.

- [x] Pilihan: Gemini, OpenAI, Claude, OpenRouter, DeepSeek, atau Custom (format OpenAI, wajib `https` publik).
- [x] Tiga langkah: pilih penyedia, isi API key, pilih model. Dites saat disimpan; kalau gagal bisa tetap disimpan.
- [x] API key terenkripsi, hanya diisi dari dashboard, dan tidak pernah ditampilkan lagi. Ganti alamat wajib mengisi key lagi.
- [x] Harga token boleh diisi untuk menghitung biaya (BA-01).

### AI-02: Pilih yang dipakai

Sebagai admin, saya ingin memilih satu penyedia utama, supaya semua fitur AI memakainya.

- [x] Penyedia dites dulu; kalau gagal, pilihan lama tetap.
- [x] `select_ai` (admin dan ChatGPT) mengganti penyedia dan model dengan aturan yang sama.
- [x] Penyedia utama yang masih dipakai tidak bisa dihapus.

### AI-03: Cek kesehatan penyedia

Sebagai admin, saya ingin tahu penyedia mana yang bermasalah, supaya bisa segera diganti.

- [x] Dashboard menampilkan Tersambung, Bermasalah (beserta sebabnya), atau Belum dites, dan ada tombol **Tes**.
- [x] Lewat MCP: `list_ai_providers`, `check_ai_health` (tes tiap penyedia), dan `list_ai_models` (maksimal 200 model). API key tidak pernah ikut.

## Persona

### PS-01: Atur cara AI berbicara

Sebagai admin, saya ingin menulis persona dan fakta yang boleh disebut, supaya jawaban AI sesuai usaha saya.

- [x] Berisi nama, instruksi (maksimal 8.000 karakter), dan fakta. Dipakai auto balas dan auto follow up.
- [x] Bisa dicoba pada obrolan contoh atau obrolan leads sungguhan, tanpa mengirim apa pun. Angka atau link di luar fakta diberi peringatan.
- [x] Persona yang sedang dipakai tidak bisa dihapus.

### PS-02: Simpan persona lewat AI

Sebagai pemilik, saya ingin menyusun persona di ChatGPT lalu menyimpannya, supaya tidak menyalin manual.

- [x] `list_personas` membaca. `save_persona` (admin dan ChatGPT) membuat atau mengganti; mengganti perlu persetujuan.
- [x] Persona yang dipakai mode kirim otomatis memakai dua langkah, karena isinya langsung berlaku ke pelanggan.

## Auto balas

### AB-01: Dijawab cepat

Sebagai kontak, saya ingin pertanyaan saya dijawab cepat, supaya tidak menunggu CS.

- [x] AI menunggu jeda setelah pesan terakhir (bawaan 20 detik, paling lama 90 detik), lalu menjawab pesan beruntun sekaligus.
- [x] Balasannya mengutip pesan kontak. Kalau pesannya tidak dikenali lagi, tetap dikirim tanpa kutipan.
- [x] Satu rombongan pesan dijawab sekali, juga kalau webhook berulang atau server mulai ulang. Hasil yang tidak pasti tidak dikirim ulang.
- [x] Pesan yang sudah lebih dari 5 menit saat diterima (misalnya riwayat setelah scan QR) tidak dijawab.

### AB-02: Nyalakan per nomor

Sebagai admin, saya ingin menyalakan auto balas per nomor, supaya hanya nomor usaha yang dijawab AI.

- [x] Bawaannya mati, secara umum dan per nomor. Perlu penyedia AI, persona, dan webhook.
- [x] Tiap nomor punya persona, mode, sasaran, jeda, dan jam aktif sendiri (bawaan sepanjang hari).
- [x] Sasaran bawaan hanya leads: hasil impor, atau berstatus Minat/Closing. Memilih **Semua orang** menampilkan peringatan soal chat pribadi.
- [x] Di luar jam aktif, pesannya masuk daftar **Perlu dijawab CS**.

### AB-03: Tinjau sebelum kirim

Sebagai CS, saya ingin meninjau jawaban AI dulu, supaya yakin isinya benar.

- [x] Mode bawaan **Tinjau dulu**: draft bisa dikirim, diubah (maksimal 4.000 karakter), atau dibuang. Draft kedaluwarsa setelah 12 jam.
- [x] Mode **Kirim otomatis** baru menyala setelah dialog yang menjelaskan akibatnya. Perubahan lain yang memperbanyak kiriman otomatis juga minta konfirmasi.

### AB-04: Serahkan ke CS

Sebagai CS, saya ingin menerima pesan yang tidak bisa dijawab AI, supaya pelanggan tidak mendapat jawaban asal.

- [x] Diserahkan kalau: AI gagal atau tidak tahu, kontak minta orang, jawabannya memuat angka atau link di luar fakta, lampirannya penting, hanya berisi lampiran atau pesan suara, atau AI mengaku sudah membuka lampiran.
- [x] Alasannya tampil, dan hilang dari daftar setelah CS membalas atau menandainya selesai.
- [x] AI hanya tahu jenis lampiran, bukan isinya.

### AB-05: Kenali jenis pesan

Sebagai admin, saya ingin AI tidak membalas bot, supaya tidak saling berbalasan tanpa henti.

- [x] Otomatis dijawab hanya pesan orang atau campuran. Sapaan otomatis, formulir, menu, dan pesan di luar jam dilewati.
- [x] Pengalihan ke kontak lain dan permintaan berhenti diserahkan ke CS; yang tidak jelas ditinjau dulu.

### AB-06: Diam saat CS membalas

Sebagai CS, saya ingin AI diam setelah saya membalas, supaya pelanggan tidak menerima dua jawaban.

- [x] Bawaan 12 jam per kontak, dihitung dari pesan CS terakhir dari HP, dashboard, atau MCP. Bisa diatur.
- [x] Template, auto kirim, dan auto follow up tidak dihitung sebagai CS. Kalau pengirimnya tidak diketahui, balasan berikutnya ditinjau dulu.

### AB-07: Batas pengaman

Sebagai admin, saya ingin membatasi jumlah balasan, supaya biaya dan risiko terkendali.

- [x] Per kontak: 10 per jam dan 30 per hari. Lewat dari itu, kontak dijeda dan diserahkan ke CS.
- [x] Permintaan AI: 300 per hari untuk semua nomor. Semua batas bisa diubah.
- [x] Ada jeda 5 detik antar balasan di satu nomor.

### AB-08: Jeda auto balas

Sebagai CS, saya ingin menjeda AI untuk satu kontak atau satu nomor, supaya bisa menangani hal khusus.

- [x] Per kontak lewat pilihan CS di Chat atau Leads (CH-08); yang dijeda tampil di menu Auto balas dan bisa dilanjutkan.
- [x] `pause_auto_reply` (admin dan ChatGPT) menjeda kontak atau nomor sampai 365 hari, atau sampai dilanjutkan.

### AB-09: Mode testing

Sebagai admin, saya ingin mencoba auto balas dengan nomor sendiri, supaya pelanggan tidak terganggu.

- [x] Hanya nomor testing (maksimal 20) yang dibalas, walau bukan leads. STOP, jeda, dan batas tetap berlaku.
- [x] `reset_test_context` (admin dan ChatGPT) membuat AI menganggap obrolan nomor testing baru dimulai, tanpa menghapus riwayat. Hanya saat mode testing menyala.

### AB-10: Coba tanpa mengirim

Sebagai admin, saya ingin melihat jawaban AI untuk contoh pertanyaan, supaya bisa memperbaiki persona.

- [x] Kotak **Coba** dan `test_auto_reply` (admin dan ChatGPT) menunjukkan jawaban, keputusannya, dan apa yang saat ini menghalangi. Tidak ada yang terkirim.

### AB-11: Coba lagi balasan yang gagal

Sebagai CS, saya ingin AI menulis ulang balasan yang gagal, supaya tidak mengetik dari awal.

- [x] Paling lama 12 jam, dan hanya kalau belum dijawab, tidak ada pesan yang lebih baru, dan hasil sebelumnya bukan terkirim atau tidak pasti.
- [x] Teksnya ditunjukkan dulu dan bisa diubah. `retry_auto_reply` (admin dan ChatGPT) memakai dua langkah; dengan `lead_id`, AI menjawab semua pesan leads itu seperti CH-09.

### AB-12: Pantau dan atur lewat AI

Sebagai pemilik, saya ingin memeriksa dan mengatur auto balas dari Claude atau ChatGPT, supaya tidak perlu membuka dashboard.

- [x] Riwayat disimpan setahun: pesan, balasan, hasil, alasan, waktu, token, dan biaya. `auto_reply_history` juga menampilkan tahapannya; `auto_reply_status` menampilkan keadaan sekarang.
- [x] `configure_auto_reply` dan `toggle_auto_reply` (admin dan ChatGPT) mengubah pengaturan. Yang memperbanyak kiriman otomatis memakai dua langkah; mematikan langsung berlaku.
- [x] `dry_run` menunjukkan sebelum dan sesudahnya tanpa mengubah apa pun.

## Auto follow up

### AF-01: Follow up ditulis AI

Sebagai admin, saya ingin AI menulis pesan lanjutan untuk leads yang diam, supaya tidak ada yang terlupakan.

- [x] Bawaannya mati. Perlu penyedia AI dan persona, dan menyalakannya minta konfirmasi.
- [x] Hari ke-2, 4, dan 7 sejak pesan terakhir kita. Bisa diubah: 1 sampai 5 kali, antara hari ke-1 dan ke-28.
- [x] Jam aktif bawaan 08.00 sampai 20.00. Batas 100 draft per hari, bisa 1 sampai 1.000.
- [x] Sasaran: belum balas, Minat, atau keduanya. Orang yang chat duluan tidak ikut kecuali dicentang.
- [x] Tidak ikut: kontak STOP, nomor tanpa webhook, obrolan lebih dari 30 hari, dan leads dengan jadwal manual di masa depan.

### AF-02: Tinjau draft

Sebagai CS, saya ingin menyetujui, mengubah, atau membuang draft, supaya pesannya tepat.

- [x] Bawaannya **Tinjau dulu**. Draft yang dibuang tidak ditulis ulang sampai ada pesan baru dari kita.
- [x] Di mode **Kirim otomatis**, draft tetap ditinjau kalau memuat angka, link, atau isian di luar fakta, atau terlalu panjang.
- [x] Menyetujui dan membuang draft hanya bisa di dashboard.

### AF-03: Berhenti saat dibalas

Sebagai kontak, saya ingin tidak dikirimi follow up lagi setelah membalas, supaya tidak terasa seperti spam.

- [x] Riwayat dibaca ulang tepat sebelum kirim. Kalau kontak sudah membalas, draft dibuang, juga yang sudah disetujui.
- [x] Kalau riwayat tidak bisa dibaca, pesan tidak dikirim.

### AF-04: Kirim dengan aman

Sebagai admin, saya ingin follow up berbagi jeda dengan auto kirim, supaya nomor tidak terlalu sering mengirim.

- [x] Jeda per nomor dihitung bersama auto kirim, dan follow up didahulukan.
- [x] Kalau penyedia AI gagal, penulisan dicoba lagi 10 menit kemudian dan alasannya tampil. Hasil kirim yang tidak pasti tidak diulang.
- [x] Nomor telepon tidak dikirim ke penyedia AI, kecuali tertulis di dalam chat.

### AF-05: Atur follow up lewat AI

Sebagai pemilik, saya ingin mengatur auto follow up dari Claude atau ChatGPT, supaya cepat diubah.

- [x] `followup_status` menampilkan pengaturan dan draft.
- [x] `configure_followup`, `toggle_followup`, dan `test_followup` (simulasi) ada di admin dan ChatGPT. `dry_run` tersedia untuk dua yang pertama.
- [x] Dua langkah dipakai saat mode otomatis, atau kalau ada draft yang sudah disetujui dan akan ikut terkirim. Mematikan langsung berlaku.

## Rekap grup

### US-20: Rekap leads tiap jam ke grup

Sebagai admin, saya ingin rekap leads per nomor terkirim tiap jam ke grup internal, lengkap dengan leads yang perlu di-follow up, supaya tim tahu keadaan tanpa membuka dashboard.

- [x] Bawaannya mati, dan ada pratinjau yang tidak mengirim apa pun.
- [x] Berisi angka hari ini per nomor, antrian, status auto kirim, dan leads yang perlu di-follow up. Kontak STOP tidak ikut.
- [x] Tidak masuk statistik kirim dan tidak kena jeda kontak baru.

### US-21: Atur grup, jam, dan nomor pengirim

Sebagai admin, saya ingin memilih satu atau beberapa grup dari daftar, mengatur jam aktif, dan nomor cadangan serta melihat log kirimannya, supaya rekap tetap jalan saat nomor utama mati.

- [x] Cadangan dipakai kalau nomor utama mati atau WAHA menolak kirim. Kiriman yang hasilnya tidak pasti tidak diulang.
- [x] Yang pasti gagal dicoba lagi tiap 10 menit, paling banyak 3 kali per jam, dan hanya ke grup yang belum menerima.

### US-22: Rekap lewat Claude

Sebagai pemilik, saya ingin Claude bisa mengambil rekap per nomor dan riwayatnya, supaya bisa ditanyakan kapan saja.

- [x] `recap` untuk semua nomor atau satu nomor, dan `recap_history` untuk riwayat kirimannya. Keduanya hanya membaca.

## Intelijen leads

### IL-01: Urutkan leads yang paling menjanjikan

Sebagai CS, saya ingin tahu siapa yang perlu dihubungi dulu dan alasannya, supaya waktu terpakai untuk peluang terbaik.

- [x] Skor 0 sampai 100 dari aturan tetap, dan jumlah poin alasannya selalu sama dengan skor.
- [x] Closing = 100. STOP, Tidak minat, atau nomor tidak terdaftar = 0.
- [x] Bisa disaring per maksud (misalnya siap beli atau tanya harga) dan **Perlu ditangani**.
- [x] `list_hot_leads` memberi urutan yang sama; `get_lead_insight` memberi rincian satu leads.

### IL-02: Baca maksud balasan

Sebagai admin, saya ingin AI membaca maksud balasan leads, supaya tidak perlu membaca semua chat.

- [x] Bawaannya mati. Batas 200 analisis per hari (bisa sampai 5.000). Hanya leads yang pernah membalas; orang yang chat duluan dilewati kecuali dicentang.
- [x] Satu leads bisa dianalisis kapan saja dari panelnya atau dengan `analyze_lead` (admin dan ChatGPT).
- [x] Tidak mengirim pesan dan tidak mengubah status leads. Permintaan berhenti hanya dicatat kalau kutipannya nyata dan AI yakin; selain itu diserahkan ke orang.

### IL-03: Ingatan tentang kontak

Sebagai CS, saya ingin ringkasan dan fakta tiap kontak tersimpan, supaya obrolan berikutnya nyambung.

- [x] Diperbarui tiap analisis dan dipakai saat AI menulis follow up.
- [x] Bisa diubah di dashboard atau dengan `save_lead_memory` (admin dan ChatGPT). Ringkasan maksimal 600 karakter dan 15 fakta.

### IL-04: Tandai sudah ditangani

Sebagai CS, saya ingin menandai leads yang sudah saya tangani, supaya daftarnya hanya berisi yang tersisa.

- [x] Leads masuk daftar ini dari analisis AI atau dari workflow formulir (FR-21).
- [x] Selesai otomatis saat kita membalas, atau lewat **Sudah ditangani** dan `resolve_handover` (admin dan ChatGPT).

## Formulir

### FR-01: Daftar formulir

Sebagai admin, saya ingin melihat semua formulir di satu tempat, supaya tahu mana yang sedang dibuka dan berapa jawabannya.

- [x] Menu **Formulir** punya tab Semua formulir, Template, Jawaban, dan Analitik. Angka di menu adalah jumlah jawaban yang perlu perhatian.
- [x] Daftarnya menampilkan judul, jumlah pertanyaan, campaign, status, produk, jumlah jawaban, dan waktu diubah. Bisa dicari dan disaring per status; arsip tidak ikut kecuali dipilih.
- [x] Status: Draft, Terbit, Ditutup, Arsip. Formulir terbit yang isinya sudah diubah lagi diberi tanda.
- [x] **Salin** membuat formulir baru berstatus draft. Jawaban dan jadwalnya tidak ikut, dan workflow-nya dimatikan.
- [x] `list_forms` dan `get_form` membaca data yang sama; `duplicate_form` (admin dan ChatGPT) menyalin.

### FR-02: Mulai dari template

Sebagai admin, saya ingin memulai dari contoh yang sudah jadi, supaya tidak menyusun dari nol.

- [x] Ada 10: Kosong, Registrasi pelanggan, Minat produk, Permintaan pesanan, Permintaan konsultasi, Permintaan demo, Masukan pelanggan, Survei kepuasan, Kebutuhan sistem, dan Pendaftaran acara.
- [x] Semua isinya bisa diubah. Formulir baru selalu draft dan hanya menyimpan jawaban, tanpa workflow.
- [x] `list_form_templates` menampilkan daftarnya.

### FR-03: Susun pertanyaan

Sebagai admin, saya ingin menyusun pertanyaan sendiri, supaya formulirnya sesuai kebutuhan usaha.

- [x] Isian: teks singkat dan panjang, angka, email, telepon, nomor WhatsApp, alamat web, pilihan ganda, kotak centang, dropdown, pilih beberapa, dua jenis kisi, tanggal, jam, tanggal dan jam, unggah file, skala, bintang, persetujuan, dan isian tersembunyi yang nilainya diambil dari alamat.
- [x] Tata letak: judul, deskripsi, garis, gambar, dan teks informasi.
- [x] Pertanyaan bisa digeser atau dipindah dengan tombol (juga antar bagian), disalin, dan dihapus. Menghapus pertanyaan ikut menghapus aturan logika yang memakainya, dan ini diberitahukan.
- [x] Tersimpan otomatis, dan statusnya tampil. Kalau gagal, bisa dicoba lagi. Kalau formulirnya sudah diubah dari tempat lain, simpanan ditolak dan diminta memuat ulang.
- [x] Batas: 50 bagian, 300 pertanyaan, 200 pilihan per pertanyaan, dan 200 aturan logika. Formulir yang diarsipkan hanya bisa dibaca.

### FR-04: Aturan isian

Sebagai admin, saya ingin menentukan jawaban yang boleh diisi, supaya datanya rapi.

- [x] Wajib diisi, contoh isian, nilai awal, panjang teks, batas angka, jumlah pilihan, rentang tanggal, pola teks (regex), dan pesan kesalahan sendiri.
- [x] File: JPG, PNG, atau PDF, 1 sampai 16 MB (bawaan 5 MB).
- [x] Tiap pertanyaan bisa dihubungkan ke data leads: nama, nama usaha, nomor, email, alamat, produk, campaign, atau data lain. Hubungan ini dipakai FR-12 dan FR-20.
- [x] Aturan diperiksa lagi di server, bukan hanya di layar.

### FR-05: Pertanyaan bercabang

Sebagai admin, saya ingin pertanyaan muncul sesuai jawaban sebelumnya, supaya pengisi hanya melihat yang relevan.

- [x] Bisa menampilkan atau menyembunyikan pertanyaan dan bagian, melewati bagian, lompat ke bagian, atau langsung menyelesaikan formulir.
- [x] Syarat digabung dengan DAN atau ATAU, maksimal 20 per aturan. Syarat hanya dari pertanyaan sebelumnya dan lompatan hanya maju, jadi tidak bisa berputar.
- [x] Pertanyaan wajib yang tersembunyi tidak menghalangi kiriman, dan jawabannya tidak disimpan.

### FR-06: Atur penerimaan jawaban

Sebagai admin, saya ingin mengatur kapan dan berapa kali formulir boleh diisi, supaya jawaban terkendali.

- [x] Terima jawaban atau tidak, waktu buka dan tutup, batas jumlah jawaban, boleh mengisi lebih dari sekali, boleh mengubah jawaban, dan saringan robot.
- [x] Alamat formulir (3 sampai 80 karakter) bisa diganti; alamat lama tetap diarahkan ke yang baru. Kategori, produk, dan campaign bisa diisi.
- [x] Pesan setelah mengisi bisa ditulis sendiri, dan pengisi bisa diarahkan ke alamat `https` lain.
- [x] Pengaturan langsung berlaku tanpa menerbitkan ulang. Pertanyaan, penunjuk kemajuan, dan pesan setelah mengisi baru berubah setelah terbit.

### FR-07: Anonim atau dikenal

Sebagai admin, saya ingin memilih apakah pengisi harus dikenal, supaya survei bisa jujur dan pendaftaran tetap jelas orangnya.

- [x] Pilihan: anonim, boleh dikenal, atau wajib dikenal. Wajib dikenal perlu pertanyaan nomor WhatsApp yang wajib diisi.
- [x] Formulir anonim tidak boleh menanyakan identitas, tidak punya link personal, dan jawabannya tidak pernah terhubung ke leads.

### FR-08: Terbit dan versi

Sebagai admin, saya ingin perubahan baru tampil setelah saya terbitkan, supaya pengisi tidak melihat formulir setengah jadi.

- [x] Draft tidak bisa dibuka orang lain. Kelengkapannya diperiksa sebelum terbit, dan yang kurang disebutkan.
- [x] Tiap terbit dengan isi baru menjadi versi baru. Jawaban lama tetap ditampilkan dengan pertanyaan versinya sendiri.
- [x] Menerbitkan perubahan pada formulir yang ditutup tidak membukanya; pakai **Buka lagi**.
- [x] Riwayat menampilkan waktu, jumlah pertanyaan, dan jumlah jawaban tiap versi. **Kembalikan** mengisi draft dengan versi lama setelah konfirmasi; yang tayang tidak berubah sampai diterbitkan.
- [x] `get_form_versions` membaca. `restore_form_version` dan `publish_form` ada di admin dan ChatGPT; menerbitkan memakai dua langkah yang menampilkan alamat, pertanyaan, dan workflow.

### FR-09: Pratinjau formulir

Sebagai admin, saya ingin mencoba formulir sebelum terbit, supaya kesalahan ketahuan lebih dulu.

- [x] Menampilkan halaman pengisi yang sebenarnya dari isi draft, dalam ukuran komputer atau HP, atau di tab baru.
- [x] Berlaku 30 menit, dan jawaban percobaan tidak disimpan. Di aplikasi desktop, pratinjau dibuka di browser.

### FR-10: Tutup, arsipkan, hapus

Sebagai admin, saya ingin menghentikan formulir yang sudah selesai, supaya tidak ada jawaban susulan.

- [x] **Tutup** menghentikan jawaban baru dan bisa dibuka lagi. **Arsipkan** juga menyembunyikannya dari daftar; saat dikeluarkan dari arsip, formulir tetap tertutup (atau draft kalau belum pernah terbit).
- [x] **Hapus** minta konfirmasi. Formulir, link, dan jawabannya tidak bisa dibuka lagi dari mana pun, tetapi datanya masih tersimpan di database.
- [x] `close_form`, `reopen_form`, dan `archive_form` ada di admin dan ChatGPT. Menghapus dan mengeluarkan dari arsip hanya dari dashboard.

### FR-11: Bagikan link umum

Sebagai admin, saya ingin satu link untuk semua orang, supaya bisa dipasang di iklan atau media sosial.

- [x] Alamatnya `/f/<alamat formulir>`, bisa disalin atau dibuka dari tab **Bagikan**.
- [x] Asal pengisi dicatat kalau link diberi `utm_source` atau `src`.

### FR-12: Link personal

Sebagai CS, saya ingin membuat link khusus untuk satu leads, supaya jawabannya langsung terhubung ke orangnya.

- [x] Dibuat dari tab Bagikan atau panel leads untuk formulir yang sudah terbit. Berlaku 7, 14, 30, atau 90 hari (bawaan 30). Membuat link tidak mengirim apa pun.
- [x] Alamatnya acak dan tidak memuat nomor atau ID leads.
- [x] Data yang dipilih terisi otomatis. Nomor, email, dan alamat yang tersimpan hanya tampil tersamar, dan boleh dikosongkan kalau sudah benar.
- [x] Statusnya tampil dengan waktunya: dibuat, terkirim, dibuka, diisi, kedaluwarsa, atau dimatikan. Mesin pratinjau link tidak dihitung sebagai dibuka.
- [x] **Matikan** berlaku permanen, dengan konfirmasi.
- [x] `list_form_links` dan `get_form_link` membaca. `generate_form_link` (1 sampai 365 hari, atau tanpa batas) dan `revoke_form_link` ada di admin dan ChatGPT.

### FR-13: Kirim link personal lewat WhatsApp

Sebagai CS, saya ingin mengirim link personal ke leads-nya, supaya tidak menyalin manual.

- [x] Pesan bisa diubah dengan `{nama}` dan `{link}`; link ditambahkan kalau terhapus. Nomor pengirim bawaannya nomor pemegang leads.
- [x] Dua langkah: **Lihat pratinjau**, lalu **Kirim sekarang**. Begitu juga `send_form_link` (admin dan ChatGPT).
- [x] Cek nomor dan jeda kontak baru sama dengan US-08. Kontak STOP ditolak, dan diperiksa lagi tepat sebelum kirim.
- [x] Ditolak kalau link mati, kedaluwarsa, atau sudah diisi, kalau formulirnya tertutup, atau kalau alamat publik belum `https`.

### FR-14: Mengisi formulir

Sebagai pengisi, saya ingin mengisi formulir dari HP tanpa akun, supaya cepat selesai.

- [x] Tampil dengan nama, logo, dan warna usaha. Formulir panjang dibagi per bagian dengan tombol Lanjut dan Kembali.
- [x] Kesalahan ditunjukkan di isiannya. Kalau koneksi putus, jawaban tetap ada di layar, dan mengirim ulang tidak membuat jawaban ganda.
- [x] Kalau tidak bisa diisi, alasannya jelas: belum dibuka, sudah ditutup, penuh, link tidak berlaku, atau sudah pernah diisi.
- [x] Ada saringan robot tanpa teka-teki dan batas kiriman per alamat internet.
- [x] Kalau hanya boleh sekali, pengisian kedua ditolak per link, per nomor, dan per perangkat.
- [x] Butuh browser dengan JavaScript.

### FR-15: Unggah file di formulir

Sebagai pengisi, saya ingin melampirkan foto atau PDF, supaya bukti atau dokumennya ikut terkirim.

- [x] Jenis file dikenali dari isinya. Yang salah jenis atau terlalu besar ditolak.
- [x] File disimpan tertutup dan hanya bisa diambil dengan login admin. File yang tidak jadi dikirim dibuang setelah sehari.
- [x] File bisa diunduh dari jawaban di dashboard.

### FR-16: Ubah jawaban yang sudah dikirim

Sebagai pengisi, saya ingin memperbaiki jawaban saya, supaya tidak perlu mengisi dari awal.

- [x] Kalau diizinkan admin, link khusus muncul setelah mengirim, dan hanya pengisi yang memilikinya.
- [x] Jawaban lama tetap tersimpan di riwayat, dan status tinjauannya kembali Baru dan ditandai perlu perhatian.
- [x] Tidak bisa lagi kalau formulir ditutup atau izinnya dimatikan.

### FR-17: Baca jawaban

Sebagai CS, saya ingin membaca jawaban satu per satu, supaya bisa menindaklanjuti tiap orang.

- [x] Bisa per formulir atau semua formulir sekaligus, dalam tampilan Satu per satu atau Tabel, 50 per halaman.
- [x] Bisa dicari dari isi jawaban atau nama leads, disaring per status tinjauan, tag, tanggal, perlu perhatian, dan arsip, lalu diurutkan.
- [x] Per formulir ada juga Ringkasan per pertanyaan, yang menghitung jawabannya, termasuk pertanyaan yang sudah dihapus.
- [x] `list_form_responses` (bawaan 20, maksimal 100) dan `get_form_response` membaca data yang sama. Isi file tidak pernah diberikan lewat MCP.

### FR-18: Tinjau jawaban

Sebagai CS, saya ingin menandai jawaban yang sudah saya urus, supaya rekan tidak mengerjakannya dua kali.

- [x] Status Baru, Ditinjau, atau Selesai; tag (maksimal 20); catatan internal; dan arsip.
- [x] Jawaban baru ditandai perlu perhatian (bisa dimatikan per formulir). Tandanya hilang setelah ditinjau.
- [x] Jawaban bisa dihubungkan ke leads secara manual, kecuali di formulir anonim.
- [x] Menghapus jawaban beserta filenya bersifat permanen, minta konfirmasi, dan hanya dari dashboard.
- [x] `update_form_response_review` (admin dan ChatGPT) mengubah status, tag, catatan, arsip, dan leads-nya.

### FR-19: Ekspor jawaban

Sebagai admin, saya ingin mengunduh jawaban ke CSV atau Excel, supaya bisa diolah di luar.

- [x] Mengikuti saringan yang sedang dipakai, maksimal 20.000 jawaban, dengan kolom gabungan dari semua versi.
- [x] Isi yang bisa terbaca sebagai rumus diamankan. Tiap ekspor tercatat di audit log.
- [x] `export_form_responses` (admin dan ChatGPT) dibatasi 200 KB.

### FR-20: Data leads tidak ditimpa

Sebagai admin, saya ingin memeriksa perubahan data dari formulir, supaya data leads yang benar tidak hilang.

- [x] Hanya terjadi kalau workflow-nya mengisi data leads. Data yang kosong langsung diisi; yang berbeda menjadi usulan dengan pilihan **Pakai** atau **Abaikan**.
- [x] Nomor utama leads tidak pernah diganti dari formulir. Nomor berbeda yang diterima disimpan sebagai **Nomor lain**.
- [x] Usulan juga bisa diputuskan lewat `update_form_response_review`.

### FR-21: Tindakan otomatis setelah diisi

Sebagai admin, saya ingin jawaban tertentu langsung ditindaklanjuti sistem, supaya tidak memindahkan data manual.

- [x] Bawaannya kosong: jawaban hanya disimpan. Jawaban tetap tersimpan walau workflow mati atau gagal.
- [x] Berjalan saat jawaban dikirim, diubah, ditinjau, atau cocok dengan syarat. Maksimal 30 aturan dan 15 tindakan per aturan.
- [x] Tindakan: hubungkan ke leads, buat leads (nomor tidak dobel), isi data leads, tambah atau hapus tag, ubah status leads, serahkan ke CS, tandai perlu perhatian, masukkan ke Perlu ditangani (IL-04), jeda auto balas, analisis AI, dan panggil webhook.
- [x] Tidak ada tindakan yang mengirim WhatsApp.
- [x] Tindakan ke leads dilewati kalau jawabannya belum terhubung ke leads. Formulir anonim tidak bisa memakainya.
- [x] **Uji** dan `test_form_workflow` menunjukkan apa yang akan jalan tanpa menjalankannya.
- [x] `get_form_workflow` membaca. `configure_form_workflow` (admin dan ChatGPT) mengganti seluruh workflow dengan dua langkah.

### FR-22: Pantau workflow dan webhook

Sebagai admin, saya ingin tahu tindakan mana yang gagal, supaya bisa diulang.

- [x] Tiap tindakan tercatat: Menunggu, Berhasil, Dilewati, atau Gagal, beserta alasannya. `get_form_workflow_logs` membacanya.
- [x] Yang gagal dicoba sampai 5 kali dengan jeda makin lama. Setelah itu **Ulangi** menjalankan yang gagal saja.
- [x] Webhook hanya ke alamat `https` publik dan ditandatangani (`X-Form-Signature`). Kunci untuk memeriksanya bisa dilihat di dashboard.

### FR-23: Analisis jawaban dengan AI

Sebagai CS, saya ingin AI merangkum jawaban, supaya cepat tahu yang penting.

- [x] Hasilnya ringkasan, fakta beserta pertanyaan sumbernya, saran, prioritas, dan usulan tag. Hanya disimpan; tidak menjalankan tindakan apa pun.
- [x] Dijalankan per jawaban, atau otomatis tiap jawaban baru (bawaannya mati). Petunjuk tambahan bisa ditulis per formulir.
- [x] Memakai penyedia AI utama, maksimal 200 per hari. Isian nomor, email, alamat, dan file tidak dikirim ke penyedia AI.
- [x] Kalau gagal, alasannya tampil dan bisa diulang.
- [x] `analyze_form_response` (satu) dan `analyze_form_responses` (maksimal 20) ada di admin dan ChatGPT.

### FR-24: Analitik formulir

Sebagai admin, saya ingin melihat hasil tiap formulir dan semuanya sekaligus, supaya tahu mana yang efektif.

- [x] Jumlah jawaban, orang yang dikenal, kali dibuka, persentase dibuka lalu diisi, link personal (terkirim, dibuka, diisi), dan keberhasilan workflow.
- [x] Rincian per formulir, produk, campaign, sumber leads, dan jalur masuk, serta tren 7, 30, 90, atau 365 hari. Angka lain dihitung sejak awal, termasuk jawaban yang diarsipkan.
- [x] Pengisi anonim tidak dihitung sebagai orang yang dikenal.
- [x] `get_form_analytics` memberikan angka yang sama untuk satu atau semua formulir.

### FR-25: Formulir di panel leads

Sebagai CS, saya ingin melihat formulir yang pernah diisi satu leads, supaya paham kebutuhannya sebelum membalas.

- [x] Bagian **Formulir** di panel berisi link personal, jawaban, ringkasan AI, catatan, tag, data tambahan, dan riwayatnya.
- [x] Link personal bisa dibuat, dikirim, disalin, dan dimatikan dari sini.
- [x] `get_lead_form_responses` membaca data yang sama.

### FR-26: Buat dan ubah formulir lewat AI

Sebagai pemilik, saya ingin meminta Claude atau ChatGPT membuat formulir, supaya tidak menyusunnya satu per satu.

- [x] `create_form` (admin dan ChatGPT) membuat formulir lengkap dalam satu panggilan atau dari template, selalu sebagai draft.
- [x] `update_form` mengubah isi dan pengaturan. Isi masuk ke draft; pengaturan dan alamat langsung berlaku, sama seperti di dashboard.
- [x] `add_form_field`, `update_form_field`, `duplicate_form_field`, `delete_form_field`, `reorder_form_fields`, dan `configure_form_logic` mengubah draft. Tidak ada yang tampil ke pengisi sebelum `publish_form` disetujui.

### FR-27: Masa simpan jawaban

Sebagai admin, saya ingin jawaban lama terhapus sendiri, supaya data pribadi tidak disimpan lebih lama dari perlunya.

- [x] Bawaannya disimpan terus. Kalau diatur, jawaban yang melewati batas hari dihapus permanen beserta filenya, dan tercatat di audit log.
- [x] Berlaku juga untuk formulir yang sudah dihapus.

## Biaya AI, audit, dan pemantauan

### BA-01: Lihat biaya AI

Sebagai admin, saya ingin melihat biaya AI per kegunaan dan model, supaya pengeluaran terkendali.

- [x] Permintaan, error, token, waktu rata-rata, dan biaya untuk 1, 7, 30, atau 90 hari terakhir.
- [x] Analisis formulir (FR-23) ikut dihitung.
- [x] Permintaan yang harganya belum diisi disebutkan terpisah, tidak dianggap gratis.
- [x] `ai_usage` memberikan ringkasan yang sama.

### BA-02: Audit log

Sebagai admin, saya ingin tahu siapa mengubah apa, supaya kesalahan bisa ditelusuri.

- [x] Mencatat waktu, pelaku (dashboard, MCP, MCP admin, ChatGPT, sistem, atau workflow formulir), tindakan, dan berhasil atau gagal. Login yang salah ikut tercatat.
- [x] Isi pesan dan API key tidak dicatat. Disimpan setahun.
- [x] `audit_log` hanya ada di server admin.

### MN-01: Cek kesehatan sistem lewat AI

Sebagai pemilik, saya ingin bertanya "semuanya jalan?" ke AI, supaya masalah cepat ketahuan.

- [x] `system_status` memeriksa semua bagian, menyebut masalahnya, dan cara memperbaikinya.
- [x] `webhook_status` menampilkan webhook dan pesan pelanggan terakhir tiap nomor.
- [x] Semuanya hanya membaca; key dan rahasia tidak pernah ditampilkan.

### MN-02: Tahu kenapa AI tidak membalas

Sebagai pemilik, saya ingin tahu kenapa satu orang tidak dibalas AI, supaya bisa langsung diperbaiki.

- [x] `get_lead_ai_status` menjelaskan penghalang untuk satu leads.
- [x] `queue_status` menampilkan antrean dan alasan tidak terkirim, bawaan 24 jam dan maksimal 30 hari.

### MN-03: Pantau keandalan AI

Sebagai pemilik, saya ingin melihat kecepatan dan error AI, supaya tahu kapan harus ganti model.

- [x] `ai_usage_stats` menampilkan token, biaya, waktu, dan 10 error terakhir, bawaan 7 hari dan maksimal 365 hari.

## Claude dan ChatGPT (MCP)

### US-18: Claude membaca dan memperbarui data

Sebagai pemilik, saya ingin Claude membaca chat, mencari leads, dan memperbarui datanya, supaya follow up lebih cepat.

- [x] Server harian punya 49 tool, admin 99, dan ChatGPT 97. Rinciannya di [tabel tool](#tool-mcp-ke-story).
- [x] Tiap pemakaian tool yang mengubah data tercatat di audit log.

### US-19: Pratinjau sebelum mengirim

Sebagai pemilik, saya ingin Claude selalu menunjukkan pratinjau sebelum mengirim pesan, supaya tidak ada yang terkirim tanpa persetujuan saya.

- [x] `send_message` memakai dua langkah. Kode yang kedaluwarsa atau sudah dipakai ditolak.
- [x] Tujuannya nomor atau ID leads. Tanpa menyebut nomor pengirim, dipakai nomor pemegang leads.
- [x] Jeda kontak baru dan penolakan nomor tidak terdaftar sama dengan US-08.
- [x] Server hanya memastikan pratinjau dibuat lebih dulu. Persetujuan pemilik tetap bergantung pada AI dan konfirmasi tool di aplikasinya, jadi konfirmasi itu jangan dimatikan.

### MC-01: Sambungkan Claude

Sebagai pemilik, saya ingin menyalin alamat dan token dari dashboard, supaya mudah menyambungkan Claude.

- [x] Menu **Akses MCP** menampilkan alamat, token (disamarkan sampai dibuka), perintah Claude Code, dan alamat khusus claude.ai.
- [x] Token harian ditolak di server admin. Token yang salah ditolak.
- [x] Token diganti di server, bukan dari dashboard.

### CG-01: Sambungkan ChatGPT

Sebagai pemilik, saya ingin menyambungkan ChatGPT dengan login biasa, supaya tidak perlu menyalin token.

- [x] Menu **ChatGPT** menampilkan alamat dan langkahnya. Login memakai akun admin, lalu **Izinkan**.
- [x] Menyala otomatis kalau alamat publik memakai `https`. Kalau dimatikan atau pengaturannya salah, alasannya tampil dan bagian lain tetap jalan.
- [x] Percobaan login dibatasi 5 per menit.

### CG-02: Putuskan sambungan

Sebagai pemilik, saya ingin memutus sambungan ChatGPT, supaya aksesnya bisa dihentikan kapan saja.

- [x] Daftar sambungan menampilkan nama, waktu tersambung, dan terakhir dipakai. **Putuskan** langsung berlaku.
- [x] Mengganti username atau password admin memutus semua sambungan.

### CG-03: Scan QR di ChatGPT

Sebagai pemilik, saya ingin scan QR nomor baru langsung di ChatGPT, supaya tidak berpindah aplikasi.

- [x] `get_session_qr` menampilkan QR yang memperbarui diri tiap 20 detik, dan berhenti saat tersambung atau setelah 10 menit.
- [x] `get_session_status` hanya dipakai tampilan QR itu, tidak ditawarkan ke AI.

## Pengaturan umum

### PU-01: Nama usaha di semua halaman

Sebagai admin, saya ingin memakai nama usaha saya sendiri, supaya dashboard dan formulir terlihat milik saya.

- [x] Nama brand, nama aplikasi, tagline, dan deskripsi dipakai di login, menu, judul tab, halaman depan, dan formulir.
- [x] Perubahan baru berlaku setelah **Simpan**, dan bisa dibatalkan. Tidak perlu menyalakan ulang server, kecuali nama yang terlihat di ChatGPT.
- [x] Kolom kosong memakai nilai cadangan.
- [x] Zona waktu (WIB, WITA, WIT) hanya dipakai untuk ekspor jawaban formulir. Pilihan bahasa hanya menandai bahasa isi formulir untuk mesin pencari dan pembaca layar; tombolnya tetap bahasa Indonesia.

### PU-02: Logo dan warna

Sebagai admin, saya ingin memasang logo dan warna usaha, supaya pengisi formulir mengenali saya.

- [x] Logo, logo untuk latar gelap, favicon (persegi, minimal 32 × 32), dan gambar pratinjau link.
- [x] Hanya JPG dan PNG, maksimal 2 MB, dengan paling banyak 50 gambar tersimpan. Data tersembunyi di dalam gambar dibuang.
- [x] Warna utama dan kedua digelapkan otomatis kalau tulisan putih di atasnya sulit dibaca.
- [x] Contoh tampilan muncul sebelum disimpan.

### PU-03: Kontak bantuan dan footer

Sebagai pengisi, saya ingin tahu harus bertanya ke mana, supaya tidak bingung saat mengisi.

- [x] Email dan nomor WhatsApp bantuan tampil di bawah formulir.
- [x] Teks footer dan hak cipta tampil di formulir dan halaman login.

### PU-04: Alamat publik dan pratinjau link

Sebagai admin, saya ingin link formulir memakai domain saya, supaya lebih dipercaya.

- [x] Alamat harus `https` dan benar-benar mengarah ke sistem ini; kalau tidak, ditolak. Kalau kosong, dipakai alamat dari pemasangan (`PUBLIC_URL`).
- [x] Link yang sudah tersebar tetap memakai domain lamanya, jadi domain itu harus tetap diarahkan ke sini.
- [x] Judul, deskripsi, dan gambar bawaan untuk pratinjau link bisa diisi.

### PU-05: Halaman hukum

Sebagai admin, saya ingin menampilkan kebijakan privasi dan ketentuan, supaya pengisi tahu datanya dipakai untuk apa.

- [x] Bisa memakai alamat `https` yang sudah ada, atau menulis teksnya langsung. Teks itu tampil di `/kebijakan-privasi` dan `/ketentuan`.
- [x] Link-nya tampil di bawah formulir.

### PU-06: Atur branding lewat AI

Sebagai pemilik, saya ingin meminta AI mengganti nama, warna, atau logo, supaya tidak perlu membuka dashboard.

- [x] `get_global_settings` dan `list_brand_assets` membaca; `preview_global_settings` menunjukkan hasilnya tanpa menyimpan.
- [x] `update_global_settings` dan `remove_brand_asset` (admin dan ChatGPT) memakai dua langkah. Kalau gambar yang dihapus sedang dipakai, tampilannya kembali ke cadangan.
- [x] `upload_brand_asset` (admin dan ChatGPT) menerima base64 atau link `https`. Gambarnya belum tampil sampai dipasang.
- [x] Tidak mengubah persona, fakta, atau pengaturan otomatis.

## Login, aplikasi, dan pemasangan

### SY-01: Masuk dan keluar

Sebagai admin, saya ingin dashboard dilindungi login, supaya data pelanggan aman.

- [x] Satu akun admin dengan password terenkripsi satu arah. Login salah ditunda 1 detik.
- [x] Sesi berlaku 8 jam (bisa diatur), tetap ada setelah halaman dimuat ulang, dan berlaku di semua tab. Keluar di satu tab mengeluarkan semua tab.
- [x] Kalau sesi habis, halaman login muncul dengan penjelasan.

### SY-02: Dashboard di browser dan desktop

Sebagai admin, saya ingin memakai tampilan yang sama di browser atau aplikasi desktop, supaya bebas memilih.

- [x] Dashboard web ada di `/dashboard/`. Aplikasi desktop meminta alamat server, yang wajib `https` kecuali di komputer sendiri.
- [x] Aplikasi desktop tidak menyimpan password atau token di disk; hanya alamat server dan username.
- [x] Kalau belum ada server WAHA, dashboard langsung membuka menu Server WAHA.

### SY-03: Pasang di server

Sebagai admin, saya ingin memasang sistem dengan satu perintah, supaya tidak perlu menyiapkan semuanya manual.

- [x] Skrip pemasangan menyiapkan Docker, token acak, password admin (minimal 10 karakter), firewall, WAHA, dan HTTPS.
- [x] Aman dijalankan ulang: pengaturan dan data lama tidak ditimpa.

## Halaman dashboard ke story

| Halaman | Story |
| --- | --- |
| Login dan Keluar | SY-01, SY-02 |
| Ringkasan | US-15 |
| Chat | KF-01 sampai KF-06, US-08, US-09, CH-01 sampai CH-09, NW-01, FR-25 |
| Follow up hari ini | US-10, US-05, FR-25 |
| Leads | US-01 sampai US-07, LD-01, LD-02, CH-08, AK-01, US-14, IL-01 sampai IL-04, ST-02, ST-03, FR-12, FR-13, FR-25 |
| Intelijen leads | IL-01 sampai IL-04 |
| Formulir | FR-01 sampai FR-24, FR-27 |
| Kontak STOP | ST-01 sampai ST-03 |
| Template pesan | US-11 |
| File siap kirim | KF-06 |
| Auto kirim | US-12, US-13, US-14, AK-01 |
| Auto follow up | AF-01 sampai AF-04, AI-02 |
| Auto balas | AB-01 sampai AB-11 |
| Persona | PS-01 |
| Rekap grup | US-20, US-21 |
| Nomor WhatsApp | US-16, US-17 |
| Server WAHA | US-17, NW-01 |
| Penyedia AI | AI-01 sampai AI-03 |
| ChatGPT | CG-01, CG-02 |
| Akses MCP | MC-01 |
| Biaya AI & audit | BA-01, BA-02 |
| Pengaturan umum | PU-01 sampai PU-05 |
| Halaman formulir untuk pengisi (tanpa login) | FR-14 sampai FR-16, PU-02, PU-03, PU-05 |

## Tool MCP ke story

"Semua" berarti ada di server harian, admin, dan ChatGPT.

| Tool | Ada di | Story |
| --- | --- | --- |
| `list_accounts` | Semua | US-16 |
| `list_chats` | Semua | NW-03 |
| `read_chat` | Semua | NW-03 |
| `find_unreplied` | Semua | US-09 |
| `send_message` | Semua | US-19, KF-07 |
| `list_files` | Semua | KF-07 |
| `upload_file` | Semua | KF-08 |
| `import_leads` | Semua | US-02 |
| `list_leads` | Semua | US-04 |
| `get_lead` | Semua | US-05 |
| `update_lead` | Semua | US-05, US-10 |
| `list_followups` | Semua | US-10 |
| `check_number` | Semua | US-14 |
| `check_numbers` | Semua | US-14 |
| `list_templates` | Semua | US-11 |
| `render_template` | Semua | US-11 |
| `autosend_status` | Semua | US-12, US-13 |
| `stats` | Semua | US-15 |
| `recap` | Semua | US-22 |
| `recap_history` | Semua | US-21, US-22 |
| `list_ai_providers` | Semua | AI-03 |
| `check_ai_health` | Semua | AI-03 |
| `list_ai_models` | Semua | AI-03 |
| `list_personas` | Semua | PS-02 |
| `followup_status` | Semua | AF-05 |
| `auto_reply_status` | Semua | AB-12 |
| `auto_reply_history` | Semua | AB-12 |
| `list_hot_leads` | Semua | IL-01 |
| `get_lead_insight` | Semua | IL-01 |
| `ai_usage` | Semua | BA-01 |
| `ai_usage_stats` | Semua | MN-03 |
| `system_status` | Semua | MN-01 |
| `webhook_status` | Semua | MN-01 |
| `queue_status` | Semua | MN-02 |
| `get_lead_ai_status` | Semua | MN-02 |
| `get_global_settings` | Semua | PU-06 |
| `preview_global_settings` | Semua | PU-06 |
| `list_brand_assets` | Semua | PU-06 |
| `list_forms` | Semua | FR-01 |
| `get_form` | Semua | FR-01 |
| `list_form_templates` | Semua | FR-02 |
| `get_form_versions` | Semua | FR-08 |
| `get_form_workflow` | Semua | FR-21 |
| `test_form_workflow` | Semua | FR-21 |
| `get_form_workflow_logs` | Semua | FR-22 |
| `list_form_links` | Semua | FR-12 |
| `get_form_link` | Semua | FR-12 |
| `list_form_responses` | Semua | FR-17 |
| `get_form_response` | Semua | FR-17 |
| `get_lead_form_responses` | Semua | FR-25 |
| `get_form_analytics` | Semua | FR-24 |
| `create_session` | Admin, ChatGPT | US-16 |
| `start_session` | Admin, ChatGPT | US-16 |
| `restart_session` | Admin, ChatGPT | US-16 |
| `set_chat_store` | Admin, ChatGPT | NW-01 |
| `delete_session` | Admin, ChatGPT | NW-02 |
| `delete_leads` | Admin, ChatGPT | LD-03 |
| `save_template` | Admin, ChatGPT | US-11 |
| `select_ai` | Admin, ChatGPT | AI-02 |
| `save_persona` | Admin, ChatGPT | PS-02 |
| `configure_auto_reply` | Admin, ChatGPT | AB-12, AB-09 |
| `toggle_auto_reply` | Admin, ChatGPT | AB-12 |
| `test_auto_reply` | Admin, ChatGPT | AB-10 |
| `pause_auto_reply` | Admin, ChatGPT | AB-08 |
| `retry_auto_reply` | Admin, ChatGPT | AB-11, CH-09 |
| `reset_test_context` | Admin, ChatGPT | AB-09 |
| `configure_followup` | Admin, ChatGPT | AF-05 |
| `toggle_followup` | Admin, ChatGPT | AF-05 |
| `test_followup` | Admin, ChatGPT | AF-05 |
| `analyze_lead` | Admin, ChatGPT | IL-02 |
| `save_lead_memory` | Admin, ChatGPT | IL-03 |
| `resolve_handover` | Admin, ChatGPT | IL-04 |
| `update_global_settings` | Admin, ChatGPT | PU-06 |
| `upload_brand_asset` | Admin, ChatGPT | PU-06 |
| `remove_brand_asset` | Admin, ChatGPT | PU-06 |
| `create_form` | Admin, ChatGPT | FR-26, FR-02 |
| `update_form` | Admin, ChatGPT | FR-26, FR-06 |
| `duplicate_form` | Admin, ChatGPT | FR-01 |
| `publish_form` | Admin, ChatGPT | FR-08, FR-26 |
| `close_form` | Admin, ChatGPT | FR-10 |
| `reopen_form` | Admin, ChatGPT | FR-10 |
| `archive_form` | Admin, ChatGPT | FR-10 |
| `restore_form_version` | Admin, ChatGPT | FR-08 |
| `add_form_field` | Admin, ChatGPT | FR-26, FR-03 |
| `update_form_field` | Admin, ChatGPT | FR-26, FR-03 |
| `delete_form_field` | Admin, ChatGPT | FR-26, FR-03 |
| `duplicate_form_field` | Admin, ChatGPT | FR-26, FR-03 |
| `reorder_form_fields` | Admin, ChatGPT | FR-26, FR-03 |
| `configure_form_logic` | Admin, ChatGPT | FR-26, FR-05 |
| `configure_form_workflow` | Admin, ChatGPT | FR-21 |
| `generate_form_link` | Admin, ChatGPT | FR-12 |
| `revoke_form_link` | Admin, ChatGPT | FR-12 |
| `send_form_link` | Admin, ChatGPT | FR-13 |
| `update_form_response_review` | Admin, ChatGPT | FR-18, FR-20 |
| `analyze_form_response` | Admin, ChatGPT | FR-23 |
| `analyze_form_responses` | Admin, ChatGPT | FR-23 |
| `export_form_responses` | Admin, ChatGPT | FR-19 |
| `get_qr` | Admin | US-16 |
| `set_webhook` | Admin | US-17 |
| `stop_session` | Admin | US-16 |
| `audit_log` | Admin | BA-02 |
| `get_session_qr` | ChatGPT | CG-03, US-16 |
| `get_session_status` | ChatGPT | CG-03 |
