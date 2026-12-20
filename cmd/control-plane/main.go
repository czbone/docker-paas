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
	if cfg.acmeEmail != "" {
		st.SetCertResolver("letsencrypt")
	}
	st.SetConfigKey(cfg.configKey)
	api := controlplane.New(st, cfg.agentToken)
	resolver := ""
	if cfg.acmeEmail != "" {
		resolver = "letsencrypt"
	}
	api.SetProxy(cfg.traefikDir, resolver, cfg.uiURL)
	if cfg.traefikDir != "" {
		if err := api.SyncAdminRoutes(ctx); err != nil {
			log.Fatal(err)
		}
		if err := controlplane.WriteCrowdSecMiddleware(cfg.traefikDir, cfg.crowdsecKey); err != nil {
			log.Printf("crowdsec middleware: %v", err)
		}
	}
	api.SetProtectionPath(cfg.protectionPath)
	go controlplane.RunBackupScheduler(ctx, st)

	srv := &http.Server{
		Addr:              cfg.httpAddr,
		Handler:           api.Routes(),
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
	acmeEmail     string
	traefikDir    string
	uiURL         string
	configKey      string
	protectionPath string
	crowdsecKey    string
}

func loadConfig() (config, error) {
	cfg := config{
		databaseURL:   os.Getenv("DATABASE_URL"),
		agentToken:    os.Getenv("AGENT_TOKEN"),
		adminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),
		adminPassword: os.Getenv("ADMIN_INITIAL_PASSWORD"),
		httpAddr:      os.Getenv("HTTP_ADDR"),
		acmeEmail:     strings.TrimSpace(os.Getenv("ACME_EMAIL")),
		traefikDir:    strings.TrimSpace(os.Getenv("TRAEFIK_DYNAMIC_DIR")),
		uiURL:         strings.TrimSpace(os.Getenv("ADMIN_UI_URL")),
		configKey:      strings.TrimSpace(os.Getenv("CONFIG_KEY")),
		protectionPath: strings.TrimSpace(os.Getenv("PROTECTION_STATUS_PATH")),
		crowdsecKey:    strings.TrimSpace(os.Getenv("CROWDSEC_BOUNCER_KEY")),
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
