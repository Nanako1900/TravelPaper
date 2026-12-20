//go:build integration

package session_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/oauth"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type grantFixture struct {
	session.Reader
	db     *pgxpool.Pool
	client oauth.Client
	grant  oauth.Grant
	other  string
}

func newGrant(t *testing.T) grantFixture {
	t.Helper()
	ctx := t.Context()
	pool := testdb.New(t)
	s := session.New(pool, rand.Text())
	user, err := s.DevelopmentAccount(ctx, account.Profile{Provider: "dev", Name: "阿树", Subject: "阿树"})
	testdb.Require(t, err)
	other, err := s.DevelopmentAccount(ctx, account.Profile{Provider: "dev", Name: "小禾", Subject: "小禾"})
	testdb.Require(t, err)
	client := oauth.Client{ID: core.NewID(), Name: "示例之旅", Refresh: true,
		RedirectURIs: []string{"https://example.invalid/callback", "http://127.0.0.1:8123/callback"}}
	testdb.Require(t, s.RegisterClient(ctx, client))
	challenge := randomDigest()
	g := oauth.Grant{
		UserID: user.UserID, ClientID: client.ID, RedirectURI: client.RedirectURIs[0],
		Challenge: base64.RawURLEncoding.EncodeToString(challenge[:]), Scope: "mcp offline_access",
		BookIDs: []string{core.NewID(), core.NewID()}, Write: true, CanCreateBooks: true,
	}
	return grantFixture{Reader: s, db: pool, client: client, grant: g, other: other.UserID}
}

func randomDigest() [32]byte { return sha256.Sum256([]byte(rand.Text())) }

func newPair() oauth.Pair { return oauth.Pair{Access: randomDigest(), Refresh: randomDigest()} }

func (f grantFixture) authorize(t *testing.T) oauth.Code {
	t.Helper()
	g := f.grant
	c := oauth.Code{Hash: randomDigest(), ClientID: g.ClientID, RedirectURI: g.RedirectURI, Challenge: g.Challenge}
	testdb.Require(t, f.SaveCode(t.Context(), c.Hash, g))
	return c
}

func (f grantFixture) issue(t *testing.T) oauth.Pair {
	t.Helper()
	pair := newPair()
	got, err := f.Exchange(t.Context(), f.authorize(t), pair)
	testdb.Require(t, err)
	if got != f.grant.Scope {
		t.Fatal("exchange changed grant scope")
	}
	return pair
}

func (f grantFixture) connections(t *testing.T, count int) []oauth.Connection {
	t.Helper()
	got, err := f.Connections(t.Context(), f.grant.UserID)
	testdb.Require(t, err)
	if got == nil || len(got) != count {
		t.Fatalf("expected a list of %d connections, got %d", count, len(got))
	}
	return got
}

func TestOAuthClientRegistrationAndRefreshCapability(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	got, err := f.FindClient(ctx, f.client.ID)
	testdb.Require(t, err)
	if !reflect.DeepEqual(got, f.client) {
		t.Fatal("registered client metadata changed")
	}
	for _, id := range []string{"", core.NewID(), "unknown"} {
		_, err = f.FindClient(ctx, id)
		reject(t, err, core.NotFound)
	}
	f.grant.ClientID = core.NewID()
	reject(t, f.SaveCode(ctx, randomDigest(), f.grant), core.Unauthenticated)
	f.client.ID, f.client.Refresh = f.grant.ClientID, false
	testdb.Require(t, f.RegisterClient(ctx, f.client))
	reject(t, f.SaveCode(ctx, randomDigest(), f.grant), core.Unauthenticated)
	f.grant.Scope, f.grant.BookIDs = "mcp", nil
	pair := f.issue(t)
	var count int
	testdb.Require(t, f.db.QueryRow(ctx, "SELECT count(*) FROM tp_oauth_tokens").Scan(&count))
	if count != 1 {
		t.Fatal("online grant did not issue exactly one token")
	}
	_, err = f.Rotate(ctx, f.client.ID, pair.Refresh, newPair())
	reject(t, err, core.Unauthenticated)
	actor, err := f.ResolveToken(ctx, pair.Access)
	testdb.Require(t, err)
	if actor.Connection.BookIDs == nil || len(actor.Connection.BookIDs) != 0 {
		t.Fatal("empty grant must have an empty book list")
	}
}

func TestOAuthCodeRejectsReadOnlyBookCreation(t *testing.T) {
	f := newGrant(t)
	f.grant.Write = false
	hash := randomDigest()
	reject(t, f.SaveCode(t.Context(), hash, f.grant), core.Unauthenticated)
	f.grant.CanCreateBooks = false
	testdb.Require(t, f.SaveCode(t.Context(), hash, f.grant))
}

