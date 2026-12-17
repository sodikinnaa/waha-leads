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
	Day      string            `json:"day"`
	Now      string            `json:"now"`
	Days     int               `json:"days"`
	Today    store.TodayStats  `json:"today"`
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
// sekarang (jumlah nomor x jam aktif / jeda).
func (a *App) capacityPerDay(cfg AutoSendConfig) int {
	hours := cfg.EndHour - cfg.StartHour
	if hours <= 0 || len(cfg.Numbers) == 0 {
		return 0
	}
	interval := a.autoInterval(cfg)
	if interval <= 0 {
		return 0
	}
	perNumber := float64(hours) * float64(time.Hour) / float64(interval)
	return int(perNumber * float64(len(cfg.Numbers)))
}

// Stats merangkum satu hari WIB beserta tren days hari terakhir.
func (a *App) Stats(ctx context.Context, day string, days int) (*Stats, error) {
	now := a.now()
	if day == "" {
		day = store.Day(now)
	}
	if days < 1 || days > 90 {
		days = 14
	}
	today, err := a.Store.StatsDay(ctx, day)
	if err != nil {
		return nil, err
	}
	series, err := a.Store.StatsSeries(ctx, day, days)
	if err != nil {
		return nil, err
	}
	numbers, err := a.Store.StatsNumbers(ctx, day)
	if err != nil {
		return nil, err
	}
	failures, err := a.Store.RecentFailures(ctx, 20)
	if err != nil {
		return nil, err
	}
	counts, err := a.Store.CountByStatus(ctx)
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

	f := Funnel{Status: map[string]int{}}
	for _, s := range store.Statuses {
		f.Status[s] = counts[s]
		f.Total += counts[s]
	}
	f.Deal = counts["deal"]
	f.Minat = counts["minat"] + f.Deal
	f.Membalas = counts["membalas"] + counts["tidak_minat"] + f.Minat
	f.Dichat = counts["sudah_dichat"] + f.Membalas
	f.TidakMinat = counts["tidak_minat"]

	return &Stats{
		Day: day, Now: now.In(WIB).Format(time.RFC3339), Days: days,
		Today: today, Numbers: numbers, Series: series, Funnel: f, Failures: failures,
		Queued: queued, Enabled: cfg.Enabled, Active: cfg.Enabled && inHours(cfg, now),
		Capacity: a.capacityPerDay(cfg),
	}, nil
}
