package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	// Jenis dan nama medianya, kalau WAHA memberitahunya. Isinya lewat InboxMedia.
	MediaType string `json:"media_type,omitempty"`
	MediaName string `json:"media_name,omitempty"`
	// ChatID: chat asal pesan, hanya kalau berbeda dari chat yang dibuka.
	ChatID string `json:"chat_id,omitempty"`
	// File: lampiran yang kita kirim lewat sistem ini (bisa dibuka lagi).
	File *store.Attachment `json:"file,omitempty"`
	// Pengirim, hanya untuk pesan masuk di grup. Nama dan nomor bisa kosong
	// kalau WhatsApp menyembunyikannya (@lid).
	SenderID    string `json:"sender_id,omitempty"`
	SenderName  string `json:"sender_name,omitempty"`
	SenderPhone string `json:"sender_phone,omitempty"`
	// Quote: pesan yang dikutip pesan ini.
	Quote *InboxQuote `json:"quote,omitempty"`
}

type InboxQuote struct {
	Body  string `json:"body"`
	Media bool   `json:"media,omitempty"`
	// From: penulis yang dikutip, "me" atau "contact". Kosong = tidak diketahui.
	From string `json:"from,omitempty"`
}

// addQuotes mengisi kutipan dari riwayat WAHA. Isi dan penulisnya dilengkapi
// dari pesan aslinya kalau ikut dimuat.
func addQuotes(msgs []InboxMessage, quotes map[string]*waha.ReplyTo, us string) {
	if len(quotes) == 0 {
		return
	}
	byKey := map[string]int{}
	for i, m := range msgs {
		byKey[waha.MessageKey(m.ID)] = i
	}
	for i := range msgs {
		r := quotes[msgs[i].ID]
		if r == nil {
			continue
		}
		q := InboxQuote{Body: r.Body, Media: r.HasMedia}
		if j, ok := byKey[waha.MessageKey(r.ID)]; ok && r.ID != "" {
			o := msgs[j]
			if q.From = "contact"; o.FromMe {
				q.From = "me"
			}
			if q.Body == "" {
				q.Body = o.Body
			}
			q.Media = q.Media || o.HasMedia
		} else if n := phone.FromChatID(r.Participant); n != "" && us != "" {
			if q.From = "contact"; n == us {
				q.From = "me"
			}
		}
		if q.Body = short(q.Body, 300); q.Body != "" || q.Media {
			msgs[i].Quote = &q
		}
	}
}

type inboxCache struct {
	mu   sync.Mutex
	at   time.Time
	accs []Account

	lidMu sync.Mutex
	lidPN map[string]string // server/session/lid -> nomor
	// lidMiss: @lid pengirim grup yang nomornya belum diketahui WAHA, dan kapan ditanya.
	lidMiss map[string]time.Time

	groupMu sync.Mutex
	groups  map[string]groupNames // server/session -> grup yang diikuti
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
	remember := func(n string) {
		a.inbox.lidMu.Lock()
		if a.inbox.lidPN == nil {
			a.inbox.lidPN = map[string]string{}
		}
		a.inbox.lidPN[key] = n
		a.inbox.lidMu.Unlock()
	}
	if n, err := a.Store.LIDPhone(ctx, server, session, chatID); err == nil && n != "" {
		remember(n)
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
		if err := a.linkLID(ctx, server, session, chatID, n); err != nil {
			slog.Warn("kontak @lid gagal disambungkan", "error", err)
			return n // dicoba lagi lain kali
		}
		remember(n)
	}
	return n
}

// chatLister membaca daftar chat satu nomor.
type chatLister func(ctx context.Context, t Account, limit int) ([]InboxChat, error)

// InboxChats: chat pribadi terbaru dari satu nomor, atau dari semua nomor
// Chat kalau session kosong. Nomor yang gagal dibaca masuk ke
// warnings; yang gagal karena store NOWEB belum aktif juga masuk ke needStore.
func (a *App) InboxChats(ctx context.Context, server, session string, limit int) (chats []InboxChat, warnings []string, needStore []Account, err error) {
	return a.inboxList(ctx, server, session, limit, a.sessionChats)
}

