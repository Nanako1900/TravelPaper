//go:build integration

package storage

import (
	"bytes"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestCoreMigrationDownUpPreservesInfrastructure(t *testing.T) {
	pool := testdb.New(t)
	newBook(t, New(pool))
	ctx := t.Context()
	var version int
	testdb.Require(t, pool.QueryRow(ctx, "SELECT max(version) FROM tp_schema_migrations").Scan(&version))
	if version < 2 {
		t.Fatal("missing core migration")
	}
	for ; version >= 2; version-- {
		testdb.Require(t, store.Migrate(ctx, pool, "down"))
	}
	var tables []string
	testdb.Require(t, pool.QueryRow(ctx, `SELECT ARRAY(SELECT tablename::text FROM pg_catalog.pg_tables
		WHERE schemaname = current_schema() ORDER BY tablename)`).Scan(&tables))
	if !slices.Equal(tables, []string{"tp_idempotency_keys", "tp_schema_migrations"}) {
		t.Fatalf("unexpected schema after reverting core: %v", tables)
	}
	testdb.Require(t, store.Migrate(ctx, pool, "up"))
	requirePartitions(t, pool, []string{
		"tp_attachments", "tp_bookings", "tp_books", "tp_days", "tp_expenses", "tp_invites", "tp_items",
		"tp_journals", "tp_legs", "tp_members", "tp_pages", "tp_rates", "tp_shares", "tp_transfers",
	})
	newBook(t, New(pool))
}

func requirePartitions(t *testing.T, pool *pgxpool.Pool, want []string) {
	t.Helper()
	var partitions []string
	testdb.Require(t, pool.QueryRow(t.Context(), `SELECT ARRAY(SELECT relid::text FROM pg_partition_tree('tp_entities')
		WHERE isleaf ORDER BY relid::text)`).Scan(&partitions))
	if !slices.Equal(partitions, want) {
		t.Fatalf("wrong core partitions: %v, want %v", partitions, want)
	}
}

func TestAccountAndDigestConstraints(t *testing.T) {
	pool := testdb.New(t)
	ctx := t.Context()
	user := core.NewID()
	const account = `INSERT INTO tp_users (id, provider, subject, display_name) VALUES ($1, $2, $3, '阿树')`
	_, err := pool.Exec(ctx, account, user, "dev", "1")
	testdb.Require(t, err)
	_, err = pool.Exec(ctx, account, core.NewID(), "dev", "1")
	wantSQLState(t, err, "23505")
	_, err = pool.Exec(ctx, account, core.NewID(), "nanako", "1")
	testdb.Require(t, err)
	hash := bytes.Repeat([]byte{1}, 32)
	const session = `INSERT INTO tp_sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now())`
	_, err = pool.Exec(ctx, session, hash, user)
	testdb.Require(t, err)
	_, err = pool.Exec(ctx, session, hash[:31], user)
	wantSQLState(t, err, "23514")
	_, err = pool.Exec(ctx, session, bytes.Repeat([]byte{2}, 32), core.NewID())
	wantSQLState(t, err, "23503")
	const login = `INSERT INTO tp_login_states (state_hash, browser_hash, verifier, expires_at)
		VALUES ($1, $2, $3, now()) RETURNING return_to`
	var path string
	testdb.Require(t, pool.QueryRow(ctx, login, hash, hash, core.NewID()).Scan(&path))
	if path != "/" {
		t.Fatal("missing local default return path")
	}
	for _, lengths := range [][2]int{{31, 32}, {32, 31}} {
		_, err = pool.Exec(ctx, login, hash[:lengths[0]], hash[:lengths[1]], core.NewID())
		wantSQLState(t, err, "23514")
	}
}

func TestMemberUniquenessWithinBook(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	member := f.record("member", "", core.Data{"name": "小禾", "status": "active", "_user_id": core.NewID(), "order": 2})
	for _, tc := range []struct {
		field string
		value any
	}{
		{"_user_id", f.UserID}, {"name", "阿树"}, {"order", 1},
	} {
		clash := core.Clone(member)
		clash.Data[tc.field] = tc.value
		err := write(t, repo, f.Scope, &state.Delta{Records: []core.Record{clash}})
		wantStep(t, err, "insert entity")
		wantSQLState(t, err, "23505")
	}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{member}}))
	left := core.Clone(member)
	left.Version, left.Data["status"] = 2, "left"
	next := core.Clone(member)
	next.ID, next.Data["order"] = core.NewID(), 3
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{left, next}}))
	a := f.record("member", "", core.Data{"name": "团团", "status": "active", "_user_id": nil, "order": 4})
	b := f.record("member", "", core.Data{"name": "星原", "status": "active", "_user_id": nil, "order": 5})
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{a, b}}))
	other := newBook(t, repo)
	member.BookID = other.BookID
	testdb.Require(t, write(t, repo, other.Scope, &state.Delta{Records: []core.Record{member}}))
}

func TestLegEndpointsAreUniqueOnlyWhileLive(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	end := core.NewID()
	for _, pair := range [][2]any{{nil, end}, {end, nil}, {core.NewID(), end}} {
		r := f.record("leg", "", core.Data{"date": "2026-12-01", "from_item_id": pair[0], "to_item_id": pair[1]})
		testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}}))
		next := r
		next.ID = core.NewID()
		err := write(t, repo, f.Scope, &state.Delta{Records: []core.Record{next}})
		wantStep(t, err, "insert entity")
		wantSQLState(t, err, "23505")
		r.Version, r.DeletedAt = 2, &f.Now
		testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r, next}}))
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, query string, want int, args ...any) {
	t.Helper()
	var got int
	testdb.Require(t, pool.QueryRow(t.Context(), query, args...).Scan(&got))
	if got != want {
		t.Fatalf("got %d rows, want %d", got, want)
	}
}
