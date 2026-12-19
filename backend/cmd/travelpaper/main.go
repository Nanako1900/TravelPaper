// Command travelpaper serves HTTP or runs embedded PostgreSQL migrations.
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

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, get func(string) string, out io.Writer) int {
	logger := diagnostic.New(out, slog.LevelInfo, get("DATABASE_URL"), get("SESSION_SECRET"))
	if len(args) != 0 {
		if len(args) != 2 || args[0] != "migrate" || (args[1] != "up" && args[1] != "down") {
			logger.Error("usage: travelpaper [migrate up|down]")
			return 2
		}
		return migrate(ctx, get("DATABASE_URL"), args[1], logger)
	}
	cfg, err := config.Load(get)
	if err != nil {
		logger.Error("invalid configuration", "reason", err.Error())
		return 1
	}
	logger = diagnostic.New(out, cfg.LogLevel, cfg.DatabaseURL, cfg.SessionSecret)
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		diagnostic.Failure(logger, "open database", err)
		return 1
	}
	defer pool.Close()
	srv, err := server.New(cfg.ListenAddr, cfg.StaticDir, logger, pool)
	if err != nil {
		diagnostic.Failure(logger, "configure HTTP server", err)
		return 1
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", srv.Addr)
	if err != nil {
		diagnostic.Failure(logger, "listen", err)
		return 1
	}
	if err := serve(ctx, srv, listener, logger); err != nil {
		diagnostic.Failure(logger, "serve HTTP", err)
		return 1
	}
	logger.Info("stopped")
	return 0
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
	if err != nil {
		diagnostic.Failure(logger, "migrate "+direction, err)
		return 1
	}
	logger.Info("migration complete", "direction", direction, "versions", versions)
	return 0
}
