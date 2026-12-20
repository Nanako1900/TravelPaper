//go:build integration

package session_test

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func reject(t *testing.T, err error, code core.Code) {
	t.Helper()
	d, ok := errors.AsType[*core.Error](err)
	if !ok || d.Code != code || code == core.RuleViolation && d.Rule != "idempotency_key_reused" {
		t.Fatalf("got %v want %s", err, code)
	}
}

func TestAuthorizationAttemptExpiresAndIsBoundAndSingleUse(t *testing.T) {
	pool := testdb.New(t)
	s := session.New(pool, rand.Text())
	ctx := t.Context()
	a := account.Attempt{StateHash: sha256.Sum256([]byte(rand.Text())), BrowserHash: sha256.Sum256([]byte(rand.Text())), Verifier: rand.Text(), ReturnTo: "/join/sample"}
	testdb.Require(t, s.Begin(ctx, a))
	var stored string
	testdb.Require(t, pool.QueryRow(ctx, "SELECT to_jsonb(s)::text FROM tp_login_states s").Scan(&stored))
	if strings.Contains(stored, a.ReturnTo) || strings.Contains(stored, a.Verifier) {
		t.Fatal("sensitive login fields readable in storage")
	}
	_, err := s.Consume(ctx, a.StateHash, [32]byte{})
	reject(t, err, core.Unauthenticated)
	var left float64
	testdb.Require(t, pool.QueryRow(ctx, "SELECT extract(epoch FROM expires_at-now()) FROM tp_login_states").Scan(&left))
	if left < 590 || left > 600 {
		t.Fatalf("lifetime %.1fs", left)
	}
	var wg sync.WaitGroup
	outcomes := make(chan error, 2)
	for range 2 {
		wg.Go(func() {
			got, attemptErr := s.Consume(ctx, a.StateHash, a.BrowserHash)
			if attemptErr == nil && got != a {
				t.Error("changed login attempt")
			}
			outcomes <- attemptErr
		})
	}
	wg.Wait()
	one, two := <-outcomes, <-outcomes
	if one == nil {
		one, two = two, one
	}
	reject(t, one, core.Unauthenticated)
	testdb.Require(t, two)
	testdb.Require(t, s.Begin(ctx, a))
	_, err = pool.Exec(ctx, "UPDATE tp_login_states SET expires_at=now()")
	testdb.Require(t, err)
	_, err = s.Consume(ctx, a.StateHash, a.BrowserHash)
	reject(t, err, core.Unauthenticated)
}

func resolve(t *testing.T, s session.Reader, raw string) (session.Principal, error) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: session.Cookie, Value: raw, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	return s.Resolve(req)
}

func TestFallbackPreservesOnlyTheNameAndRefreshesThePicture(t *testing.T) {
	s := session.New(testdb.New(t), rand.Text())
	p := account.Profile{Provider: "nanako", Subject: "0001", Name: "阿树"}
	first, err := s.Issue(t.Context(), p, "", "")
	testdb.Require(t, err)
	picture := "https://example.org/avatar"
	p.Name, p.NameIsFallback, p.Picture = "同行人", true, &picture
	second, err := s.Issue(t.Context(), p, "", "")
	testdb.Require(t, err)
	for _, token := range []string{first, second} {
		got, err := resolve(t, s, token)
		testdb.Require(t, err)
		if got.User.DisplayName != "阿树" || got.User.AvatarURL == nil || *got.User.AvatarURL != picture {
			t.Fatal("missing name overwrote the saved name or prevented avatar refresh")
		}
	}
}

func TestLoginRefreshesOnlyTheSameProviderSubjectAndSlidesSession(t *testing.T) {
	pool := testdb.New(t)
	secret := rand.Text()
	s := session.New(pool, secret)
	ctx := t.Context()
	p := account.Profile{Provider: "nanako", Subject: "0001", Name: "阿树"}
	raw, err := s.Issue(ctx, p, "", "")
	testdb.Require(t, err)
	first, err := resolve(t, s, raw)
	testdb.Require(t, err)
	if first.User.DisplayName != "阿树" || first.User.AvatarURL != nil || !core.ValidID(first.Actor.UserID) || first.Actor.Account == nil || first.Actor.Account.ID != first.Actor.UserID || first.CSRF != session.CSRF(secret, raw) {
		t.Fatal("wrong initial principal")
	}
	hash := sha256.Sum256([]byte(raw))
	var hours float64
	testdb.Require(t, pool.QueryRow(ctx, "SELECT extract(epoch FROM expires_at-now())/3600 FROM tp_sessions WHERE token_hash=$1", hash[:]).Scan(&hours))
	if hours < 719.9 || hours > 720 {
		t.Errorf("session lifetime %v", hours)
	}
	_, err = pool.Exec(ctx, "UPDATE tp_sessions SET expires_at=now()+interval '1 minute'")
	testdb.Require(t, err)
	picture := "https://example.org/avatar"
	p.Name, p.Picture = "小禾", &picture
	token, err := s.Issue(ctx, p, "", "")
	testdb.Require(t, err)
	current, err := resolve(t, s, raw)
	testdb.Require(t, err)
	if token == raw || current.User.ID != first.User.ID || current.User.DisplayName != "小禾" || current.User.AvatarURL == nil || *current.User.AvatarURL != picture {
		t.Fatal("relogin did not refresh account and rotate session")
	}
	testdb.Require(t, pool.QueryRow(ctx, "SELECT extract(epoch FROM expires_at-now())/3600 FROM tp_sessions WHERE token_hash=$1", hash[:]).Scan(&hours))
	if hours < 719.9 || hours > 720 {
		t.Errorf("unrenewed session %v", hours)
	}
	for _, other := range []account.Profile{{Provider: "nanako", Subject: "1", Name: "小禾"}, {Provider: "dev", Subject: "0001", Name: "小禾"}} {
		value, e := s.Issue(ctx, other, "", "")
		testdb.Require(t, e)
		third, e := resolve(t, s, value)
		testdb.Require(t, e)
		if third.User.ID == first.User.ID {
			t.Fatal("conflated distinct accounts")
		}
	}
	_, err = pool.Exec(ctx, "UPDATE tp_sessions SET expires_at=now()")
	testdb.Require(t, err)
	_, err = resolve(t, s, raw)
	reject(t, err, core.Unauthenticated)
}

