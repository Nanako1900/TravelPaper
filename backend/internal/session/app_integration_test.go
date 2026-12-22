//go:build integration

package session_test

import (
	"crypto/rand"
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/pkce"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestAppMigrationRoundTripPreservesExistingBrowserSession(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	cookie, err := g.Issue(ctx, g.profile, "", "")
	testdb.Require(t, err)
	before, err := resolve(t, g.Reader, cookie)
	testdb.Require(t, err)
	token, err := g.ExchangeApp(ctx, g.authorize(t))
	testdb.Require(t, err)
	pending := g.authorize(t)
	var version int
	testdb.Require(t, g.db.QueryRow(ctx, "SELECT max(version) FROM tp_schema_migrations").Scan(&version))
	if version < 16 {
		t.Fatal("missing native session migration")
	}
	for ; version > 15; version-- {
		testdb.Require(t, store.Migrate(ctx, g.db, "down"))
	}
	var gone bool
	testdb.Require(t, g.db.QueryRow(ctx, "SELECT to_regclass('tp_app_sessions') IS NULL AND to_regclass('tp_app_codes') IS NULL").Scan(&gone))
	if !gone {
		t.Fatal("reverting migration 16 left native credentials")
	}
	testdb.Require(t, store.Migrate(ctx, g.db, "up"))
	after, err := resolve(t, g.Reader, cookie)
	testdb.Require(t, err)
	if before.User.ID != after.User.ID || before.CSRF != after.CSRF {
		t.Fatal("native migration changed a web session")
	}
	_, err = g.ResolveApp(ctx, token)
	reject(t, err, core.Unauthenticated)
	g.rejectExchange(t, pending)
	_, err = g.ExchangeApp(ctx, g.authorize(t))
	testdb.Require(t, err)
}

