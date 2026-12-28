// Package config memuat daftar server WAHA dan pengaturan aplikasi.
//
// Server WAHA diatur dari aplikasi desktop dan disimpan di database. Daftar
// servers di config.yaml opsional: hanya dipakai sekali untuk mengisi database
// kalau nama servernya belum ada. Rahasia (token, password admin, kunci
// enkripsi) ada di environment variable (.env), bukan di YAML.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Server adalah satu instance WAHA (dari YAML, untuk isian awal).
type Server struct {
	Name      string `yaml:"name"`
	URL       string `yaml:"url"`
	APIKeyEnv string `yaml:"api_key_env"`

	APIKey string `yaml:"-"`
}

// Config adalah seluruh pengaturan aplikasi.
type Config struct {
	Servers []Server `yaml:"servers"`

	// Jeda minimal antar pesan ke kontak yang belum pernah membalas, per nomor.
	ColdSendInterval Duration `yaml:"cold_send_interval"`
	// Batas default "belum dibalas" untuk find_unreplied.
	UnrepliedAfter Duration `yaml:"unreplied_after"`
	// Masa berlaku login admin.
	AdminSessionTTL Duration `yaml:"admin_session_ttl"`

	// Dari environment.
	ListenAddr string
	PublicURL  string
	// WebhookBaseURL: alamat backend dilihat dari WAHA. Default sama dengan
	// PUBLIC_URL; di docker-compose diisi http://app:8080 supaya webhook
	// tidak keluar-masuk internet.
	WebhookBaseURL    string
	DBPath            string
	MCPToken          string
	MCPAdminToken     string
	AdminUsername     string
	AdminPasswordHash string
	WebhookSecret     string
	EncryptionKey     string
	// BrandName: nama usaha pemilik, opsional. Dipakai di petunjuk MCP.
	BrandName string
}

// Duration membaca "1h", "30m" dari YAML.
type Duration struct{ time.Duration }

func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf("durasi tidak valid %q: %w", n.Value, err)
	}
	d.Duration = v
	return nil
}

// Load membaca file YAML dan environment variable.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("baca config: %w", err)
	}
	cfg := &Config{}
	if err := yaml.Unmarshal(b, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.ColdSendInterval.Duration == 0 {
		cfg.ColdSendInterval.Duration = time.Hour
	}
	if cfg.UnrepliedAfter.Duration == 0 {
		cfg.UnrepliedAfter.Duration = 24 * time.Hour
	}
	if cfg.AdminSessionTTL.Duration == 0 {
		cfg.AdminSessionTTL.Duration = 8 * time.Hour
	}

	cfg.ListenAddr = envOr("LISTEN_ADDR", ":8080")
	cfg.PublicURL = strings.TrimRight(os.Getenv("PUBLIC_URL"), "/")
	cfg.WebhookBaseURL = strings.TrimRight(envOr("WEBHOOK_BASE_URL", cfg.PublicURL), "/")
	cfg.DBPath = envOr("DB_PATH", "data/waha-leads.db")
	cfg.MCPToken = os.Getenv("MCP_TOKEN")
	cfg.MCPAdminToken = os.Getenv("MCP_ADMIN_TOKEN")
	cfg.AdminUsername = envOr("ADMIN_USERNAME", "admin")
	cfg.AdminPasswordHash = os.Getenv("ADMIN_PASSWORD_HASH")
	cfg.WebhookSecret = os.Getenv("WEBHOOK_SECRET")
	cfg.EncryptionKey = os.Getenv("ENCRYPTION_KEY")
	cfg.BrandName = strings.TrimSpace(os.Getenv("BRAND_NAME"))

	seen := map[string]bool{}
	for i := range cfg.Servers {
		s := &cfg.Servers[i]
		if s.Name == "" || s.URL == "" {
			return nil, fmt.Errorf("config: server ke-%d butuh name dan url", i+1)
		}
		if seen[s.Name] {
			return nil, fmt.Errorf("config: nama server %q dobel", s.Name)
		}
		seen[s.Name] = true
		if _, err := url.Parse(s.URL); err != nil {
			return nil, fmt.Errorf("config: url server %q tidak valid", s.Name)
		}
		s.URL = strings.TrimRight(s.URL, "/")
		if s.APIKeyEnv != "" {
			s.APIKey = os.Getenv(s.APIKeyEnv)
			if s.APIKey == "" {
				return nil, fmt.Errorf("config: env %s untuk server %q kosong", s.APIKeyEnv, s.Name)
			}
		}
	}

	var missing []string
	for k, v := range map[string]string{
		"MCP_TOKEN":           cfg.MCPToken,
		"MCP_ADMIN_TOKEN":     cfg.MCPAdminToken,
		"ADMIN_PASSWORD_HASH": cfg.AdminPasswordHash,
		"WEBHOOK_SECRET":      cfg.WebhookSecret,
		"ENCRYPTION_KEY":      cfg.EncryptionKey,
	} {
		if v == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("env wajib belum diisi: %s", strings.Join(missing, ", "))
	}
	if cfg.MCPToken == cfg.MCPAdminToken {
		return nil, fmt.Errorf("MCP_TOKEN dan MCP_ADMIN_TOKEN harus berbeda")
	}
	return cfg, nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
