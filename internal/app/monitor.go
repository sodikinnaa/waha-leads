package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Monitoring: apakah tiap bagian menyala, benar-benar berjalan, dan sehat,
// beserta alasannya kalau tidak. Hanya membaca.

// State: satu kata untuk keadaan sebuah bagian.
//
//	disabled  dimatikan
//	paused    menyala, tapi dijeda orang
//	error     menyala, tapi ada yang menghalanginya bekerja
//	enabled   menyala, tapi sedang tidak bekerja (di luar jam aktif, atau
//	          prosesnya belum terlihat berputar sejak server menyala)
//	running   prosesnya berputar, tapi belum terbukti berhasil
//	healthy   berputar, dan percobaan terakhirnya berhasil
const (
	StateDisabled = "disabled"
	StatePaused   = "paused"
	StateError    = "error"
	StateEnabled  = "enabled"
	StateRunning  = "running"
	StateHealthy  = "healthy"
)

type Health struct {
	State    string   `json:"state"`
	Enabled  bool     `json:"enabled"`
	Running  bool     `json:"running"`
	Healthy  bool     `json:"healthy"`
	Paused   bool     `json:"paused"`
	Problems []string `json:"problems"`
}

// settle menentukan State dari isian lain. broken = Problems berarti rusak,
// bukan sekadar sedang istirahat.
func (h *Health) settle(proven, broken bool) {
	if h.Problems == nil {
		h.Problems = []string{}
	}
	h.Healthy = h.Enabled && h.Running && !h.Paused && proven && len(h.Problems) == 0
	switch {
	case !h.Enabled:
		h.State, h.Running = StateDisabled, false
	case h.Paused:
		h.State = StatePaused
	case broken:
		h.State = StateError
	case !h.Running || len(h.Problems) > 0:
		h.State = StateEnabled
	case !h.Healthy:
		h.State = StateRunning
	default:
		h.State = StateHealthy
	}
}

// ---- Denyut proses latar ----

const (
	workReply   = "auto_reply"
	workDraft   = "follow_up_writer"
	workSend    = "sender"
	workInsight = "lead_analysis"
	workRecap   = "group_recap"

	// beatLate: proses yang tidak berputar selama ini dianggap macet. Satu putaran
	// bisa lama karena menunggu AI.
	beatLate = 10 * time.Minute
)

var workers = []string{workReply, workDraft, workSend, workInsight, workRecap}

type heartbeat struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func (a *App) beat(name string) {
	a.beats.mu.Lock()
	defer a.beats.mu.Unlock()
	if a.beats.last == nil {
		a.beats.last = map[string]time.Time{}
	}
	a.beats.last[name] = a.now()
}

// alive: prosesnya masih berputar, dan kapan terakhir (0 = belum pernah).
func (a *App) alive(name string) (bool, int64) {
	a.beats.mu.Lock()
	defer a.beats.mu.Unlock()
	t, ok := a.beats.last[name]
	if !ok {
		return false, 0
	}
	return a.now().Sub(t) < beatLate, t.Unix()
}

func (a *App) workerProblem(name string) string {
	switch ok, last := a.alive(name); {
	case ok:
		return ""
	case last == 0:
		return "Prosesnya belum berputar sejak server menyala. Tunggu sekitar satu menit, lalu cek lagi."
	default:
		return "Prosesnya tidak berputar sejak " + wibTime(last) + "; server perlu di-restart."
	}
}

func wibTime(ts int64) string { return time.Unix(ts, 0).In(WIB).Format("2006-01-02 15:04") + " WIB" }

// at: waktu untuk dibaca orang; kosong kalau belum pernah.
func at(ts int64) string {
	if ts == 0 {
		return ""
	}
	return time.Unix(ts, 0).In(WIB).Format(time.RFC3339)
}

// ---- Webhook ----

type WebhookStatus struct {
	Health
	Server  string `json:"server"`
	Session string `json:"session"`
	Phone   string `json:"phone"`
	// SessionStatus: keadaan nomornya di WAHA, mis. WORKING.
	SessionStatus string `json:"session_status"`
	// Installed: on, off, outdated (alamat lama), atau unknown.
	Installed           string `json:"webhook"`
	LastReceived        string `json:"last_webhook_at"`
	LastCustomerMessage string `json:"last_customer_message_at"`
	EventsToday         int    `json:"events_today"`
	LastError           string `json:"last_error,omitempty"`
	LastErrorAt         string `json:"last_error_at,omitempty"`
}

func (a *App) webhookProblem(acc Account) string {
	switch {
	case acc.Error != "":
		return "Server WAHA tidak bisa dihubungi: " + acc.Error
	case acc.Status != "WORKING":
		return "Nomor tidak tersambung (" + acc.Status + "). Pulihkan dengan restart_session, atau scan QR lagi."
	case acc.Webhook == WebhookOff:
		return "Webhook belum dipasang, jadi pesan masuk tidak diketahui sistem. Pasang di dashboard, halaman Nomor WhatsApp."
	case acc.Webhook == WebhookOutdated:
		return "Webhook memakai alamat atau rahasia lama. Pasang ulang di dashboard, halaman Nomor WhatsApp."
	case acc.Webhook != WebhookOn:
		return "Pengaturan webhook tidak terbaca dari WAHA."
	}
	return ""
}

