// Command travelpaper serves HTTP and runs migrations, seeding and cleanup.
package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/feedback"
	"github.com/Nanako1900/TravelPaper/backend/internal/sample"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stderr)
	stop()
	os.Exit(code)
}

func processLogger(out io.Writer, level slog.Level, get func(string) string) *slog.Logger {
	return diagnostic.New(out, level, get("DATABASE_URL"), get("SESSION_SECRET"),
		get("NANAKO_CLIENT_ID"), get("NANAKO_CLIENT_SECRET"), get("S3_ACCESS_KEY"), get("S3_SECRET_KEY"))
}

func run(ctx context.Context, args []string, get func(string) string, out io.Writer) int {
	if len(args) == 1 && args[0] == "healthcheck" {
		return healthcheck(ctx, get("LISTEN_ADDR"))
	}
	logger := processLogger(out, slog.LevelInfo, get)
	seed := len(args) == 1 && args[0] == "seed"
	manual := len(args) == 1 && args[0] == "cleanup"
	deploy := len(args) == 1 && args[0] == "deploy"
	if len(args) != 0 && !seed && !manual && !deploy {
		if len(args) != 2 || args[0] != "migrate" || (args[1] != "up" && args[1] != "down") {
			logger.Error("usage: travelpaper [migrate up|down|seed|cleanup|deploy|healthcheck]")
			return 2
		}
		return migrate(ctx, get("DATABASE_URL"), args[1], logger)
	}
	load := config.Load
	if manual {
		load = config.LoadCleanup
	}
	cfg, err := load(get)
	if err != nil {
		logger.Error("invalid configuration", "reason", err.Error())
		return 1
	}
	if seed && cfg.AuthMode != "dev" {
		logger.Error("seed requires AUTH_MODE=dev")
		return 1
	}
	logger = processLogger(out, cfg.LogLevel, get)
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		diagnostic.Failure(logger, "open database", err)
		return 1
	}
	defer pool.Close()
	engine := changes.New(pool, cfg.UploadQuotas)
	if seed {
		sessions := session.New(pool, cfg.SessionSecret)
		// Register real commands and replay guards without opening file storage.
		web.New(engine, sessions, cfg)
		created, seedErr := sample.Seed(ctx, engine, sessions, time.Now())
		if seedErr != nil {
			diagnostic.Failure(logger, "seed example", seedErr)
			return 1
		}
		logger.Info("seed complete", "created", created)
		return 0
	}
	files, err := fileStore(cfg)
	if err != nil {
		diagnostic.Failure(logger, "configure attachments", err)
		return 1
	}
	transfers := attachments.New(engine, files, logger)
	if cfg.Storage.Driver == "local" {
		transfers.SetLocalSpace(cfg.Storage.Dir, cfg.StorageMinFree)
	}
	gallery := transfers.Album
	gallery.Max, gallery.Quota = cfg.AlbumMax, cfg.AlbumQuota
	inbox := feedback.New(pool)
	job := maintenanceJob{feedback: inbox.Cleanup, album: gallery.Clean, purge: engine.Purge, registry: engine.FileRegistry(), files: files, logger: logger}
	if manual {
		if _, err = job.run(ctx); err != nil {
			diagnostic.Failure(logger, "expire data", diagnostic.At("changes", "purge expired data", err))
			return 1
		}
		return 0
	}
	api := web.New(engine, session.New(pool, cfg.SessionSecret), cfg)
	api.Files = transfers
	api.Feedback = inbox
	srv, err := server.New(cfg.ListenAddr, cfg.StaticDir, logger, pool, api.Register)
	if err != nil {
		diagnostic.Failure(logger, "configure HTTP server", err)
		return 1
	}
	// The image opts in explicitly. Validate the entire runtime environment
	// first, then commit the schema before serving traffic or starting cleanup.
	if deploy {
		attempt, cancel := context.WithTimeout(ctx, time.Minute)
		versions, migrationErr := store.MigrateVersions(attempt, pool, "up")
		cancel()
		if code := reportMigration(logger, "up", versions, migrationErr); code != 0 {
			return code
		}
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", srv.Addr)
	if err != nil {
		diagnostic.Failure(logger, "listen", err)
		return 1
	}
	maintenance, stopMaintenance := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); cleanup(maintenance, logger, job.run, time.Hour) }()
	previewsDone := make(chan struct{})
	go func() {
		defer close(previewsDone)
		gallery.Run(maintenance, func(err error) {
			diagnostic.Failure(logger, "album preview", diagnostic.At("album", "generate preview", err))
		})
	}()
	defer func() { stopMaintenance(); <-done; <-previewsDone }()
	if err := serve(ctx, srv, listener, logger); err != nil {
		diagnostic.Failure(logger, "serve HTTP", err)
		return 1
	}
	logger.Info("stopped")
	return 0
}

func cleanup(ctx context.Context, logger *slog.Logger, purge func(context.Context) (int64, error), interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, time.Minute)
		_, err := purge(attempt)
		cancel()
		if err != nil && ctx.Err() == nil {
			diagnostic.Failure(logger, "expire data", diagnostic.At("changes", "purge expired data", err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func serve(ctx context.Context, srv *http.Server, listener net.Listener, logger *slog.Logger) error {
	logger.Info("listening", "address", listener.Addr().String())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			return errors.Join(err, srv.Close())
		}
		return nil
	}
}

func migrate(ctx context.Context, dsn, direction string, logger *slog.Logger) int {
	if err := config.ValidateDatabaseURL(dsn); err != nil {
		logger.Error("invalid configuration", "reason", err.Error())
		return 1
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	pool, err := store.Open(ctx, dsn)
	if err != nil {
		diagnostic.Failure(logger, "open database", err)
		return 1
	}
	defer pool.Close()
	versions, err := store.MigrateVersions(ctx, pool, direction)
	return reportMigration(logger, direction, versions, err)
}

func reportMigration(logger *slog.Logger, direction string, versions []int64, err error) int {
	if err != nil {
		diagnostic.Failure(logger, "migrate "+direction, err)
		return 1
	}
	logger.Info("migration complete", "direction", direction, "versions", versions)
	return 0
}
