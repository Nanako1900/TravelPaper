//go:build integration

package storage

import (
	"context"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestCleanupReclaimsOldRegistrationsWithoutDeletingNewGrants(t *testing.T) {
	db := testdb.New(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Microsecond)
	repo := New(db)
	unused, issued, recent, user := core.NewID(), core.NewID(), core.NewID(), core.NewID()
	_, err := db.Exec(ctx, `INSERT INTO tp_users(id,provider,subject,display_name) VALUES ($1,'dev','阿树','阿树')`, user)
	testdb.Require(t, err)
	for id, age := range map[string]time.Duration{unused: 24 * time.Hour, issued: 91 * 24 * time.Hour, recent: 24*time.Hour - time.Microsecond} {
		_, err = db.Exec(ctx, `INSERT INTO tp_oauth_clients(id,client_name,redirect_uris,refresh,created_at)
      VALUES ($1,'示例之旅',ARRAY['https://example.invalid/callback'],false,$2)`, id, now.Add(-age))
		testdb.Require(t, err)
	}
	tx, err := db.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	// The FK holds a key-share lock. The new code is not yet visible to
	// cleanup, which must skip this client instead of waiting to cascade it.
	_, err = tx.Exec(ctx, `INSERT INTO tp_oauth_codes(code_hash,user_id,client_id,redirect_uri,challenge,scope,book_ids,access,can_create_books,hold_changes,expires_at)
      VALUES (sha256('sample'),$1,$2,'https://example.invalid/callback','challenge','mcp','{}','read',false,false,$3)`, user, issued, now.Add(time.Minute))
	testdb.Require(t, err)
	limited, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	n, err := repo.Purge(limited, now)
	testdb.Require(t, err)
	if n != 1 {
		t.Fatalf("purged %d registrations, want one", n)
	}
	testdb.Require(t, tx.Commit(ctx))
	countRows(t, db, "SELECT count(*) FROM tp_oauth_clients WHERE id=$1", 0, unused)
	countRows(t, db, "SELECT count(*) FROM tp_oauth_clients WHERE id=$1", 1, recent)
	countRows(t, db, "SELECT count(*) FROM tp_oauth_codes WHERE client_id=$1", 1, issued)
	n, err = repo.Purge(ctx, now.Add(time.Microsecond))
	testdb.Require(t, err)
	if n != 1 {
		t.Fatalf("purged %d rows with a live authorization code, want one", n)
	}
	countRows(t, db, "SELECT count(*) FROM tp_oauth_clients WHERE id=$1", 1, issued)
	n, err = repo.Purge(ctx, now.Add(time.Minute))
	testdb.Require(t, err)
	if n != 2 {
		t.Fatalf("purged %d rows after code expiry, want code and registration", n)
	}
	countRows(t, db, "SELECT count(*) FROM tp_oauth_clients", 0)
}
