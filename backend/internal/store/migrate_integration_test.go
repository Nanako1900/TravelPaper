//go:build integration

package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/migrations"
)

// Never fall back to DATABASE_URL or let an unqualified table name resolve
// outside this test's schema, even with multiple pooled connections.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(url) == "" {
		t.Fatal("TEST_DATABASE_URL is required for integration tests")
	}
	cfg, err := poolConfig(url)
	requireDBSuccess(t, err)
	schema := "tp_test_" + strings.ToLower(rand.Text())
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, setErr := conn.Exec(ctx, "SELECT pg_catalog.set_config('search_path', $1, false)", schema)
		return setErr
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	requireDBSuccess(t, err)
	t.Cleanup(pool.Close)
	identifier := pgx.Identifier{schema}.Sanitize()
	_, err = pool.Exec(t.Context(), "CREATE SCHEMA "+identifier)
	requireDBSuccess(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, dropErr := pool.Exec(ctx, "DROP SCHEMA "+identifier+" CASCADE")
		requireDBSuccess(t, dropErr)
	})
	return pool
}

func requireDBSuccess(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	var step *diagnostic.StepError
	var pgErr *pgconn.PgError
	var operation, code string
	if errors.As(err, &step) {
		operation = step.Error()
	}
	if errors.As(err, &pgErr) {
		code = pgErr.Code
	}
	t.Fatalf("database error %T at %q (SQLSTATE %q)", err, operation, code)
}

func requireSQLState(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected SQLSTATE %s, got %T", code, err)
	}
	if pgErr.Code != code {
		t.Fatalf("SQLSTATE %s, want %s", pgErr.Code, code)
	}
	if pgErr.Message == "" {
		t.Fatal("missing PostgreSQL message")
	}
}

func requireTables(t *testing.T, pool *pgxpool.Pool, want ...string) {
	t.Helper()
	var got []string
	err := pool.QueryRow(t.Context(), `SELECT ARRAY(SELECT tablename::text FROM pg_catalog.pg_tables
		WHERE schemaname = current_schema() ORDER BY tablename)`).Scan(&got)
	requireDBSuccess(t, err)
	if !slices.Equal(got, want) {
		t.Fatalf("tables %v, want %v", got, want)
	}
}

func requireVersions(t *testing.T, pool *pgxpool.Pool, want ...int64) {
	t.Helper()
	var got []int64
	err := pool.QueryRow(t.Context(), "SELECT ARRAY(SELECT version FROM tp_schema_migrations ORDER BY version)").Scan(&got)
	requireDBSuccess(t, err)
	if !slices.Equal(got, want) {
		t.Fatalf("versions %v, want %v", got, want)
	}
}

func requireMigration(t *testing.T, pool *pgxpool.Pool, files fs.FS, direction string, want ...int64) {
	t.Helper()
	got, err := runMigrations(t.Context(), pool, direction, files)
	requireDBSuccess(t, err)
	if got == nil || !slices.Equal(got, want) {
		t.Fatalf("%s returned %#v, want committed versions %v (non-nil)", direction, got, want)
	}
}

func TestEmbeddedMigrateUpDownUp(t *testing.T) {
	pool := testPool(t)
	t.Chdir(t.TempDir())
	chain, err := migrationChain(migrations.Files)
	requireDBSuccess(t, err)
	versions := make([]int64, len(chain))
	for i := range versions {
		versions[i] = int64(i + 1)
	}
	for _, direction := range []string{"up", "down", "up"} {
		requireDBSuccess(t, Migrate(t.Context(), pool, direction))
		want := versions
		if direction == "down" {
			want = versions[:len(versions)-1]
		}
		requireVersions(t, pool, want...)
		switch len(want) {
		case 0:
			requireTables(t, pool, "tp_schema_migrations")
		case 1:
			requireTables(t, pool, "tp_idempotency_keys", "tp_schema_migrations")
		}
	}
}

