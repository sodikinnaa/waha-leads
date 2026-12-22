# User story waha-leads

"Admin" adalah pemilik atau tim yang memakai dashboard.

| Kelompok | Kode | Status |
| --- | --- | --- |
| Kirim file, versi pertama | KF-01 sampai KF-05 | Selesai di kode; belum diuji dengan nomor WhatsApp asli |
| Kirim file lanjutan | KF-06 sampai KF-08 | Selesai di kode; belum diuji dengan nomor WhatsApp asli |
| Tanggal dibuat di tabel leads | US-01 | Belum dikerjakan |
| Fitur yang sudah ada | US-02 sampai US-19 | Ada di kode |

## Kirim file: versi pertama

### KF-01: Kirim file dari halaman Chat

Sebagai admin, saya ingin melampirkan gambar atau PDF di chat, supaya bisa mengirim brosur, price list, atau invoice tanpa membuka HP.

- [x] Ada tombol lampiran di samping kotak pesan. File juga bisa ditarik ke chat atau ditempel (paste).
- [x] Format: JPG, PNG, dan PDF, satu file per kiriman, maksimal 16 MB.
- [x] Gambar tampil sebagai foto di WhatsApp, dan PDF tampil sebagai dokumen dengan nama file aslinya.

### KF-02: Pratinjau sebelum kirim

Sebagai admin, saya ingin melihat file, caption, dan tujuannya sebelum terkirim, supaya tidak salah file atau salah orang.

- [x] Pratinjau menampilkan gambar atau nama file, ukuran, nama leads, dan nomor pengirim.
- [x] Caption boleh kosong.
- [x] File baru terkirim setelah admin menekan **Kirim**, dan bisa dibatalkan.

### KF-03: Status dan kegagalan jelas

Sebagai admin, saya ingin tahu file terkirim atau gagal, supaya tidak mengirim dua kali.

- [x] Selama proses kirim, tombol kirim terkunci.
- [x] Kalau gagal, alasannya tampil: file terlalu besar, format tidak didukung, atau nomor terputus.
- [x] Setelah gagal, file dan caption tetap ada untuk dicoba lagi.

### KF-04: Tercatat di riwayat chat

Sebagai admin, saya ingin file yang saya kirim muncul di riwayat chat, supaya tahu apa yang sudah diterima leads.

- [x] Riwayat menampilkan nama file, caption, dan waktu kirim.
- [x] File yang sudah dikirim bisa dibuka lagi dari riwayat.
- [x] Status leads yang belum dichat naik jadi **Sudah dichat**, sama seperti kirim teks.

### KF-05: Aturan aman tetap berlaku

Sebagai admin, saya ingin kirim file mengikuti jeda yang sama dengan teks, supaya nomor tidak mudah diblokir.

- [x] Jeda untuk kontak yang belum pernah membalas juga berlaku untuk file.

## Kirim file: lanjutan

### KF-06: File siap pakai

Sebagai admin, saya ingin menyimpan file yang sering dikirim, supaya tidak mengunggah brosur yang sama berulang kali.

### KF-07: Kirim file lewat Claude

Sebagai admin, saya ingin meminta Claude mengirim file yang sudah tersimpan, dengan pratinjau dan persetujuan saya dulu, supaya follow up lebih cepat.

### KF-08: Tambah file lewat Claude

Sebagai admin, saya ingin memberi Claude link file lalu memintanya disimpan, supaya tidak perlu membuka dashboard.

- [x] `upload_file` menerima nama dan link `https`; link Google Drive yang dibagikan publik ikut didukung.
- [x] `upload_file` juga menerima isi file sebagai base64; file rusak atau terpotong ditolak.
- [x] Format dan batas ukuran sama seperti unggah dari dashboard.
- [x] Menyimpan file tidak mengirim apa pun.
- [x] Link ke alamat internal ditolak.

### Di luar cakupan

File di auto kirim, voice note, video, dan menampilkan file yang dikirim leads.

## Tanggal dibuat di tabel leads

### US-01: Kolom Dibuat

Sebagai admin, saya ingin melihat kapan leads dibuat di tabel Leads, supaya tahu mana yang baru dan mana yang sudah lama.

