package forms

import "fmt"

// Template hanyalah titik awal: begitu dipakai, isinya disalin ke formulir baru
// dan bisa diubah sepenuhnya. Tidak ada kode lain yang memeriksa nama template.
type Template struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Category    string     `json:"category"`
	Definition  Definition `json:"definition"`
}

func f(id, typ, label string, mod ...func(*Field)) Field {
	x := Field{ID: id, Type: typ, Label: label}
	for _, m := range mod {
		m(&x)
	}
	return x
}

func req(x *Field) { x.Required = true }

func to(attr string) func(*Field) { return func(x *Field) { x.Map, x.Prefill = attr, true } }

func hint(s string) func(*Field) { return func(x *Field) { x.Placeholder = s } }

func pick(labels ...string) func(*Field) {
	return func(x *Field) {
		for i, l := range labels {
			x.Options = append(x.Options, Option{ID: fmt.Sprintf("o%d", i+1), Label: l})
		}
	}
}

func rows(labels ...string) func(*Field) {
	return func(x *Field) {
		for i, l := range labels {
			x.Rows = append(x.Rows, Option{ID: fmt.Sprintf("b%d", i+1), Label: l})
		}
	}
}

func scale(from, upto float64, low, high string) func(*Field) {
	return func(x *Field) { x.Min, x.Max, x.MinLabel, x.MaxLabel = &from, &upto, low, high }
}

func one(title, desc, done string, fields ...Field) Definition {
	return Definition{Title: title, Description: desc, Success: done, Sections: []Section{{ID: "s1", Fields: fields}}}
}

func contact() []Field {
	return []Field{
		f("nama", ShortText, "Nama lengkap", req, to("name")),
		f("whatsapp", WhatsApp, "Nomor WhatsApp", req, to("phone"), hint("0812 3456 7890")),
	}
}

var agree = f("setuju", Consent, "Saya setuju data ini dipakai untuk menindaklanjuti isian saya.", req)

func with(a []Field, b ...Field) []Field { return append(a, b...) }

