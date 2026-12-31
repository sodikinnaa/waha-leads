// Package app berisi logika inti: akun WhatsApp di banyak server WAHA,
// kirim pesan dengan konfirmasi dan jeda, serta pencatatan dari webhook.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/config"
	"github.com/sodikinnaa/waha-leads/internal/phone"
	"github.com/sodikinnaa/waha-leads/internal/secret"
	"github.com/sodikinnaa/waha-leads/internal/store"
	"github.com/sodikinnaa/waha-leads/internal/waha"
)

type App struct {
	Cfg   *config.Config
	Store *store.Store
	Box   *secret.Box
	now   func() time.Time

	// Auto kirim: autoRun mencegah putaran tumpang tindih; autoMu menjaga log & rotor.
	autoRun    sync.Mutex
	autoMu     sync.Mutex
	autoEvents []AutoEvent
	autoRotor  int
	// CheckGap: jeda antarcek nomor supaya tidak membanjiri WhatsApp.
	CheckGap time.Duration
	// Fetcher mengunduh file dari link (upload_file). Bawaannya hanya mau
	// menghubungi alamat publik; diganti di tes.
	Fetcher *http.Client
	// AIHTTP menghubungi penyedia AI; juga hanya ke alamat publik.
	AIHTTP *http.Client

	// Auto follow up: masalah terakhir dan yang sedang ditunda.
	followMu      sync.Mutex
	followErr     string
	followRetryAt time.Time
	followSkips   map[int64]time.Time
	insightWait   aiBackoff

	// Auto balas: replyMu menjaga perubahan pengaturan dan kode konfirmasinya.
	replyMu    sync.Mutex
	replyCodes map[string]pendingReplyChange
	retries    map[string]pendingRetry

	// Monitoring: kapan server menyala dan denyut proses latar.
	started time.Time
	beats   heartbeat

	srvMu   sync.RWMutex
	clients map[string]*waha.Client
	names   []string // urutan sesuai waktu ditambahkan

	mu          sync.Mutex
	pending     map[string]pendingSend
	deletes     map[string]pendingDelete     // hapus sesi yang menunggu konfirmasi
	leadDeletes map[string]pendingLeadDelete // hapus leads yang menunggu konfirmasi

	// Halaman Chat: cache daftar nomor dan nomor di balik @lid.
	inbox inboxCache

	brand brandState
	codes codeBox
	forms formState
	// HookHTTP memanggil webhook formulir; hanya ke alamat publik.
	HookHTTP *http.Client
}

// New membuat App dan memuat server dari database. Server di config.yaml
// yang belum ada di database dimasukkan dulu (isian awal).
func New(ctx context.Context, cfg *config.Config, st *store.Store, box *secret.Box) (*App, error) {
	a := &App{Cfg: cfg, Store: st, Box: box, clients: map[string]*waha.Client{}, now: time.Now, pending: map[string]pendingSend{}, CheckGap: 700 * time.Millisecond, Fetcher: safeFetcher(), AIHTTP: aiHTTP(), HookHTTP: hookHTTP(), forms: formState{kick: make(chan struct{}, 1)}, followSkips: map[int64]time.Time{}, started: time.Now()}
	for _, s := range cfg.Servers {
		enc, err := box.Encrypt(s.APIKey)
		if err != nil {
			return nil, err
		}
		err = st.InsertServer(ctx, store.ServerRow{Name: s.Name, URL: s.URL, APIKeyEnc: enc})
		if err != nil && !errors.Is(err, store.ErrExists) {
			return nil, err
		}
	}
	a.cleanPending()
	return a, a.ReloadServers(ctx)
}

