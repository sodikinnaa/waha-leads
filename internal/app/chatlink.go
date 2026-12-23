package app

import "strconv"

// ChatLink: alamat dashboard yang langsung membuka ruang chat satu leads.
// Memakai ID leads, bukan nomor HP, supaya nomor tidak ikut di URL.
// "" kalau PUBLIC_URL belum diisi.
func (a *App) ChatLink(leadID int64) string {
	if a.Cfg.PublicURL == "" || leadID <= 0 {
		return ""
	}
	return a.Cfg.PublicURL + "/dashboard/#chat/" + strconv.FormatInt(leadID, 10)
}

// ChatLinkPattern: pola link untuk daftar panjang, {id} diganti ID leads.
func (a *App) ChatLinkPattern() string {
	if a.Cfg.PublicURL == "" {
		return ""
	}
	return a.Cfg.PublicURL + "/dashboard/#chat/{id}"
}