func TestAppCredentialsStoredAsDigestsAndIsolatedFromCookiesAndAI(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	e := g.authorize(t)
	token, err := g.ExchangeApp(ctx, e)
	testdb.Require(t, err)
	suffix, ok := strings.CutPrefix(token, account.AppTokenPrefix)
	if !ok || !pkce.ValidChallenge(suffix) {
		t.Fatal("invalid app token encoding")
	}
	digest := sha256.Sum256([]byte(token))
	var stored string
	testdb.Require(t, g.db.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM tp_app_sessions s
		WHERE token_hash = $1 AND source_code_hash = $2 AND source_challenge = $3
		AND created_at = last_used_at AND expires_at - created_at = interval '720 hours'
		AND NOT EXISTS (SELECT FROM tp_app_codes) AND NOT EXISTS (SELECT FROM tp_sessions)
		AND NOT EXISTS (SELECT FROM tp_oauth_tokens)`, digest[:], e.CodeHash[:], e.Challenge).Scan(&stored))
	if strings.Contains(stored, suffix) {
		t.Fatal("app credential stored in plaintext")
	}
	_, err = resolve(t, g.Reader, token)
	reject(t, err, core.Unauthenticated)
	_, err = g.ResolveToken(ctx, digest)
	reject(t, err, core.Unauthenticated)
	cookie, err := g.Issue(ctx, g.profile, "", "")
	testdb.Require(t, err)
	_, err = g.ResolveApp(ctx, cookie)
	reject(t, err, core.Unauthenticated)
	_, err = g.ResolveApp(ctx, account.AppTokenPrefix+cookie)
	reject(t, err, core.Unauthenticated)
	_, err = resolve(t, g.Reader, suffix)
	reject(t, err, core.Unauthenticated)
}

func TestAppAndCookieIdentifySamePersonWithDistinctStableDownloadBindings(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	cookie, err := g.Issue(ctx, g.profile, "", "")
	testdb.Require(t, err)
	web, err := resolve(t, g.Reader, cookie)
	testdb.Require(t, err)
	g.profile.Name, g.profile.NameIsFallback = "同行人", true
	token, err := g.ExchangeApp(ctx, g.authorize(t))
	testdb.Require(t, err)
	app, err := g.ResolveApp(ctx, token)
	testdb.Require(t, err)
	if app.User.ID != web.User.ID || app.User.DisplayName != web.User.DisplayName ||
		app.Actor.UserID != web.User.ID || app.Actor.Account == nil || app.Actor.Account.ID != web.User.ID ||
		app.Actor.Via != core.Web || app.Actor.Connection != nil || app.Actor.AIConnectionID != "" ||
		app.CSRF != "" || !core.ValidID(app.AppSessionID) || web.CSRF == "" || web.AppSessionID != "" {
		t.Fatal("wrong app or web principal")
	}
	again, err := g.ResolveApp(ctx, token)
	testdb.Require(t, err)
	webAgain, err := resolve(t, g.Reader, cookie)
	testdb.Require(t, err)
	next, err := g.ExchangeApp(ctx, g.authorize(t))
	testdb.Require(t, err)
	other, err := g.ResolveApp(ctx, next)
	testdb.Require(t, err)
	if app.SessionHash == [32]byte{} || web.SessionHash == [32]byte{} ||
		app.SessionHash != again.SessionHash || web.SessionHash != webAgain.SessionHash ||
		app.SessionHash == web.SessionHash || app.SessionHash == other.SessionHash ||
		app.SessionHash == sha256.Sum256([]byte(token)) || web.SessionHash == sha256.Sum256([]byte(cookie)) ||
		web.SessionHash == sha256.Sum256([]byte(web.CSRF)) {
		t.Fatal("download binding changed, was reused, or disclosed a credential digest")
	}
}

func (g appGrant) devLogin(t *testing.T, name, device string) (string, session.Principal) {
	t.Helper()
	p := account.Profile{Provider: "dev", Subject: name, Name: name}
	token, err := g.IssueDevApp(t.Context(), p, device)
	testdb.Require(t, err)
	who, err := g.ResolveApp(t.Context(), token)
	testdb.Require(t, err)
	return token, who
}

func TestAppSlidingExpiryAndExpiredSessionCannotBeRevived(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	token, who := g.devLogin(t, "示例", "模拟器")
	_, err := g.db.Exec(ctx, `UPDATE tp_app_sessions
		SET last_used_at = now()-interval '719 hours',expires_at = now()+interval '1 hour'`)
	testdb.Require(t, err)
	_, err = g.ResolveApp(ctx, token)
	testdb.Require(t, err)
	items, err := g.AppSessions(ctx, who.User.ID)
	testdb.Require(t, err)
	if len(items) != 1 || items[0].DeviceName != "模拟器" || items[0].Client != "ios" || items[0].ID != who.AppSessionID ||
		!items[0].LastUsedAt.After(items[0].CreatedAt) || items[0].ExpiresAt.Sub(items[0].LastUsedAt) != 720*time.Hour ||
		items[0].LastUsedAt.Location() != time.UTC || items[0].CreatedAt.Location() != time.UTC || items[0].ExpiresAt.Location() != time.UTC {
		t.Fatal("incorrect device metadata, last use, or sliding expiration")
	}
	_, err = g.db.Exec(ctx, "UPDATE tp_app_sessions SET expires_at=now()")
	testdb.Require(t, err)
	_, err = g.ResolveApp(ctx, token)
	reject(t, err, core.Unauthenticated)
	reject(t, g.LogoutApp(ctx, token, rand.Text()), core.Unauthenticated)
	reject(t, g.RevokeApp(ctx, who.User.ID, who.AppSessionID), core.NotFound)
	items, err = g.AppSessions(ctx, who.User.ID)
	testdb.Require(t, err)
	if items == nil || len(items) != 0 {
		t.Fatal("expired sessions must be omitted before cleanup")
	}
}

func TestAppSessionListAndRevocationAreOwnerScoped(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	first, one := g.devLogin(t, "示例", "甲")
	second, two := g.devLogin(t, "示例", "乙")
	third, three := g.devLogin(t, "同行人", "丙")
	if one.User.ID != two.User.ID || one.User.ID == three.User.ID {
		t.Fatal("inconsistent development account identities")
	}
	// Reverse chronological order relative to the sortable UUIDs.
	_, err := g.db.Exec(ctx, "UPDATE tp_app_sessions SET created_at=now()-interval '1 hour' WHERE id=$1", two.AppSessionID)
	testdb.Require(t, err)
	items, err := g.AppSessions(ctx, one.User.ID)
	testdb.Require(t, err)
	if len(items) != 2 || items[0].ID != one.AppSessionID || items[1].ID != two.AppSessionID {
		t.Fatal("list includes another account or is not newest first")
	}
	_, err = g.db.Exec(ctx, "UPDATE tp_app_sessions SET created_at=now()")
	testdb.Require(t, err)
	items, err = g.AppSessions(ctx, one.User.ID)
	testdb.Require(t, err)
	if len(items) != 2 || items[0].ID <= items[1].ID {
		t.Fatal("equal creation times must be sorted by descending ID")
	}
	reject(t, g.RevokeApp(ctx, three.User.ID, one.AppSessionID), core.NotFound)
	reject(t, g.RevokeApp(ctx, one.User.ID, core.NewID()), core.NotFound)
	_, err = g.ResolveApp(ctx, first)
	testdb.Require(t, err)
	testdb.Require(t, g.RevokeApp(ctx, one.User.ID, one.AppSessionID))
	reject(t, g.RevokeApp(ctx, one.User.ID, one.AppSessionID), core.NotFound)
	_, err = g.ResolveApp(ctx, first)
	reject(t, err, core.Unauthenticated)
	for _, live := range []string{second, third} {
		_, err = g.ResolveApp(ctx, live)
		testdb.Require(t, err)
	}
}

func TestAppLogoutRetriesRequireOriginalAppCredentialAndKey(t *testing.T) {
	g := newAppGrant(t)
	ctx := t.Context()
	token, err := g.ExchangeApp(ctx, g.authorize(t))
	testdb.Require(t, err)
	cookie, err := g.Issue(ctx, g.profile, "", "")
	testdb.Require(t, err)
	web, err := resolve(t, g.Reader, cookie)
	testdb.Require(t, err)
	key := rand.Text()
	testdb.Require(t, g.LogoutApp(ctx, token, key))
	_, err = g.ResolveApp(ctx, token)
	reject(t, err, core.Unauthenticated)
	testdb.Require(t, g.LogoutApp(ctx, token, key))
	reject(t, g.LogoutApp(ctx, token, ""), core.Unauthenticated)
	reject(t, g.LogoutApp(ctx, token, rand.Text()), core.Unauthenticated)
	reject(t, g.LogoutApp(ctx, account.AppTokenPrefix+core.RandomToken(), key), core.Unauthenticated)
	reject(t, g.Revoke(ctx, token, web.CSRF, key), core.Unauthenticated)
	reject(t, g.LogoutApp(ctx, cookie, key), core.Unauthenticated)
	testdb.Require(t, g.Revoke(ctx, cookie, web.CSRF, key))
	reject(t, g.LogoutApp(ctx, cookie, key), core.Unauthenticated)
	hash := sha256.Sum256([]byte(token))
	var stored string
	testdb.Require(t, g.db.QueryRow(ctx, `SELECT to_jsonb(r)::text FROM tp_session_replays r
		WHERE token_hash=$1 AND expires_at-now() BETWEEN interval '23 hours 59 minutes' AND interval '24 hours'`,
		hash[:]).Scan(&stored))
	if strings.Contains(stored, token) || strings.Contains(stored, key) {
		t.Fatal("logout replay stored a raw credential or key")
	}
	_, err = g.db.Exec(ctx, "UPDATE tp_session_replays SET expires_at=now()")
	testdb.Require(t, err)
	reject(t, g.LogoutApp(ctx, token, key), core.Unauthenticated)
}