// ReloadServers membaca ulang daftar server dari database.
func (a *App) ReloadServers(ctx context.Context) error {
	rows, err := a.Store.ListServers(ctx)
	if err != nil {
		return err
	}
	clients := make(map[string]*waha.Client, len(rows))
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		key, err := a.Box.Decrypt(r.APIKeyEnc)
		if err != nil {
			return fmt.Errorf("server %s: %w", r.Name, err)
		}
		clients[r.Name] = waha.New(r.URL, key)
		names = append(names, r.Name)
	}
	a.srvMu.Lock()
	a.clients, a.names = clients, names
	a.srvMu.Unlock()
	return nil
}

// Client mengembalikan klien WAHA. Nama server boleh kosong kalau hanya ada satu server.
func (a *App) Client(server string) (string, *waha.Client, error) {
	a.srvMu.RLock()
	defer a.srvMu.RUnlock()
	if len(a.names) == 0 {
		return "", nil, errors.New("belum ada server WAHA; tambahkan dulu di aplikasi desktop (menu Server WAHA)")
	}
	if server == "" {
		if len(a.names) != 1 {
			return "", nil, fmt.Errorf("sebutkan server; pilihan: %s", strings.Join(a.names, ", "))
		}
		server = a.names[0]
	}
	c, ok := a.clients[server]
	if !ok {
		return "", nil, fmt.Errorf("server %q tidak ada; pilihan: %s", server, strings.Join(a.names, ", "))
	}
	return server, c, nil
}

// LeadAccount memeriksa nomor WA yang akan dipasang ke leads. Keduanya
// kosong = kosongkan. Server boleh kosong kalau hanya ada satu server.
func (a *App) LeadAccount(server, session string) ([2]string, error) {
	server, session = strings.TrimSpace(server), strings.TrimSpace(session)
	if server == "" && session == "" {
		return [2]string{}, nil
	}
	if session == "" {
		return [2]string{}, errors.New("sebutkan sesi (nomor WA); lihat list_accounts")
	}
	name, _, err := a.Client(server)
	if err != nil {
		return [2]string{}, err
	}
	return [2]string{name, session}, nil
}

func autoNote(auto bool, server, session string) string {
	if !auto {
		return ""
	}
	return fmt.Sprintf("Dikirim dari %s/%s, nomor yang memegang leads ini. ", server, session)
}

func (a *App) ServerNames() []string {
	a.srvMu.RLock()
	defer a.srvMu.RUnlock()
	return append([]string(nil), a.names...)
}

func (a *App) snapshot() map[string]*waha.Client {
	a.srvMu.RLock()
	defer a.srvMu.RUnlock()
	out := make(map[string]*waha.Client, len(a.clients))
	for k, v := range a.clients {
		out[k] = v
	}
	return out
}

// WebhookURL yang dipasang ke sesi WAHA milik server tertentu.
func (a *App) WebhookURL(server string) string {
	if a.Cfg.WebhookBaseURL == "" {
		return ""
	}
	return a.Cfg.WebhookBaseURL + "/webhook/waha/" + url.PathEscape(server) + "?secret=" + url.QueryEscape(a.Cfg.WebhookSecret)
}

// ---- Akun ----

type Account struct {
	Server   string `json:"server"`
	Session  string `json:"session,omitempty"`
	Status   string `json:"status,omitempty"`
	Phone    string `json:"phone,omitempty"`
	PushName string `json:"push_name,omitempty"`
	Error    string `json:"error,omitempty"`
	// Webhook sistem ini di sesi: on, off, outdated, unknown.
	Webhook string `json:"webhook,omitempty"`
	// Penyimpanan chat (store NOWEB): on, no_full_sync, off, atau kosong bila
	// config tidak terbaca.
	ChatStore string `json:"chat_store,omitempty"`
}

