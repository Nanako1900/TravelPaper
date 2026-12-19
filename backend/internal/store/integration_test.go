//go:build integration

package store

import (
	"context"
	"os"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/database"
)

func TestInfrastructureMigrationAgainstPostgres(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	migrations, err := LoadMigrations(os.DirFS("../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	migrator, err := NewMigrator(db, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrator.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var tableName string
	if err := db.QueryRowContext(ctx, `SELECT to_regclass('public.tp_idempotency_keys')`).Scan(&tableName); err != nil {
		t.Fatal(err)
	}
	if tableName != "tp_idempotency_keys" {
		t.Fatalf("migration table missing, got %q", tableName)
	}
}