// WebhookStatuses: webhook tiap nomor yang ada di WAHA sekarang.
func (a *App) WebhookStatuses(ctx context.Context, acc store.Account) ([]WebhookStatus, error) {
	return a.webhookStatuses(ctx, acc, a.Accounts(ctx))
}

func (a *App) webhookStatuses(ctx context.Context, acc store.Account, accs []Account) ([]WebhookStatus, error) {
	seen, err := a.Store.WebhooksSeen(ctx, a.now())
	if err != nil {
		return nil, err
	}
	out := []WebhookStatus{}
	for _, c := range accs {
		if acc.Server != "" && c.Server != acc.Server || acc.Session != "" && c.Session != acc.Session && c.Error == "" {
			continue
		}
		w := seen[store.Account{Server: c.Server, Session: c.Session}]
		s := WebhookStatus{Server: c.Server, Session: c.Session, Phone: c.Phone, SessionStatus: c.Status, Installed: c.Webhook,
			LastReceived: at(w.LastAt), LastCustomerMessage: at(w.LastCustomerAt), EventsToday: w.Today, LastError: w.LastError, LastErrorAt: at(w.LastErrorAt)}
		if s.Installed == "" {
			s.Installed = WebhookUnknown
		}
		s.Enabled = c.Webhook != WebhookOff // juga saat servernya tidak bisa ditanya
		s.Running = c.Webhook == WebhookOn && c.Status == "WORKING"
		broken := false
		if p := a.webhookProblem(c); p != "" {
			s.Problems, broken = append(s.Problems, p), true
		}
		if w.LastErrorAt > 0 && w.LastErrorAt >= w.LastAt {
			s.Problems, broken = append(s.Problems, "Webhook terakhir gagal diproses."), true
		}
		s.settle(w.LastAt > 0, broken)
		out = append(out, s)
	}
	if acc.Session != "" && len(out) == 0 {
		return nil, fmt.Errorf("nomor %q tidak ada; lihat list_accounts", acc.Session)
	}
	return out, nil
}

// ---- Penyedia AI ----

type AIState struct {
	Health
	Provider    string `json:"provider"`
	Kind        string `json:"kind"`
	Model       string `json:"model"`
	LastSuccess string `json:"last_success_at"`
	LastCheck   string `json:"last_check_at"`
	LatencyMS   int64  `json:"latency_ms"`
	LastError   string `json:"last_error,omitempty"`
}

