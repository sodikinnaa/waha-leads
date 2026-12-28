package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/phone"
	"github.com/sodikinnaa/waha-leads/internal/store"
	"github.com/sodikinnaa/waha-leads/internal/waha"
)

// Inbox: halaman Chat ala WhatsApp Web. Hanya nomor yang webhook sistem ini
// terpasang (status "on") yang ditampilkan; sesi lain di server WAHA yang
// sama (milik bisnis lain) tidak bisa dibuka lewat sini.

// ErrNotInbox: nomor diminta tapi webhook sistem ini tidak terpasang di sana.
var ErrNotInbox = errors.New("nomor ini tidak tampil di Chat: webhook sistem ini belum dipasang di nomor tersebut")

const (
	inboxCacheTTL     = 30 * time.Second
	InboxDefaultChats = 50
	InboxMaxChats     = 200
	InboxMaxMessages  = 200
)

type InboxChat struct {
	Server     string `json:"server"`
	Session    string `json:"session"`
	ChatID     string `json:"chat_id"`
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	LastBody   string `json:"last_body"`
	LastFromMe bool   `json:"last_from_me"`
	LastAt     int64  `json:"last_at"`
	LastMedia  bool   `json:"last_media"`
	// Data leads kalau nomor kontak ada di daftar leads.
	LeadID     int64  `json:"lead_id,omitempty"`
	LeadName   string `json:"lead_name,omitempty"`
	LeadStatus string `json:"lead_status,omitempty"`
	LeadLabel  string `json:"lead_label,omitempty"`
}

type InboxMessage struct {
	ID       string `json:"id"`
	FromMe   bool   `json:"from_me"`
	Body     string `json:"body"`
	TS       int64  `json:"ts"`
	HasMedia bool   `json:"has_media"`
	// File: lampiran yang kita kirim lewat sistem ini (bisa dibuka lagi).
	File *store.Attachment `json:"file,omitempty"`
}

type inboxCache struct {
	mu   sync.Mutex
	at   time.Time
	accs []Account

	lidMu sync.Mutex
	lidPN map[string]string // server/session/lid -> nomor
}

// resetInbox membuang cache daftar nomor (dipanggil saat webhook diubah).
func (a *App) resetInbox() {
	a.inbox.mu.Lock()
	a.inbox.accs = nil
	a.inbox.mu.Unlock()
}

// InboxAccounts: nomor yang tampil di Chat (webhook sistem ini "on").
// Disimpan sebentar supaya polling halaman tidak membebani WAHA.
func (a *App) InboxAccounts(ctx context.Context) []Account {
	a.inbox.mu.Lock()
	defer a.inbox.mu.Unlock()
	if a.inbox.accs != nil && time.Since(a.inbox.at) < inboxCacheTTL {
		return a.inbox.accs
	}
	out := []Account{}
	for _, acc := range a.Accounts(ctx) {
		if acc.Error == "" && acc.Session != "" && acc.Webhook == WebhookOn {
			out = append(out, acc)
		}
	}
	a.inbox.accs, a.inbox.at = out, time.Now()
	return out
}

func (a *App) inboxAccount(ctx context.Context, server, session string) (Account, error) {
	for _, acc := range a.InboxAccounts(ctx) {
		if acc.Session == session && (server == "" || acc.Server == server) {
			return acc, nil
		}
	}
	return Account{}, ErrNotInbox
}

// privateChat: chat pribadi (bukan grup, saluran, atau status).
func privateChat(id string) bool {
	return id != "" && id != "status@broadcast" &&
		!strings.HasSuffix(id, "@g.us") && !strings.HasSuffix(id, "@newsletter") && !strings.HasSuffix(id, "@broadcast")
}

// chatPhone: nomor kontak dari chatId; "@lid" ditanyakan ke WAHA (disimpan).
func (a *App) chatPhone(ctx context.Context, c *waha.Client, server, session, chatID string) string {
	if n := phone.FromChatID(chatID); n != "" {
		return n
	}
	if !strings.HasSuffix(chatID, "@lid") {
		return ""
	}
	key := server + "/" + session + "/" + chatID
	a.inbox.lidMu.Lock()
	n, ok := a.inbox.lidPN[key]
	a.inbox.lidMu.Unlock()
	if ok {
		return n
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	pn, err := c.PNByLID(cctx, session, chatID)
	if err != nil {
		return ""
	}
	n = phone.FromChatID(pn)
	if n != "" {
		a.inbox.lidMu.Lock()
		if a.inbox.lidPN == nil {
			a.inbox.lidPN = map[string]string{}
		}
		a.inbox.lidPN[key] = n
		a.inbox.lidMu.Unlock()
	}
	return n
}

// InboxChats: chat pribadi terbaru dari satu nomor, atau dari semua nomor
// Chat kalau session kosong. Nomor yang gagal dibaca masuk ke warnings.
func (a *App) InboxChats(ctx context.Context, server, session string, limit int) ([]InboxChat, []string, error) {
	if limit <= 0 {
		limit = InboxDefaultChats
	}
	limit = min(limit, InboxMaxChats)
	var targets []Account
	if session != "" {
		acc, err := a.inboxAccount(ctx, server, session)
		if err != nil {
			return nil, nil, err
		}
		targets = []Account{acc}
	} else {
		targets = a.InboxAccounts(ctx)
	}

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		out      = []InboxChat{}
		warnings = []string{}
	)
	for _, t := range targets {
		if t.Status != "WORKING" {
			warnings = append(warnings, fmt.Sprintf("%s: sesi WhatsApp %s, perlu di-restart atau scan ulang di halaman Nomor WhatsApp", t.Session, t.Status))
			continue
		}
		wg.Add(1)
		go func(t Account) {
			defer wg.Done()
			list, err := a.sessionChats(ctx, t, limit)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				warnings = append(warnings, inboxWarning(t.Session, err))
				return
			}
			out = append(out, list...)
		}(t)
	}
	wg.Wait()
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastAt > out[j].LastAt })
	sort.Strings(warnings)
	return out, warnings, nil
}