func (a *App) inboxList(ctx context.Context, server, session string, limit int, list chatLister) (chats []InboxChat, warnings []string, needStore []Account, err error) {
	if limit <= 0 {
		limit = InboxDefaultChats
	}
	limit = min(limit, InboxMaxChats)
	var targets []Account
	if session != "" {
		acc, err := a.inboxAccount(ctx, server, session)
		if err != nil {
			return nil, nil, nil, err
		}
		targets = []Account{acc}
	} else {
		targets = a.InboxAccounts(ctx)
	}

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = []InboxChat{}
	)
	warnings, needStore = []string{}, []Account{}
	for _, t := range targets {
		if t.Status != "WORKING" {
			warnings = append(warnings, fmt.Sprintf("%s: sesi WhatsApp %s, perlu di-restart atau scan ulang di halaman Nomor WhatsApp", t.Session, t.Status))
			continue
		}
		wg.Add(1)
		go func(t Account) {
			defer wg.Done()
			found, err := list(ctx, t, limit)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				warnings = append(warnings, inboxWarning(t.Session, err))
				if storeOff(err) {
					needStore = append(needStore, t)
				}
				return
			}
			out = append(out, found...)
		}(t)
	}
	wg.Wait()
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastAt > out[j].LastAt })
	sort.Strings(warnings)
	return out, warnings, needStore, nil
}

// storeOff: WAHA menolak karena store NOWEB belum aktif di sesi itu.
func storeOff(err error) bool { return strings.Contains(err.Error(), "noweb.store") }

// inboxWarning: alasan nomor gagal dibaca, dalam kalimat yang bisa dipahami
// pemilik (bukan JSON mentah dari WAHA).
func inboxWarning(session string, err error) string {
	msg := err.Error()
	switch {
	case storeOff(err):
		return session + ": penyimpanan chat (NOWEB store) belum aktif di sesi WAHA ini, jadi daftar chat tidak bisa dibaca"
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(msg, "deadline exceeded") || strings.Contains(msg, "Timeout"):
		return session + ": WAHA terlalu lama menjawab, coba muat ulang"
	}
	if r := []rune(msg); len(r) > 160 {
		msg = string(r[:160]) + "…"
	}
	return session + ": " + msg
}

// overviewPages: batas halaman yang dibaca untuk melengkapi chat pribadi.
const overviewPages = 5

// privateOverview: sampai limit chat pribadi terbaru. WAHA menghitung grup ke
// dalam limit-nya, jadi chat yang tergeser grup diambil dari halaman berikutnya.
func privateOverview(ctx context.Context, c *waha.Client, session string, limit int) ([]waha.ChatOverview, error) {
	var out []waha.ChatOverview
	seen := map[string]bool{}
	for page, offset, size := 0, 0, limit; page < overviewPages; page++ {
		chats, err := c.ChatsOverviewPage(ctx, session, size, offset)
		if err != nil && page == 0 {
			return nil, err
		}
		if err != nil {
			break // halaman tambahan gagal: tampilkan yang sudah ada
		}
		for _, ch := range chats {
			if privateChat(ch.ID) && !seen[ch.ID] && len(out) < limit {
				seen[ch.ID] = true
				out = append(out, ch)
			}
		}
		if len(out) >= limit || len(chats) < size {
			break
		}
		offset += len(chats)
		size = min(limit, 2*(limit-len(out)))
	}
	return out, nil
}

func inboxChat(t Account, ch waha.ChatOverview) InboxChat {
	r := InboxChat{Server: t.Server, Session: t.Session, ChatID: ch.ID, Name: ch.Name}
	if m := ch.LastMessage; m != nil {
		r.LastBody, r.LastFromMe, r.LastAt, r.LastMedia = m.Body, m.FromMe, m.Timestamp, m.HasMedia
	}
	return r
}

