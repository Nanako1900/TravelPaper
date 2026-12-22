package identity_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/pkce"
)

const (
	appRedirect  = "org.example.App:/login/callback"
	appChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	appState     = "!~?code=extra&state=again+#%/;"
)

func appQuery() url.Values {
	return url.Values{
		"client": {"ios"}, "redirect_uri": {appRedirect}, "state": {appState},
		"code_challenge": {appChallenge}, "code_challenge_method": {"S256"},
	}
}

type fakeCodes struct {
	saves   int
	app     account.AppRequest
	profile account.Profile
	code    string
	err     error
}

func (c *fakeCodes) SaveAppCode(_ context.Context, p account.Profile, app account.AppRequest) (string, error) {
	c.saves++
	c.app, c.profile = app, p
	return c.code, c.err
}

func (l *login) enableApp() *fakeCodes {
	codes := &fakeCodes{code: core.RandomToken()}
	l.flow.AppCodes = codes
	l.flow.AppRedirects = []string{"org.example.other:/login/callback", appRedirect}
	return codes
}

func (l *login) launch(t *testing.T, q url.Values) (url.Values, string) {
	t.Helper()
	location, browser, err := l.flow.Login(t.Context(), q)
	if err != nil || browser == "" {
		t.Fatal("expected a login with a browser binding")
	}
	target, err := url.Parse(location)
	if err != nil || target.Scheme+"://"+target.Host != l.host || target.Path != "/oauth/authorize" ||
		target.User != nil || target.Fragment != "" || target.Query().Get("state") == "" {
		t.Fatal("unexpected authorization target")
	}
	return target.Query(), browser
}

func (l *login) startApp(t *testing.T) (url.Values, string) {
	t.Helper()
	upstream, browser := l.launch(t, appQuery())
	return url.Values{"state": upstream["state"], "code": {l.code}}, browser
}

func TestLoginWebUsesCookieEvenWhenAppEnabled(t *testing.T) {
	l := standard(t)
	codes := l.enableApp()
	for _, q := range []url.Values{nil, {"return_to": {"/join/sample-invite-token"}}} {
		upstream, browser := l.launch(t, q)
		grant := url.Values{"state": upstream["state"], "code": {l.code}}
		path, cookie, err := l.flow.Callback(t.Context(), grant, browser)
		want := "/"
		if q.Has("return_to") {
			want = q.Get("return_to")
		}
		if err != nil || path != want || cookie != "mock-local-cookie" || l.store.attempt.App != nil {
			t.Fatal("web login lost the session or return path")
		}
	}
	if codes.saves != 0 || l.store.issues != 2 {
		t.Fatal("web login issued an App code or missed a cookie")
	}
}

func (l *login) invalidLogin(t *testing.T, q url.Values, field string) {
	t.Helper()
	begins := l.store.begins
	location, browser, err := l.flow.Login(t.Context(), q)
	wantError(t, err, core.Error{Code: core.InvalidRequest, Fields: []string{field}})
	if location != "" || browser != "" || l.store.begins != begins || len(l.calls()) != 0 {
		t.Fatal("invalid login started an authorization attempt")
	}
}

func TestLoginRejectsIncompleteOrMixedRequests(t *testing.T) {
	l := standard(t)
	l.enableApp()
	for key := range appQuery() {
		t.Run(key, func(t *testing.T) {
			q := appQuery()
			q.Del(key)
			l.invalidLogin(t, q, key)
			q = appQuery()
			q.Set(key, "")
			l.invalidLogin(t, q, key)
			q = appQuery()
			q.Add(key, q.Get(key))
			l.invalidLogin(t, q, key)
		})
	}
	for _, paths := range [][]string{{""}, {"/", "/"}, {"//example.org"}, {appRedirect}} {
		l.invalidLogin(t, url.Values{"return_to": paths}, "return_to")
	}
	q := appQuery()
	q.Set("return_to", "/")
	l.invalidLogin(t, q, "return_to")
	q = appQuery()
	q.Set("extra", "ignored")
	l.invalidLogin(t, q, "query")
	l.invalidLogin(t, url.Values{"extra": {"ignored"}}, "client")
	l.flow.AppRedirects = nil
	l.invalidLogin(t, appQuery(), "redirect_uri")
	l.enableApp()
	l.flow.AppCodes = nil
	l.invalidLogin(t, appQuery(), "redirect_uri")
}