// AIState: penyedia utama menurut pemakaian atau tes terakhirnya.
func (a *App) AIState(ctx context.Context) (*AIState, error) {
	st := &AIState{}
	last, err := a.Store.LastAISuccess(ctx)
	if err != nil {
		return nil, err
	}
	st.LastSuccess = at(last)
	p, err := a.Store.MainAIProvider(ctx)
	if errors.Is(err, store.ErrNotFound) {
		st.Problems = []string{"Belum ada penyedia AI. Tambahkan di dashboard, menu Penyedia AI."}
		st.settle(false, true)
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	i := a.aiInfo(*p)
	st.Provider, st.Kind, st.Model, st.LatencyMS, st.LastCheck, st.LastError = i.Name, i.KindLabel, i.Model, i.LatencyMS, at(i.CheckedAt), i.Error
	st.Enabled, st.Running = true, i.Status != "error"
	if i.Status == "error" {
		st.Problems = []string{"Permintaan terakhir ke AI gagal: " + i.Error + ". Cek dengan check_ai_health, atau ganti dengan select_ai."}
	}
	st.settle(i.Status == "ok", i.Status == "error")
	return st, nil
}

// ---- Auto balas ----

type ReplyNumberHealth struct {
	Health
	Server              string `json:"server"`
	Session             string `json:"session"`
	Phone               string `json:"phone"`
	Mode                string `json:"mode"`
	Audience            string `json:"audience"`
	Persona             string `json:"persona"`
	Model               string `json:"model"`
	SentToday           int    `json:"sent_today"`
	LastWebhook         string `json:"last_webhook_at"`
	LastCustomerMessage string `json:"last_customer_message_at"`
	LastReply           string `json:"last_reply_at"`
}

type ReplyHealth struct {
	Health
	AI *AIState `json:"ai"`
	// TestMode: hanya nomor testing yang dibalas.
	TestMode bool `json:"test_mode"`
	// LastReply: balasan AI terakhir yang terkirim, dan yang tanpa ditinjau.
	LastReply     string              `json:"last_reply_at"`
	LastAutoReply string              `json:"last_automatic_reply_at"`
	Numbers       []ReplyNumberHealth `json:"numbers"`
}

// ReplyHealth: kesehatan auto balas secara umum dan per nomor.
func (a *App) ReplyHealth(ctx context.Context, st *ReplyStatus, acc store.Account) (*ReplyHealth, error) {
	return a.replyHealth(ctx, st, acc, a.Accounts(ctx))
}

func (a *App) replyHealth(ctx context.Context, st *ReplyStatus, acc store.Account, accs []Account) (*ReplyHealth, error) {
	out := &ReplyHealth{Numbers: []ReplyNumberHealth{}}
	var err error
	if out.AI, err = a.AIState(ctx); err != nil {
		return nil, err
	}
	seen, err := a.Store.WebhooksSeen(ctx, a.now())
	if err != nil {
		return nil, err
	}
	shared, broken := []string{}, false
	running, _ := a.alive(workReply)
	if st.Config.Enabled {
		if p := a.workerProblem(workReply); p != "" {
			_, last := a.alive(workReply)
			shared, broken = append(shared, p), last > 0
		}
		if out.AI.State == StateError {
			shared, broken = append(shared, out.AI.Problems...), true
		}
		if st.AIToday >= st.Config.AIPerDay {
			shared, broken = append(shared, "Batas permintaan AI hari ini sudah habis."), true
		}
	}
	on, good, bad, paused := 0, 0, 0, 0
	for _, n := range st.Numbers {
		if acc.Server != "" && n.Server != acc.Server || acc.Session != "" && n.Session != acc.Session {
			continue
		}
		key := store.Account{Server: n.Server, Session: n.Session}
		h := ReplyNumberHealth{Server: n.Server, Session: n.Session, Phone: n.Phone, Mode: n.Mode, Audience: n.Audience, Persona: n.Persona, Model: out.AI.Model, SentToday: n.SentToday,
			LastWebhook: at(seen[key].LastAt), LastCustomerMessage: at(seen[key].LastCustomerAt)}
		last, err := a.Store.LastAutoReply(ctx, key, false)
		if err != nil {
			return nil, err
		}
		h.LastReply = at(last)
		h.Enabled, h.Running = st.Config.Enabled && n.Enabled, running
		broke := broken
		switch {
		case !n.Enabled:
			h.Problems = append(h.Problems, "Auto balas di nomor ini mati. Nyalakan dengan toggle_auto_reply.")
		case !st.Config.Enabled:
			h.Problems = append(h.Problems, "Saklar umum auto balas mati. Nyalakan dengan toggle_auto_reply tanpa session.")
		default:
			h.Problems = append(h.Problems, shared...)
			h.Paused = slices.ContainsFunc(st.Paused, func(p store.ReplyPause) bool {
				return p.Contact == "" && p.Server == n.Server && p.Session == n.Session
			})
			if h.Paused {
				h.Problems = append(h.Problems, "Nomor ini dijeda. Lanjutkan dengan pause_auto_reply resume=true.")
			}
			if n.Persona == "" {
				h.Problems, broke = append(h.Problems, "Persona nomor ini tidak ada."), true
			}
			i := slices.IndexFunc(accs, func(c Account) bool { return c.Server == n.Server && (c.Session == n.Session || c.Error != "") })
			if i < 0 {
				h.Problems, broke = append(h.Problems, "Nomor ini tidak ada lagi di WAHA."), true
			} else if p := a.webhookProblem(accs[i]); p != "" {
				h.Problems, broke = append(h.Problems, p), true
			}
			if hour := a.now().In(WIB).Hour(); hour < n.StartHour || hour >= n.EndHour {
				h.Problems = append(h.Problems, fmt.Sprintf("Di luar jam aktif (%02d-%02d WIB); pesan diserahkan ke CS.", n.StartHour, n.EndHour))
			}
		}
		h.settle(out.AI.Healthy && seen[key].LastAt > 0, broke)
		if h.Enabled {
			on++
		}
		switch h.State {
		case StateHealthy, StateRunning:
			good++
		case StateError:
			bad++
		case StatePaused:
			paused++
		}
		out.Numbers = append(out.Numbers, h)
	}
	if acc.Session != "" && len(out.Numbers) == 0 {
		return nil, fmt.Errorf("nomor %q tidak ada; lihat list_accounts", acc.Session)
	}
	last, err := a.Store.LastAutoReply(ctx, acc, false)
	if err != nil {
		return nil, err
	}
	lastAuto, err := a.Store.LastAutoReply(ctx, acc, true)
	if err != nil {
		return nil, err
	}
	out.LastReply, out.LastAutoReply = at(last), at(lastAuto)
	out.Enabled, out.Running, out.Problems, out.TestMode = st.Config.Enabled, running, shared, st.Config.TestMode
	if st.Config.Enabled && on == 0 {
		out.Problems = append(out.Problems, "Saklar umum menyala, tapi belum ada nomor yang dinyalakan.")
	} else if on > 0 && good < on {
		out.Problems = append(out.Problems, fmt.Sprintf("%d dari %d nomor yang menyala tidak bisa membalas sekarang; lihat numbers.", on-good, on))
	}
	out.Paused = on > 0 && paused == on
	out.settle(out.AI.Healthy && good > 0, broken || bad > 0)
	return out, nil
}

// ---- Auto follow up ----

type FollowUpHealth struct {
	Health
	Mode        string `json:"mode"` // draft atau otomatis
	Persona     string `json:"persona"`
	Model       string `json:"model"`
	DraftsToday int    `json:"drafts_today"`
	DailyLimit  int    `json:"daily_limit"`
}

func (a *App) FollowUpHealth(ctx context.Context, ai *AIState) (*FollowUpHealth, error) {
	st, err := a.FollowUpStatus(ctx)
	if err != nil {
		return nil, err
	}
	out := &FollowUpHealth{Mode: "draft", Model: ai.Model, DraftsToday: st.DraftToday, DailyLimit: st.Config.DailyLimit}
	if st.Config.Auto {
		out.Mode = "otomatis"
	}
	if p, err := a.Store.GetPersona(ctx, st.Config.PersonaID); err == nil {
		out.Persona = p.Name
	}
	out.Enabled = st.Config.Enabled
	broken := false
	if out.Enabled {
		w, _ := a.alive(workDraft)
		s, _ := a.alive(workSend)
		out.Running = w && s
		for _, name := range []string{workDraft, workSend} {
			if p := a.workerProblem(name); p != "" {
				_, last := a.alive(name)
				out.Problems, broken = append(out.Problems, p), broken || last > 0
				break
			}
		}
		if out.Persona == "" {
			out.Problems, broken = append(out.Problems, "Persona yang dipilih tidak ada."), true
		}
		if ai.State == StateError {
			out.Problems, broken = append(out.Problems, ai.Problems...), true
		}
		if st.Error != "" {
			out.Problems, broken = append(out.Problems, st.Error), true
		}
		if !a.followHours(st.Config) {
			out.Problems = append(out.Problems, fmt.Sprintf("Di luar jam aktif (%02d-%02d WIB).", st.Config.StartHour, st.Config.EndHour))
		}
		if st.DraftToday >= st.Config.DailyLimit {
			out.Problems = append(out.Problems, "Batas draft hari ini sudah tercapai.")
		}
	}
	out.settle(ai.Healthy, broken)
	return out, nil
}

// ---- Keseluruhan ----

type WorkerState struct {
	Name     string `json:"name"`
	Running  bool   `json:"running"`
	LastBeat string `json:"last_run_at"`
}

type SystemStatus struct {
	// State: healthy, degraded (ada bagian yang menyala tapi bermasalah), atau
	// error (tidak ada nomor yang bisa menerima pesan).
	State      string          `json:"state"`
	Now        string          `json:"now"`
	StartedAt  string          `json:"server_started_at"`
	Sessions   []WebhookStatus `json:"sessions"`
	AI         *AIState        `json:"ai"`
	AutoReply  *ReplyHealth    `json:"auto_reply"`
	FollowUp   *FollowUpHealth `json:"auto_follow_up"`
	Features   map[string]bool `json:"other_features_enabled"`
	Workers    []WorkerState   `json:"background_workers"`
	NeedsHuman int             `json:"needs_human"`
	Problems   []string        `json:"problems"`
}

func (a *App) SystemStatus(ctx context.Context, acc store.Account) (*SystemStatus, error) {
	out := &SystemStatus{Now: at(a.now().Unix()), StartedAt: at(a.started.Unix()), Problems: []string{}, Features: map[string]bool{}, Workers: []WorkerState{}}
	var err error
	accs := a.Accounts(ctx)
	if out.Sessions, err = a.webhookStatuses(ctx, acc, accs); err != nil {
		return nil, err
	}
	rs, err := a.ReplyStatus(ctx)
	if err != nil {
		return nil, err
	}
	hasNumber := slices.ContainsFunc(rs.Numbers, func(n ReplyNumberStatus) bool {
		return acc.Session == "" || n.Session == acc.Session && (acc.Server == "" || n.Server == acc.Server)
	})
	if hasNumber {
		out.AutoReply, err = a.replyHealth(ctx, rs, acc, accs)
	} else {
		// Nomor yang webhook-nya belum terpasang tidak punya pengaturan auto balas.
		if out.AutoReply, err = a.replyHealth(ctx, rs, store.Account{}, accs); err == nil {
			out.AutoReply.Numbers = []ReplyNumberHealth{}
		}
	}
	if err != nil {
		return nil, err
	}
	out.AI = out.AutoReply.AI
	if out.FollowUp, err = a.FollowUpHealth(ctx, out.AI); err != nil {
		return nil, err
	}
	for _, r := range rs.NeedsHuman {
		if acc.Session == "" || r.Session == acc.Session {
			out.NeedsHuman++
		}
	}
	send, err := a.AutoSend(ctx)
	if err != nil {
		return nil, err
	}
	ins, err := a.InsightConfig(ctx)
	if err != nil {
		return nil, err
	}
	rec, err := a.RecapConfig(ctx)
	if err != nil {
		return nil, err
	}
	out.Features["auto_send"], out.Features["lead_analysis"], out.Features["group_recap"] = send.Enabled, ins.Enabled, rec.Enabled
	for _, name := range workers {
		ok, last := a.alive(name)
		out.Workers = append(out.Workers, WorkerState{Name: name, Running: ok, LastBeat: at(last)})
		if !ok && last > 0 {
			out.Problems = append(out.Problems, "Proses "+name+": "+a.workerProblem(name))
		}
	}
	receiving := 0
	for _, s := range out.Sessions {
		if s.State == StateHealthy || s.State == StateRunning {
			receiving++
			continue
		}
		if s.State == StateDisabled && acc.Session == "" {
			continue // sesi yang tidak dipakai sistem ini, mis. milik usaha lain
		}
		name := s.Server
		if s.Session != "" {
			name += "/" + s.Session
		}
		for _, p := range s.Problems {
			out.Problems = append(out.Problems, "Nomor "+name+": "+p)
		}
	}
	add := func(what string, h Health) {
		if h.State == StateError || h.State == StatePaused {
			for _, p := range h.Problems {
				if line := what + ": " + p; !slices.Contains(out.Problems, line) {
					out.Problems = append(out.Problems, line)
				}
			}
		}
	}
	add("Auto balas", out.AutoReply.Health)
	add("Auto follow up", out.FollowUp.Health)
	switch {
	case len(out.Sessions) == 0:
		out.State = StateError
		out.Problems = append(out.Problems, "Belum ada nomor WhatsApp.")
	case receiving == 0:
		out.State = StateError
		out.Problems = append(out.Problems, "Tidak ada nomor yang bisa menerima pesan pelanggan sekarang.")
	case len(out.Problems) > 0:
		out.State = "degraded"
	default:
		out.State = StateHealthy
	}
	return out, nil
}

// ---- Antrean ----

// QueueInfo: isi satu antrean, dan apakah ada yang memprosesnya.
type QueueInfo struct {
	store.Queue
	OldestPending string `json:"oldest_pending_at"`
	Processed     bool   `json:"being_processed"`
	Note          string `json:"note,omitempty"`
}

type QueueStatus struct {
	// Hours: rentang untuk yang sudah selesai (completed, failed, dan lainnya).
	Hours     int       `json:"hours"`
	AutoReply QueueInfo `json:"auto_reply"`
	FollowUp  QueueInfo `json:"auto_follow_up"`
	AutoSend  QueueInfo `json:"auto_send"`
	// NoReply: alasan balasan yang diproses tapi tidak terkirim sendiri.
	// Skipped: kontak yang pesan terakhirnya dilewati sebelum masuk antrean.
	NoReply []store.ReasonCount `json:"why_not_sent"`
	Skipped []store.ReasonCount `json:"why_skipped_contacts"`
}

func (a *App) QueueStatus(ctx context.Context, acc store.Account, hours int) (*QueueStatus, error) {
	since := a.now().Add(-time.Duration(hours) * time.Hour)
	out := &QueueStatus{Hours: hours}
	info := func(get func(context.Context, store.Account, time.Time) (store.Queue, error), worker string, on bool) (QueueInfo, error) {
		q, err := get(ctx, acc, since)
		alive, _ := a.alive(worker)
		i := QueueInfo{Queue: q, OldestPending: at(q.OldestPending), Processed: on && alive}
		if q.Pending > 0 && !on {
			i.Note = "Fiturnya mati, jadi antrean ini tidak dikerjakan."
		} else if on && !alive {
			i.Note = a.workerProblem(worker)
		}
		return i, err
	}
	rc, err := a.ReplyConfig(ctx)
	if err != nil {
		return nil, err
	}
	fc, err := a.FollowUp(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := a.AutoSend(ctx)
	if err != nil {
		return nil, err
	}
	if out.AutoReply, err = info(a.Store.ReplyQueue, workReply, rc.Enabled); err != nil {
		return nil, err
	}
	if o := out.AutoReply.Queue.OldestPending; o > 0 && a.now().Unix()-o > 600 && out.AutoReply.Note == "" {
		out.AutoReply.Note = "Ada yang tertahan lebih dari 10 menit; lihat auto_reply_status."
	}
	if out.FollowUp, err = info(a.Store.FollowUpQueue, workSend, fc.Enabled); err != nil {
		return nil, err
	}
	if out.AutoSend, err = info(a.Store.AutoSendQueue, workSend, sc.Enabled); err != nil {
		return nil, err
	}
	if out.NoReply, err = a.Store.NoReplyReasons(ctx, acc, since); err != nil {
		return nil, err
	}
	out.Skipped, err = a.Store.SkipReasons(ctx, acc, since)
	for i := range out.Skipped {
		out.Skipped[i].Reason = blockText(out.Skipped[i].Reason)
	}
	return out, err
}

func blockText(code string) string {
	if t := store.ReplyBlocks[code]; t != "" {
		return t
	}
	return code
}

// ---- Pemakaian AI ----

type AIUsageStats struct {
	Days  int `json:"days"`
	Total struct {
		Calls     int     `json:"calls"`
		Errors    int     `json:"errors"`
		ErrorRate float64 `json:"error_rate"` // 0-1
		TokensIn  int     `json:"tokens_in"`
		TokensOut int     `json:"tokens_out"`
		CostUSD   float64 `json:"cost_usd"`
		// Unpriced: berhasil, tapi harga tokennya belum diisi.
		Unpriced  int   `json:"unpriced"`
		LatencyMS int64 `json:"avg_latency_ms"`
	} `json:"total"`
	Rows      []store.UsageRow       `json:"rows"`
	Daily     []store.UsageDay       `json:"daily"`
	Sessions  []store.SessionAIUsage `json:"auto_reply_by_session"`
	Errors    []store.AICall         `json:"recent_errors"`
	LastOK    string                 `json:"last_success_at"`
	ByPurpose string                 `json:"purpose,omitempty"`
}

// AIUsageStats: acc hanya menyaring Sessions; fitur selain auto balas tidak
// mencatat nomornya.
func (a *App) AIUsageStats(ctx context.Context, purpose string, acc store.Account, days int) (*AIUsageStats, error) {
	since := a.startOfDay().AddDate(0, 0, 1-days)
	out := &AIUsageStats{Days: days, ByPurpose: purpose, Rows: []store.UsageRow{}}
	rows, err := a.Store.AIUsageSummary(ctx, since)
	if err != nil {
		return nil, err
	}
	t, ms := &out.Total, int64(0)
	for _, r := range rows {
		if purpose != "" && r.Purpose != purpose {
			continue
		}
		out.Rows = append(out.Rows, r)
		t.Calls, t.Errors, t.TokensIn, t.TokensOut = t.Calls+r.Calls, t.Errors+r.Errors, t.TokensIn+r.TokensIn, t.TokensOut+r.TokensOut
		t.CostUSD, t.Unpriced = t.CostUSD+r.CostUSD, t.Unpriced+r.Unpriced
		ms += r.LatencyMS * int64(r.Calls-r.Errors)
	}
	if t.Calls > 0 {
		t.ErrorRate = float64(t.Errors) / float64(t.Calls)
	}
	if ok := t.Calls - t.Errors; ok > 0 {
		t.LatencyMS = ms / int64(ok)
	}
	if out.Daily, err = a.Store.AIUsageDaily(ctx, purpose, since); err != nil {
		return nil, err
	}
	if out.Sessions, err = a.Store.ReplyUsageBySession(ctx, acc, since); err != nil {
		return nil, err
	}
	if out.Errors, err = a.Store.AIErrors(ctx, purpose, since, 10); err != nil {
		return nil, err
	}
	last, err := a.Store.LastAISuccess(ctx)
	out.LastOK = at(last)
	return out, err
}

// ---- Satu leads ----

type LeadReplyState struct {
	// WouldReply: pesan yang masuk sekarang akan diproses. Reasons: penghalangnya.
	WouldReply  bool     `json:"would_reply_now"`
	Mode        string   `json:"mode"` // draft atau otomatis
	Reasons     []string `json:"reasons"`
	Note        string   `json:"note,omitempty"`
	Paused      bool     `json:"paused"`
	PausedUntil string   `json:"paused_until,omitempty"` // kosong saat Paused = sampai dilanjutkan
	PauseReason string   `json:"pause_reason,omitempty"`
	Persona     string   `json:"persona"`
	Model       string   `json:"model"`
	NumberState string   `json:"number_state"`
	// Last: hasil pesan terakhir yang masuk antrean. LastSkip: pesan setelah itu
	// yang dilewati.
	Last     *LeadReply `json:"last"`
	LastSkip *LeadSkip  `json:"last_skipped"`
	// LastOutSource: siapa yang menulis pesan terakhir kita (manual_cs,
	// outbound_template, auto_send, auto_followup, ai_auto_reply,
	// external_manual, unknown).
	LastOutSource string `json:"last_our_message_source,omitempty"`
	// TestContact: nomor testing. ContextSince: AI hanya membaca pesan setelah ini.
	TestContact  bool          `json:"test_contact"`
	ContextSince string        `json:"context_since,omitempty"`
	Trace        []store.Trace `json:"trace"`
}

type LeadReply struct {
	ID        int64  `json:"id"`
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
	Error     string `json:"error,omitempty"`
	MessageAt string `json:"customer_message_at"`
	SentAt    string `json:"sent_at,omitempty"`
}

type LeadSkip struct {
	Reason string `json:"reason"`
	At     string `json:"at"`
}

type LeadFollowState struct {
	// Eligible: draft berikutnya akan ditulis pada DueAt. Reasons: penghalangnya.
	Eligible bool            `json:"eligible"`
	Reasons  []string        `json:"reasons"`
	Sent     int             `json:"sent"` // terkirim sejak balasan terakhirnya
	Max      int             `json:"max"`
	DueAt    string          `json:"due_at,omitempty"`
	Latest   *store.FollowUp `json:"latest_draft"`
	// blocked: kontaknya tidak boleh dihubungi atau isi chatnya tidak boleh
	// dikirim ke AI.
	blocked bool
}

type LeadAIStatus struct {
	LeadID   int64  `json:"lead_id"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Status   string `json:"status"`
	Server   string `json:"server"`
	Session  string `json:"session"`
	ChatLink string `json:"chat_link,omitempty"`
	// CanContact false = minta berhenti; tidak ada kiriman otomatis apa pun.
	CanContact bool             `json:"can_contact"`
	OptedOutAt string           `json:"opted_out_at,omitempty"`
	LastIn     string           `json:"last_customer_message_at"`
	LastOut    string           `json:"last_our_message_at"`
	AutoReply  *LeadReplyState  `json:"auto_reply"`
	FollowUp   *LeadFollowState `json:"auto_follow_up"`
	Insight    *LeadAIInsight   `json:"insight"` // null = belum dianalisis
}

type LeadAIInsight struct {
	Score      int    `json:"score"`
	Intent     string `json:"intent"`
	Stage      string `json:"stage"`
	NeedsHuman bool   `json:"needs_human"`
	NextAction string `json:"next_action"`
	UpdatedAt  string `json:"updated_at"`
}

// LeadByIDOrPhone mencari leads dari ID, atau nomornya kalau ID kosong.
func (a *App) LeadByIDOrPhone(ctx context.Context, id int64, phone string) (*store.Lead, error) {
	if id > 0 {
		return a.Store.GetLead(ctx, id)
	}
	num, err := a.ContactPhone(ctx, phone)
	if err != nil {
		return nil, err
	}
	l, err := a.Store.GetLeadByPhone(ctx, num)
	if errors.Is(err, store.ErrNotFound) {
		err = errors.New("nomor ini belum tercatat sebagai leads")
	}
	return l, err
}

func (a *App) LeadAIStatus(ctx context.Context, l *store.Lead) (*LeadAIStatus, error) {
	stop, err := a.Store.OptedOutAt(ctx, l.Phone)
	if err != nil {
		return nil, err
	}
	stopped, err := a.Store.OptedOut(ctx, l.Phone)
	if err != nil {
		return nil, err
	}
	out := &LeadAIStatus{LeadID: l.ID, Name: l.Name, Phone: l.Phone, Status: l.Status, Server: l.WAServer, Session: l.WASession, ChatLink: a.ChatLink(l.ID),
		CanContact: !stopped, OptedOutAt: at(stop), LastIn: at(l.LastInboundAt), LastOut: at(l.LastOutboundAt)}
	if out.AutoReply, err = a.leadReplyState(ctx, l); err != nil {
		return nil, err
	}
	if out.FollowUp, err = a.leadFollowState(ctx, l); err != nil {
		return nil, err
	}
	in, err := a.LeadInsight(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	if i := in.Insight; i != nil {
		out.Insight = &LeadAIInsight{Score: in.Score, Intent: i.Intent, Stage: i.Stage, NeedsHuman: in.NeedsHuman, NextAction: i.NextAction, UpdatedAt: at(i.UpdatedAt)}
	}
	return out, nil
}

func (a *App) leadReplyState(ctx context.Context, l *store.Lead) (*LeadReplyState, error) {
	out := &LeadReplyState{Mode: "draft", Reasons: []string{}, NumberState: StateDisabled, Trace: []store.Trace{}}
	if l.WASession == "" {
		out.Reasons = append(out.Reasons, "Leads ini belum dipegang nomor WhatsApp mana pun.")
		return out, nil
	}
	acc := store.Account{Server: l.WAServer, Session: l.WASession}
	st, err := a.ReplyStatus(ctx)
	if err != nil {
		return nil, err
	}
	n := defaultReplyNumber(acc.Server, acc.Session)
	i := slices.IndexFunc(st.Numbers, func(o ReplyNumberStatus) bool { return o.Server == acc.Server && o.Session == acc.Session })
	if i < 0 {
		out.Reasons = append(out.Reasons, "Nomor pemegangnya tidak memakai webhook sistem ini, jadi pesannya tidak diketahui.")
	} else {
		n = st.Numbers[i].ReplyNumber
		h, err := a.ReplyHealth(ctx, st, acc)
		if err != nil {
			return nil, err
		}
		num := h.Numbers[0]
		out.Mode, out.Persona, out.Model, out.NumberState = num.Mode, num.Persona, num.Model, num.State
		out.Reasons = append(out.Reasons, num.Problems...)
	}
	codes, err := a.Store.ReplyContactBlocks(ctx, n, l, a.now())
	if err != nil {
		return nil, err
	}
	for _, c := range codes {
		if c != "nomor_dijeda" { // sudah ada di masalah nomornya
			out.Reasons = append(out.Reasons, blockText(c))
		}
		if c == "dijeda" || c == "cs" {
			out.Paused, out.PauseReason = true, blockText(c)
		}
	}
	for _, p := range st.Paused {
		if p.Server == acc.Server && p.Session == acc.Session && p.Contact == l.Phone {
			out.PauseReason = p.Reason
			if p.Until > 0 {
				out.PausedUntil = at(p.Until)
			}
		}
	}
	out.WouldReply = len(out.Reasons) == 0
	if out.WouldReply && out.Mode == "otomatis" {
		unknown, err := a.Store.ReplyUnknownSender(ctx, acc.Server, acc.Session, l, a.now())
		if err != nil {
			return nil, err
		}
		if unknown {
			out.Mode, out.Note = "draft", store.ReplyUnknown
		}
	}
	msgs, err := a.Store.LeadMessages(ctx, l.ID, 30)
	if err != nil {
		return nil, err
	}
	for _, m := range msgs {
		if m.FromMe {
			out.LastOutSource = m.Source
		}
	}
	if out.TestContact = st.Config.testing(l.Phone); out.TestContact {
		since, err := a.Store.ReplyContextSince(ctx, acc.Server, acc.Session, l.Phone)
		if err != nil {
			return nil, err
		}
		out.ContextSince = at(since)
	}
	if out.Trace, err = a.Store.ContactTrace(ctx, acc.Server, acc.Session, l.Phone, 24); err != nil {
		return nil, err
	}
	last, err := a.Store.LastReplyTo(ctx, acc.Server, acc.Session, l.Phone)
	if err != nil {
		return nil, err
	}
	if last != nil {
		out.Last = &LeadReply{ID: last.ID, Status: last.Status, Reason: last.Reason, Error: last.Error, MessageAt: at(last.LastTS), SentAt: at(last.SentAt)}
	}
	skip, err := a.Store.LastSkip(ctx, acc.Server, acc.Session, l.Phone)
	if err != nil {
		return nil, err
	}
	if skip != nil && (last == nil || skip.TS >= last.LastTS) {
		out.LastSkip = &LeadSkip{Reason: blockText(skip.Reason), At: at(skip.TS)}
	}
	return out, nil
}

func (a *App) leadFollowState(ctx context.Context, l *store.Lead) (*LeadFollowState, error) {
	cfg, err := a.FollowUp(ctx)
	if err != nil {
		return nil, err
	}
	out := &LeadFollowState{Reasons: []string{}, Max: len(cfg.Days)}
	no := func(why string) { out.Reasons = append(out.Reasons, why) }
	if !cfg.Enabled {
		no("Auto follow up dimatikan.")
	}
	if out.Sent, err = a.Store.FollowStep(ctx, l.ID); err != nil {
		return nil, err
	}
	stopped, err := a.Store.OptedOut(ctx, l.Phone)
	if err != nil {
		return nil, err
	}
	private := l.Source == "whatsapp_masuk" && l.Status != "minat" && !cfg.IncludeInbound
	out.blocked = stopped || private
	switch {
	case stopped:
		no(blockText("stop"))
	case private:
		no("Kontak ini chat duluan tanpa pernah diimpor, jadi dianggap chat pribadi.")
	case l.WASession == "":
		no("Leads ini belum dipegang nomor WhatsApp mana pun.")
	case l.LastOutboundAt == 0:
		no("Belum pernah kita kirimi pesan.")
	default:
		why, err := a.Store.FollowUpBlocked(ctx, &store.FollowUp{LeadID: l.ID, Anchor: l.LastOutboundAt}, cfg.filter(), followMaxAge, a.now())
		if err != nil {
			return nil, err
		}
		if why == store.FollowChanged {
			why = "Status leads tidak termasuk yang di-follow up, jadwalnya diisi manual ke tanggal mendatang, atau nomornya tidak terdaftar di WhatsApp."
		}
		if why != "" {
			no(why)
		}
		if !slices.Contains(a.followAccounts(ctx), store.Account{Server: l.WAServer, Session: l.WASession}) {
			no("Nomor pemegangnya tidak tersambung atau webhook-nya tidak terpasang.")
		}
	}
	if out.Sent >= out.Max {
		no(fmt.Sprintf("Sudah %d kali di-follow up tanpa dibalas (batasnya %d).", out.Sent, out.Max))
	}
	list, err := a.Store.LeadFollowUps(ctx, l.ID, 1)
	if err != nil {
		return nil, err
	}
	if len(list) > 0 {
		out.Latest = &list[0]
		switch f := list[0]; {
		case f.Status == store.FollowReview:
			no("Sudah ada draft yang menunggu ditinjau.")
		case f.Status == store.FollowApproved || f.Status == store.FollowSending:
			no("Draft-nya sudah disetujui dan menunggu giliran kirim.")
		case f.Status == store.FollowDiscarded && f.Anchor == l.LastOutboundAt:
			no("Draft untuk pesan terakhir kita sudah dibuang.")
		}
	}
	if out.Eligible = len(out.Reasons) == 0; out.Eligible {
		gap := cfg.Days[out.Sent]
		if out.Sent > 0 {
			gap -= cfg.Days[out.Sent-1]
		}
		out.DueAt = at(time.Unix(l.LastOutboundAt, 0).AddDate(0, 0, gap).Unix())
	}
	return out, nil
}