// inboxWarning: alasan nomor gagal dibaca, dalam kalimat yang bisa dipahami
// pemilik (bukan JSON mentah dari WAHA).
func inboxWarning(session string, err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "noweb.store"):
		return session + ": penyimpanan chat (NOWEB store) belum aktif di sesi WAHA ini, jadi daftar chat tidak bisa dibaca"
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(msg, "deadline exceeded") || strings.Contains(msg, "Timeout"):
		return session + ": WAHA terlalu lama menjawab, coba muat ulang"
	}
	if r := []rune(msg); len(r) > 160 {
		msg = string(r[:160]) + "…"
	}
	return session + ": " + msg
}

func (a *App) sessionChats(ctx context.Context, t Account, limit int) ([]InboxChat, error) {
	_, c, err := a.Client(t.Server)
	if err != nil {
		return nil, err
	}
	chats, err := c.ChatsOverview(ctx, t.Session, limit)
	if err != nil {
		return nil, err
	}
	out := make([]InboxChat, 0, len(chats))
	for _, ch := range chats {
		if !privateChat(ch.ID) {
			continue
		}
		r := InboxChat{Server: t.Server, Session: t.Session, ChatID: ch.ID, Name: ch.Name}
		if m := ch.LastMessage; m != nil {
			r.LastBody, r.LastFromMe, r.LastAt, r.LastMedia = m.Body, m.FromMe, m.Timestamp, m.HasMedia
		}
		out = append(out, r)
	}
	// Nomor dari @lid ditanyakan paralel (dibatasi) supaya daftar tetap cepat.
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i := range out {
		wg.Add(1)
		sem <- struct{}{}
		go func(r *InboxChat) {
			defer wg.Done()
			defer func() { <-sem }()
			r.Phone = a.chatPhone(ctx, c, t.Server, t.Session, r.ChatID)
		}(&out[i])
	}
	wg.Wait()
	for i := range out {
		if out[i].Phone == "" {
			continue
		}
		if l, err := a.Store.GetLeadByPhone(ctx, out[i].Phone); err == nil && l != nil {
			out[i].LeadID, out[i].LeadName, out[i].LeadStatus, out[i].LeadLabel = l.ID, l.Name, l.Status, l.Category
		}
	}
	return out, nil
}

// InboxMessages: isi satu chat, urut dari lama ke baru, plus leads-nya (kalau ada).
// Hanya membaca; tidak mengubah status leads.
func (a *App) InboxMessages(ctx context.Context, server, session, chat string, limit int) ([]InboxMessage, *store.Lead, error) {
	acc, err := a.inboxAccount(ctx, server, session)
	if err != nil {
		return nil, nil, err
	}
	chatID, err := a.ContactChatID(ctx, strings.TrimSpace(chat))
	if err != nil {
		return nil, nil, err
	}
	if !privateChat(chatID) {
		return nil, nil, errors.New("hanya chat pribadi yang bisa dibuka di sini")
	}
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, InboxMaxMessages)
	_, c, err := a.Client(acc.Server)
	if err != nil {
		return nil, nil, err
	}
	msgs, err := c.Messages(ctx, acc.Session, chatID, limit)
	if err != nil {
		return nil, nil, err
	}
	out := make([]InboxMessage, 0, len(msgs))
	for i := len(msgs) - 1; i >= 0; i-- { // WAHA: terbaru dulu
		m := msgs[i]
		out = append(out, InboxMessage{ID: m.ID, FromMe: m.FromMe, Body: m.Body, TS: m.Timestamp, HasMedia: m.HasMedia})
	}
	var keys []string
	for _, m := range out {
		if m.FromMe {
			keys = append(keys, waha.MessageKey(m.ID))
		}
	}
	files, err := a.Store.AttachmentsByKey(ctx, acc.Server, acc.Session, keys)
	if err != nil {
		return nil, nil, err
	}
	for i := range out {
		if f := files[waha.MessageKey(out[i].ID)]; f != nil && out[i].FromMe {
			out[i].File, out[i].HasMedia = f, true
		}
	}
	var lead *store.Lead
	if n := a.chatPhone(ctx, c, acc.Server, acc.Session, chatID); n != "" {
		if l, err := a.Store.GetLeadByPhone(ctx, n); err == nil {
			lead = l
		}
	}
	if lead != nil {
		if out, err = a.mergeRecorded(ctx, out, lead.ID, acc, limit); err != nil {
			return nil, nil, err
		}
	}
	return out, lead, nil
}

// mergeRecorded menambahkan pesan leads yang tercatat dari webhook di nomor
// ini tapi tidak ada di riwayat chat WAHA. Balasan bisa masuk lewat ID "@lid",
// terpisah dari chat nomornya.
func (a *App) mergeRecorded(ctx context.Context, msgs []InboxMessage, leadID int64, acc Account, limit int) ([]InboxMessage, error) {
	recorded, err := a.Store.LeadMessages(ctx, leadID, limit)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, m := range msgs {
		have[waha.MessageKey(m.ID)] = true
	}
	for _, m := range recorded {
		if m.Server != acc.Server || m.Session != acc.Session || have[m.Key] {
			continue
		}
		msgs = append(msgs, InboxMessage{ID: m.Key, FromMe: m.FromMe, Body: m.Body, TS: m.TS,
			HasMedia: m.File != nil || m.Body == "", File: m.File})
	}
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].TS < msgs[j].TS })
	if len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	return msgs, nil
}