func TestAppLoginChecksS256StateAndExactRedirect(t *testing.T) {
	l := standard(t)
	l.enableApp()
	for field, invalid := range map[string][]string{
		"client":                {"IOS", "web"},
		"code_challenge_method": {"plain", "s256"},
		"code_challenge":        {appChallenge + "=", appChallenge[:42], appChallenge[:42] + "N", "+" + appChallenge[1:]},
		"state":                 {" ", "a b", "\n", "\x7f", "\xff", "示例", strings.Repeat("x", 513)},
		"redirect_uri": {
			"org.example.unregistered:/login/callback", "https:/login/callback", "org.example.App://login/callback",
			strings.ToLower(appRedirect), appRedirect + "x", appRedirect + "?code=extra", appRedirect + "#fragment",
			"org.example.App:/login/%63allback", "org.example.App:/login/./callback",
		},
	} {
		t.Run(field, func(t *testing.T) {
			for _, value := range invalid {
				q := appQuery()
				q.Set(field, value)
				l.invalidLogin(t, q, field)
			}
		})
	}
}

func TestAppLoginUsesIndependentUpstreamStateAndS256(t *testing.T) {
	l := standard(t)
	codes := l.enableApp()
	upstream, browser := l.launch(t, appQuery())
	a := l.store.attempt
	want := account.AppRequest{Client: "ios", Challenge: appChallenge, RedirectURI: appRedirect, State: appState}
	if a.App == nil || *a.App != want || a.ReturnTo != "" {
		t.Fatal("missing native request binding or mixed web and App return paths")
	}
	state := upstream.Get("state")
	if state == appState || state == browser || a.StateHash != sha256.Sum256([]byte(state)) ||
		a.BrowserHash != sha256.Sum256([]byte(browser)) || !pkce.ValidVerifier(a.Verifier) || pkce.Challenge(a.Verifier) == appChallenge {
		t.Fatal("upstream authorization reused an App value or lost its browser binding")
	}
	wantUpstream := url.Values{
		"client_id": {clientID}, "response_type": {"code"}, "redirect_uri": {callback},
		"state": {state}, "scope": {"profile"}, "code_challenge_method": {"S256"},
		"code_challenge": {pkce.Challenge(a.Verifier)},
	}
	if !reflect.DeepEqual(upstream, wantUpstream) {
		t.Fatal("unexpected upstream authorization fields")
	}
	grant := url.Values{"state": {state}, "code": {l.code}}
	l.reject(t, grant, state)
	l.reject(t, url.Values{"state": {appState}, "code": {l.code}}, browser)
	path, cookie, err := l.flow.Callback(t.Context(), grant, browser)
	if err != nil || path != appRedirect+"?code="+codes.code+"&state="+url.QueryEscape(appState) || cookie != "" {
		t.Fatal("expected only the local App code and original state on the registered URI")
	}
	l.reject(t, grant, browser)
	picture := "https://cdn.example.org/avatar"
	profile := account.Profile{Provider: "nanako", Subject: "0195f000-0000-7000-8000-000000009001", Name: "阿树", Picture: &picture}
	if codes.saves != 1 || codes.app != want || !reflect.DeepEqual(codes.profile, profile) || l.store.issues != 0 || l.store.pending {
		t.Fatal("grant did not yield exactly one bound App code for the verified profile")
	}
	calls := l.calls()
	if len(calls) != 2 || calls[1] != (request{method: "GET", uri: "/oauth/userinfo", auth: "Bearer mock-access="}) {
		t.Fatal("unexpected upstream calls or replay reached provider")
	}
	wantForm := url.Values{
		"grant_type": {"authorization_code"}, "code": {l.code}, "code_verifier": {a.Verifier},
		"client_id": {clientID}, "client_secret": {l.secret}, "redirect_uri": {callback},
	}
	form, err := url.ParseQuery(calls[0].body)
	if err != nil || calls[0].uri != "/oauth/token" || !reflect.DeepEqual(form, wantForm) {
		t.Fatal("token exchange lost its upstream bindings")
	}
}

