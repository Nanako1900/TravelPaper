//go:build integration

package session_test

import (
	"context"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
	"github.com/jackc/pgx/v5"
)

// Hold competing requests until they have reached PostgreSQL, so the test
// cannot accidentally pass because one goroutine finished before another ran.
func waitForClientWaiters(t *testing.T, tx pgx.Tx, want int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		var waiting int
		testdb.Require(t, tx.QueryRow(ctx, `SELECT count(DISTINCT pid) FROM pg_catalog.pg_locks
			WHERE NOT granted AND pg_backend_pid() = ANY(pg_blocking_pids(pid))`).Scan(&waiting))
		if waiting == want {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("expected %d waiting requests, got %d", want, waiting)
		case <-tick.C:
		}
	}
}

func TestOAuthConcurrentRegistrationSharesLastUnusedSlot(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	// Neither a current connection nor a pending authorization costs a slot.
	f.issue(t)
	f.client.ID = core.NewID()
	testdb.Require(t, f.RegisterClient(ctx, f.client))
	f.grant.ClientID = f.client.ID
	f.authorize(t)
	ids := make([]string, 4095)
	for i := range ids {
		ids[i] = core.NewID()
	}
	_, err := f.db.Exec(ctx, `INSERT INTO tp_oauth_clients(id, client_name, redirect_uris, refresh)
		SELECT id, $2, $3, true FROM unnest($1::text[]::uuid[]) id`, ids, f.client.Name, f.client.RedirectURIs)
	testdb.Require(t, err)

	tx, err := f.db.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, "LOCK TABLE tp_oauth_clients IN SHARE MODE")
	testdb.Require(t, err)
	outcomes := make(chan error, 2)
	for range cap(outcomes) {
		client := f.client
		client.ID = core.NewID()
		go func() { outcomes <- f.RegisterClient(ctx, client) }()
	}
	waitForClientWaiters(t, tx, cap(outcomes))
	testdb.Require(t, tx.Commit(ctx))
	first, second := <-outcomes, <-outcomes
	if first != nil {
		first, second = second, first
	}
	testdb.Require(t, first)
	reject(t, second, core.RateLimited)
	var count int
	testdb.Require(t, f.db.QueryRow(ctx, "SELECT count(*) FROM tp_oauth_clients").Scan(&count))
	if count != 4096+2 {
		t.Fatalf("expected 4096 unused and two active registrations, got %d total", count)
	}
}

func TestOAuthSaveCodeRejectsClientRemovedDuringConsent(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	tx, err := f.db.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, "DELETE FROM tp_oauth_clients WHERE id = $1", f.client.ID)
	testdb.Require(t, err)
	outcome := make(chan error, 1)
	go func() { outcome <- f.SaveCode(ctx, randomDigest(), f.grant) }()
	waitForClientWaiters(t, tx, 1)
	testdb.Require(t, tx.Commit(ctx))
	reject(t, <-outcome, core.Unauthenticated)
}
