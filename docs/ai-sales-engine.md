# AI Sales Intelligence Engine: audit dan rencana

Dokumen kerja untuk mengembangkan GemariLeads dari CRM WhatsApp menjadi AI Sales Agent. Status tiap tahap diperbarui di sini.

## 1. Audit sistem

### Arsitektur

| Lapisan | Paket | Tugas |
| --- | --- | --- |
| HTTP | `internal/httpapi` | API admin, webhook WAHA, endpoint MCP |
| MCP | `internal/mcptools` | Tools untuk Claude dan ChatGPT |
| Logika | `internal/app` | Kirim pesan, auto kirim, auto follow up, inbox |
| Klien AI | `internal/ai` | Penyedia berformat OpenAI |
| Klien WAHA | `internal/waha` | WhatsApp HTTP API |
| Data | `internal/store` | SQLite, satu file, satu koneksi |
| OAuth ChatGPT | `internal/chatgpt` | Modul mandiri |

Satu proses melayani satu perusahaan. Satu objek `app.App` memegang satu `store.Store`, dan tidak ada variabel global yang menyimpan data pelanggan.

### Kebutuhan dibandingkan dengan yang sudah ada

| # | Kebutuhan | Sebelum proyek ini |
| --- | --- | --- |
| 1 | Intent detection | Hanya kata STOP di awal pesan |
| 2 | Lead scoring | Belum ada |
| 3 | Dynamic persona | Satu persona untuk semua leads |
| 4 | Knowledge base + RAG | Teks "fakta" di dalam persona |
| 5 | Conversation memory | 20 pesan terakhir, tanpa ringkasan |
| 6 | Simulasi persona | Contoh satu pesan, tanpa evaluasi |
| 7 | A/B testing | Belum ada |
| 8 | Hasil transaksi | Hanya status `deal`, tanpa nilai |
| 9 | Handover + approval | Approval draft ada, handover belum |
| 10 | Tools MCP | 25 harian, 35 admin, 34 ChatGPT |
| 11 | Multi-tenant, role, audit, kredensial | Kredensial terenkripsi. Satu login admin; tanpa role, tenant, dan audit log |
| 12 | Opt-out, frekuensi, persetujuan | Opt-out per nomor sampai dibatalkan orang, jeda per nomor, konfirmasi dua langkah |

### Mekanisme lama yang wajib tetap jalan

- `send_message` di MCP: pratinjau, lalu `confirm_code` sekali pakai.
- Jeda kontak baru, jeda auto kirim, dan jam aktif per nomor.
- `opt_outs` per nomor telepon, terpisah dari chat dan leads.
- Kiriman yang hasilnya tidak pasti tidak diulang (`holdUncertain`, status `uncertain`).
- Satu draft follow up per pesan terakhir kita (`UNIQUE (lead_id, anchor)`).

### Temuan

1. **Chat pribadi tercatat sebagai leads.** Setiap pengirim pesan masuk menjadi leads bersumber `whatsapp_masuk`. Fitur AI harus melewati mereka secara bawaan. Auto follow up sudah diperbaiki; fitur baru mengikuti aturan yang sama.
2. **Biaya AI tidak tercatat.** Token dan biaya tidak pernah disimpan.
3. **Balasan otomatis dihitung sebagai balasan.** Leads dengan auto-reply WhatsApp Business berhenti di-follow up padahal belum ada orang yang membaca.
4. **Tidak ada jejak siapa mengubah apa.**

## 2. Keputusan rancangan

- **Skor dihitung dengan aturan, bukan oleh AI.** AI hanya membaca intent. Poin tiap alasan tetap dan bisa diperiksa, dan skor yang sama selalu keluar dari data yang sama.
- **Skor tidak disimpan**, dihitung saat dibaca, karena ikut berubah seiring waktu.
- **AI tidak mengubah status leads.** Satu-satunya tindakan otomatis dari hasil analisis adalah mencatat opt-out, karena arahnya selalu mengurangi kiriman.
- **Kutipan wajib nyata.** Opt-out dari AI hanya berlaku kalau kutipannya benar ada di pesan kontak.
- **Semua fitur AI bawaannya mati** dan punya batas harian.
- **Multi-tenant dengan satu database per perusahaan.** Tiap perusahaan mendapat `App` dan file SQLite sendiri, dipilih saat login. Kebocoran lewat lupa `WHERE tenant_id` tidak mungkin terjadi, dan semua kueri lama tidak perlu diubah.

## 3. Tahapan

| Tahap | Isi | Kebutuhan | Status |
| --- | --- | --- | --- |
| 1. Memahami | Intent, skor beralasan, memory, daftar handover, catatan token/biaya/latency/error, audit log, opt-out lebih luas | 1, 2, 5, 9, 11 (audit), 12 | Selesai di kode |
| Auto balas | Balasan AI real-time untuk pesan masuk, persona per nomor, mode draft/otomatis, ambil alih CS (lihat bagian 5) | 9, 10, 12 | Selesai di kode |
| 2. Menulis lebih tepat | Knowledge base + RAG, persona per intent dan tahap, simulasi dan evaluasi, balasan otomatis tidak menghentikan follow up | 3, 4, 6 | Belum |
| 3. Mengukur | Transaksi dengan nilai, conversion rate, A/B testing template dan persona | 7, 8 | Belum |
| 4. Banyak perusahaan | Tenant, pengguna, role, persetujuan komunikasi, batas frekuensi per kontak | 11, 12 | Belum |

Tools MCP (kebutuhan 10) dan tes dikerjakan di tiap tahap, bukan di akhir.

### Perlu diputuskan pemilik sebelum tahap 4

