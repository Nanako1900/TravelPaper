package identity_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/identity"
)

func TestDevelopmentLogin(t *testing.T) {
	var dev account.Provider = identity.Dev{}
	ctx := t.Context()
	limit := strings.Repeat("小禾", 10)
	for _, name := range []string{" 阿树 ", limit, limit + " ", "　" + limit + " "} {
		got, err := dev.Identify(ctx, name, "")
		want := strings.TrimSpace(name)
		if err != nil || got != (account.Profile{Provider: "dev", Subject: want, Name: want}) {
			t.Fatal("development login did not use the validated name")
		}
	}
	for _, name := range []string{"", "  ", limit + "禾", " " + limit + "禾 ", "阿\x00树", "阿树\t", "\n小禾", "团\u200b团", "\xff"} {
		got, err := dev.Identify(ctx, name, "")
		wantError(t, err, core.Error{Code: core.InvalidRequest, Fields: []string{"name"}})
		if got != (account.Profile{}) {
			t.Fatal("invalid name produced a profile")
		}
	}
	_, err := dev.Identify(ctx, "阿树", "verifier")
	wantError(t, err, core.Error{Code: core.Unauthenticated})
	store := &fakeStore{}
	flow := identity.Flow{Store: store, Provider: dev}
	location, browser, err := flow.Begin(ctx, "/")
	wantError(t, err, core.Error{Code: core.NotFound})
	if store.begins != 0 || location != "" || browser != "" {
		t.Fatal("development mode initiated an OAuth login")
	}
}

