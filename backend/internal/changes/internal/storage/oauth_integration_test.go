//go:build integration

package storage

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestOAuthHardeningMigrationPreservesLegacyFamiliesAndChecksSubsequentWrites(t *testing.T) {
	p := testdb.New(t)
	ctx := t.Context()
	downgradeTo(t, p, 11)
	user, client := core.NewID(), core.NewID()
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := p.Exec(ctx, sql, args...)
		testdb.Require(t, err)
	}
	exec("INSERT INTO tp_users(id,provider,subject,display_name) VALUES ($1,'dev','阿树','阿树')", user)
	exec("INSERT INTO tp_oauth_clients(id,client_name,redirect_uris,refresh) VALUES ($1,'示例之旅',ARRAY['https://example.invalid/callback'],true)", client)
	for _, access := range []string{"read", "write"} {
		exec(`INSERT INTO tp_ai_connections(id,user_id,client_id,scope,book_ids,access,can_create_books,hold_changes,expires_at)
     VALUES ($1,$2,$3,'mcp','{}',$4,true,false,now()+interval '1 hour')`, core.NewID(), user, client, access)
		exec(`INSERT INTO tp_oauth_codes(code_hash,user_id,client_id,redirect_uri,challenge,scope,book_ids,access,can_create_books,hold_changes,expires_at)
     VALUES (sha256($1::text::bytea),$2,$3,'https://example.invalid/callback','challenge','mcp','{}',$1,true,false,now()+interval '1 minute')`, access, user, client)
	}
	testdb.Require(t, store.Migrate(ctx, p, "up"))
	countRows(t, p, "SELECT count(*) FROM tp_ai_connections WHERE source_code_hash IS NULL AND source_challenge IS NULL AND source_redirect_hash IS NULL", 2)
	countRows(t, p, "SELECT count(*) FROM tp_ai_connections WHERE access='write' AND can_create_books AND version=1", 1)
	countRows(t, p, "SELECT count(*) FROM tp_ai_connections WHERE access='read' AND can_create_books AND version=1", 1)
	countRows(t, p, "SELECT count(*) FROM tp_oauth_codes WHERE can_create_books", 2)
	for _, table := range []string{"tp_ai_connections", "tp_oauth_codes"} {
		_, err := p.Exec(ctx, "UPDATE "+table+" SET can_create_books=true WHERE access='read'")
		wantConstraint(t, err, "23514", table+"_create_access")
	}
	_, err := p.Exec(ctx, "UPDATE tp_ai_connections SET source_code_hash=sha256('sample') WHERE access='write'")
	wantConstraint(t, err, "23514", "tp_ai_connections_redemption")
	const proof = `UPDATE tp_ai_connections SET source_code_hash=sha256('sample'), source_challenge='challenge', source_redirect_hash=sha256('https://example.invalid/callback')`
	exec(proof + ", can_create_books=false WHERE access='write'")
	_, err = p.Exec(ctx, proof+", can_create_books=false WHERE access='read'")
	wantConstraint(t, err, "23505", "tp_ai_connections_source_code")
	downgradeTo(t, p, 11)
	countRows(t, p, "SELECT count(*) FROM tp_ai_connections", 2)
	countRows(t, p, "SELECT count(*) FROM tp_oauth_codes", 2)
	countRows(t, p, "SELECT count(*) FROM pg_attribute WHERE attrelid='tp_ai_connections'::regclass AND attname LIKE 'source_%' AND NOT attisdropped", 0)
	testdb.Require(t, store.Migrate(ctx, p, "up"))
	countRows(t, p, "SELECT count(*) FROM tp_ai_connections WHERE access='read' AND can_create_books AND version=1", 1)
}