func TestIdempotencyScopeAndReplayFields(t *testing.T) {
	pool := testPool(t)
	ctx := t.Context()
	requireDBSuccess(t, Migrate(ctx, pool, "up"))
	actor, key, request := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32), bytes.Repeat([]byte{3}, 32)
	const insert = `INSERT INTO tp_idempotency_keys (actor_scope, key_hash, request_hash, response_status)
		VALUES ($1, $2, $3, 204)`
	_, err := pool.Exec(ctx, insert, actor, key, request[:31])
	requireSQLState(t, err, "23514")
	var emptyBody, noChangeSet, expires bool
	err = pool.QueryRow(ctx, insert+` RETURNING response_body IS NULL, change_set_id IS NULL,
		expires_at - created_at = interval '24 hours'`, actor, key, request).Scan(&emptyBody, &noChangeSet, &expires)
	requireDBSuccess(t, err)
	if !emptyBody || !noChangeSet || !expires {
		t.Fatalf("null body=%t null change_set_id=%t expires in 24h=%t", emptyBody, noChangeSet, expires)
	}
	_, err = pool.Exec(ctx, insert, actor, key, bytes.Repeat([]byte{4}, 32))
	requireSQLState(t, err, "23505")
	const id = "0195f000-0000-7000-8000-000000000001"
	body := []byte(`{"status":"held"}`)
	var status int
	var saved []byte
	var changeSet string
	err = pool.QueryRow(ctx, `INSERT INTO tp_idempotency_keys
		(actor_scope, key_hash, request_hash, response_status, response_body, change_set_id)
		VALUES ($1, $2, $3, 202, $4, $5) RETURNING response_status, response_body, change_set_id::text`,
		bytes.Repeat([]byte{5}, 32), key, request, body, id).Scan(&status, &saved, &changeSet)
	requireDBSuccess(t, err)
	if status != 202 || !bytes.Equal(saved, body) || changeSet != id {
		t.Fatal("response for another actor with the same key did not round-trip")
	}
}

func TestDownRevertsOnlyLatestAndNoPendingWorkIsSafe(t *testing.T) {
	pool := testPool(t)
	files := testMigrations()
	for _, versions := range [][]int64{{1, 2}, {}} {
		requireMigration(t, pool, files, "up", versions...)
		requireVersions(t, pool, 1, 2)
		requireTables(t, pool, "tp_first", "tp_schema_migrations", "tp_second")
	}
	requireMigration(t, pool, files, "down", 2)
	requireVersions(t, pool, 1)
	requireTables(t, pool, "tp_first", "tp_schema_migrations")
	requireMigration(t, pool, files, "up", 2)
	requireVersions(t, pool, 1, 2)
	requireMigration(t, pool, files, "down", 2)
	for _, versions := range [][]int64{{1}, {}} {
		requireMigration(t, pool, files, "down", versions...)
		requireVersions(t, pool)
		requireTables(t, pool, "tp_schema_migrations")
	}
}

func TestMigrateRejectsUnknownVersionGapAndRenamedFile(t *testing.T) {
	for _, tc := range []struct {
		name, sql, step string
		version         int64
		versions        []int64
	}{
		{"unknown", "INSERT INTO tp_schema_migrations (version, name) VALUES (99, 'private')",
			"unknown migration version", 99, []int64{1, 2, 99}},
		{"gap", "DELETE FROM tp_schema_migrations WHERE version = 1",
			"gap in migration history", 2, []int64{2}},
		{"renamed", "UPDATE tp_schema_migrations SET name = 'private' WHERE version = 2",
			"migration name mismatch", 2, []int64{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := testPool(t)
			files := testMigrations()
			requireMigration(t, pool, files, "up", 1, 2)
			_, err := pool.Exec(t.Context(), tc.sql)
			requireDBSuccess(t, err)
			for _, direction := range []string{"up", "down"} {
				_, err = runMigrations(t.Context(), pool, direction, files)
				requireStep(t, err, tc.step, "", tc.version)
				requireVersions(t, pool, tc.versions...)
				requireTables(t, pool, "tp_first", "tp_schema_migrations", "tp_second")
			}
		})
	}
}

