package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

type pendingLeadDelete struct {
	Target  store.LeadDelete // IDs = persis yang dipratinjau
	Key     string           // sasaran yang diminta
	Actor   string
	Expires time.Time
}

// LeadDeleteResult: pratinjau (ConfirmCode terisi) atau hasil hapus.
type LeadDeleteResult struct {
	Deleted bool `json:"dihapus"`
	// Count dan IDs: yang akan, atau sudah, dihapus.
	Count int     `json:"jumlah"`
	IDs   []int64 `json:"lead_ids"`
	// Sample: beberapa contoh supaya pemilik bisa mengenali isinya.
	Sample []LeadDeleteSample `json:"contoh,omitempty"`
	// Kept: cocok dengan filter tapi dilindungi, per alasan.
	Kept map[string]int `json:"dilindungi,omitempty"`
	// Rest: boleh dihapus tapi melebihi batas sekali jalan.
	Rest int `json:"sisa,omitempty"`
	// Skipped: ada di pratinjau tapi keadaannya sudah berubah.
	Skipped     []int64 `json:"dilewati,omitempty"`
	ConfirmCode string  `json:"confirm_code,omitempty"`
	Note        string  `json:"catatan"`
}

type LeadDeleteSample struct {
	ID    int64  `json:"id"`
	Name  string `json:"nama"`
	Phone string `json:"nomor"`
}

var errLeadDeleteCode = errors.New("kode konfirmasi salah, sudah dipakai, kedaluwarsa, atau untuk sasaran lain; panggil lagi tanpa confirm_code untuk pratinjau baru")

func checkLeadDelete(t *store.LeadDelete) error {
	f := &t.Filter
	f.Status, f.WACheck, f.Label, f.Q = strings.TrimSpace(f.Status), strings.TrimSpace(f.WACheck), strings.TrimSpace(f.Label), strings.TrimSpace(f.Q)
	if f.Status != "" && !slices.Contains(store.Statuses, f.Status) {
		return fmt.Errorf("status %q tidak dikenal; pilihan: %s", f.Status, strings.Join(store.Statuses, ", "))
	}
	switch f.WACheck {
	case "", "invalid", "none":
	case "ok":
		return errors.New("leads dengan nomor valid tidak bisa dihapus lewat filter")
	default:
		return store.ErrWACheck
	}
	if f.Account.Server != "" && f.Account.Session == "" {
		return errors.New("filter server perlu disertai sesinya")
	}
	for _, id := range t.IDs {
		if id <= 0 {
			return errors.New("lead_ids harus berisi ID leads")
		}
	}
	slices.Sort(t.IDs)
	t.IDs = slices.Compact(t.IDs)
	if len(t.IDs) > store.MaxLeadDelete {
		return fmt.Errorf("paling banyak %d leads per sekali hapus", store.MaxLeadDelete)
	}
	if len(t.IDs) == 0 && f.Status == "" && f.WACheck == "" && f.Label == "" && f.Q == "" && f.HasDraft == nil && f.Account.Session == "" {
		return errors.New("isi lead_ids atau minimal satu filter")
	}
	return nil
}