func TestLoginAndLogoutRetriesVerifyOriginalCredentials(t *testing.T) {
	pool := testdb.New(t)
	secret := rand.Text()
	s := session.New(pool, secret)
	ctx := t.Context()
	p := account.Profile{Provider: "dev", Name: "阿树", Subject: "阿树"}
	key := rand.Text()
	raw, err := s.Issue(ctx, p, key, "")
	testdb.Require(t, err)
	csrf := session.CSRF(secret, raw)
	other, err := s.Issue(ctx, p, "", "")
	testdb.Require(t, err)
	for _, bad := range []string{"", other} {
		got, e := s.Issue(ctx, p, key, bad)
		reject(t, e, core.Unauthenticated)
		if got != "" {
			t.Fatal("returned cookie on replay rejection")
		}
	}
	_, err = s.Issue(ctx, account.Profile{Provider: "dev", Name: "小禾", Subject: "小禾"}, key, raw)
	reject(t, err, core.RuleViolation)
	got, err := s.Issue(ctx, p, key, raw)
	testdb.Require(t, err)
	if got != raw {
		t.Fatal("retry created a different cookie")
	}
	keyOut := rand.Text()
	reject(t, s.Revoke(ctx, raw, "", keyOut), core.Forbidden)
	_, err = resolve(t, s, raw)
	testdb.Require(t, err)
	testdb.Require(t, s.Revoke(ctx, raw, csrf, keyOut))
	_, err = resolve(t, s, raw)
	reject(t, err, core.Unauthenticated)
	_, err = s.Issue(ctx, p, key, raw)
	reject(t, err, core.Unauthenticated)
	reject(t, s.Revoke(ctx, raw, session.CSRF(secret, other), keyOut), core.Forbidden)
	reject(t, s.Revoke(ctx, raw, csrf, ""), core.Unauthenticated)
	reject(t, s.Revoke(ctx, raw, csrf, rand.Text()), core.Unauthenticated)
	testdb.Require(t, s.Revoke(ctx, raw, csrf, keyOut))
	var count int
	testdb.Require(t, pool.QueryRow(ctx, `SELECT count(*) FROM tp_session_replays WHERE expires_at-now() BETWEEN interval '23 hours 59 minutes' AND interval '24 hours'`).Scan(&count))
	if count != 2 {
		t.Fatalf("24h session replays %d", count)
	}
	_, err = pool.Exec(ctx, "UPDATE tp_session_replays SET expires_at=now()")
	testdb.Require(t, err)
	reject(t, s.Revoke(ctx, raw, csrf, keyOut), core.Unauthenticated)
	fresh, err := s.Issue(ctx, p, key, "")
	testdb.Require(t, err)
	if fresh == raw {
		t.Fatal("expired proof returned original cookie")
	}
	removed, err := changes.New(pool).Purge(ctx)
	testdb.Require(t, err)
	if removed != 1 {
		t.Fatalf("expected only expired logout proof purged, got %d", removed)
	}
}

func TestConcurrentLoginKeyCannotRecoverACookie(t *testing.T) {
	pool := testdb.New(t)
	s := session.New(pool, rand.Text())
	ctx := t.Context()
	key := rand.Text()
	p := account.Profile{Provider: "dev", Name: "团团", Subject: "团团"}
	type result struct {
		token string
		err   error
	}
	outcomes := make(chan result, 6)
	var wg sync.WaitGroup
	for range cap(outcomes) {
		wg.Go(func() { cookie, err := s.Issue(ctx, p, key, ""); outcomes <- result{cookie, err} })
	}
	wg.Wait()
	close(outcomes)
	issued := 0
	for r := range outcomes {
		if (r.err == nil) != (r.token != "") {
			t.Fatal("cookie issuance disagreed with login result")
		}
		if r.err != nil {
			reject(t, r.err, core.Unauthenticated)
		}
		if r.token != "" {
			issued++
		}
	}
	var count int
	testdb.Require(t, pool.QueryRow(ctx, "SELECT count(*) FROM tp_sessions").Scan(&count))
	if issued != 1 || count != 1 {
		t.Fatalf("issued %d stored %d", issued, count)
	}
}
