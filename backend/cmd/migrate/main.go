package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/Nanako1900/TravelPaper/backend/internal/database"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
)

func main() {
	if len(os.Args) < 2 || (os.Args[1] != "up" && os.Args[1] != "down") {
		fmt.Fprintln(os.Stderr, "usage: migrate up | migrate down [steps]")
		os.Exit(2)
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(2)
	}
	ctx := context.Background()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		slog.Error("database connection failed", "error_type", fmt.Sprintf("%T", err))
		os.Exit(1)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		slog.Error("database connection failed", "error_type", fmt.Sprintf("%T", err))
		os.Exit(1)
	}
	migrations, err := store.LoadMigrations(os.DirFS(store.MigrationDir()))
	if err != nil {
		slog.Error("load migrations failed", "error_type", fmt.Sprintf("%T", err))
		os.Exit(1)
	}
	migrator, err := store.NewMigrator(db, migrations)
	if err != nil {
		slog.Error("create migrator failed", "error_type", fmt.Sprintf("%T", err))
		os.Exit(1)
	}
	if os.Args[1] == "up" {
		err = migrator.Up(ctx)
	} else {
		steps := 1
		if len(os.Args) > 2 {
			steps, err = strconv.Atoi(os.Args[2])
			if err != nil {
				fmt.Fprintln(os.Stderr, "steps must be a positive integer")
				os.Exit(2)
			}
		}
		err = migrator.Down(ctx, steps)
	}
	if err != nil {
		slog.Error("migration failed", "error_type", fmt.Sprintf("%T", err))
		os.Exit(1)
	}
}
