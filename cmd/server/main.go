// Command server menjalankan backend waha-leads: MCP, webhook WAHA, dan API admin.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/config"
	"github.com/sodikinnaa/waha-leads/internal/httpapi"
	"github.com/sodikinnaa/waha-leads/internal/secret"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "path file config")
	hashPw := flag.Bool("hash-password", false, "baca password dari stdin, cetak hash bcrypt untuk ADMIN_PASSWORD_HASH, lalu keluar")
	flag.Parse()

	if *hashPw {
		os.Exit(hashPassword())
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	box, err := secret.New(cfg.EncryptionKey)
	if err != nil {
		log.Fatal(err)
	}
	a, err := app.New(context.Background(), cfg, st, box)
	if err != nil {
		log.Fatal(err)
	}
	if len(a.ServerNames()) == 0 {
		log.Print("Belum ada server WAHA. Tambahkan dari aplikasi desktop, menu Server WAHA.")
	}
	if cfg.WebhookBaseURL == "" {
		log.Print("PERINGATAN: PUBLIC_URL kosong; sesi baru tidak dipasangi webhook")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	connector := httpapi.NewChatGPT(ctx, a)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           httpapi.Handler(a, connector),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("waha-leads jalan di %s (%d server WAHA)", cfg.ListenAddr, len(a.ServerNames()))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	go a.RunAutoSend(ctx)  // mati sendiri kalau auto kirim tidak dinyalakan
	go a.RunFollowUp(ctx)  // draft follow up oleh AI; bawaannya mati
	go a.RunInsight(ctx)   // analisis balasan leads oleh AI; bawaannya mati
	go a.RunAutoReply(ctx) // balasan AI untuk pesan masuk; bawaannya mati
	go a.RunForms(ctx)     // workflow dan analisis formulir; tidak mengirim WhatsApp
	go a.RunRecap(ctx)     // rekap leads tiap jam ke grup; juga bawaannya mati
	go connector.Run(ctx)  // bersihkan data OAuth kedaluwarsa tiap jam
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}

func hashPassword() int {
	pw, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && pw == "" {
		fmt.Fprintln(os.Stderr, "gagal membaca password:", err)
		return 1
	}
	pw = strings.TrimRight(pw, "\r\n")
	if len(pw) < 10 {
		fmt.Fprintln(os.Stderr, "password minimal 10 karakter")
		return 1
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(string(h))
	return 0
}
