// Encurtador is a single-owner URL shortener.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/sync/errgroup"

	"github.com/jhermesn/encurtador/internal/links"
	"github.com/jhermesn/encurtador/internal/server"
	"github.com/jhermesn/encurtador/web"
)

const (
	requestTimeout  = 10 * time.Second
	shutdownTimeout = 10 * time.Second
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "encurtador"))
	if err := run(); err != nil {
		slog.Error("encurtador stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	store, err := links.Open(cfg.dataFile)
	if err != nil {
		return err
	}
	ui, err := web.Files()
	if err != nil {
		return err
	}

	group, ctx := errgroup.WithContext(ctx)
	serve(ctx, group, cfg.publicPort, server.NewPublic(store, cfg.clientIPHeader))
	serve(ctx, group, cfg.adminPort, server.NewAdmin(store, cfg.baseURL, ui, adminAuthentication(cfg)))
	slog.Info("listening", "public_port", cfg.publicPort, "admin_port", cfg.adminPort, "links", len(store.List()))
	return group.Wait()
}

func serve(ctx context.Context, group *errgroup.Group, port string, handler http.Handler) {
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: requestTimeout,
		ReadTimeout:       requestTimeout,
		WriteTimeout:      requestTimeout,
	}
	group.Go(func() error {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serving port %s: %w", port, err)
		}
		return nil
	})
	group.Go(func() error {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	})
}

func adminAuthentication(cfg config) func(http.Handler) http.Handler {
	if cfg.insecureNoAuth {
		slog.Warn("INSECURE_NO_AUTH is set: anyone who reaches the admin port can manage links")
		return func(next http.Handler) http.Handler { return next }
	}
	issuer := "https://" + cfg.accessTeamDomain
	keys := oidc.NewRemoteKeySet(context.Background(), issuer+"/cdn-cgi/access/certs")
	return server.RequireAccess(oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: cfg.accessAudience}))
}

type config struct {
	baseURL          string
	dataFile         string
	publicPort       string
	adminPort        string
	clientIPHeader   string
	accessTeamDomain string
	accessAudience   string
	insecureNoAuth   bool
}

func loadConfig() (config, error) {
	cfg := config{
		baseURL:          strings.TrimSuffix(os.Getenv("BASE_URL"), "/"),
		dataFile:         envOr("DATA_FILE", "/data/links.json"),
		publicPort:       envOr("PORT", "8080"),
		adminPort:        envOr("ADMIN_PORT", "8081"),
		clientIPHeader:   os.Getenv("CLIENT_IP_HEADER"),
		accessTeamDomain: os.Getenv("ACCESS_TEAM_DOMAIN"),
		accessAudience:   os.Getenv("ACCESS_AUD"),
		insecureNoAuth:   os.Getenv("INSECURE_NO_AUTH") == "true",
	}
	if cfg.baseURL == "" {
		return config{}, errors.New("BASE_URL is required")
	}
	if !cfg.insecureNoAuth && (cfg.accessTeamDomain == "" || cfg.accessAudience == "") {
		return config{}, errors.New("ACCESS_TEAM_DOMAIN and ACCESS_AUD are required")
	}
	return cfg, nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