// Templates membuat daftar baru setiap kali, jadi hasilnya aman diubah.
func Templates() []Template {
	const thanks = "Terima kasih, jawaban Anda sudah kami terima."
	multi := Definition{Title: "Kebutuhan sistem", Description: "Ceritakan kebutuhan Anda supaya kami bisa menyiapkan usulan yang tepat.", Success: thanks, ShowProgress: true,
		Sections: []Section{
			{ID: "s1", Title: "Tentang Anda", Fields: with(contact(), f("usaha", ShortText, "Nama usaha atau instansi", to("business")))},
			{ID: "s2", Title: "Kebutuhan", Fields: []Field{
				f("masalah", LongText, "Masalah utama yang ingin diselesaikan", req),
				f("prioritas", ChoiceGrid, "Seberapa penting hal berikut?", pick("Tidak penting", "Cukup penting", "Sangat penting"), rows("Kemudahan dipakai", "Laporan", "Integrasi dengan sistem lain")),
				f("sistem_lama", Choice, "Apakah sudah memakai sistem lain?", pick("Sudah", "Belum")),
				f("nama_sistem", ShortText, "Sistem apa yang dipakai sekarang?"),
			}},
			{ID: "s3", Title: "Rencana", Fields: []Field{
				f("mulai", Date, "Target mulai dipakai"),
				f("berkas", File, "Dokumen pendukung"),
				agree,
			}},
		},
		Logic: []Rule{{ID: "r1", Action: Show, Target: "nama_sistem", When: Cond{Tests: []Test{{Field: "sistem_lama", Op: "equals", Value: "o1"}}}}},
	}
	return []Template{
		{"kosong", "Kosong", "Mulai dari satu pertanyaan.", "", one("Formulir tanpa judul", "", thanks, f("q1", ShortText, "Pertanyaan pertama"))},
		{"registrasi", "Registrasi pelanggan", "Data dasar pelanggan baru.", "Registrasi", one("Registrasi pelanggan", "", "Pendaftaran Anda sudah kami terima.",
			with(contact(), f("email", Email, "Email", to("email")), f("alamat", LongText, "Alamat", to("address")), agree)...)},
		{"minat", "Minat produk", "Produk apa yang diminati dan seberapa siap.", "Minat", one("Minat produk", "", thanks,
			with(contact(), f("produk", Checkbox, "Produk yang diminati", req, pick("Produk A", "Produk B", "Produk C")),
				f("siap", Scale, "Seberapa siap Anda membeli?", scale(1, 5, "Baru melihat-lihat", "Siap membeli")), f("catatan", LongText, "Pertanyaan atau catatan"))...)},
		{"pesanan", "Permintaan pesanan", "Rincian pesanan sebelum dibuatkan penawaran.", "Pesanan", one("Permintaan pesanan", "Ini bukan bukti pembelian. Kami akan menghubungi Anda untuk konfirmasi harga dan ketersediaan.", thanks,
			with(contact(), f("produk", Dropdown, "Produk", req, pick("Produk A", "Produk B", "Produk C"), to("product")),
				f("jumlah", Number, "Jumlah", req, func(x *Field) { n := 1.0; x.Min = &n }), f("alamat", LongText, "Alamat pengiriman", to("address")), f("catatan", LongText, "Catatan"))...)},
		{"konsultasi", "Permintaan konsultasi", "Topik dan waktu konsultasi.", "Konsultasi", one("Permintaan konsultasi", "", "Permintaan Anda sudah kami terima. Kami akan mengonfirmasi jadwalnya.",
			with(contact(), f("topik", LongText, "Apa yang ingin dikonsultasikan?", req), f("waktu", DateTime, "Waktu yang diinginkan"), f("cara", Choice, "Cara konsultasi", pick("Chat WhatsApp", "Telepon", "Tatap muka")))...)},
		{"demo", "Permintaan demo", "Jadwal dan kebutuhan demo.", "Demo", one("Permintaan demo", "", "Permintaan demo sudah kami terima. Kami akan mengonfirmasi jadwalnya.",
			with(contact(), f("usaha", ShortText, "Nama usaha atau instansi", to("business")), f("tanggal", Date, "Tanggal yang diinginkan", req), f("jam", Time, "Jam yang diinginkan"), f("fokus", LongText, "Bagian yang ingin dilihat"))...)},
		{"masukan", "Masukan pelanggan", "Saran bebas, boleh tanpa nama.", "Masukan", one("Masukan pelanggan", "", "Terima kasih atas masukan Anda.",
			f("jenis", Choice, "Jenis masukan", req, pick("Saran", "Keluhan", "Pujian")), f("isi", LongText, "Masukan Anda", req), f("nama", ShortText, "Nama (boleh dikosongkan)", to("name")))},
		{"kepuasan", "Survei kepuasan", "Nilai layanan dan kemungkinan merekomendasikan.", "Survei", one("Survei kepuasan pelanggan", "", "Terima kasih sudah meluangkan waktu.",
			f("nilai", Rating, "Seberapa puas Anda secara keseluruhan?", req), f("rekomendasi", Scale, "Seberapa mungkin Anda merekomendasikan kami?", scale(0, 10, "Tidak mungkin", "Sangat mungkin")),
			f("aspek", ChoiceGrid, "Nilai tiap aspek", pick("Kurang", "Cukup", "Baik"), rows("Kecepatan", "Keramahan", "Kualitas")), f("saran", LongText, "Apa yang perlu kami perbaiki?"))},
		{"kebutuhan", "Kebutuhan sistem", "Beberapa bagian, dengan pertanyaan yang muncul sesuai jawaban.", "Kebutuhan", multi},
		{"acara", "Pendaftaran acara", "Peserta, sesi, dan jumlah orang.", "Acara", one("Pendaftaran acara", "", "Pendaftaran Anda sudah kami terima.",
			with(contact(), f("email", Email, "Email", to("email")), f("sesi", Checkbox, "Sesi yang diikuti", req, pick("Sesi pagi", "Sesi siang")),
				f("orang", Number, "Jumlah peserta", req, func(x *Field) { a, b := 1.0, 10.0; x.Min, x.Max = &a, &b }), agree)...)},
	}
}

// FindTemplate mencari template; nil kalau tidak ada.
func FindTemplate(id string) *Template {
	for _, t := range Templates() {
		if t.ID == id {
			return &t
		}
	}
	return nil
}