func TestBeginFreshBrowserStateAndS256(t *testing.T) {
	l := standard(t)
	seen := map[string]bool{}
	for range 2 {
		location, browser, err := l.flow.Begin(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(location)
		if err != nil {
			t.Fatal("authorization URL failed to parse")
		}
		state := u.Query().Get("state")
		a := l.store.attempt
		for _, value := range []string{state, browser, a.Verifier} {
			b, decodeErr := base64.RawURLEncoding.Strict().DecodeString(value)
			if decodeErr != nil || len(b) != 32 || seen[value] || strings.Trim(string(b), "\x00") == "" {
				t.Fatal("expected independent URL-safe random values for each attempt")
			}
			seen[value] = true
		}
		if a.StateHash != sha256.Sum256([]byte(state)) || a.BrowserHash != sha256.Sum256([]byte(browser)) || a.ReturnTo != "/" {
			t.Fatal("wrong state digest, browser digest or default path")
		}
		challenge := sha256.Sum256([]byte(a.Verifier))
		want := url.Values{
			"client_id": {clientID}, "response_type": {"code"}, "redirect_uri": {callback},
			"state": {state}, "scope": {"profile"}, "code_challenge_method": {"S256"},
			"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])},
		}
		if !reflect.DeepEqual(u.Query(), want) || u.Fragment != "" {
			t.Fatal("authorization must send exactly profile, state, S256 challenge and public client parameters")
		}
	}
	if l.store.begins != 2 || len(l.calls()) != 0 {
		t.Fatal("authorization must save one attempt per navigation without a server request")
	}
}

func TestReturnPathValidation(t *testing.T) {
	l := standard(t)
	for _, path := range []string{
		"https://example.org", "//example.org", "///example.org", "join/token", "\\example.org",
		"/\\example.org", "/a\\b", "/a b", "/a\u3000b", "/\x00", "/\n", "/\x7f", "/\xff", "/%",
		"/%2fexample.org", "/%252fexample.org", "/%5Cexample.org", "/%255cexample.org", "/%00", "/%0d%0A",
		"/%20", "/%E3%80%80", "/%252525252fexample.org", "/join?x=%09", "/join#%5c", "/%ff",
		"/" + strings.Repeat("禾", 2048),
	} {
		location, browser, err := l.flow.Begin(t.Context(), path)
		wantError(t, err, core.Error{Code: core.InvalidRequest, Fields: []string{"return_to"}})
		if location != "" || browser != "" || l.store.begins != 0 {
			t.Fatal("invalid return path reached authorization")
		}
	}
	for _, path := range []string{
		"/", "/join/sample-invite-token", "/?book=示例之旅", "/books?from=%2F&name=%E9%9B%BE%E5%B7%9D#today",
		"/books?progress=20%25", "/" + strings.Repeat("禾", 2047),
	} {
		l.begin(t, path)
		if l.store.attempt.ReturnTo != path {
			t.Fatal("valid local return path changed")
		}
	}
}

func TestCallbackRequiresSingleUseStateAndMatchingBrowser(t *testing.T) {
	l := standard(t)
	q, browser := l.begin(t, "/")
	denied := url.Values{"state": q["state"], "error": {"access_denied"}}
	for _, attempt := range []url.Values{q, denied} {
		l.reject(t, attempt, "")
		l.reject(t, attempt, q.Get("state"))
		l.reject(t, attempt, strings.Repeat("x", 257))
		original := attempt.Get("state")
		attempt.Set("state", browser)
		l.reject(t, attempt, browser)
		attempt.Set("state", original)
	}
	if !l.store.pending || l.store.issues != 0 || len(l.calls()) != 0 {
		t.Fatal("unbound callback used the valid browser's attempt")
	}
	location, cookie, err := l.flow.Callback(t.Context(), q, browser)
	if err != nil || location != "/" || cookie != "mock-local-cookie" {
		t.Fatal("valid browser failed after mismatched callbacks")
	}
	l.reject(t, q, browser)
	if l.store.issues != 1 || len(l.calls()) != 2 {
		t.Fatal("replay reached the provider or issued a second session")
	}
}

func TestDenialConsumesStateWithoutExchangeOrSession(t *testing.T) {
	l := standard(t)
	q, browser := l.begin(t, "/join/sample-invite-token")
	denied := url.Values{
		"state": q["state"], "error": {"access_denied"},
		"error_description": {"authorization denied"}, "error_uri": {"https://accounts.example.org/errors"},
	}
	location, cookie, err := l.flow.Callback(t.Context(), denied, browser)
	if err != nil || location != "/" || cookie != "" {
		t.Fatal("denial must return to the home sign-in screen without credentials")
	}
	l.reject(t, q, browser)
	if l.store.pending || l.store.issues != 0 || len(l.calls()) != 0 {
		t.Fatal("denial allowed a later exchange")
	}
}

func TestCallbackProviderErrorConsumesStateAndOnlyReturnsSafeLoginCode(t *testing.T) {
	for provider, target := range map[string]string{
		"server_error":            "/?login_error=server_error",
		"temporarily_unavailable": "/?login_error=temporarily_unavailable",
		"login_required":          "/?login_error=authorization_failed",
		"private_detail&return_to=https://example.org": "/?login_error=authorization_failed",
	} {
		l := standard(t)
		q, browser := l.begin(t, "/join/sample-invite-token")
		failure := url.Values{"state": q["state"], "error": {provider}, "error_description": {"private detail"}}
		l.reject(t, failure, q.Get("state"))
		path, cookie, err := l.flow.Callback(t.Context(), failure, browser)
		if err != nil || path != target || cookie != "" || l.store.pending {
			t.Error("expected only a safe, static redirect to the sign-in page")
		}
		l.reject(t, q, browser)
		l.reject(t, failure, browser)
		if l.store.issues != 0 || len(l.calls()) != 0 {
			t.Error("provider error reached the exchange or created a session")
		}
	}
}

func TestMalformedBindingNeverReachesStore(t *testing.T) {
	l := standard(t)
	q, browser := l.begin(t, "/")
	for _, invalid := range []string{"", "\x00", "\xff", strings.Repeat("a", 257)} {
		l.reject(t, q, invalid)
	}
	for _, invalid := range []string{"", "\x00", "\xff", strings.Repeat("a", 513)} {
		q.Set("state", invalid)
		l.reject(t, q, browser)
	}
	if l.store.consumes != 0 || !l.store.pending {
		t.Fatal("malformed state or browser value reached storage")
	}
}

func TestCallbackRechecksStoredPathAndVerifier(t *testing.T) {
	l := standard(t)
	q, browser := l.begin(t, "/")
	l.store.attempt.ReturnTo = "/%252fexample.org"
	l.reject(t, q, browser)
	q, browser = l.begin(t, "/")
	l.store.attempt.Verifier = ""
	deny(q)
	l.reject(t, q, browser)
	if len(l.calls()) != 0 || l.store.issues != 0 {
		t.Fatal("unsafe stored attempt reached the provider or issued a session")
	}
}

func TestCallbackRejectsAmbiguousOrMalformedParameters(t *testing.T) {
	l := standard(t)
	for name, edit := range map[string]func(url.Values){
		"missing state":         func(q url.Values) { q.Del("state") },
		"duplicate state":       func(q url.Values) { q.Add("state", q.Get("state")) },
		"missing code":          func(q url.Values) { q.Del("code") },
		"empty code":            func(q url.Values) { q.Set("code", "") },
		"duplicate code":        func(q url.Values) { q.Add("code", q.Get("code")) },
		"long code":             func(q url.Values) { q.Set("code", strings.Repeat("a", 4097)) },
		"space in code":         func(q url.Values) { q.Set("code", "a b") },
		"both code and denial":  func(q url.Values) { q.Set("error", "access_denied") },
		"denial text with code": func(q url.Values) { q.Set("error_description", "authorization denied") },
		"unknown field":         func(q url.Values) { q.Set("return_to", "/") },
		"empty error":           func(q url.Values) { deny(q); q.Set("error", "") },
		"oversized error":       func(q url.Values) { deny(q); q.Set("error", strings.Repeat("x", 129)) },
		"control error":         func(q url.Values) { deny(q); q.Set("error", "server_error\n") },
		"duplicate error":       func(q url.Values) { q.Del("code"); q["error"] = []string{"access_denied", "access_denied"} },
		"long description":      func(q url.Values) { deny(q); q.Set("error_description", strings.Repeat("a", 2049)) },
		"empty description":     func(q url.Values) { deny(q); q.Set("error_description", "") },
		"relative error URI":    func(q url.Values) { deny(q); q.Set("error_uri", "/errors") },
		"unknown denial field":  func(q url.Values) { deny(q); q.Set("return_to", "/") },
	} {
		t.Run(name, func(t *testing.T) {
			q, browser := l.begin(t, "/")
			edit(q)
			l.reject(t, q, browser)
			if l.store.issues != 0 || len(l.calls()) != 0 {
				t.Fatal("invalid callback reached the provider or issued a session")
			}
		})
	}
}

func deny(q url.Values) {
	q.Del("code")
	q.Set("error", "access_denied")
}

func TestStoreFailuresCarryIdentityStepAndNoReturnValues(t *testing.T) {
	for op, step := range map[string]string{"begin": "save login attempt", "consume": "consume login attempt", "issue": "issue session"} {
		t.Run(op, func(t *testing.T) {
			l := standard(t)
			l.store.failAt = op
			location, cookie, err := l.flow.Begin(t.Context(), "/")
			if err == nil {
				u, parseErr := url.Parse(location)
				if parseErr != nil {
					t.Fatal("invalid authorization URL")
				}
				q := url.Values{"state": {u.Query().Get("state")}, "code": {l.code}}
				location, cookie, err = l.flow.Callback(t.Context(), q, cookie)
			}
			got, ok := errors.AsType[*diagnostic.StepError](err)
			if !ok || got.Module != "identity" || got.Step != step || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal("missing identity operation or original cause")
			}
			if location != "" || cookie != "" || op != "issue" && len(l.calls()) != 0 {
				t.Fatal("failed operation leaked credentials or continued the exchange")
			}
		})
	}
}
