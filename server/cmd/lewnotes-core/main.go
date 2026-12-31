// Command lewnotes-core is the lewnotes server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/caleblewallen/lewnotes/server/internal/api"
	"github.com/caleblewallen/lewnotes/server/internal/attachments"
	"github.com/caleblewallen/lewnotes/server/internal/auth"
	"github.com/caleblewallen/lewnotes/server/internal/boards"
	"github.com/caleblewallen/lewnotes/server/internal/clilogin"
	"github.com/caleblewallen/lewnotes/server/internal/config"
	"github.com/caleblewallen/lewnotes/server/internal/events"
	"github.com/caleblewallen/lewnotes/server/internal/index"
	"github.com/caleblewallen/lewnotes/server/internal/notes"
	"github.com/caleblewallen/lewnotes/server/internal/prefs"
	"github.com/caleblewallen/lewnotes/server/internal/settings"
	"github.com/caleblewallen/lewnotes/server/internal/todos"
	"github.com/caleblewallen/lewnotes/server/internal/trash"
	"github.com/caleblewallen/lewnotes/server/internal/vault"
	"github.com/caleblewallen/lewnotes/server/internal/version"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "lewnotes-core:", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		configPath  = flag.String("config", "", "path to lewnotes.toml (default: ./lewnotes.toml if present)")
		listen      = flag.String("listen", "", "override the listen address")
		vaultPath   = flag.String("vault", "", "override the vault path")
		dataDir     = flag.String("data-dir", "", "override the data directory")
		showVersion = flag.Bool("version", false, "print version and exit")
		healthcheck = flag.Bool("healthcheck", false, "probe the local health endpoint and exit")
		rebuild     = flag.Bool("rebuild-index", false, "rescan every note on startup")
		noWeb       = flag.Bool("no-web", false, "disable the embedded web UI and serve only the API")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(version.Version)
		return nil
	}
	if *healthcheck {
		addr := *listen
		if addr == "" {
			addr = envOr("LEWNOTES_LISTEN", ":8080")
		}
		return probeHealth(addr)
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if *listen != "" {
		cfg.Server.Listen = *listen
	}
	if *vaultPath != "" {
		cfg.Vault.Path = *vaultPath
	}
	if *dataDir != "" {
		cfg.Server.DataDir = *dataDir
	}
	if *noWeb {
		cfg.Server.Web = false
	}
	if err := cfg.Normalize(); err != nil {
		return err
	}

	logger, err := newLogger(cfg.Server.LogLevel)
	if err != nil {
		return err
	}
	slog.SetDefault(logger)

	v, err := vault.Open(cfg.Vault.Path, cfg.Vault.Ignore)
	if err != nil {
		return err
	}
	for _, dir := range []string{cfg.Vault.Inbox, cfg.Vault.Attachments} {
		if dir == "" {
			continue
		}
		if err := v.EnsureDir(dir); err != nil {
			return err
		}
	}

	dbPath := filepath.Join(cfg.Server.DataDir, "lewnotes.db")
	ix, err := index.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := ix.Close(); err != nil {
			logger.Error("close index", "error", err)
		}
	}()

	authService, err := auth.NewService(auth.ServiceOptions{
		Store:                 auth.NewStore(ix.DB()),
		SessionTTL:            cfg.Auth.SessionTTL.Std(),
		TokenLastUsedInterval: cfg.Auth.TokenLastUsedInterval.Std(),
		CookieSecure:          cfg.Auth.CookieSecure,
	})
	if err != nil {
		return err
	}

	settingsStore := settings.NewStore(ix.DB())
	prefsStore := prefs.NewStore(ix.DB())
	cliLogin, err := clilogin.NewService(clilogin.Options{DB: ix.DB(), Auth: authService})
	if err != nil {
		return err
	}
	sweepCtx, sweepCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := cliLogin.Sweep(sweepCtx, 24*time.Hour); err != nil {
		logger.Warn("sweep login requests", "error", err)
	}
	sweepCancel()
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			if err := cliLogin.Sweep(ctx, 24*time.Hour); err != nil {
				logger.Warn("sweep login requests", "error", err)
			}
			cancel()
		}
	}()

	hub := events.New(events.Options{Buffer: 1000})
	noteService := notes.New(notes.Options{
		Vault:       v,
		Index:       ix,
		Events:      hub,
		Logger:      logger,
		Attachments: cfg.Vault.Attachments,
	})
	attachmentService := attachments.New(attachments.Options{
		Vault:        v,
		Index:        ix,
		Events:       hub,
		Logger:       logger,
		Folder:       cfg.Vault.Attachments,
		MaxBytes:     int64(cfg.Attachments.MaxSizeMB) << 20,
		AllowedMIME:  cfg.Attachments.AllowedMIME,
		NameStrategy: cfg.Attachments.NameStrategy,
	})
	boardService := boards.New(boards.Options{
		Vault:  v,
		Index:  ix,
		Notes:  noteService,
		Events: hub,
		Logger: logger,
	})
	todoService := todos.New(todos.Options{
		Vault:  v,
		Notes:  noteService,
		Index:  ix,
		Events: hub,
		Logger: logger,
		Globs:  cfg.Todos.Globs,
	})

	scanner := index.NewScanner(v, ix, logger)
	scanner.AddPostScan(attachmentService.SyncIndex)
	scanner.AddPostScan(boardService.SyncIndex)
	scanner.AddPostScan(todoService.SyncIndex)
	trashService := trash.New(trash.Options{Vault: v, Scanner: scanner, Events: hub, Logger: logger})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if _, err := scanner.Run(ctx, *rebuild); err != nil {
			logger.Error("initial index scan failed", "error", err)
		}
	}()

	logger.Info("starting",
		"version", version.Version,
		"vault", v.Root(),
		"database", dbPath,
		"listen", cfg.Server.Listen,
		"web", cfg.Server.Web,
		"config", cfg.Source,
	)

	srv := &http.Server{
		Addr: cfg.Server.Listen,
		Handler: api.NewRouter(api.Options{
			Version:     version.Version,
			Started:     time.Now(),
			Logger:      logger,
			Index:       ix,
			Scanner:     scanner,
			Auth:        authService,
			Notes:       noteService,
			Attachments: attachmentService,
			Boards:      boardService,
			Todos:       todoService,
			Trash:       trashService,
			Events:      hub,
			Settings:    settingsStore,
			Prefs:       prefsStore,
			CLILogin:    cliLogin,
			TrustProxy:  cfg.Server.TrustProxy,
			PublicURL:   cfg.Server.PublicURL,
			Listen:      cfg.Server.Listen,
			DisableWeb:  !cfg.Server.Web,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errs := make(chan error, 1)
	go func() {
		errs <- srv.ListenAndServe()
	}()

	select {
	case err := <-errs:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	// Shutdown waits for active handlers and does not cancel their request
	// contexts, so close open SSE streams first to unblock them.
	hub.Close()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func newLogger(level string) (*slog.Logger, error) {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("log level %q: %w", level, err)
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l})), nil
}

func probeHealth(listen string) error {
	addr := listen
	switch {
	case strings.HasPrefix(addr, ":"):
		addr = "127.0.0.1" + addr
	case strings.HasPrefix(addr, "0.0.0.0:"):
		addr = "127.0.0.1:" + strings.TrimPrefix(addr, "0.0.0.0:")
	}

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + addr + "/api/v1/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check returned %s", resp.Status)
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