func TestMigrationFailureRollsBackDDLAndHistoryAndPreservesCause(t *testing.T) {
	for _, direction := range []string{"up", "down"} {
		t.Run(direction, func(t *testing.T) {
			pool := testPool(t)
			files := testMigrations()
			if direction == "down" {
				requireMigration(t, pool, files, "up", 1, 2)
			}
			filename := "0002_second." + direction + ".sql"
			files[filename].Data = append(files[filename].Data, "; SELECT 1/0"...)
			versions, err := runMigrations(t.Context(), pool, direction, files)
			if versions != nil {
				t.Fatalf("reported rolled-back versions %v", versions)
			}
			requireStep(t, err, "execute migration", filename, 2)
			requireSQLState(t, err, "22012")
			if direction == "down" {
				requireTables(t, pool, "tp_first", "tp_schema_migrations", "tp_second")
				requireVersions(t, pool, 1, 2)
			} else {
				requireTables(t, pool)
			}
		})
	}
}

func TestHistoryWriteFailureRollsBackSuccessfulDDL(t *testing.T) {
	pool := testPool(t)
	ctx := t.Context()
	files := testMigrations()
	requireMigration(t, pool, files, "down")
	_, err := pool.Exec(ctx, "ALTER TABLE tp_schema_migrations ADD CONSTRAINT tp_guard CHECK (version < 2)")
	requireDBSuccess(t, err)
	_, err = runMigrations(ctx, pool, "up", files)
	requireStep(t, err, "update migration history", "0002_second.up.sql", 2)
	requireSQLState(t, err, "23514")
	requireTables(t, pool, "tp_schema_migrations")
	requireVersions(t, pool)

	_, err = pool.Exec(ctx, "ALTER TABLE tp_schema_migrations DROP CONSTRAINT tp_guard")
	requireDBSuccess(t, err)
	requireMigration(t, pool, files, "up", 1, 2)
	_, err = pool.Exec(ctx, `CREATE TABLE tp_guard (version bigint REFERENCES tp_schema_migrations);
		INSERT INTO tp_guard VALUES (2)`)
	requireDBSuccess(t, err)
	_, err = runMigrations(ctx, pool, "down", files)
	requireStep(t, err, "update migration history", "0002_second.down.sql", 2)
	requireSQLState(t, err, "23503")
	requireTables(t, pool, "tp_first", "tp_guard", "tp_schema_migrations", "tp_second")
	requireVersions(t, pool, 1, 2)
}

func TestMigrateUsesAdvisoryLockForUpAndDown(t *testing.T) {
	pool := testPool(t)
	ctx := t.Context()
	holder, err := pool.Begin(ctx)
	requireDBSuccess(t, err)
	defer func() { _ = holder.Rollback(ctx) }()
	_, err = holder.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLock)
	requireDBSuccess(t, err)
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "250ms"
	contender, err := pgxpool.NewWithConfig(ctx, cfg)
	requireDBSuccess(t, err)
	defer contender.Close()
	for _, direction := range []string{"up", "down"} {
		err = Migrate(ctx, contender, direction)
		requireStep(t, err, "lock migrations", "", 0)
		requireSQLState(t, err, "55P03")
		requireTables(t, pool)
	}
	// The short timeout above tests a deliberately held lock. Once we
	// release it, other test schemas can still be queued for this database's
	// migration lock. Both successful runners must use normal pool settings.
	type result struct {
		versions []int64
		err      error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			versions, runErr := runMigrations(ctx, pool, "up", testMigrations())
			results <- result{versions, runErr}
		}()
	}
	requireDBSuccess(t, holder.Rollback(ctx))
	a, b := <-results, <-results
	requireDBSuccess(t, a.err)
	requireDBSuccess(t, b.err)
	if len(a.versions) == 0 {
		a, b = b, a
	}
	if !slices.Equal(a.versions, []int64{1, 2}) || b.versions == nil || len(b.versions) != 0 {
		t.Fatalf("concurrent runs reported %#v and %#v, want [1 2] and []", a.versions, b.versions)
	}
	requireVersions(t, pool, 1, 2)
	requireTables(t, pool, "tp_first", "tp_schema_migrations", "tp_second")
}