// DeleteLeads menghapus leads dalam dua langkah. Tanpa code: pratinjau, tidak
// ada yang dihapus. Dengan code: hanya ID di pratinjau itu yang dihapus, dan
// tiap ID diperiksa ulang lebih dulu.
func (a *App) DeleteLeads(ctx context.Context, actor string, t store.LeadDelete, code string) (*LeadDeleteResult, error) {
	if err := checkLeadDelete(&t); err != nil {
		return nil, err
	}
	b, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	now := a.now()
	if code != "" {
		a.mu.Lock()
		p, ok := a.leadDeletes[code]
		delete(a.leadDeletes, code)
		a.mu.Unlock()
		if !ok || now.After(p.Expires) || p.Key != string(b) || p.Actor != actor {
			return nil, errLeadDeleteCode
		}
		ids, err := a.Store.DeletePlannedLeads(ctx, p.Target, store.AuditEntry{Actor: actor, Action: "hapus_leads", Target: describeLeadDelete(t)},
			func(ids []int64) string { return fmt.Sprintf("%d leads: %s", len(ids), idRanges(ids)) }, now)
		if err != nil {
			return nil, err
		}
		out := &LeadDeleteResult{Deleted: true, Count: len(ids), IDs: ids, Note: fmt.Sprintf("%d leads dihapus permanen.", len(ids))}
		for _, id := range p.Target.IDs {
			if _, found := slices.BinarySearch(ids, id); !found {
				out.Skipped = append(out.Skipped, id)
			}
		}
		if n := len(out.Skipped); n > 0 {
			out.Note += fmt.Sprintf(" %d dilewati karena berubah sejak pratinjau.", n)
		}
		return out, nil
	}

	plan, err := a.Store.PlanLeadDelete(ctx, t)
	if err != nil {
		return nil, err
	}
	out := &LeadDeleteResult{Count: len(plan.Leads), IDs: []int64{}, Kept: plan.Kept, Rest: plan.Total - len(plan.Leads)}
	for i, l := range plan.Leads {
		out.IDs = append(out.IDs, l.ID)
		if i < 5 {
			out.Sample = append(out.Sample, LeadDeleteSample{l.ID, l.Name, l.Phone})
		}
	}
	if out.Count == 0 {
		out.Note = "Tidak ada leads yang bisa dihapus."
		if plan.Matched > 0 {
			out.Note += fmt.Sprintf(" %d leads cocok, tetapi semuanya dilindungi.", plan.Matched)
		}
		return out, nil
	}
	if code, err = randomCode(); err != nil {
		return nil, err
	}
	approved := t
	approved.IDs = out.IDs
	a.mu.Lock()
	for k, p := range a.leadDeletes {
		if now.After(p.Expires) {
			delete(a.leadDeletes, k)
		}
	}
	if a.leadDeletes == nil {
		a.leadDeletes = map[string]pendingLeadDelete{}
	}
	a.leadDeletes[code] = pendingLeadDelete{Target: approved, Key: string(b), Actor: actor, Expires: now.Add(10 * time.Minute)}
	a.mu.Unlock()
	out.ConfirmCode = code
	out.Note = fmt.Sprintf("BELUM dihapus. %d leads akan dihapus permanen dan tidak bisa dikembalikan. Tunjukkan jumlah dan ID-nya ke pemilik; "+
		"hanya setelah pemilik setuju, panggil lagi dengan parameter yang persis sama ditambah confirm_code. Kode berlaku 10 menit dan sekali pakai.", out.Count)
	if out.Rest > 0 {
		out.Note += fmt.Sprintf(" Masih ada %d lagi di luar batas %d per sekali hapus; ulangi setelah ini.", out.Rest, store.MaxLeadDelete)
	}
	return out, nil
}

// describeLeadDelete: sasaran untuk audit log, tanpa kata kuncinya karena bisa
// berupa nama atau nomor orang.
func describeLeadDelete(t store.LeadDelete) string {
	var out []string
	f := t.Filter
	add := func(k, v string) {
		if v != "" {
			out = append(out, k+"="+v)
		}
	}
	add("status", f.Status)
	add("wa_check", f.WACheck)
	add("label", f.Label)
	add("server", f.Account.Server)
	add("session", f.Account.Session)
	if f.HasDraft != nil {
		add("ada_pesan", fmt.Sprint(*f.HasDraft))
	}
	if f.Q != "" {
		out = append(out, "kata_kunci")
	}
	if n := len(t.IDs); n > 0 {
		out = append(out, fmt.Sprintf("%d ID dipilih", n))
	}
	return strings.Join(out, " ")
}

// idRanges meringkas ID terurut: 1-3, 7.
func idRanges(ids []int64) string {
	var out []string
	for i := 0; i < len(ids); {
		j := i
		for j+1 < len(ids) && ids[j+1] == ids[j]+1 {
			j++
		}
		if i == j {
			out = append(out, fmt.Sprint(ids[i]))
		} else {
			out = append(out, fmt.Sprintf("%d-%d", ids[i], ids[j]))
		}
		i = j + 1
	}
	return strings.Join(out, ", ")
}