func TestOAuthCodeBindingAndConsumption(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	f.grant.RedirectURI = "http://127.0.0.1:9123/callback"
	code := f.authorize(t)
	other := f.client
	other.ID = core.NewID()
	testdb.Require(t, f.RegisterClient(ctx, other))
	challenge := randomDigest()
	f.connections(t, 0)
	mismatches := []func(*oauth.Code){
		func(c *oauth.Code) { c.ClientID = other.ID },
		func(c *oauth.Code) { c.RedirectURI = f.client.RedirectURIs[1] },
		func(c *oauth.Code) { c.Challenge = base64.RawURLEncoding.EncodeToString(challenge[:]) },
		func(c *oauth.Code) { c.Hash = randomDigest() },
	}
	for _, change := range mismatches {
		bad := code
		change(&bad)
		rejectCode(t, f, bad)
		f.connections(t, 0)
	}
	first := newPair()
	scope, err := f.Exchange(ctx, code, first)
	testdb.Require(t, err)
	if scope != f.grant.Scope {
		t.Fatal("valid code lost its approved scope")
	}
	f.connections(t, 1)
	for _, change := range mismatches {
		bad := code
		change(&bad)
		rejectCode(t, f, bad)
		_, err = f.ResolveToken(ctx, first.Access)
		testdb.Require(t, err)
	}
	rejectCode(t, f, code)
	f.connections(t, 0)
	f.requireRevoked(t, first)
}

func rejectCode(t *testing.T, f grantFixture, code oauth.Code) {
	t.Helper()
	scope, err := f.Exchange(t.Context(), code, newPair())
	reject(t, err, core.Unauthenticated)
	if scope != "" {
		t.Fatal("failed exchange disclosed grant scope")
	}
}

func TestOAuthCodeReplayRevokesRotatedTokensButKeepsAnotherGrant(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	other := f.issue(t)
	code := f.authorize(t)
	first, next, latest := newPair(), newPair(), newPair()
	_, err := f.Exchange(ctx, code, first)
	testdb.Require(t, err)
	_, err = f.Rotate(ctx, f.client.ID, first.Refresh, next)
	testdb.Require(t, err)
	_, err = f.Rotate(ctx, f.client.ID, next.Refresh, latest)
	testdb.Require(t, err)
	_, err = f.ResolveToken(ctx, latest.Access)
	testdb.Require(t, err)
	code.RedirectURI = ""
	rejectCode(t, f, code)
	f.connections(t, 1)
	f.requireRevoked(t, first, next, latest)
	_, err = f.ResolveToken(ctx, other.Access)
	testdb.Require(t, err)
	_, err = f.Rotate(ctx, f.client.ID, other.Refresh, newPair())
	testdb.Require(t, err)
}

func TestOAuth21ExchangeOmitsRedirectButStillRequiresPKCE(t *testing.T) {
	f := newGrant(t)
	f.grant.Scope = "mcp"
	f.grant.Write, f.grant.CanCreateBooks = false, false
	code := f.authorize(t)
	code.RedirectURI = ""
	bad := code
	bad.Challenge = rand.Text()
	_, err := f.Exchange(t.Context(), bad, newPair())
	reject(t, err, core.Unauthenticated)
	pair := newPair()
	_, err = f.Exchange(t.Context(), code, pair)
	testdb.Require(t, err)
	f.connections(t, 1)
	rejectCode(t, f, bad)
	_, err = f.ResolveToken(t.Context(), pair.Access)
	testdb.Require(t, err)
	code.RedirectURI = f.grant.RedirectURI
	rejectCode(t, f, code)
	f.connections(t, 0)
	f.requireRevoked(t, pair)
}

func TestOAuthReplayReportsFailedRevocationAndCanRetry(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	code, pair := f.authorize(t), newPair()
	_, err := f.Exchange(ctx, code, pair)
	testdb.Require(t, err)
	_, err = f.db.Exec(ctx, `CREATE TABLE block_revocation (
		id uuid REFERENCES tp_ai_connections(id)
	); INSERT INTO block_revocation SELECT id FROM tp_ai_connections`)
	testdb.Require(t, err)
	scope, err := f.Exchange(ctx, code, newPair())
	step, stepped := errors.AsType[*diagnostic.StepError](err)
	pg, database := errors.AsType[*pgconn.PgError](err)
	if scope != "" || !stepped || step.Module != "session" || step.Step != "revoke replayed code" ||
		!database || pg.Code != "23503" {
		t.Fatal("failed revocation must return the storage error without a scope")
	}
	_, err = f.ResolveToken(ctx, pair.Access)
	testdb.Require(t, err)
	_, err = f.db.Exec(ctx, "DELETE FROM block_revocation")
	testdb.Require(t, err)
	rejectCode(t, f, code)
	f.requireRevoked(t, pair)
}

