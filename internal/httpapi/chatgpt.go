package httpapi

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"os"
	"strconv"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/chatgpt"
	"github.com/sodikinnaa/waha-leads/internal/chatgpt/core"
	"github.com/sodikinnaa/waha-leads/internal/config"
	"github.com/sodikinnaa/waha-leads/internal/mcptools"
)

// NewChatGPT menyiapkan connector ChatGPT (docs/chatgpt-connector.md) untuk
// Handler. Menyala secara bawaan; CHATGPT_ENABLED=false mematikannya. Pengaturan
// yang salah hanya mematikan connector, bukan layanan lain.
func NewChatGPT(ctx context.Context, a *app.App) *chatgpt.Module {
	brand, _ := a.Branding(ctx)
	return chatgpt.Setup(ctx, chatgpt.Options{
		Getenv:    os.Getenv,
		PublicURL: a.Cfg.PublicURL,
		Title:     cmp.Or(brand.AppName, brand.BrandName, "WAHA Leads"), // dibaca saat server menyala
		Permissions: []string{
			"Membaca chat WhatsApp dan data leads di semua nomor yang tersambung.",
			"Menambah dan mengubah data leads, serta menambah file siap kirim.",
			"Mengirim pesan WhatsApp atas nama Anda. ChatGPT diminta menunjukkan pratinjau dan menunggu persetujuan Anda, tetapi server tidak bisa memastikannya: jangan matikan konfirmasi tool di ChatGPT.",
			"Menambah, menyalakan, me-restart, dan menghapus nomor WhatsApp, serta mengatur penyimpanan chatnya.",
		},
		DB:    a.Store.DB(),
		Users: adminUser{a.Cfg},
		MCP:   mcpHandler(a, mcptools.NewChatGPTServer(a), core.PathMCP),
		Log:   slog.Default(),
	})
}

const adminUserID = "admin"

// adminUser menghubungkan login OAuth ke akun admin, satu-satunya akun. Tidak ada
// jeda tambahan saat gagal: connector sudah membatasi percobaan login.
type adminUser struct{ cfg *config.Config }

func (u adminUser) Authenticate(_ context.Context, username, password string) (core.User, error) {
	if !validAdminLogin(u.cfg, username, password) {
		return core.User{}, core.ErrInvalidCredentials
	}
	return core.User{ID: adminUserID, Name: u.cfg.AdminUsername, Version: u.version()}, nil
}

func (u adminUser) CheckUser(_ context.Context, userID, version string) error {
	if !eq(userID, adminUserID) || !eq(version, u.version()) {
		return core.ErrUserInvalid
	}
	return nil
}

// version berubah bila username atau password diganti. Panjang username ditulis
// dulu supaya batas antara keduanya tidak bisa digeser.
func (u adminUser) version() string {
	sum := sha256.Sum256([]byte(strconv.Itoa(len(u.cfg.AdminUsername)) + ":" + u.cfg.AdminUsername + ":" + u.cfg.AdminPasswordHash))
	return hex.EncodeToString(sum[:])
}
