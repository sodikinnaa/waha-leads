package app

import (
	"context"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Funnel: corong kumulatif. Tiap tahap menghitung leads yang pernah sampai ke
// sana, jadi "membalas" ikut menghitung yang sudah minat atau deal.
type Funnel struct {
	Total      int            `json:"total"`
	Dichat     int            `json:"dichat"`
	Membalas   int            `json:"membalas"`
	Minat      int            `json:"minat"`
	Deal       int            `json:"deal"`
	TidakMinat int            `json:"tidak_minat"`
	Status     map[string]int `json:"status"`
}

// Stats: isi halaman Ringkasan, dalam satu panggilan.
type Stats struct {
	Day     string `json:"day"`
	Now     string `json:"now"`
	Days    int    `json:"days"`
	Server  string `json:"server,omitempty"`
	Session string `json:"session,omitempty"`

	Today store.TodayStats `json:"today"`
	// Totals: jumlah sepanjang rentang tren. Repliers di sini unik sepanjang
	// rentang, jadi bukan hasil penjumlahan angka harian.
	Totals   store.RangeTotals `json:"totals"`
	Numbers  []store.NumberDay `json:"numbers"`
	Series   []store.DayPoint  `json:"series"`
	Funnel   Funnel            `json:"funnel"`
	Failures []store.Event     `json:"failures"`

	// Antrian & kapasitas auto kirim, supaya angka hari ini ada pembandingnya.
	Queued   int  `json:"queued"`
	Active   bool `json:"autosend_active"`
	Enabled  bool `json:"autosend_enabled"`
	Capacity int  `json:"capacity_per_day"`
}

// capacityPerDay: berapa pesan yang bisa dikirim sehari dengan pengaturan
// sekarang (jumlah nomor x jam aktif / jeda). Kalau disaring ke satu nomor,
// yang dihitung hanya nomor itu.
func (a *App) capacityPerDay(cfg AutoSendConfig, f store.StatsFilter) int {
	hours := cfg.EndHour - cfg.StartHour
	count := len(cfg.Numbers)
	if f.Active() {
		count = 0
		for _, n := range cfg.Numbers {
			if n.Session == f.Session && (f.Server == "" || n.Server == f.Server) {
				count++
			}
		}
	}
	if hours <= 0 || count == 0 {
		return 0
	}
	// Jedanya diacak dalam rentang, jadi kapasitasnya pakai jeda rata-rata.
	interval := a.avgGap(cfg)
	if interval <= 0 {
		return 0
	}
	perNumber := float64(hours) * float64(time.Hour) / float64(interval)
	return int(perNumber * float64(count))
}

// Stats merangkum satu hari WIB beserta tren days hari terakhir. Kalau
// filter.Session diisi, semua angka kecuali tabel per nomor dibatasi ke nomor
// itu; tabel per nomor memang untuk membandingkan antar nomor.
func (a *App) Stats(ctx context.Context, day string, days int, f store.StatsFilter) (*Stats, error) {
	now := a.now()
	if day == "" {
		day = store.Day(now)
	}
	if days < 1 || days > 90 {
		days = 14
	}
	today, err := a.Store.StatsDay(ctx, day, f)
	if err != nil {
		return nil, err
	}
	totals, err := a.Store.StatsTotals(ctx, day, days, f)
	if err != nil {
		return nil, err
	}
	series, err := a.Store.StatsSeries(ctx, day, days, f)
	if err != nil {
		return nil, err
	}
	numbers, err := a.Store.StatsNumbers(ctx, day)
	if err != nil {
		return nil, err
	}
	failures, err := a.Store.RecentFailures(ctx, 20, f)
	if err != nil {
		return nil, err
	}
	counts, err := a.Store.StatsFunnel(ctx, f)
	if err != nil {
		return nil, err
	}
	queued, err := a.Store.CountQueued(ctx)
	if err != nil {
		return nil, err
	}
	cfg, err := a.AutoSend(ctx)
	if err != nil {
		return nil, err
	}

	fn := Funnel{Status: map[string]int{}}
	for _, s := range store.Statuses {
		fn.Status[s] = counts[s]
		fn.Total += counts[s]
	}
	fn.Deal = counts["deal"]
	fn.Minat = counts["minat"] + fn.Deal
	fn.Membalas = counts["membalas"] + counts["tidak_minat"] + fn.Minat
	fn.Dichat = counts["sudah_dichat"] + fn.Membalas
	fn.TidakMinat = counts["tidak_minat"]

	return &Stats{
		Day: day, Now: now.In(WIB).Format(time.RFC3339), Days: days,
		Server: f.Server, Session: f.Session,
		Today: today, Totals: totals, Numbers: numbers, Series: series,
		Funnel: fn, Failures: failures,
		Queued: queued, Enabled: cfg.Enabled, Active: cfg.Enabled && inHours(cfg, now),
		Capacity: a.capacityPerDay(cfg, f),
	}, nil
}