func (a *App) sessionChats(ctx context.Context, t Account, limit int) ([]InboxChat, error) {
	_, c, err := a.Client(t.Server)
	if err != nil {
		return nil, err
	}
	chats, err := privateOverview(ctx, c, t.Session, limit)
	if err != nil {
		return nil, err
	}
	out := make([]InboxChat, 0, len(chats))
	for _, ch := range chats {
		out = append(out, inboxChat(t, ch))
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
	visible := out[:0]
	for _, r := range out {
		deleted, err := a.Store.ChatDeletedAt(ctx, t.Server, t.Session, r.ChatID, r.Phone)
		if err != nil {
			return nil, err
		}
		if deleted == 0 || r.LastAt > deleted {
			visible = append(visible, r)
		}
	}
	out = visible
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

// InboxMessages: isi satu chat, urut dari lama ke baru, plus leads-nya (kalau
// ada). Grup dibaca terpisah (lihat groupMessages) dan tidak pernah punya leads.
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
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, InboxMaxMessages)
	if IsGroup(chatID) {
		msgs, err := a.groupMessages(ctx, acc, chatID, limit)
		return msgs, nil, err
	}
	if !privateChat(chatID) {
		return nil, nil, errors.New("hanya chat pribadi dan grup yang bisa dibuka di sini")
	}
	_, c, err := a.Client(acc.Server)
	if err != nil {
		return nil, nil, err
	}
	msgs, err := c.Messages(ctx, acc.Session, chatID, limit)
	if err != nil {
		return nil, nil, err
	}
	num := a.chatPhone(ctx, c, acc.Server, acc.Session, chatID)
	deleted, err := a.Store.ChatDeletedAt(ctx, acc.Server, acc.Session, chatID, num)
	if err != nil {
		return nil, nil, err
	}
	out, quotes := make([]InboxMessage, 0, len(msgs)), map[string]*waha.ReplyTo{}
	for i := len(msgs) - 1; i >= 0; i-- { // WAHA: terbaru dulu
		m := msgs[i]
		if m.ReplyTo != nil {
			quotes[m.ID] = m.ReplyTo
		}
		if deleted > 0 && m.Timestamp <= deleted {
			continue
		}
		out = append(out, InboxMessage{ID: m.ID, FromMe: m.FromMe, Body: m.Body, TS: m.Timestamp, HasMedia: m.HasMedia, MediaType: m.MediaType(), MediaName: m.MediaName()})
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
	if num != "" {
		if l, err := a.Store.GetLeadByPhone(ctx, num); err == nil {
			lead = l
		}
	}
	if lead != nil {
		if out, err = a.mergeRecorded(ctx, out, lead.ID, acc, limit); err != nil {
			return nil, nil, err
		}
	}
	addQuotes(out, quotes, acc.Phone)
	return out, lead, nil
}

// DeleteChat menghapus chat dari dashboard: riwayat tercatatnya dihapus dan
// chatnya disembunyikan sampai ada pesan baru. WhatsApp di HP tidak berubah.
func (a *App) DeleteChat(ctx context.Context, server, session, chat string) error {
	acc, err := a.inboxAccount(ctx, server, session)
	if err != nil {
		return err
	}
	chatID, err := a.ContactChatID(ctx, strings.TrimSpace(chat))
	if err != nil {
		return err
	}
	if !privateChat(chatID) {
		return errors.New("hanya chat pribadi yang bisa dihapus di sini")
	}
	_, c, err := a.Client(acc.Server)
	if err != nil {
		return err
	}
	num := a.chatPhone(ctx, c, acc.Server, acc.Session, chatID)
	return a.Store.DeleteChat(ctx, acc.Server, acc.Session, chatID, num, a.now())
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
	// Kiriman yang ID WAHA-nya dulu tidak terbaca: pasangannya di riwayat WAHA
	// dicari dari isinya, satu untuk satu.
	own := map[string]bool{}
	for _, m := range recorded {
		own[m.Key] = true
	}
	twin := func(r store.Message) bool {
		for _, m := range msgs {
			key := waha.MessageKey(m.ID)
			if m.FromMe && !own[key] && r.Body != "" && strings.TrimSpace(m.Body) == strings.TrimSpace(r.Body) && max(m.TS-r.TS, r.TS-m.TS) <= store.LocalWindow {
				own[key] = true
				return true
			}
		}
		return false
	}
	for _, m := range recorded {
		if m.Server != acc.Server || m.Session != acc.Session || have[m.Key] {
			continue
		}
		if m.FromMe && strings.HasPrefix(m.Key, store.LocalID) && twin(m) {
			continue
		}
		msgs = append(msgs, InboxMessage{ID: m.Key, FromMe: m.FromMe, Body: m.Body, TS: m.TS,
			HasMedia: m.File != nil || m.Body == "" || m.Media != "", File: m.File, ChatID: m.ChatID})
	}
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].TS < msgs[j].TS })
	if len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	return msgs, nil
}

// linkLID menyambungkan semua yang tercatat atas nama lid ke nomornya: pesan
// (beserta permintaan berhenti di dalamnya), jeda, dan jejak.
func (a *App) linkLID(ctx context.Context, server, session, lid, num string) error {
	msgs, err := a.Store.ChatMessages(ctx, server, session, lid)
	if err != nil {
		return err
	}
	for id, m := range msgs {
		if _, err := a.Store.RecordMessage(ctx, id, num, m); err != nil {
			return err
		}
	}
	return a.Store.LinkLID(ctx, server, session, lid, num)
}
