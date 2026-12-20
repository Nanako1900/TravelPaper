//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"io/fs"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
	"github.com/Nanako1900/TravelPaper/backend/migrations"
)

// Reserve the address so startup stops at bind, after validation and before
// any traffic. The image test in CI exercises an actual successful startup.
func deployment(t *testing.T, dsn string) map[string]string {
	t.Helper()
	var lc net.ListenConfig
	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	testdb.Require(t, err)
	t.Cleanup(func() { testdb.Require(t, listener.Close()) })
	return map[string]string{
		"DATABASE_URL": dsn, "ENVIRONMENT": "development", "AUTH_MODE": "dev",
		"LISTEN_ADDR": listener.Addr().String(), "SESSION_SECRET": rand.Text() + rand.Text(),
		"ATTACHMENT_DIR": filepath.Join(t.TempDir(), "attachments"),
	}
}

func startupFailure(t *testing.T, env map[string]string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var output bytes.Buffer
	exit := run(ctx, args, func(k string) string { return env[k] }, &output)
	if exit != 1 || ctx.Err() != nil {
		t.Fatalf("startup exit %d, want prompt failure", exit)
	}
	for _, value := range []string{env["SESSION_SECRET"], env["DATABASE_URL"], "postgres://"} {
		if strings.Contains(output.String(), value) {
			t.Fatal("sensitive startup log")
		}
	}
	return output.String()
}

func TestDeployMigratesOnlyAfterValidationAndBeforeListening(t *testing.T) {
	dsn, pool := migrationDatabase(t)
	env := deployment(t, dsn)
	env["STATIC_DIR"] = t.TempDir()
	first := startupFailure(t, env, "deploy")
	if !strings.Contains(first, "open STATIC_DIR/index.html") || strings.Contains(first, "migration complete") {
		t.Fatal("invalid runtime changed schema")
	}
	delete(env, "STATIC_DIR")
	standard := startupFailure(t, env)
	if !strings.Contains(standard, `"operation":"listen"`) || strings.Contains(standard, "migration complete") {
		t.Fatal("plain startup unexpectedly migrated")
	}
	var empty bool
	testdb.Require(t, pool.QueryRow(t.Context(), "SELECT to_regclass('tp_schema_migrations') IS NULL").Scan(&empty))
	if !empty {
		t.Fatal("migration ran before explicit validated deploy")
	}
	files, err := fs.Glob(migrations.Files, "*.up.sql")
	testdb.Require(t, err)
	for i := range 2 {
		log := startupFailure(t, env, "deploy")
		_, tail, ok := strings.Cut(log, `"msg":"migration complete"`)
		if !ok || !strings.Contains(tail, `"direction":"up"`) || !strings.Contains(tail, `"operation":"listen"`) || strings.Contains(log, "cleanup complete") || strings.Contains(tail, `"versions":[]`) != (i == 1) {
			t.Fatalf("wrong deploy order on attempt %d", i+1)
		}
		var count int
		testdb.Require(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM tp_schema_migrations").Scan(&count))
		if count != len(files) {
			t.Fatalf("%d committed migrations, want %d", count, len(files))
		}
	}
}

func TestDeployMigrationFailureStopsBeforeListenAndCleanup(t *testing.T) {
	dsn, pool := migrationDatabase(t)
	env := deployment(t, dsn)
	_, err := pool.Exec(t.Context(), "CREATE TABLE tp_idempotency_keys (id int)")
	testdb.Require(t, err)
	log := startupFailure(t, env, "deploy")
	for _, part := range []string{`"operation":"migrate up"`, `"migration":"0001_infrastructure.up.sql"`, `"sqlstate":"42P07"`} {
		if !strings.Contains(log, part) {
			t.Fatalf("missing %s", part)
		}
	}
	if strings.Contains(log, "listen") || strings.Contains(log, "cleanup") || strings.Contains(log, "migration complete") {
		t.Fatal("continued after migration failure")
	}
}
