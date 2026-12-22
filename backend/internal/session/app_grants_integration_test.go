//go:build integration

package session_test

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/pkce"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func appAttempt() account.Attempt {
	return account.Attempt{
		StateHash: randomDigest(), BrowserHash: randomDigest(), Verifier: core.RandomToken(),
		App: &account.AppRequest{
			Client: "ios", Challenge: pkce.Challenge(core.RandomToken()),
			RedirectURI: "org.example.app:/login/callback", State: rand.Text() + "&=+%?#<>",
		},
	}
}

func TestAppLoginAttemptEncryptedAndBoundToBrowser(t *testing.T) {
	db := testdb.New(t)
	ctx := t.Context()
	s := session.New(db, rand.Text())
	a := appAttempt()
	testdb.Require(t, s.Begin(ctx, a))
	var stored string
	testdb.Require(t, db.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM tp_login_states s
		WHERE state_hash = $1 AND browser_hash = $2 AND expires_at - created_at = interval '10 minutes'`,
		a.StateHash[:], a.BrowserHash[:]).Scan(&stored))
	for _, value := range []string{a.Verifier, a.App.Challenge, a.App.RedirectURI, a.App.State, `"ios"`} {
		if strings.Contains(stored, value) {
			t.Fatal("readable app login parameters in storage")
		}
	}
	_, err := s.Consume(ctx, a.StateHash, randomDigest())
	reject(t, err, core.Unauthenticated)
	got, err := s.Consume(ctx, a.StateHash, a.BrowserHash)
	testdb.Require(t, err)
	if got.App == nil || *got.App != *a.App || got.ReturnTo != "" || got.Verifier != a.Verifier {
		t.Fatal("lost or misclassified app login parameters")
	}
	_, err = s.Consume(ctx, a.StateHash, a.BrowserHash)
	reject(t, err, core.Unauthenticated)
}

func TestAppAndBrowserConcurrentLoginShareLastLiveSlot(t *testing.T) {
	db := testdb.New(t)
	ctx := t.Context()
	s := session.New(db, rand.Text())
	_, err := db.Exec(ctx, `INSERT INTO tp_login_states(state_hash,browser_hash,verifier,return_to,expires_at)
		SELECT sha256(i::text::bytea),sha256(i::text::bytea),'sample','sample',
			now()+CASE WHEN i=1024 THEN interval '-1 minute' ELSE interval '10 minutes' END
		FROM generate_series(1,1024) i`)
	testdb.Require(t, err)
	tx, err := db.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, "LOCK TABLE tp_login_states IN SHARE MODE")
	testdb.Require(t, err)
	web := appAttempt()
	web.App, web.ReturnTo = nil, "/"
	results := make(chan error, 2)
	for _, attempt := range []account.Attempt{web, appAttempt()} {
		go func() { results <- s.Begin(ctx, attempt) }()
	}
	waitForClientWaiters(t, tx, cap(results))
	testdb.Require(t, tx.Commit(ctx))
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	testdb.Require(t, first)
	reject(t, second, core.RateLimited)
	reject(t, s.Begin(ctx, web), core.RateLimited)
	reject(t, s.Begin(ctx, appAttempt()), core.RateLimited)
	var live int
	testdb.Require(t, db.QueryRow(ctx, "SELECT count(*) FROM tp_login_states WHERE expires_at>now()").Scan(&live))
	if live != 1024 {
		t.Fatalf("expected 1024 live attempts, got %d", live)
	}
}

type appGrant struct {
	session.Reader
	db      *pgxpool.Pool
	profile account.Profile
	request account.AppRequest
}

func newAppGrant(t *testing.T) appGrant {
	t.Helper()
	db := testdb.New(t)
	return appGrant{
		Reader: session.New(db, rand.Text()), db: db, request: *appAttempt().App,
		profile: account.Profile{Provider: "nanako", Subject: rand.Text(), Name: "示例"},
	}
}

func (g appGrant) authorize(t *testing.T) account.AppExchange {
	t.Helper()
	ctx := t.Context()
	raw, err := g.SaveAppCode(ctx, g.profile, g.request)
	testdb.Require(t, err)
	hash := sha256.Sum256([]byte(raw))
	var stored string
	testdb.Require(t, g.db.QueryRow(ctx, `SELECT to_jsonb(c)::text FROM tp_app_codes c
		WHERE code_hash = $1 AND client = $2 AND redirect_uri = $3 AND challenge = $4
		AND expires_at - now() BETWEEN interval '110 seconds' AND interval '120 seconds'`,
		hash[:], g.request.Client, g.request.RedirectURI, g.request.Challenge).Scan(&stored))
	if !pkce.ValidChallenge(raw) || strings.Contains(stored, raw) || strings.Contains(stored, g.request.State) {
		t.Fatal("invalid code encoding or plaintext authorization data")
	}
	return account.AppExchange{CodeHash: hash, Client: g.request.Client, Challenge: g.request.Challenge,
		DeviceName: "示例设备", Redirects: []string{"org.example.other:/login/callback", g.request.RedirectURI}}
}

func (g appGrant) rejectExchange(t *testing.T, e account.AppExchange) {
	t.Helper()
	token, err := g.ExchangeApp(t.Context(), e)
	reject(t, err, core.Unauthenticated)
	if token != "" {
		t.Fatal("rejected exchange leaked an app credential")
	}
}

func TestAppCodeBindingAndProvenReplayRevokeOnlyIssuedSession(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	other, err := g.ExchangeApp(ctx, g.authorize(t))
	testdb.Require(t, err)
	e := g.authorize(t)
	mismatches := []func(*account.AppExchange){
		func(b *account.AppExchange) { b.Client = "other" },
		func(b *account.AppExchange) { b.Challenge = pkce.Challenge(core.RandomToken()) },
		func(b *account.AppExchange) { b.CodeHash = randomDigest() },
	}
	for _, change := range mismatches {
		bad := e
		change(&bad)
		g.rejectExchange(t, bad)
	}
	for _, allowed := range [][]string{nil, {g.request.RedirectURI + "/"}, {strings.ToUpper(g.request.RedirectURI)}} {
		bad := e
		bad.Redirects = allowed
		g.rejectExchange(t, bad)
	}
	token, err := g.ExchangeApp(ctx, e)
	testdb.Require(t, err)
	for _, change := range mismatches {
		bad := e
		change(&bad)
		g.rejectExchange(t, bad)
		_, err = g.ResolveApp(ctx, token)
		testdb.Require(t, err)
	}
	g.rejectExchange(t, e)
	_, err = g.ResolveApp(ctx, token)
	reject(t, err, core.Unauthenticated)
	_, err = g.ResolveApp(ctx, other)
	testdb.Require(t, err)
}

func TestAppConcurrentCodeExchangeDetectsReplayAfterLockWait(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	e := g.authorize(t)
	tx, err := g.db.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, "LOCK TABLE tp_app_codes IN SHARE MODE")
	testdb.Require(t, err)
	type outcome struct {
		token string
		err   error
	}
	results := make(chan outcome, 2)
	for range cap(results) {
		go func() {
			token, exchangeErr := g.ExchangeApp(ctx, e)
			results <- outcome{token, exchangeErr}
		}()
	}
	waitForClientWaiters(t, tx, cap(results))
	testdb.Require(t, tx.Commit(ctx))
	first, second := <-results, <-results
	if first.err != nil {
		first, second = second, first
	}
	testdb.Require(t, first.err)
	reject(t, second.err, core.Unauthenticated)
	if first.token == "" || second.token != "" {
		t.Fatal("expected exactly one token before replay revocation")
	}
	_, err = g.ResolveApp(ctx, first.token)
	reject(t, err, core.Unauthenticated)
}

func TestAppExpiredCodeAndFailedSessionInsert(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	expired := g.authorize(t)
	_, err := g.db.Exec(ctx, "UPDATE tp_app_codes SET expires_at = now()")
	testdb.Require(t, err)
	g.rejectExchange(t, expired)
	e := g.authorize(t)
	_, err = g.db.Exec(ctx, "ALTER TABLE tp_app_sessions ADD CONSTRAINT refuse_issue CHECK (false)")
	testdb.Require(t, err)
	token, err := g.ExchangeApp(ctx, e)
	step, stepped := errors.AsType[*diagnostic.StepError](err)
	pg, database := errors.AsType[*pgconn.PgError](err)
	if token != "" || !stepped || step.Step != "exchange app code" || !database || pg.Code != "23514" {
		t.Fatal("failed issuance did not report a storage failure without a token")
	}
	_, err = g.db.Exec(ctx, "ALTER TABLE tp_app_sessions DROP CONSTRAINT refuse_issue")
	testdb.Require(t, err)
	token, err = g.ExchangeApp(ctx, e)
	testdb.Require(t, err)
	_, err = g.ResolveApp(ctx, token)
	testdb.Require(t, err)
}

func TestAppReplayRevocationFailureIsReportedAndRetryable(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	e := g.authorize(t)
	token, err := g.ExchangeApp(ctx, e)
	testdb.Require(t, err)
	_, err = g.db.Exec(ctx, `CREATE TABLE block_app_revocation(id uuid REFERENCES tp_app_sessions(id));
		INSERT INTO block_app_revocation SELECT id FROM tp_app_sessions`)
	testdb.Require(t, err)
	replay, err := g.ExchangeApp(ctx, e)
	step, stepped := errors.AsType[*diagnostic.StepError](err)
	pg, database := errors.AsType[*pgconn.PgError](err)
	if replay != "" || !stepped || step.Step != "revoke replayed app code" || !database || pg.Code != "23503" {
		t.Fatal("could not distinguish failed replay revocation from authentication failure")
	}
	_, err = g.ResolveApp(ctx, token)
	testdb.Require(t, err)
	_, err = g.db.Exec(ctx, "DELETE FROM block_app_revocation")
	testdb.Require(t, err)
	g.rejectExchange(t, e)
	_, err = g.ResolveApp(ctx, token)
	reject(t, err, core.Unauthenticated)
}