- Siapa saja role-nya dan apa batasnya (usulan: pemilik, admin, sales, hanya baca).
- Apakah perusahaan lain mendaftar sendiri atau dibuatkan.
- Berapa lama data pelanggan dan log disimpan.

## 4. Tahap 1: rincian

### Tabel baru

| Tabel | Isi |
| --- | --- |
| `lead_insights` | Hasil analisis terakhir dan memory satu leads |
| `lead_intents` | Riwayat intent beserta kutipan dan sumbernya |
| `ai_usage` | Tiap permintaan AI: tujuan, model, token, biaya, latency, error |
| `audit_log` | Siapa melakukan apa, dari dashboard, MCP, atau sistem |

`ai_providers` ditambah `price_in` dan `price_out` (USD per 1 juta token). Kalau harga kosong, biaya dicatat sebagai tidak diketahui, bukan nol.

### Intent

`balasan_otomatis`, `tertarik`, `tanya_harga`, `pertanyaan_lain`, `keberatan`, `penolakan`, `opt_out`, `siap_beli`, `netral`.

### Skor

Jumlah poin dari alasan di bawah, dibatasi 0 sampai 100. `deal` selalu 100. Opt-out, `tidak_minat`, dan nomor yang tidak terdaftar selalu 0.

| Alasan | Poin |
| --- | --- |
| Pernah membalas | +10 |
| Intent siap beli / tanya harga / tertarik | +40 / +25 / +20 |
| Intent pertanyaan lain / keberatan / netral | +12 / +8 / +3 |
| Intent penolakan / balasan otomatis | -30 / -10 |
| Status Minat (ditandai orang) | +15 |
| Membalas dalam 1 / 3 / 7 hari terakhir | +20 / +12 / +6 |
| Diam lebih dari 30 hari | -15 |
| 3 pesan atau lebih / 8 atau lebih dari kontak | +8 / +15 |
| Tiap follow up yang belum dibalas | -5 |

Poin intent dikalikan tingkat keyakinan AI.

## 5. Auto balas: rincian

Webhook hanya mencatat pekerjaan ke `auto_replies`; AI dan pengiriman dikerjakan `RunAutoReply` (3 pekerja, tiap detik).

```
waiting -> writing -> ready -> sending -> sent
                   -> review -> approved -> sending
           (AI gagal / tidak tahu)       -> handover
           (CS membalas, STOP, bot)      -> discarded
                        (hasil kirim)    -> uncertain
```

| Tabel | Isi |
| --- | --- |
| `auto_reply_numbers` | Pengaturan per nomor |
| `auto_replies` | Satu baris per rombongan pesan: isi, hasil, alasan, token, biaya, latency, error |
| `auto_reply_seen` | ID pesan yang sudah masuk rombongan, supaya webhook berulang tidak dijawab dua kali |
| `auto_reply_pauses` | Jeda per kontak atau per nomor |
| `auto_reply_skips` | Alasan terakhir pesan satu kontak dilewati sebelum masuk antrean (tanpa isi pesan, disimpan 40 hari) |
| `auto_reply_trace` | Tahapan tiap pesan: `webhook_received`, `lead_resolved`, `eligibility_checked`, `human_pause_checked`, `persona_loaded`, `ai_generated`, `response_validated`, `message_sent` (tanpa isi pesan, 40 hari; tidak dicatat selama auto balas mati) |
| `auto_reply_resets` | Awal konteks untuk nomor testing |
| `wa_lids` | Nomor di balik `@lid` yang sudah diketahui |
| `machine_sends` | Asal tiap kiriman dari sistem ini, dicatat sebelum dikirim |
| `webhook_seen` | Kapan webhook dan pesan pelanggan terakhir diterima tiap nomor, jumlah hari ini, dan error terakhir |

Keputusan:

- **Satu aturan penghalang.** `replyBlock` di `internal/store/autoreply.go` dipakai saat pesan masuk, sebelum bertanya ke AI, dan di perintah SQL yang mengambil giliran kirim (`ClaimSend`).
- **Asal pesan keluar.** `messages.message_source` menentukan siapa yang dianggap mengambil alih:

  | Asal | Contoh | Akibatnya |
  | --- | --- | --- |
  | `manual_cs` | Ditulis di dashboard atau lewat `send_message` | Auto balas diam |
  | `external_manual` | Webhook WAHA dengan `source: app` (HP, WhatsApp Web) | Auto balas diam |
  | `outbound_template` | Isinya template tersimpan, atau pesan yang disiapkan untuk leads itu | Tetap dibalas |
  | `auto_send`, `auto_followup`, `ai_auto_reply` | Kiriman mesin | Tetap dibalas |
  | `unknown` | Sistem lain lewat API WAHA, atau hanya terbaca dari riwayat | Tidak menjeda; balasannya ditinjau dulu |

  Catatan kiriman sendiri menang atas laporan WAHA. `source` hanya dipercaya di webhook: di riwayat, WAHA mengisinya `app` untuk semua pesan.
- **Gema kiriman sendiri.** Webhook WAHA bisa datang sebelum jawaban `sendText`. Isi balasan dan waktu kirimnya disimpan sebelum mengirim, jadi gemanya dikenali dari isinya, bukan hanya dari ID.
- **Pesan baru membatalkan hasil lama.** `rev` naik tiap rombongannya berubah; hasil AI untuk `rev` lama dibuang.
- **Pertanyaan tidak hilang.** Kalau dimatikan atau dijeda di tengah jalan, yang belum terkirim masuk daftar CS.
- **@lid.** Kontak yang nomornya masih tersembunyi ditanyakan ulang ke WAHA selama 2 menit. Selama belum diketahui, tidak ada yang dikirim ke AI atau dibalas, karena STOP dan status leads dicek per nomor.