// Accounts mengambil semua sesi dari semua server secara paralel.
func (a *App) Accounts(ctx context.Context) []Account {
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = []Account{}
	)
	for name, c := range a.snapshot() {
		wg.Add(1)
		go func(name string, c *waha.Client) {
			defer wg.Done()
			var list []Account
			sess, err := c.ListSessions(ctx)
			if err != nil {
				list = []Account{{Server: name, Error: err.Error()}}
			}
			for _, s := range sess {
				acc := Account{Server: name, Session: s.Name, Status: s.Status, Webhook: WebhookUnknown}
				if s.Me != nil {
					acc.Phone = phone.FromChatID(s.Me.ID)
					acc.PushName = s.Me.PushName
				}
				if cfg, err := sessionConfig(ctx, c, s); err == nil {
					acc.Webhook = a.webhookState(name, cfg)
					acc.ChatStore = chatStoreState(cfg)
				}
				list = append(list, acc)
			}
			mu.Lock()
			out = append(out, list...)
			mu.Unlock()
		}(name, c)
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Server != out[j].Server {
			return out[i].Server < out[j].Server
		}
		return out[i].Session < out[j].Session
	})
	return out
}

// ---- Belum dibalas ----

type Unreplied struct {
	Server      string `json:"server"`
	Session     string `json:"session"`
	ChatID      string `json:"chat_id"`
	Name        string `json:"name,omitempty"`
	LastMessage string `json:"last_message"`
	At          string `json:"at"`
	HoursWaited int    `json:"hours_waited"`
}

// FindUnreplied mencari chat pribadi yang pesan terakhirnya dari kontak dan
// sudah lebih lama dari `after`. server/session kosong = semua akun aktif.
func (a *App) FindUnreplied(ctx context.Context, server, session string, after time.Duration, perSession int) ([]Unreplied, []string, error) {
	var targets []Account
	for _, acc := range a.Accounts(ctx) {
		if acc.Error != "" || acc.Status != "WORKING" {
			continue
		}
		if server != "" && acc.Server != server {
			continue
		}
		if session != "" && acc.Session != session {
			continue
		}
		targets = append(targets, acc)
	}
	if len(targets) == 0 {
		return nil, nil, errors.New("tidak ada akun aktif (status WORKING) yang cocok")
	}
	now := a.now()
	out := []Unreplied{}
	var warnings []string
	for _, t := range targets {
		_, c, err := a.Client(t.Server)
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		chats, err := c.ChatsOverview(ctx, t.Session, perSession)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s/%s: %v", t.Server, t.Session, err))
			continue
		}
		for _, ch := range chats {
			m := ch.LastMessage
			if m == nil || m.FromMe || strings.HasSuffix(ch.ID, "@g.us") || strings.HasSuffix(ch.ID, "@newsletter") || ch.ID == "status@broadcast" {
				continue
			}
			at := time.Unix(m.Timestamp, 0)
			if now.Sub(at) < after {
				continue
			}
			out = append(out, Unreplied{
				Server: t.Server, Session: t.Session, ChatID: ch.ID, Name: ch.Name,
				LastMessage: m.Body, At: at.Format(time.RFC3339), HoursWaited: int(now.Sub(at).Hours()),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].HoursWaited > out[j].HoursWaited })
	return out, warnings, nil
}

// ---- Kirim pesan dengan konfirmasi ----

type pendingSend struct {
	Server, Session, ChatID, Text string
	Cold                          bool
	Expires                       time.Time
	// Auto: pratinjau ini dibuat auto kirim, bukan orang. Dipakai supaya
	// statistik tidak menghitungnya dua kali sebagai kiriman manual.
	Auto bool
	// Source: asal pesannya (store.SourceManualCS dst.).
	Source string
	// File: lampiran; Text jadi caption. nil = pesan teks biasa.
	File *pendingFile
}

// markAutoSend menandai pratinjau sebagai kiriman mesin.
func (a *App) markAutoSend(code, source string) {
	a.mu.Lock()
	if p, ok := a.pending[code]; ok {
		p.Auto, p.Source = true, source
		a.pending[code] = p
	}
	a.mu.Unlock()
}