func TestOAuthCodeAndTokensPersistDigestsWithExactLifetimes(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	rawCode, rawAccess, rawRefresh := rand.Text(), rand.Text(), rand.Text()
	code := oauth.Code{Hash: sha256.Sum256([]byte(rawCode)), ClientID: f.client.ID,
		RedirectURI: f.grant.RedirectURI, Challenge: f.grant.Challenge}
	testdb.Require(t, f.SaveCode(ctx, code.Hash, f.grant))
	var stored string
	testdb.Require(t, f.db.QueryRow(ctx, `SELECT to_jsonb(c)::text FROM tp_oauth_codes c
		WHERE code_hash = $1 AND expires_at - created_at = interval '5 minutes'`, code.Hash[:]).Scan(&stored))
	if strings.Contains(stored, rawCode) {
		t.Fatal("raw authorization code stored")
	}
	pair := oauth.Pair{Access: sha256.Sum256([]byte(rawAccess)), Refresh: sha256.Sum256([]byte(rawRefresh))}
	_, err := f.Exchange(ctx, code, pair)
	testdb.Require(t, err)
	var count int
	testdb.Require(t, f.db.QueryRow(ctx, "SELECT count(*) FROM tp_oauth_codes").Scan(&count))
	if count != 0 {
		t.Fatal("redeemed code still present")
	}
	redirect := sha256.Sum256([]byte(f.grant.RedirectURI))
	testdb.Require(t, f.db.QueryRow(ctx, `SELECT to_jsonb(c)::text FROM tp_ai_connections c
		WHERE source_code_hash = $1 AND source_challenge = $2 AND source_redirect_hash = $3`,
		code.Hash[:], code.Challenge, redirect[:]).Scan(&stored))
	if strings.Contains(stored, rawCode) || strings.Contains(stored, f.grant.RedirectURI) {
		t.Fatal("raw authorization code or redirect stored on connection")
	}
	testdb.Require(t, f.db.QueryRow(ctx, `SELECT count(*), jsonb_agg(to_jsonb(t))::text
		FROM tp_oauth_tokens t JOIN tp_ai_connections c ON c.id = t.connection_id
		WHERE (kind = 'access' AND token_hash = $1 AND t.expires_at - t.created_at = interval '1 hour')
		OR (kind = 'refresh' AND token_hash = $2 AND t.expires_at - t.created_at = interval '720 hours'
			AND c.expires_at = t.expires_at AND t.used_at IS NULL)`,
		pair.Access[:], pair.Refresh[:]).Scan(&count, &stored))
	if count != 2 || strings.Contains(stored, rawAccess) || strings.Contains(stored, rawRefresh) {
		t.Fatal("incorrect token digest, lifetime or storage")
	}
}

func checkIssuanceCollision(t *testing.T, err error) {
	t.Helper()
	step, stepped := errors.AsType[*diagnostic.StepError](err)
	pg, database := errors.AsType[*pgconn.PgError](err)
	if !stepped || step.Module != "session" || step.Step != "save issued tokens" || !database || pg.Code != "23505" {
		t.Fatal("expected wrapped duplicate digest failure at token issuance")
	}
}

func TestOAuthIssuanceFailureRollsBackExchangeAndRotation(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	first := f.issue(t)
	code := f.authorize(t)
	bad := oauth.Pair{Access: randomDigest(), Refresh: first.Access}
	_, err := f.Exchange(ctx, code, bad)
	checkIssuanceCollision(t, err)
	f.connections(t, 1)
	_, err = f.ResolveToken(ctx, bad.Access)
	reject(t, err, core.Unauthenticated)
	_, err = f.Exchange(ctx, code, newPair())
	testdb.Require(t, err)
	_, err = f.Rotate(ctx, f.client.ID, first.Refresh, bad)
	checkIssuanceCollision(t, err)
	_, err = f.ResolveToken(ctx, bad.Access)
	reject(t, err, core.Unauthenticated)
	_, err = f.Rotate(ctx, f.client.ID, first.Refresh, newPair())
	testdb.Require(t, err)
	f.connections(t, 2)
}
