//go:build integration

package session_test

import (
	"sync"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/oauth"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func raceIssuance(t *testing.T, issue func(oauth.Pair) (string, error)) oauth.Pair {
	t.Helper()
	type result struct {
		pair  oauth.Pair
		scope string
		err   error
	}
	outcomes := make(chan result, 6)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range cap(outcomes) {
		wg.Go(func() {
			pair := newPair()
			<-start
			scope, err := issue(pair)
			outcomes <- result{pair, scope, err}
		})
	}
	close(start)
	wg.Wait()
	close(outcomes)
	successes := 0
	var issued oauth.Pair
	for r := range outcomes {
		if r.err != nil {
			reject(t, r.err, core.Unauthenticated)
			if r.scope != "" {
				t.Fatal("failed issuance disclosed grant scope")
			}
			continue
		}
		if r.scope != "mcp offline_access" {
			t.Fatal("issued with the wrong scope")
		}
		successes++
		issued = r.pair
	}
	if successes != 1 {
		t.Fatalf("expected exactly one successful issuance, got %d", successes)
	}
	return issued
}

func (f grantFixture) requireRevoked(t *testing.T, pairs ...oauth.Pair) {
	t.Helper()
	ctx := t.Context()
	for _, pair := range pairs {
		var count int
		testdb.Require(t, f.db.QueryRow(ctx, `SELECT count(*) FROM tp_oauth_tokens
			WHERE token_hash IN ($1, $2)`, pair.Access[:], pair.Refresh[:]).Scan(&count))
		if count != 0 {
			t.Fatal("revocation retained token digests")
		}
		_, err := f.ResolveToken(ctx, pair.Access)
		reject(t, err, core.Unauthenticated)
		_, err = f.Rotate(ctx, f.client.ID, pair.Refresh, newPair())
		reject(t, err, core.Unauthenticated)
	}
}

func TestOAuthConcurrentExchangeAndRefreshRevokeOnlyReplayedFamily(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	other := f.issue(t)
	code := f.authorize(t)
	winner := raceIssuance(t, func(p oauth.Pair) (string, error) { return f.Exchange(ctx, code, p) })
	f.connections(t, 1)
	f.requireRevoked(t, winner)
	pair := f.issue(t)
	f.connections(t, 2)
	_, err := f.ResolveToken(ctx, pair.Access)
	testdb.Require(t, err)
	next := raceIssuance(t, func(p oauth.Pair) (string, error) {
		return f.Rotate(ctx, f.client.ID, pair.Refresh, p)
	})
	f.connections(t, 1)
	f.requireRevoked(t, pair, next)
	_, err = f.ResolveToken(ctx, other.Access)
	testdb.Require(t, err)
	_, err = f.Rotate(ctx, f.client.ID, other.Refresh, newPair())
	testdb.Require(t, err)
}

func TestOAuthRefreshChecksClientAndTokenKindBeforeMutatingGrant(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	pair := f.issue(t)
	other := f.client
	other.ID = core.NewID()
	testdb.Require(t, f.RegisterClient(ctx, other))
	_, err := f.ResolveToken(ctx, pair.Refresh)
	reject(t, err, core.Unauthenticated)
	_, err = f.Rotate(ctx, f.client.ID, pair.Access, newPair())
	reject(t, err, core.Unauthenticated)
	_, err = f.Rotate(ctx, other.ID, pair.Refresh, newPair())
	reject(t, err, core.Unauthenticated)
	next := newPair()
	scope, err := f.Rotate(ctx, f.client.ID, pair.Refresh, next)
	testdb.Require(t, err)
	if scope != f.grant.Scope {
		t.Fatal("rotation changed the approved scope")
	}
	_, err = f.Rotate(ctx, other.ID, pair.Refresh, newPair())
	reject(t, err, core.Unauthenticated)
	_, err = f.ResolveToken(ctx, next.Access)
	testdb.Require(t, err)
	_, err = f.Rotate(ctx, f.client.ID, next.Refresh, newPair())
	testdb.Require(t, err)
}

func TestOAuthRevocationByEitherTokenIsScopedToItsClient(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	other := f.client
	other.ID = core.NewID()
	testdb.Require(t, f.RegisterClient(ctx, other))
	for _, refresh := range []bool{false, true} {
		pair := f.issue(t)
		digest := pair.Access
		if refresh {
			digest = pair.Refresh
		}
		testdb.Require(t, f.RevokeToken(ctx, other.ID, digest))
		testdb.Require(t, f.RevokeToken(ctx, f.client.ID, randomDigest()))
		_, err := f.ResolveToken(ctx, pair.Access)
		testdb.Require(t, err)
		testdb.Require(t, f.RevokeToken(ctx, f.client.ID, digest))
		testdb.Require(t, f.RevokeToken(ctx, f.client.ID, digest))
		f.connections(t, 0)
		_, err = f.ResolveToken(ctx, pair.Access)
		reject(t, err, core.Unauthenticated)
		_, err = f.Rotate(ctx, f.client.ID, pair.Refresh, newPair())
		reject(t, err, core.Unauthenticated)
	}
}