type SendPreview struct {
	ConfirmCode string `json:"confirm_code"`
	Server      string `json:"server"`
	Session     string `json:"session"`
	To          string `json:"to"`
	Text        string `json:"text"`
	Cold        bool   `json:"cold"`
	ExpiresAt   string `json:"expires_at"`
	Note        string `json:"note"`
	// File: terisi kalau yang akan dikirim lampiran (Text = caption).
	File *FileInfo `json:"file,omitempty"`
}

// PrepareSend memeriksa tujuan dan jeda, lalu membuat kode konfirmasi.
// Pesan BELUM dikirim; panggil ConfirmSend dengan kodenya.
func (a *App) PrepareSend(ctx context.Context, server, session, to, text string) (*SendPreview, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("isi pesan kosong")
	}
	return a.prepare(ctx, server, session, to, text, nil)
}

// prepare: bagian bersama kirim teks dan file (tujuan, jeda, kode konfirmasi).
func (a *App) prepare(ctx context.Context, server, session, to, text string, file *pendingFile) (*SendPreview, error) {
	// Tanpa session: pakai nomor WA yang memegang leads tujuan (kalau ada),
	// supaya percakapan tetap dari nomor yang sama.
	auto := false
	if session == "" {
		if n, err := a.ContactPhone(ctx, to); err == nil {
			if l, err := a.Store.GetLeadByPhone(ctx, n); err == nil && l.WASession != "" {
				server, session, auto = l.WAServer, l.WASession, true
			}
		}
	}
	if session == "" {
		return nil, errors.New("sebutkan session (nomor pengirim); lihat list_accounts. Leads ini belum dipegang nomor mana pun")
	}
	server, c, err := a.Client(server)
	if err != nil {
		return nil, err
	}
	chatID, err := a.ContactChatID(ctx, to)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(chatID, "@c.us") {
		ex, err := c.CheckExists(ctx, session, phone.FromChatID(chatID))
		if err != nil {
			return nil, fmt.Errorf("cek nomor gagal: %w", err)
		}
		if !ex.NumberExists {
			return nil, fmt.Errorf("nomor %s tidak terdaftar di WhatsApp", phone.FromChatID(chatID))
		}
		if ex.ChatID != "" {
			chatID = ex.ChatID
		}
	}

	cold, err := a.isCold(ctx, c, session, chatID)
	if err != nil {
		return nil, err
	}
	note := "Kontak ini sudah pernah membalas, jadi tidak kena jeda."
	if cold {
		if err := a.checkColdInterval(ctx, server, session); err != nil {
			return nil, err
		}
		note = fmt.Sprintf("Kontak ini belum pernah membalas. Setelah terkirim, nomor ini harus menunggu %s sebelum chat kontak baru lagi.", a.Cfg.ColdSendInterval.Duration)
	}

	code, err := randomCode()
	if err != nil {
		return nil, err
	}
	exp := a.now().Add(10 * time.Minute)
	a.mu.Lock()
	for k, p := range a.pending {
		if a.now().After(p.Expires) {
			delete(a.pending, k)
			a.dropPending(p)
		}
	}
	a.pending[code] = pendingSend{Server: server, Session: session, ChatID: chatID, Text: text, Cold: cold, Expires: exp, File: file}
	a.mu.Unlock()

	var info *FileInfo
	if file != nil {
		info = &FileInfo{Name: file.Name, Mimetype: file.Mimetype, Size: file.Size}
	}
	return &SendPreview{
		File:        info,
		ConfirmCode: code, Server: server, Session: session, To: chatID, Text: text, Cold: cold,
		ExpiresAt: exp.Format(time.RFC3339),
		Note:      autoNote(auto, server, session) + note + " Tampilkan pratinjau ini ke pemilik dan kirim hanya setelah pemilik setuju.",
	}, nil
}

// maybeSentError: pengiriman teks gagal, tapi pesannya mungkin sudah sampai.
type maybeSentError struct{ err error }

