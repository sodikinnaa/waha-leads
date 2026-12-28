package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/phone"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

// MaxCheck: nomor paling banyak per sekali cek (dijeda CheckGap per nomor).
const MaxCheck = 30

type NumberCheck struct {
	Input  string `json:"input"`
	Phone  string `json:"phone,omitempty"`
	LeadID int64  `json:"lead_id,omitempty"`
	Name   string `json:"name,omitempty"`
	// Status: "ok" terdaftar di WhatsApp, "invalid" tidak terdaftar,
	// "format" bukan nomor yang valid, "error" gagal dicek.
	Status string `json:"status"`
	ChatID string `json:"chat_id,omitempty"`
	Error  string `json:"error,omitempty"`
}

type CheckReport struct {
	Server  string        `json:"server"`
	Session string        `json:"session"`
	Results []NumberCheck `json:"results"`
	OK      int           `json:"ok"`
	Invalid int           `json:"invalid"`
	Failed  int           `json:"failed"`
	// Remaining: leads yang belum pernah dicek (setelah cek ini).
	Remaining int `json:"remaining_unchecked"`
}

// ContactPhone menormalkan nomor yang diketik atau dikirim dashboard. Nomor
// leads yang tersimpan dipakai apa adanya: nomor luar negeri tersimpan tanpa
// "+" ("8190..."), dan menormalkannya lagi mengubahnya jadi nomor Indonesia.
func (a *App) ContactPhone(ctx context.Context, raw string) (string, error) {
	if l, err := a.Store.GetLeadByPhone(ctx, strings.TrimSpace(raw)); err == nil {
		return l.Phone, nil
	}
	return phone.Normalize(raw)
}

// ContactChatID: chatId tujuan; input yang sudah berupa chatId dipakai apa adanya.
func (a *App) ContactChatID(ctx context.Context, raw string) (string, error) {
	if strings.Contains(raw, "@") {
		return raw, nil
	}
	n, err := a.ContactPhone(ctx, raw)
	if err != nil {
		return "", err
	}
	return phone.ToChatID(n), nil
}

// checkerSession memilih sesi untuk mengecek: yang diminta, atau sesi
// WORKING pertama.
func (a *App) checkerSession(ctx context.Context, server, session string) (string, string, error) {
	if session != "" {
		srv, _, err := a.Client(server)
		return srv, session, err
	}
	for _, acc := range a.Accounts(ctx) {
		if acc.Status == "WORKING" && (server == "" || acc.Server == server) {
			return acc.Server, acc.Session, nil
		}
	}
	return "", "", errors.New("tidak ada nomor WhatsApp yang aktif (WORKING) untuk mengecek nomor")
}

// CheckNumbers mengecek apakah nomor valid dan terdaftar di WhatsApp. Hasil
// disimpan ke leads bernomor sama (kolom wa_check).
func (a *App) CheckNumbers(ctx context.Context, server, session string, inputs []string) (*CheckReport, error) {
	if len(inputs) == 0 {
		return nil, errors.New("tidak ada nomor untuk dicek")
	}
	if len(inputs) > MaxCheck {
		return nil, errors.New("maksimal 30 nomor sekali cek")
	}
	srv, sess, err := a.checkerSession(ctx, server, session)
	if err != nil {
		return nil, err
	}
	_, c, err := a.Client(srv)
	if err != nil {
		return nil, err
	}
	rep := &CheckReport{Server: srv, Session: sess, Results: []NumberCheck{}}
	for i, in := range inputs {
		r := NumberCheck{Input: in}
		n, err := a.ContactPhone(ctx, in)
		if err != nil {
			r.Status, r.Error = "format", err.Error()
			rep.Invalid++
			rep.Results = append(rep.Results, r)
			continue
		}
		r.Phone = n
		if l, err := a.Store.GetLeadByPhone(ctx, n); err == nil {
			r.LeadID, r.Name = l.ID, l.Name
		}
		if i > 0 && a.CheckGap > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(a.CheckGap):
			}
		}
		ex, err := c.CheckExists(ctx, sess, n)
		switch {
		case err != nil:
			r.Status, r.Error = "error", err.Error()
			rep.Failed++
		case ex.NumberExists:
			r.Status, r.ChatID = "ok", ex.ChatID
			rep.OK++
		default:
			r.Status = "invalid"
			rep.Invalid++
		}
		if r.Status == "ok" || r.Status == "invalid" {
			if err := a.Store.SetWACheck(ctx, n, r.Status, a.now()); err != nil {
				return nil, err
			}
		}
		rep.Results = append(rep.Results, r)
	}
	rep.Remaining, _ = a.Store.CountUnchecked(ctx)
	return rep, nil
}

// CheckLeads mengecek nomor leads: ids tertentu, atau leads yang belum pernah
// dicek (filter status/nomor), paling banyak limit (<= MaxCheck).
func (a *App) CheckLeads(ctx context.Context, server, session string, ids []int64, status string, acc store.Account, limit int) (*CheckReport, error) {
	if limit <= 0 || limit > MaxCheck {
		limit = MaxCheck
	}
	if len(ids) > MaxCheck {
		return nil, errors.New("maksimal 30 leads sekali cek")
	}
	leads, err := a.Store.LeadsToCheck(ctx, ids, status, acc, limit)
	if err != nil {
		return nil, err
	}
	if len(leads) == 0 {
		n, _ := a.Store.CountUnchecked(ctx)
		return &CheckReport{Results: []NumberCheck{}, Remaining: n}, nil
	}
	phones := make([]string, len(leads))
	for i, l := range leads {
		phones[i] = l.Phone
	}
	return a.CheckNumbers(ctx, server, session, phones)
}
