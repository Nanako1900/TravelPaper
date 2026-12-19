//go:build integration

// Package testdb provides a migrated, disposable PostgreSQL schema. This
// package is available only to integration builds and requires TEST_DATABASE_URL.
package testdb

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Require reports diagnostic structure, never a connection string or data.
func Require(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	var code, step string
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		code = pg.Code
	}
	if st, ok := errors.AsType[*diagnostic.StepError](err); ok {
		step = st.Step
	}
	t.Fatalf("database error %T, step %q SQLSTATE %q", err, step, code)
}

// New never changes the search path outside a single isolated test pool.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if url == "" {
		t.Fatal("TEST_DATABASE_URL is required")
	}
	cfg, err := pgxpool.ParseConfig(url)
	Require(t, err)
	schema := "tp_it_" + strings.ToLower(rand.Text())
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, setErr := c.Exec(ctx, "SELECT pg_catalog.set_config('search_path',$1,false)", schema)
		return setErr
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	Require(t, err)
	t.Cleanup(pool.Close)
	id := pgx.Identifier{schema}.Sanitize()
	_, err = pool.Exec(t.Context(), "CREATE SCHEMA "+id)
	Require(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, dropErr := pool.Exec(ctx, "DROP SCHEMA "+id+" CASCADE")
		Require(t, dropErr)
	})
	Require(t, store.Migrate(t.Context(), pool, "up"))
	return pool
}