func (e *maybeSentError) Error() string { return e.err.Error() }
func (e *maybeSentError) Unwrap() error { return e.err }

// ConfirmSend mengirim pesan yang sudah disiapkan PrepareSend. Kode hanya berlaku sekali.
func (a *App) ConfirmSend(ctx context.Context, code string) (*waha.Message, *pendingSend, error) {
	a.mu.Lock()
	p, ok := a.pending[code]
	if ok {
		delete(a.pending, code)
	}
	a.mu.Unlock()
	if ok {
		// File sementara selalu dibuang; yang terkirim sudah dipindah keepFile.
		defer a.dropPending(p)
	}
	if !ok || a.now().After(p.Expires) {
		return nil, nil, errors.New("kode konfirmasi tidak dikenal atau kedaluwarsa; siapkan ulang pesannya")
	}
	if p.Cold {
		if err := a.checkColdInterval(ctx, p.Server, p.Session); err != nil {
			return nil, nil, err
		}
	}
	_, c, err := a.Client(p.Server)
	if err != nil {
		return nil, nil, err
	}
	// Asalnya dicatat sebelum dikirim, supaya auto balas bisa membedakan CS yang
	// mengambil alih dari template dan kiriman mesin.
	contact := phone.FromChatID(p.ChatID)
	if p.Source == "" {
		p.Source = store.SourceManualCS
		if ok, err := a.Store.IsTemplate(ctx, contact, p.Text); err != nil {
			return nil, nil, err
		} else if ok {
			p.Source = store.SourceTemplate
		}
	}
	mark, err := a.Store.StartSend(ctx, p.Server, p.Session, contact, p.Text, p.Source, a.now())
	if err != nil {
		return nil, nil, err
	}
	// Kalau hasilnya tidak pasti, catatannya dibiarkan: pesannya mungkin sampai.
	marked := func(msg *waha.Message, err error) {
		id := ""
		if err == nil {
			id = msg.ID
		}
		if err == nil && id == "" || err != nil && waha.MaybeSent(err) {
			return
		}
		if merr := a.Store.EndSend(context.WithoutCancel(ctx), mark, id); merr != nil {
			slog.Warn("asal kiriman gagal dilengkapi", "error", merr)
		}
	}
	var msg *waha.Message
	var keepErr error
	if p.File != nil {
		msg, err = a.sendPendingFile(ctx, c, p)
		marked(msg, err)
		if err != nil {
			return nil, nil, sendFileError(err)
		}
		// Sudah terkirim: pencatatan tidak boleh batal karena browser ditutup.
		ctx = context.WithoutCancel(ctx)
		if msg.ID == "" {
			msg.ID = store.LocalID + p.File.ID
		}
		keepErr = a.keepFile(ctx, p, msg)
	} else {
		msg, err = c.SendText(ctx, p.Session, p.ChatID, p.Text)
		marked(msg, err)
		if err != nil {
			if waha.MaybeSent(err) {
				err = &maybeSentError{err}
			}
			return nil, nil, err
		}
	}
	a.recordSent(ctx, p, msg)
	a.humanReplied(ctx, msg.ID, store.Message{Server: p.Server, Session: p.Session, ChatID: p.ChatID, FromMe: true, Body: p.Text, TS: a.now().Unix(), Source: p.Source}, phone.FromChatID(p.ChatID))
	if !p.Auto {
		// Kiriman auto dicatat di autoSendOne, lengkap dengan alasan gagalnya.
		a.logSend(ctx, store.Event{Source: store.SourceManual, OK: true,
			LeadID: a.leadIDByChat(ctx, p.ChatID), Server: p.Server, Session: p.Session,
			Detail: "terkirim"})
	}
	// Kiriman auto selalu memakai jatah jeda, juga kalau kontaknya ternyata
	// pernah membalas di WhatsApp; kalau tidak, rotator mengirim tiap menit.
	if err := a.Store.RecordSend(ctx, p.Server, p.Session, p.ChatID, p.Cold || p.Auto, a.now()); err != nil {
		return msg, &p, fmt.Errorf("terkirim, tapi gagal dicatat: %w", err)
	}
	a.formLinkSent(ctx, code)
	if keepErr != nil {
		slog.Warn("file terkirim tapi gagal disimpan", "error", keepErr)
		return msg, &p, fmt.Errorf("terkirim, tapi file tidak tersimpan di riwayat: %w", keepErr)
	}
	return msg, &p, nil
}

