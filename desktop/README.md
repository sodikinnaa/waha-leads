# Aplikasi desktop admin

Aplikasi desktop untuk mengelola leads dan nomor WhatsApp di backend waha-leads. Dibuat dengan [Wails v2](https://wails.io) (Go + React), komponen bergaya shadcn/ui, dan Tailwind.

Halaman:

- **Follow up hari ini**: leads yang jadwalnya hari ini atau sudah lewat, yang telat ditandai merah.
- **Leads**: tab per status dengan jumlahnya, pencarian, impor CSV, dan panel detail (ubah status, atur jadwal follow up, tambah catatan, lihat riwayat chat).
- **Server WAHA**: tambah, ubah alamat atau API key, dan hapus server WAHA. Koneksi dites sebelum disimpan; kalau WAHA belum menyala, bisa tetap disimpan tanpa tes.
- **Nomor WhatsApp**: status tiap sesi di tiap server, tambah nomor dengan QR yang diperbarui otomatis, restart, matikan, dan logout dengan konfirmasi.

Login pakai username dan password admin dari backend (`ADMIN_USERNAME`, `ADMIN_PASSWORD_HASH`). Token login hanya disimpan di memori aplikasi. Yang disimpan di disk hanya alamat server dan username terakhir.

## Build

Butuh Go 1.26+, Node 20+, dan Wails CLI:

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
cd desktop
wails build            # hasilnya di build/bin/
```

Di Linux, pasang dulu `libgtk-3-dev` dan `libwebkit2gtk-4.1-dev`, lalu build dengan `wails build -tags webkit2_41`. Di Windows butuh WebView2 (biasanya sudah ada).

## Mengerjakan tampilan tanpa backend

```bash
cd desktop/frontend
npm install
npm run dev
```

Kalau dibuka di browser biasa, aplikasi memakai data contoh fiktif (`src/lib/mock.ts`) dan password apa saja bisa masuk.

## Tes

**Sambungan ke backend** (fungsi Go yang dipakai tampilan, ke backend yang sedang jalan dan WAHA asli). Tes ini membuat server `e2edesk` dan satu sesi, lalu menghapusnya. Tidak ada pesan WhatsApp yang terkirim, dan pengaturan aplikasi di komputer kamu tidak tersentuh.

```bash
cd desktop
E2E_BASE_URL=https://leads.example.com E2E_ADMIN_PASS=... \
E2E_WAHA_URL=http://waha:3000 E2E_WAHA_KEY=... \
E2E_WAHA_DIRECT_URL=...   # opsional: alamat WAHA dari komputer ini, supaya sesi tes ikut dihapus
go test -tags e2e -v .
```

**Interaksi tampilan** (mode contoh, tanpa backend): ubah status, simpan catatan, jadwal follow up, pencarian, tab status, kelola nomor dan server, keluar.

```bash
cd desktop/frontend
npm run build && (npx vite preview --port 4173 &)
pip install playwright && python -m playwright install chromium   # sekali saja
python tests/ui_check.py
```

## Warna brand

Warna masih sementara (hijau tua `#0f5c4c` di atas kertas krem). Ganti di `frontend/src/index.css` bagian `@theme` dengan warna dan font brand kamu. Nama yang tampil di aplikasi diatur lewat `VITE_BRAND_NAME` saat build (default `WAHA Leads`).
