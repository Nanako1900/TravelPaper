//go:build integration

package contract_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"maps"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

const appRedirect = "org.example.app:/login/callback"

func nativeSettings() *config.App {
	return &config.App{Redirects: []string{appRedirect}}
}

func nativeDevSite(t *testing.T) *site {
	t.Helper()
	return newSite(t, config.Config{AuthMode: "dev", PublicURL: "http://127.0.0.1:8080", SessionSecret: rand.Text() + rand.Text(), App: nativeSettings()})
}

type appLogin struct {
	verifier string
	params   url.Values
}

func nativeLogin() appLogin {
	verifier := core.RandomToken() + ".~-_"
	challenge := sha256.Sum256([]byte(verifier))
	return appLogin{verifier, url.Values{
		"client": {"ios"}, "redirect_uri": {appRedirect}, "state": {rand.Text() + "+~&=%?/#"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
	}}
}

func (s *nanakoSite) appCode(t *testing.T) (*nanakoAttempt, appLogin, string) {
	t.Helper()
	l := nativeLogin()
	a := s.beginQuery(t, "?"+l.params.Encode(), nil)
	if a.challenge == l.params.Get("code_challenge") || a.state == l.params.Get("state") {
		t.Fatal("browser flow reused native proof or state")
	}
	bad := s.rejected(t, a.codeQuery(), "tp_login="+rand.Text())
	result := s.call(t, browser{}, "loginCallback", a.codeQuery(), "", 302, "Cookie", a.cookie)
	assertCookie(t, result.cookie(t, "tp_login"), "/auth/callback", -1)
	target := result.header.Get("Location")
	u, err := url.Parse(target)
	if err != nil || !strings.HasPrefix(target, appRedirect+"?") {
		t.Fatal("callback left the registered destination")
	}
	code := u.Query().Get("code")
	want := url.Values{"code": {code}, "state": {l.params.Get("state")}}
	if code == "" || code == a.code || target != appRedirect+"?"+want.Encode() ||
		len(result.header.Values("Set-Cookie")) != 1 || result.header.Get("Referrer-Policy") != "no-referrer" ||
		result.header.Get("Cache-Control") != "no-store" {
		t.Fatal("callback lost state, leaked a credential, or created a web session")
	}
	reused := s.rejected(t, a.codeQuery(), a.cookie)
	a.checkCalls(t, 1, 1)
	s.checkPrivate(t, a, fmt.Sprint(bad, reused, result), l.verifier)
	var n int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT count(*) FROM tp_sessions").Scan(&n))
	if n != 0 {
		t.Fatal("native authorization persisted a browser session")
	}
	return a, l, code
}

func (l appLogin) exchange(code string) object {
	return object{"code": code, "client": "ios", "code_verifier": l.verifier, "device_name": "示例之旅 📷"}
}

func appToken(t *testing.T, r reply) string {
	t.Helper()
	if len(r.body) != 1 || r.header.Get("Location") != "" || r.header.Get("Set-Cookie") != "" ||
		r.header.Get("Cache-Control") != "no-store" {
		t.Fatal("token must be returned once in a non-cacheable JSON body")
	}
	return textField(t, r.body, "token")
}

func (s *site) nativeDev(t *testing.T, name, device string) string {
	t.Helper()
	input := object{"name": name, "client": "ios", "device_name": device}
	return appToken(t, s.call(t, browser{}, "devLogin", "", ledgerInput(t, input), 200))
}

func (s *site) native(t *testing.T, token, op, ids, body string, status int, more ...string) reply {
	t.Helper()
	r := s.call(t, browser{}, op, ids, body, status, append([]string{"Authorization", "Bearer " + token}, more...)...)
	if len(r.header.Values("Set-Cookie")) != 0 || strings.Contains(fmt.Sprint(r), token) || strings.Contains(s.logs.String(), token) {
		t.Fatal("App token leaked or a browser cookie was set")
	}
	return r
}

func TestNativeNanakoToPersonalSessionAndLogout(t *testing.T) {
	s := nanakoWithApp(t, nativeSettings())
	a, l, code := s.appCode(t)
	token := appToken(t, s.call(t, browser{}, "exchangeAppSession", "", ledgerInput(t, l.exchange(code)), 200))
	me := s.native(t, token, "getMe", "", "", 200)
	wantFields(t, me.body, object{"display_name": "阿树", "csrf_token": "app"})
	for range 2 {
		s.native(t, token, "logout", "", "", 204, "Idempotency-Key", "sample-native-logout")
		wantProblem(t, s.native(t, token, "getMe", "", "", 401), "unauthenticated", nil)
	}
	unauthorized := s.native(t, token, "logout", "", "", 401)
	wantProblem(t, unauthorized, "unauthenticated", nil)
	s.checkPrivate(t, a, fmt.Sprint(me, unauthorized), l.verifier, code, token, l.params.Get("state"), url.QueryEscape(l.params.Get("state")))
}

func TestNativeNanakoDenialAndFailurePreserveAppStateOnly(t *testing.T) {
	s := nanakoWithApp(t, nativeSettings())
	for _, tc := range []struct{ provider, want string }{
		{"access_denied", "access_denied"}, {"server_error", "server_error"},
		{"temporarily_unavailable", "temporarily_unavailable"}, {"unrecognized", "authorization_failed"},
		{"", "authorization_failed"},
	} {
		l := nativeLogin()
		a := s.beginQuery(t, "?"+l.params.Encode(), func(token, _ object) { token["scope"] = "invalid" })
		detail := rand.Text()
		query := "?" + url.Values{"state": {a.state}, "error": {tc.provider}, "error_description": {detail}}.Encode()
		if tc.provider == "" {
			query = a.codeQuery()
		}
		want := appRedirect + "?" + url.Values{"state": {l.params.Get("state")}, "login_error": {tc.want}}.Encode()
		r := s.redirected(t, a, query, want, 1)
		s.rejected(t, query, a.cookie)
		s.checkPrivate(t, a, fmt.Sprint(r), detail, l.verifier)
		if tc.provider == "" {
			a.checkCalls(t, 1, 0)
		} else {
			a.checkCalls(t, 0, 0)
		}
		s.checkLoggedOut(t)
	}
	var n int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM tp_app_codes)+(SELECT count(*) FROM tp_app_sessions)").Scan(&n))
	if n != 0 {
		t.Fatal("denied sign-in issued a grant or a session")
	}
}