func TestAppDenialOnlyReturnsSafeErrorAndOriginalState(t *testing.T) {
	l := standard(t)
	codes := l.enableApp()
	for _, tc := range []struct{ upstream, expected, state string }{
		{"access_denied", "access_denied", appState},
		{"server_error", "server_error", "!"},
		{"temporarily_unavailable", "temporarily_unavailable", strings.Repeat("~", 512)},
		{"private&code=detail", "authorization_failed", appState},
	} {
		q := appQuery()
		q.Set("state", tc.state)
		upstream, browser := l.launch(t, q)
		failure := url.Values{
			"state": upstream["state"], "error": {tc.upstream}, "error_description": {"private detail"},
			"error_uri": {"https://example.org/private"},
		}
		l.reject(t, failure, "")
		l.reject(t, failure, upstream.Get("state"))
		path, cookie, err := l.flow.Callback(t.Context(), failure, browser)
		if err != nil || cookie != "" || path != appRedirect+"?login_error="+tc.expected+"&state="+url.QueryEscape(tc.state) {
			t.Fatal("App error response lost the original state, set a cookie or exposed provider details")
		}
		l.reject(t, url.Values{"state": upstream["state"], "code": {l.code}}, browser)
	}
	if codes.saves != 0 || l.store.issues != 0 || l.store.pending || len(l.calls()) != 0 {
		t.Fatal("denial left a usable attempt, issued credentials or reached the provider")
	}
}

func TestAppCallbackRechecksStoredRequestBeforeGrantOrDenial(t *testing.T) {
	for name, edit := range map[string]func(*login){
		"removed address": func(l *login) { l.flow.AppRedirects = l.flow.AppRedirects[:1] },
		"disabled":        func(l *login) { l.flow.AppCodes = nil },
		"redirect":        func(l *login) { l.store.attempt.App.RedirectURI += "x" },
		"client":          func(l *login) { l.store.attempt.App.Client = "other" },
		"challenge":       func(l *login) { l.store.attempt.App.Challenge += "=" },
		"state":           func(l *login) { l.store.attempt.App.State = " " },
		"web path":        func(l *login) { l.store.attempt.ReturnTo = "/" },
		"no App":          func(l *login) { l.store.attempt.App = nil },
		"verifier":        func(l *login) { l.store.attempt.Verifier = "short" },
	} {
		t.Run(name, func(t *testing.T) {
			l := standard(t)
			for _, denied := range []bool{false, true} {
				codes := l.enableApp()
				q, browser := l.startApp(t)
				if denied {
					deny(q)
				}
				edit(l)
				l.reject(t, q, browser)
				if l.store.pending || codes.saves != 0 || l.store.issues != 0 || len(l.calls()) != 0 {
					t.Fatal("invalid stored request remained usable, issued credentials or reached the provider")
				}
			}
		})
	}
}

func TestAppCallbackRejectsParametersBeforeRedirect(t *testing.T) {
	l := standard(t)
	codes := l.enableApp()
	for _, key := range []string{"code", "redirect_uri", "state", "return_to", "error", "client"} {
		q, browser := l.startApp(t)
		q.Add(key, appRedirect)
		l.reject(t, q, browser)
	}
	if codes.saves != 0 || l.store.issues != 0 || len(l.calls()) != 0 {
		t.Fatal("invalid callback issued credentials or contacted provider")
	}
}

func TestAppIdentityFailureReturnsAuthorizationFailedWithoutDetails(t *testing.T) {
	for _, tc := range []struct {
		token, user reply
		calls       int
	}{
		{reply{503, "private token error"}, reply{200, goodUser}, 1},
		{reply{200, goodToken}, reply{200, `{"error":"private user error"}`}, 2},
	} {
		l := newLogin(t, tc.token, tc.user)
		codes := l.enableApp()
		q, browser := l.startApp(t)
		path, cookie, err := l.flow.Callback(t.Context(), q, browser)
		if err != nil || cookie != "" || path != appRedirect+"?login_error=authorization_failed&state="+url.QueryEscape(appState) {
			t.Fatal("identity failure exposed credentials, provider data or lost the App error redirect")
		}
		l.reject(t, q, browser)
		if codes.saves != 0 || l.store.issues != 0 || l.store.pending || len(l.calls()) != tc.calls {
			t.Fatal("failed identification created credentials or allowed replay")
		}
	}
}

func TestSaveAppCodeFailureDiscardsCodeAndKeepsDiagnosticCause(t *testing.T) {
	l := standard(t)
	codes := l.enableApp()
	codes.err = context.DeadlineExceeded
	q, browser := l.startApp(t)
	path, cookie, err := l.flow.Callback(t.Context(), q, browser)
	step, ok := errors.AsType[*diagnostic.StepError](err)
	if !ok || step.Module != "identity" || step.Step != "save app code" || !errors.Is(err, codes.err) {
		t.Fatal("missing App storage operation or original cause")
	}
	l.reject(t, q, browser)
	if path != "" || cookie != "" || codes.saves != 1 || l.store.issues != 0 || l.store.pending || len(l.calls()) != 2 {
		t.Fatal("failed App storage returned a credential, fell back to a web session or allowed replay")
	}
}
