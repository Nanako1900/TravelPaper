//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/migrations"
)

// The CLI opens its own pool. Set search_path in its URL so every connection
// can resolve application objects only inside this test's schema.
func migrationDatabase(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if config.ValidateDatabaseURL(raw) != nil {
		t.Fatal("integration tests require a PostgreSQL TEST_DATABASE_URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal("cannot parse TEST_DATABASE_URL")
	}
	schema := "tp_cli_" + strings.ToLower(rand.Text())
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	pool, err := store.Open(t.Context(), u.String())
	if err != nil {
		t.Fatalf("open test pool: %T", err)
	}
	t.Cleanup(pool.Close)
	name := pgx.Identifier{schema}.Sanitize()
	if _, err = pool.Exec(t.Context(), "CREATE SCHEMA "+name); err != nil {
		t.Fatalf("create test schema: %T", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, dropErr := pool.Exec(ctx, "DROP SCHEMA "+name+" CASCADE"); dropErr != nil {
			t.Errorf("drop test schema: %T", dropErr)
		}
	})
	var current string
	if err = pool.QueryRow(t.Context(), "SELECT current_schema()").Scan(&current); err != nil || current != schema {
		t.Fatal("test schema is not isolated")
	}
	return u.String(), pool
}

func migrationLog(t *testing.T, dsn, direction string, wantExit int) []byte {
	t.Helper()
	var out bytes.Buffer
	env := map[string]string{"DATABASE_URL": dsn, "SESSION_SECRET": rand.Text() + rand.Text()}
	code := run(t.Context(), []string{"migrate", direction}, func(k string) string { return env[k] }, &out)
	if code != wantExit {
		t.Fatalf("migrate %s exit code %d, want %d", direction, code, wantExit)
	}
	for _, value := range []string{dsn, "postgres://", "postgresql://", env["SESSION_SECRET"]} {
		if strings.Contains(out.String(), value) {
			t.Fatal("migration command logged a private value")
		}
	}
	return out.Bytes()
}

func TestMigrationCommandLogsOnlyCommittedVersions(t *testing.T) {
	dsn, pool := migrationDatabase(t)
	files, err := fs.Glob(migrations.Files, "*.up.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("missing embedded migrations")
	}
	all := make([]int64, len(files))
	for i := range all {
		all[i] = int64(i + 1)
	}
	last := all[len(all)-1:]
	for _, tc := range []struct {
		direction string
		logged    []int64
		history   []int64
	}{
		{"down", []int64{}, []int64{}},
		{"up", all, all},
		{"up", []int64{}, all},
		{"down", last, all[:len(all)-1]},
		{"up", last, all},
	} {
		var line struct {
			Msg, Direction string
			Versions       []int64
		}
		if err = json.Unmarshal(migrationLog(t, dsn, tc.direction, 0), &line); err != nil {
			t.Fatal(err)
		}
		if line.Msg != "migration complete" || line.Direction != tc.direction ||
			line.Versions == nil || !slices.Equal(line.Versions, tc.logged) {
			t.Fatalf("migrate %s must log committed versions %#v, got %#v", tc.direction, tc.logged, line)
		}
		var history []int64
		err = pool.QueryRow(t.Context(), "SELECT ARRAY(SELECT version FROM tp_schema_migrations ORDER BY version)").Scan(&history)
		if err != nil || !slices.Equal(history, tc.history) {
			t.Fatalf("migrate %s history %v, want %v (error %T)", tc.direction, history, tc.history, err)
		}
	}
}

func TestFailedMigrationCommandLogsOnlyFailingStep(t *testing.T) {
	dsn, pool := migrationDatabase(t)
	if _, err := pool.Exec(t.Context(), "CREATE TABLE tp_idempotency_keys (id int)"); err != nil {
		t.Fatalf("create conflicting table: %T", err)
	}
	var line map[string]any
	if err := json.Unmarshal(migrationLog(t, dsn, "up", 1), &line); err != nil {
		t.Fatal(err)
	}
	if line["msg"] != "database error" || line["operation"] != "migrate up" ||
		line["step"] != "execute migration" || line["migration"] != "0001_infrastructure.up.sql" ||
		line["version"] != float64(1) || line["sqlstate"] != "42P07" {
		t.Fatal("missing failed migration, step or SQLSTATE")
	}
	if _, ok := line["versions"]; ok {
		t.Fatal("failed transaction reported committed versions")
	}
}