func TestOAuthExpiryCheckedBeforeCleanup(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	pair := f.issue(t)
	code := f.authorize(t)
	_, err := f.db.Exec(ctx, "UPDATE tp_oauth_codes SET expires_at = clock_timestamp()")
	testdb.Require(t, err)
	_, err = f.Exchange(ctx, code, newPair())
	reject(t, err, core.Unauthenticated)
	_, err = f.db.Exec(ctx, "UPDATE tp_oauth_tokens SET expires_at = clock_timestamp() WHERE kind = 'access'")
	testdb.Require(t, err)
	_, err = f.ResolveToken(ctx, pair.Access)
	reject(t, err, core.Unauthenticated)
	_, err = f.db.Exec(ctx, "UPDATE tp_oauth_tokens SET expires_at = clock_timestamp() WHERE kind = 'refresh'")
	testdb.Require(t, err)
	_, err = f.Rotate(ctx, f.client.ID, pair.Refresh, newPair())
	reject(t, err, core.Unauthenticated)
	if f.connections(t, 1)[0].LastUsedAt != nil {
		t.Fatal("expired credentials updated last-used time")
	}
}

func TestOAuthPurgeKeepsSpentRefreshProofUntilFamilyExpires(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	first, next, latest := f.issue(t), newPair(), newPair()
	_, err := f.Rotate(ctx, f.client.ID, first.Refresh, next)
	testdb.Require(t, err)
	_, err = f.Rotate(ctx, f.client.ID, next.Refresh, latest)
	testdb.Require(t, err)
	f.authorize(t)
	_, err = f.db.Exec(ctx, "UPDATE tp_oauth_codes SET expires_at = now()")
	testdb.Require(t, err)
	_, err = f.db.Exec(ctx, "UPDATE tp_oauth_tokens SET expires_at = now() WHERE token_hash IN ($1, $2)",
		first.Access[:], first.Refresh[:])
	testdb.Require(t, err)
	f.grant.Scope = "mcp"
	expired := f.issue(t)
	_, err = f.db.Exec(ctx, "UPDATE tp_ai_connections SET expires_at = now() WHERE scope = 'mcp'")
	testdb.Require(t, err)
	_, err = f.ResolveToken(ctx, expired.Access)
	reject(t, err, core.Unauthenticated)
	f.connections(t, 1)
	n, err := changes.New(f.db).Purge(ctx)
	testdb.Require(t, err)
	if n != 3 {
		t.Fatalf("expected one code, one connection and one access token removed directly, got %d", n)
	}
	var codes, tokens, grants int
	testdb.Require(t, f.db.QueryRow(ctx, `SELECT (SELECT count(*) FROM tp_oauth_codes),
		(SELECT count(*) FROM tp_oauth_tokens), (SELECT count(*) FROM tp_ai_connections)`).Scan(&codes, &tokens, &grants))
	if codes != 0 || tokens != 5 || grants != 1 {
		t.Fatalf("after cleanup got %d codes, %d tokens, %d grants", codes, tokens, grants)
	}
	_, err = f.ResolveToken(ctx, latest.Access)
	testdb.Require(t, err)
	_, err = f.Rotate(ctx, f.client.ID, first.Refresh, newPair())
	reject(t, err, core.Unauthenticated)
	_, err = f.ResolveToken(ctx, latest.Access)
	reject(t, err, core.Unauthenticated)
	f.connections(t, 0)
}

func TestUnusedRegistrationsExpireWithoutRevokingActiveClient(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	pair := f.issue(t)
	unused := f.client
	unused.ID = core.NewID()
	testdb.Require(t, f.RegisterClient(ctx, unused))
	n, err := changes.New(f.db).Purge(ctx)
	testdb.Require(t, err)
	if n != 0 {
		t.Fatal("recent client prematurely expired")
	}
	_, err = f.db.Exec(ctx, "UPDATE tp_oauth_clients SET created_at=now()-interval '24 hours'")
	testdb.Require(t, err)
	n, err = changes.New(f.db).Purge(ctx)
	testdb.Require(t, err)
	if n != 1 {
		t.Fatal("must remove exactly the unused client")
	}
	_, err = f.FindClient(ctx, unused.ID)
	reject(t, err, core.NotFound)
	_, err = f.ResolveToken(ctx, pair.Access)
	testdb.Require(t, err)
}
