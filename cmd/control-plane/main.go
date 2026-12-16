package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"docker-paas/internal/controlplane"
	"docker-paas/internal/store"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		log.Fatal(err)
	}
	if err := st.EnsureAdmin(ctx, cfg.adminEmail, cfg.adminPassword); err != nil {
		log.Fatal(err)
	}
	if _, err := st.EnsureLocalAgent(ctx, cfg.agentToken); err != nil && !errors.Is(err, store.ErrNotFound) {
		log.Fatal(err)
	}

	srv := &http.Server{
		Addr:              cfg.httpAddr,
		Handler:           controlplane.New(st, cfg.agentToken).Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()
	log.Printf("control plane を %s で待ち受けます", cfg.httpAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

type config struct {
	databaseURL   string
	agentToken    string
	adminEmail    string
	adminPassword string
	httpAddr      string
}

func loadConfig() (config, error) {
	cfg := config{
		databaseURL:   os.Getenv("DATABASE_URL"),
		agentToken:    os.Getenv("AGENT_TOKEN"),
		adminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),
		adminPassword: os.Getenv("ADMIN_INITIAL_PASSWORD"),
		httpAddr:      os.Getenv("HTTP_ADDR"),
	}
	if cfg.adminEmail == "" {
		cfg.adminEmail = "admin@localhost"
	}
	if cfg.httpAddr == "" {
		cfg.httpAddr = ":8080"
	}
	if cfg.databaseURL == "" {
		return config{}, errors.New("DATABASE_URL が必要です")
	}
	if cfg.agentToken == "" {
		return config{}, errors.New("AGENT_TOKEN が必要です")
	}
	return cfg, nil
}

var _ controlplane.Backend = (*store.Store)(nil)