// recordSent menyimpan pesan keluar ke riwayat chat sendiri, jadi tidak
// bergantung pada webhook WAHA (yang bisa hanya mengirim pesan masuk).
// Kalau webhook juga datang, ID yang sama tidak dobel.
func (a *App) recordSent(ctx context.Context, p pendingSend, msg *waha.Message) {
	id, ts := "", a.now().Unix()
	if msg != nil {
		id = msg.ID
		if msg.Timestamp > 0 {
			ts = msg.Timestamp
		}
	}
	if id == "" {
		code, _ := randomCode()
		id = store.LocalID + code
	}
	_, err := a.Store.RecordMessage(ctx, id, phone.FromChatID(p.ChatID), store.Message{
		Server: p.Server, Session: p.Session, ChatID: p.ChatID, FromMe: true, Body: p.Text, TS: ts, Source: p.Source,
	})
	if err != nil {
		slog.Warn("gagal mencatat pesan keluar", "error", err)
	}
}

// SyncLeadChat menarik riwayat chat leads dari WAHA dan menyimpan yang belum
// tercatat (pesan lama sebelum pencatatan keluar ada, atau webhook yang
// terlewat). Hanya jalan bila leads sudah dipegang satu nomor.
func (a *App) SyncLeadChat(ctx context.Context, l *store.Lead) error {
	if l == nil || l.WAServer == "" || l.WASession == "" {
		return nil
	}
	_, c, err := a.Client(l.WAServer)
	if err != nil {
		return err
	}
	chatID := phone.ToChatID(l.Phone)
	msgs, err := c.Messages(ctx, l.WASession, chatID, 50)
	if err != nil {
		return err
	}
	// Leads bisa dihapus selagi menunggu WAHA; mencatat pesannya akan membuatnya lagi.
	if _, err := a.Store.GetLead(ctx, l.ID); err != nil {
		return err
	}
	deleted, err := a.Store.ChatDeletedAt(ctx, l.WAServer, l.WASession, chatID, l.Phone)
	if err != nil {
		return err
	}
	for i := len(msgs) - 1; i >= 0; i-- { // WAHA: terbaru dulu; catat dari yang lama
		m := msgs[i]
		if m.ID == "" || m.Timestamp == 0 || m.Timestamp <= deleted {
			continue
		}
		if _, err := a.Store.RecordMessage(ctx, m.ID, l.Phone, store.Message{
			Server: l.WAServer, Session: l.WASession, ChatID: chatID, FromMe: m.FromMe, Body: m.Body, TS: m.Timestamp, Media: m.Attachment(), Quote: m.Quoted(),
		}); err != nil {
			return err
		}
	}
	return nil
}

// leadIDByChat mencari leads dari chatId. 0 kalau nomornya bukan leads.
func (a *App) leadIDByChat(ctx context.Context, chatID string) int64 {
	l, err := a.Store.GetLeadByPhone(ctx, phone.FromChatID(chatID))
	if err != nil || l == nil {
		return 0
	}
	return l.ID
}

// logSend mencatat satu percobaan kirim ke riwayat permanen.
func (a *App) logSend(ctx context.Context, e store.Event) {
	e.Kind = store.EventSend
	if err := a.Store.LogEvent(ctx, e, a.now()); err != nil {
		slog.Warn("gagal mencatat statistik kirim", "error", err)
	}
}

