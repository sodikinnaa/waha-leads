// Package phone menormalkan nomor WhatsApp Indonesia.
package phone

import (
	"fmt"
	"strings"
)

// Normalize mengubah "0812-3456-7890", "+62 812..." atau "62812..." menjadi
// "628123456789" (hanya angka, kode negara 62). Nomor yang diawali "+" atau
// "00" sudah membawa kode negaranya sendiri ("+81 90..." tetap nomor Jepang).
func Normalize(raw string) (string, error) {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	intl := strings.HasPrefix(strings.TrimSpace(raw), "+")
	if rest, ok := strings.CutPrefix(d, "00"); ok {
		d, intl = rest, true
	}
	switch {
	case strings.HasPrefix(d, "620"): // "+62 0812...": nol di depan tidak dipakai
		d = "62" + strings.TrimLeft(d[2:], "0")
	case strings.HasPrefix(d, "62"):
	case strings.HasPrefix(d, "0"):
		d = "62" + d[1:]
	case strings.HasPrefix(d, "8") && !intl:
		d = "62" + d
	}
	if len(d) < 10 || len(d) > 15 {
		return "", fmt.Errorf("nomor tidak valid: %q", raw)
	}
	return d, nil
}

// ChatID mengubah nomor menjadi chatId WAHA ("628...@c.us").
// Kalau input sudah berupa chatId (ada "@"), dikembalikan apa adanya.
func ChatID(raw string) (string, error) {
	if strings.Contains(raw, "@") {
		return raw, nil
	}
	n, err := Normalize(raw)
	if err != nil {
		return "", err
	}
	return ToChatID(n), nil
}

// ToChatID: chatId dari nomor yang sudah dinormalkan.
func ToChatID(n string) string { return n + "@c.us" }

// FromChatID mengambil nomor dari chatId "628...@c.us". Untuk format lain
// (grup "@g.us", "@lid") hasilnya kosong karena nomornya tidak terlihat.
func FromChatID(chatID string) string {
	if n, ok := strings.CutSuffix(chatID, "@c.us"); ok {
		return n
	}
	if n, ok := strings.CutSuffix(chatID, "@s.whatsapp.net"); ok {
		return n
	}
	return ""
}