func TestNativeLoginInvalidOrUnconfiguredNeverStartsBrowserLogin(t *testing.T) {
	s := nanakoWithApp(t, nativeSettings())
	reject := func(site *nanakoSite, q url.Values, field string) {
		t.Helper()
		r := site.call(t, browser{}, "login", "?"+q.Encode(), "", 400)
		wantInvalid(t, r, field)
		if r.header.Get("Location") != "" || len(r.header.Values("Set-Cookie")) != 0 {
			t.Fatal("invalid App login redirected or set a cookie")
		}
	}
	base := nativeLogin().params
	for name := range base {
		q := maps.Clone(base)
		q.Del(name)
		reject(s, q, name)
		q = maps.Clone(base)
		q.Add(name, base.Get(name))
		reject(s, q, name)
	}
	for _, tc := range []struct{ name, value string }{
		{"code_challenge_method", "plain"}, {"client", "other"}, {"code_challenge", "invalid"},
		{"redirect_uri", appRedirect + "a"}, {"redirect_uri", "https://example.org/login/callback"},
		{"redirect_uri", "org.example.other:/login/callback"}, {"redirect_uri", "org.example.app://login/callback"},
		{"state", ""}, {"state", strings.Repeat("s", 513)}, {"return_to", "/"},
	} {
		q := maps.Clone(base)
		q.Set(tc.name, tc.value)
		reject(s, q, tc.name)
	}
	s.checkLoggedOut(t)
	disabled := newNanakoSite(t)
	reject(disabled, base, "redirect_uri")
	disabled.checkLoggedOut(t)
	disabled.begin(t, nil)
	disabled.call(t, browser{}, "exchangeAppSession", "", "{}", 404)
}

func TestNativeExchangeUniformRejectionAndProvenReplayRevokes(t *testing.T) {
	s := nanakoWithApp(t, nativeSettings())
	a, l, code := s.appCode(t)
	base := l.exchange(code)
	failure := func(input object) {
		t.Helper()
		r := s.call(t, browser{}, "exchangeAppSession", "", ledgerInput(t, input), 401)
		wantProblem(t, r, "unauthenticated", nil)
		if r.header.Get("Location") != "" || r.header.Get("Set-Cookie") != "" {
			t.Fatal("failed exchange redirected or issued cookie")
		}
		s.checkPrivate(t, a, fmt.Sprint(r), code, l.verifier)
	}
	for _, name := range []string{"code", "code_verifier", "client"} {
		in := maps.Clone(base)
		delete(in, name)
		failure(in)
		in[name] = core.RandomToken()
		failure(in)
	}
	in := maps.Clone(base)
	in["code_verifier"] = strings.Repeat("x", 42)
	failure(in)
	token := appToken(t, s.call(t, browser{}, "exchangeAppSession", "", ledgerInput(t, base), 200))
	in["code_verifier"] = core.RandomToken()
	failure(in)
	s.native(t, token, "getMe", "", "", 200)
	failure(base)
	wantProblem(t, s.native(t, token, "getMe", "", "", 401), "unauthenticated", nil)
	_, next, expired := s.appCode(t)
	_, err := s.pool.Exec(t.Context(), "UPDATE tp_app_codes SET expires_at=now()-interval '1 second'")
	testdb.Require(t, err)
	failure(next.exchange(expired))
}

func TestNativeExchangeRejectsUnexpectedInputsBeforeConsumingCode(t *testing.T) {
	s := nanakoWithApp(t, nativeSettings())
	_, l, code := s.appCode(t)
	base := l.exchange(code)
	for _, v := range []any{"", " \u3000", "a\nb", "a\u202eb", "a\u2028b", "a\u2029b", strings.Repeat("旅", 65), nil, 42} {
		in := maps.Clone(base)
		in["device_name"] = v
		wantInvalid(t, s.call(t, browser{}, "exchangeAppSession", "", ledgerInput(t, in), 400), "device_name")
	}
	bad := maps.Clone(base)
	bad["redirect_uri"] = appRedirect
	wantInvalid(t, s.call(t, browser{}, "exchangeAppSession", "", ledgerInput(t, bad), 400), "body")
	for _, name := range []string{"X-Change-Set", "Idempotency-Key", "If-Match"} {
		wantInvalid(t, s.call(t, browser{}, "exchangeAppSession", "", ledgerInput(t, base), 400, name, "sample"), name)
	}
	body := ledgerInput(t, base)
	for _, headers := range [][]string{{"Authorization", "Bearer " + core.RandomToken()}, {"Cookie", "tp_session=" + core.RandomToken()}} {
		wantInvalid(t, s.call(t, browser{}, "exchangeAppSession", "", body, 400, headers...), "request")
	}
	r := s.request(t, browser{}, "exchangeAppSession", "", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, r)
	wantInvalid(t, s.check(t, "exchangeAppSession", rec, 400), "Content-Type")
	base["device_name"] = strings.Repeat("旅", 64)
	appToken(t, s.call(t, browser{}, "exchangeAppSession", "", ledgerInput(t, base), 200))
}