- [ ] Ada kolom **Dibuat** berisi tanggal dan jam WIB, contoh: `22 Des 2026, 14:30`.
- [ ] Leads dari CSV memakai waktu impor. Leads dari WhatsApp memakai waktu pertama kali tercatat di sistem.
- [ ] Leads lama juga tampil tanggalnya, karena datanya sudah tersimpan di database.
- [ ] Tanggal tidak berubah saat leads diedit, dipindah nomor, atau membalas.

Belum diputuskan: apakah tabel juga perlu bisa diurutkan dari yang terbaru dibuat. Sekarang urutannya berdasarkan leads yang terakhir diperbarui.

## Fitur yang sudah ada

### Leads

- **US-02:** Sebagai admin, saya ingin mengimpor leads dari CSV, supaya tidak mengetik satu per satu.
- **US-03:** Sebagai admin, saya ingin nomor baru yang mengirim WhatsApp otomatis jadi leads, supaya tidak ada yang terlewat.
- **US-04:** Sebagai admin, saya ingin mencari dan menyaring leads (status, label, nomor WA, pesan), supaya cepat menemukan yang perlu ditangani.
- **US-05:** Sebagai admin, saya ingin mengubah status, label, catatan, dan nomor pemegang leads, supaya datanya sesuai kondisi terakhir.
- **US-06:** Sebagai admin, saya ingin status berubah otomatis saat pesan terkirim atau dibalas, supaya tidak perlu memperbaruinya manual.
- **US-07:** Sebagai admin, saya ingin mencentang banyak leads lalu mengisi pesan atau memindahkan nomornya sekaligus, supaya hemat waktu.

### Chat dan follow up

- **US-08:** Sebagai admin, saya ingin membaca dan membalas chat teks dari dashboard, supaya tidak perlu membuka HP.
- **US-09:** Sebagai admin, saya ingin melihat chat yang belum dibalas, supaya leads tidak menunggu lama.
- **US-10:** Sebagai admin, saya ingin menjadwalkan follow up dan melihat yang jatuh tempo atau telat, supaya tidak lupa menghubungi.

### Auto kirim

- **US-11:** Sebagai admin, saya ingin membuat template dengan isian seperti `{nama}`, supaya pesan terasa personal.
- **US-12:** Sebagai admin, saya ingin pesan pertama terkirim otomatis bergiliran dari beberapa nomor, supaya calon leads terhubungi tanpa kirim manual.
- **US-13:** Sebagai admin, saya ingin mengatur jeda dan jam aktif tiap nomor, supaya risiko diblokir berkurang.
- **US-14:** Sebagai admin, saya ingin mengecek apakah nomor terdaftar di WhatsApp, supaya tidak mengirim ke nomor mati.

### Pemantauan dan pengaturan

- **US-15:** Sebagai admin, saya ingin melihat ringkasan harian (terkirim, gagal, balasan, leads baru), supaya tahu hasil tiap nomor.
- **US-16:** Sebagai admin, saya ingin menambah nomor lewat scan QR serta menyalakan, me-restart, atau mematikannya, supaya tidak perlu masuk ke server.
- **US-17:** Sebagai admin, saya ingin mengelola server WAHA dan webhook tiap nomor, supaya chat masuk tercatat.

### Claude (MCP)

- **US-18:** Sebagai admin, saya ingin Claude membaca chat, mencari leads, dan memperbarui datanya, supaya follow up lebih cepat.
- **US-19:** Sebagai admin, saya ingin Claude selalu menunjukkan pratinjau sebelum mengirim pesan, supaya tidak ada yang terkirim tanpa persetujuan saya.

### Rekap grup

- **US-20:** Sebagai admin, saya ingin rekap leads per nomor terkirim tiap jam ke grup internal, lengkap dengan leads yang perlu di-follow up, supaya tim tahu keadaan tanpa membuka dashboard.
- **US-21:** Sebagai admin, saya ingin memilih satu atau beberapa grup dari daftar, mengatur jam aktif, dan nomor cadangan serta melihat log kirimannya, supaya rekap tetap jalan saat nomor utama mati.
- **US-22:** Sebagai admin, saya ingin Claude bisa mengambil rekap per nomor dan riwayatnya, supaya bisa ditanyakan kapan saja.