func (a *App) checkColdInterval(ctx context.Context, server, session string) error {
	last, err := a.Store.LastColdSend(ctx, server, session)
	if err != nil {
		return err
	}
	if last.IsZero() {
		return nil
	}
	wait := a.Cfg.ColdSendInterval.Duration - a.now().Sub(last)
	if wait > 0 {
		return fmt.Errorf("nomor %s/%s baru saja chat kontak baru; tunggu %s lagi (jeda %s untuk keamanan nomor)",
			server, session, wait.Round(time.Minute), a.Cfg.ColdSendInterval.Duration)
	}
	return nil
}

// isCold: belum ada satu pun pesan dari kontak di percakapan ini.
func (a *App) isCold(ctx context.Context, c *waha.Client, session, chatID string) (bool, error) {
	msgs, err := c.Messages(ctx, session, chatID, 50)
	if err != nil {
		var apiErr *waha.APIError
		if errors.As(err, &apiErr) && apiErr.Status == 404 {
			return true, nil
		}
		return false, fmt.Errorf("baca riwayat chat gagal: %w", err)
	}
	for _, m := range msgs {
		if !m.FromMe {
			return false, nil
		}
	}
	return true, nil
}

func randomCode() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ---- Webhook ----

// HandleEvent mencatat pesan dari webhook WAHA ke database, beserta jejak
// webhook-nya untuk monitoring.
func (a *App) HandleEvent(ctx context.Context, server string, ev waha.Event) error {
	customer, err := a.handleEvent(ctx, server, ev)
	msg := ""
	if err != nil {
		msg = short(err.Error(), 200)
	}
	if e := a.Store.SawWebhook(context.WithoutCancel(ctx), server, ev.Session, customer, msg, a.now()); e != nil {
		slog.Warn("jejak webhook gagal dicatat", "server", server, "session", ev.Session, "error", e)
	}
	return err
}

// handleEvent: customer = pesan pribadi dari pelanggan.
func (a *App) handleEvent(ctx context.Context, server string, ev waha.Event) (customer bool, err error) {
	if ev.Event != "message.any" && ev.Event != "message" {
		return false, nil
	}
	var m waha.Message
	if err := json.Unmarshal(ev.Payload, &m); err != nil {
		return false, fmt.Errorf("payload pesan tidak terbaca: %w", err)
	}
	chatID := m.ChatID()
	if strings.HasSuffix(chatID, "@g.us") || chatID == "status@broadcast" || strings.HasSuffix(chatID, "@newsletter") {
		return false, nil
	}
	customer = !m.FromMe
	ts := m.Timestamp
	if ts == 0 {
		ts = a.now().Unix()
	}
	num := phone.FromChatID(chatID)
	if num == "" && strings.HasSuffix(chatID, "@lid") {
		// WhatsApp menyembunyikan nomor di balik @lid; tanya WAHA nomornya
		// supaya pesan tetap bisa dicocokkan ke leads.
		if _, c, err := a.Client(server); err == nil {
			num = a.chatPhone(ctx, c, server, ev.Session, chatID)
		}
	}
	// Webhook yang terlambat untuk chat yang sudah dihapus tidak dicatat lagi.
	deleted, err := a.Store.ChatDeletedAt(ctx, server, ev.Session, chatID, num)
	if err != nil || ts <= deleted {
		return customer, err
	}
	rec := store.Message{Server: server, Session: ev.Session, ChatID: chatID, FromMe: m.FromMe, Body: m.Body, TS: ts, Media: m.Attachment(), Quote: m.Quoted()}
	if m.FromMe && m.Source == "app" {
		rec.Source = store.SourceExternal
	}
	lead, err := a.Store.RecordMessage(ctx, m.ID, num, rec)
	if err != nil {
		return customer, err
	}
	if m.FromMe {
		a.humanReplied(ctx, m.ID, rec, num)
		return customer, nil
	}
	return customer, a.queueReply(ctx, m, rec, num, lead)
}
