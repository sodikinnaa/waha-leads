// Command server menjalankan backend waha-leads: MCP, webhook WAHA, dan API admin.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/config"
	"github.com/sodikinnaa/waha-leads/internal/httpapi"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "path file config")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	a := app.New(cfg, st)
	if cfg.PublicURL == "" {
		log.Print("PERINGATAN: PUBLIC_URL kosong; sesi baru tidak dipasangi webhook")
	}

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           httpapi.Handler(a),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("waha-leads jalan di %s (%d server WAHA)", cfg.ListenAddr, len(cfg.Servers))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}
