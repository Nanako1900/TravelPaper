//go:build integration

package contract_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func assertCookie(t *testing.T, c *http.Cookie, path string, maxAge int) {
	t.Helper()
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != path || c.MaxAge != maxAge || c.Domain != "" || (c.Value == "") != (maxAge == -1) {
		t.Fatalf("invalid attributes for cookie %s", c.Name)
	}
}

func TestDevSessionContractLifetimeAndLogout(t *testing.T) {
	s := devSite(t)
	empty := browser{}
	s.call(t, empty, "login", "", "", 404)
	s.call(t, empty, "loginCallback", "", "", 404)
	s.call(t, empty, "getMe", "", "", 401)
	s.call(t, empty, "logout", "", "", 401)
	s.call(t, empty, "devLogin", "", `{"name":""}`, 400)
	const body = `{"name":"小禾"}`
	const key = "Idempotency-Key"
	start := s.call(t, empty, "devLogin", "", body, 204, key, "sample-login")
	cookie := start.cookie(t, session.Cookie)
	assertCookie(t, cookie, "/", 30*24*60*60)
	c := browser{token: cookie.Value}
	me := s.call(t, c, "getMe", "", "", 200)
	if me.body["display_name"] != "小禾" || me.body["avatar_url"] != nil {
		t.Fatal("unexpected me")
	}
	renewed := me.cookie(t, session.Cookie)
	assertCookie(t, renewed, "/", 30*24*60*60)
	if renewed.Value != cookie.Value {
		t.Fatal("renewal changed the session")
	}
	c.csrf, _ = me.body["csrf_token"].(string)
	retry := s.call(t, c, "devLogin", "", body, 204, key, "sample-login")
	if retry.cookie(t, session.Cookie).Value != cookie.Value {
		t.Fatal("login retry replaced session")
	}
	s.call(t, empty, "devLogin", "", body, 401, key, "sample-login")
	s.call(t, c, "devLogin", "", `{"name":"阿树"}`, 422, key, "sample-login")
	s.call(t, browser{token: c.token}, "logout", "", "", 403)
	s.call(t, c, "logout", "", "", 403, "X-TP-CSRF", c.csrf)
	for range 2 {
		result := s.call(t, c, "logout", "", "", 204, key, "sample-logout")
		assertCookie(t, result.cookie(t, session.Cookie), "/", -1)
		s.call(t, c, "getMe", "", "", 401)
	}
	s.call(t, c, "logout", "", "", 401)
	s.call(t, browser{token: c.token}, "logout", "", "", 403, key, "sample-logout")
	s.call(t, c, "devLogin", "", body, 401, key, "sample-login")
	if strings.Contains(s.logs.String(), cookie.Value) || strings.Contains(s.logs.String(), c.csrf) || strings.Contains(s.logs.String(), "小禾") {
		t.Fatal("private login data in logs")
	}
}

type nanakoSite struct {
	*site
	cfg config.Config
	// Tests run one login at a time. Publish its complete responses to the
	// loopback server before sending the browser callback.
	current atomic.Pointer[nanakoAttempt]
}

type nanakoAttempt struct {
	state, cookie, challenge, code, access, refresh string
	token, user                                     object
	exchanges, profiles                             atomic.Int32
}

func newNanakoSite(t *testing.T) *nanakoSite {
	t.Helper()
	return nanakoWithApp(t, nil)
}

func nanakoWithApp(t *testing.T, app *config.App) *nanakoSite {
	t.Helper()
	s := &nanakoSite{cfg: config.Config{
		App:      app,
		AuthMode: "nanako", PublicURL: "https://example.org", NanakoClientID: rand.Text(),
		NanakoClientSecret: rand.Text() + "=", SessionSecret: rand.Text() + rand.Text(),
	}}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := s.current.Load()
		if a == nil {
			t.Error("unexpected provider request before authorization")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.RequestURI {
		case "/oauth/token":
			a.exchanges.Add(1)
			if err := r.ParseForm(); err != nil {
				t.Error("invalid exchange")
				w.WriteHeader(400)
				return
			}
			proof := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
			if r.Method != "POST" || r.PostForm.Get("client_secret") != s.cfg.NanakoClientSecret ||
				r.PostForm.Get("client_id") != s.cfg.NanakoClientID || r.PostForm.Get("code") != a.code ||
				r.PostForm.Get("redirect_uri") != s.cfg.PublicURL+"/auth/callback" ||
				base64.RawURLEncoding.EncodeToString(proof[:]) != a.challenge {
				t.Error("exchange mismatch")
				w.WriteHeader(400)
				return
			}
			_ = json.NewEncoder(w).Encode(a.token)
		case "/oauth/userinfo":
			a.profiles.Add(1)
			if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer "+a.access {
				t.Error("invalid profile request")
				w.WriteHeader(400)
				return
			}
			_ = json.NewEncoder(w).Encode(a.user)
		default:
			t.Error("unexpected upstream route")
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(upstream.Close)
	s.cfg.NanakoBaseURL = upstream.URL
	s.site = newSite(t, s.cfg)
	return s
}

func (s *nanakoSite) begin(t *testing.T, edit func(token, user object)) *nanakoAttempt {
	t.Helper()
	return s.beginQuery(t, "?return_to=%2Fjoin%2Fsample%2Fclaim", edit)
}

func (s *nanakoSite) beginQuery(t *testing.T, query string, edit func(token, user object)) *nanakoAttempt {
	t.Helper()
	init := s.call(t, browser{}, "login", query, "", 302)
	if len(init.header.Values("Set-Cookie")) != 1 {
		t.Fatal("only a browser binding may be set before sign-in")
	}
	u, err := url.Parse(init.header.Get("Location"))
	if err != nil || u.Scheme+"://"+u.Host+u.Path != s.cfg.NanakoBaseURL+"/oauth/authorize" ||
		u.Query().Get("scope") != "profile" || u.Query().Get("code_challenge_method") != "S256" ||
		u.Query().Get("redirect_uri") != s.cfg.PublicURL+"/auth/callback" || u.Query().Get("state") == "" {
		t.Fatal("authorization request mismatch")
	}
	b := init.cookie(t, "tp_login")
	assertCookie(t, b, "/auth/callback", 600)
	a := &nanakoAttempt{
		state: u.Query().Get("state"), cookie: "tp_login=" + b.Value, challenge: u.Query().Get("code_challenge"),
		code: rand.Text() + "+=", access: rand.Text(), refresh: rand.Text(),
		user: object{"sub": json.Number("9007199254740993"), "name": "阿树"},
	}
	a.token = object{"access_token": a.access, "token_type": "Bearer", "scope": "profile", "refresh_token": a.refresh}
	if edit != nil {
		edit(a.token, a.user)
	}
	s.current.Store(a)
	return a
}

func (a *nanakoAttempt) codeQuery() string {
	return "?" + url.Values{"state": {a.state}, "code": {a.code}}.Encode()
}

func (a *nanakoAttempt) checkCalls(t *testing.T, exchanges, profiles int32) {
	t.Helper()
	if a.exchanges.Load() != exchanges || a.profiles.Load() != profiles {
		t.Fatalf("provider exchanges/profile reads %d/%d, want %d/%d", a.exchanges.Load(), a.profiles.Load(), exchanges, profiles)
	}
}

func (s *nanakoSite) checkPrivate(t *testing.T, a *nanakoAttempt, output string, extra ...string) {
	t.Helper()
	output += s.logs.String()
	private := []string{s.cfg.NanakoClientSecret, url.QueryEscape(s.cfg.NanakoClientSecret), s.cfg.NanakoClientID, s.cfg.SessionSecret, a.access, a.refresh,
		a.code, url.QueryEscape(a.code), a.state, strings.TrimPrefix(a.cookie, "tp_login=")}
	for _, value := range append(private, extra...) {
		if value == "" || strings.Contains(output, value) {
			t.Fatal("login data escaped into response, logs or persistent storage")
		}
	}
}

func (s *nanakoSite) rejected(t *testing.T, query, cookie string) reply {
	t.Helper()
	r := s.call(t, browser{}, "loginCallback", query, "", 401, "Cookie", cookie)
	wantProblem(t, r, "unauthenticated", nil)
	if len(r.header.Values("Location")) != 0 || len(r.header.Values("Set-Cookie")) != 0 {
		t.Fatal("unauthenticated callback redirected or changed cookies")
	}
	return r
}

func (s *nanakoSite) redirected(t *testing.T, a *nanakoAttempt, query, path string, cookies int) reply {
	t.Helper()
	r := s.call(t, browser{}, "loginCallback", query, "", 302, "Cookie", a.cookie)
	assertCookie(t, r.cookie(t, "tp_login"), "/auth/callback", -1)
	if len(r.header.Values("Set-Cookie")) != cookies || !reflect.DeepEqual(r.header.Values("Location"), []string{path}) ||
		r.header.Get("Referrer-Policy") != "no-referrer" || r.header.Get("Cache-Control") != "no-store" {
		t.Fatal("unexpected cookies, redirect or privacy headers")
	}
	return r
}

func (s *nanakoSite) finish(t *testing.T, a *nanakoAttempt, name string) (id, token string) {
	t.Helper()
	result := s.redirected(t, a, a.codeQuery(), "/join/sample/claim", 2)
	cookie := result.cookie(t, session.Cookie)
	assertCookie(t, cookie, "/", 30*24*3600)
	me := s.call(t, browser{token: cookie.Value}, "getMe", "", "", 200)
	id, _ = me.body["id"].(string)
	csrf, _ := me.body["csrf_token"].(string)
	if id == "" || csrf == "" || me.body["display_name"] != name || me.body["avatar_url"] != nil {
		t.Fatal("unexpected local account profile")
	}
	replay := s.rejected(t, a.codeQuery(), a.cookie)
	a.checkCalls(t, 1, 1)
	s.checkPrivate(t, a, fmt.Sprint(result, me, replay), fmt.Sprint(a.user["sub"]))
	s.checkPrivate(t, a, "", cookie.Value, csrf)
	t.Logf("fake Nanako callback 302 %s, GET /api/v1/me 200 display_name=%s, code replay 401", result.header.Get("Location"), me.body["display_name"])
	return id, cookie.Value
}

func TestNanakoHTTPFlowBindsBrowserAndKeepsOnlyProfile(t *testing.T) {
	s := newNanakoSite(t)
	s.call(t, browser{}, "devLogin", "", `{"name":"阿树"}`, 404)
	wantProblem(t, s.call(t, browser{}, "login", "", "", 403, "Authorization", "Bearer "+rand.Text()), "human_only", nil)
	a := s.begin(t, func(_, user object) { user["picture"] = "" })
	var storedPath, storedVerifier string
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT return_to,verifier FROM tp_login_states").Scan(&storedPath, &storedVerifier))
	if storedPath == "" || strings.Contains(storedPath, "sample") || storedVerifier == "" {
		t.Fatal("unprotected or missing login state")
	}
	query := a.codeQuery()
	wantProblem(t, s.call(t, browser{}, "loginCallback", query, "", 403, "Cookie", a.cookie, "Authorization", "Bearer "+rand.Text()), "human_only", nil)
	s.rejected(t, query, "tp_login="+rand.Text())
	_, token := s.finish(t, a, "阿树")
	denied := s.begin(t, nil)
	s.redirected(t, denied, "?state="+denied.state+"&error=access_denied", "/", 1)
	denied.checkCalls(t, 0, 0)
	var subject, stored string
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT u.subject, to_jsonb(u)::text || to_jsonb(s)::text
 FROM tp_users u JOIN tp_sessions s ON u.id=s.user_id WHERE u.provider='nanako'`).Scan(&subject, &stored))
	if subject != "9007199254740993" {
		t.Fatal("lost subject precision")
	}
	var pending int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT count(*) FROM tp_login_states").Scan(&pending))
	if pending != 0 {
		t.Fatal("unused or reusable states")
	}
	s.checkPrivate(t, a, stored, token, denied.state)
}

func TestNanakoHTTPOptionalNameScopeAndBearerCase(t *testing.T) {
	s := newNanakoSite(t)
	first, second := rand.Text(), rand.Text()
	accounts := map[string]string{}
	for _, tc := range []struct {
		name, subject, display string
		edit                   func(token, user object)
	}{
		{"missing name", first, "同行人", func(_, user object) { delete(user, "name") }},
		{"empty name", second, "同行人", func(_, user object) { user["name"] = "" }},
		{"blank name", first, "同行人", func(_, user object) { user["name"] = " \u3000 " }},
		{"null name", second, "同行人", func(_, user object) { user["name"] = nil }},
		{"missing scope", first, "阿树", func(token, _ object) { delete(token, "scope") }},
		{"multiple scopes", second, "阿树", func(token, _ object) { token["scope"] = "openid profile email" }},
		{"mixed case bearer", first, "阿树", func(token, _ object) { token["token_type"] = "bEaReR" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := s.begin(t, func(token, user object) {
				user["sub"] = tc.subject
				tc.edit(token, user)
			})
			id, _ := s.finish(t, a, tc.display)
			var subject string
			testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT subject FROM tp_users WHERE provider='nanako' AND id=$1", id).Scan(&subject))
			if subject != tc.subject {
				t.Fatal("local account did not retain the Nanako subject")
			}
			for sub, known := range accounts {
				if (sub == tc.subject) != (known == id) {
					t.Fatal("changing or sharing a display name changed the subject-to-account mapping")
				}
			}
			accounts[tc.subject] = id
		})
	}
}

func TestNanakoHTTPKeepsSavedNameOnlyWhenNameIsMissing(t *testing.T) {
	s := newNanakoSite(t)
	for _, tc := range []struct {
		label, want string
		edit        func(_, user object)
	}{
		{"omitted", "阿树", func(_, user object) { delete(user, "name") }},
		{"null", "阿树", func(_, user object) { user["name"] = nil }},
		{"empty", "阿树", func(_, user object) { user["name"] = "" }},
		{"whitespace", "阿树", func(_, user object) { user["name"] = " \u3000 " }},
		{"explicit fallback text", "同行人", func(_, user object) { user["name"] = "同行人" }},
		{"updated", "小禾❤️", func(_, user object) { user["name"] = "小禾❤️" }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			id, _ := s.finish(t, s.begin(t, nil), "阿树")
			if got, _ := s.finish(t, s.begin(t, tc.edit), tc.want); got != id {
				t.Fatal("returning subject created another account")
			}
		})
	}
}

func TestNanakoHTTPEmojiDisplayNameSurvivesAutomaticJoin(t *testing.T) {
	s := newNanakoSite(t)
	login := func(name string) browser {
		t.Helper()
		a := s.begin(t, func(_, user object) { user["name"], user["sub"] = name, rand.Text() })
		_, token := s.finish(t, a, name)
		c := browser{token: token}
		c.csrf = textField(t, s.call(t, c, "getMe", "", "", 200).body, "csrf_token")
		return c
	}
	owner, peer := login("小禾❤️"), login("团团👩‍🚀")
	id := textField(t, s.call(t, owner, "createBook", "", exampleBook, 201).body, "id")
	invite := s.call(t, owner, "setInvite", id, `{"enabled":true}`, 200)
	token, ok := strings.CutPrefix(textField(t, invite.body, "url"), s.cfg.PublicURL+"/join/")
	if !ok || token == "" {
		t.Fatal("invalid invitation URL")
	}
	join := s.call(t, peer, "acceptInvite", token, "{}", 201)
	members := rowsOf(t, s.call(t, owner, "listMembers", id, "", 200).body, "items", 2)
	wantFields(t, members[0], object{"claimed": true, "name": "小禾❤️"})
	wantFields(t, members[1], object{"id": join.body["member_id"], "claimed": true, "name": "团团👩‍🚀"})
}

func (s *nanakoSite) checkLoggedOut(t *testing.T) {
	t.Helper()
	wantProblem(t, s.call(t, browser{}, "getMe", "", "", 401), "unauthenticated", nil)
	var pending, accounts, sessions int
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT
 (SELECT count(*) FROM tp_login_states), (SELECT count(*) FROM tp_users), (SELECT count(*) FROM tp_sessions)`).Scan(&pending, &accounts, &sessions))
	if pending != 0 || accounts != 0 || sessions != 0 {
		t.Fatal("failed callback left a pending attempt, local account or session")
	}
}

func TestNanakoHTTPInvalidGrantCannotBeReplayed(t *testing.T) {
	s := newNanakoSite(t)
	for _, tc := range []struct {
		name     string
		edit     func(token, user object)
		profiles int32
	}{
		{"scope substring", func(token, _ object) { token["scope"] = "openid profile_read" }, 0},
		{"scope tab", func(token, _ object) { token["scope"] = "openid\tprofile" }, 0},
		{"empty scope", func(token, _ object) { token["scope"] = "" }, 0},
		{"null scope", func(token, _ object) { token["scope"] = nil }, 0},
		{"wrong token type", func(token, _ object) { token["token_type"] = "Basic" }, 0},
		{"missing subject", func(_, user object) { delete(user, "sub") }, 1},
		{"invalid name type", func(_, user object) { user["name"] = false }, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := s.begin(t, tc.edit)
			for range 2 {
				r := s.rejected(t, a.codeQuery(), a.cookie)
				s.checkPrivate(t, a, fmt.Sprint(r))
			}
			s.checkLoggedOut(t)
			a.checkCalls(t, 1, tc.profiles)
		})
	}
}

func TestNanakoHTTPAuthorizationErrorsRedirectOnce(t *testing.T) {
	s := newNanakoSite(t)
	for _, tc := range []struct{ name, code, path string }{
		{"denied", "access_denied", "/"},
		{"server", "server_error", "/?login_error=server_error"},
		{"temporary", "temporarily_unavailable", "/?login_error=temporarily_unavailable"},
		{"unknown", "login_required", "/?login_error=authorization_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := s.begin(t, nil)
			detail, uri := rand.Text(), rand.Text()
			query := "?" + url.Values{
				"state": {a.state}, "error": {tc.code},
				"error_description": {"<script>" + detail + "</script>&return_to=//example.org/"},
				"error_uri":         {"https://example.org/" + uri},
			}.Encode()
			wrong := s.rejected(t, strings.Replace(query, a.state, rand.Text(), 1), a.cookie)
			mismatch := s.rejected(t, query, "tp_login="+rand.Text())
			s.rejected(t, "?error="+tc.code, a.cookie)
			s.rejected(t, query+"&state="+a.state, a.cookie)
			s.rejected(t, query, "")
			s.rejected(t, query, a.cookie+"; "+a.cookie)
			result := s.redirected(t, a, query, tc.path, 1)
			replay := s.rejected(t, query, a.cookie)
			reuse := s.rejected(t, a.codeQuery(), a.cookie)
			s.checkLoggedOut(t)
			a.checkCalls(t, 0, 0)
			s.checkPrivate(t, a, fmt.Sprint(wrong, mismatch, result, replay, reuse), detail, uri)
			t.Logf("fake Nanako error=%s, callback 302 %s, GET /api/v1/me 401, token and userinfo calls 0, replay 401", tc.code, result.header.Get("Location"))
		})
	}
}

func TestNanakoHTTPMalformedAuthorizationErrorsStayUnauthorized(t *testing.T) {
	s := newNanakoSite(t)
	for _, tc := range []struct{ name, suffix string }{
		{"grant and error", "&code=" + rand.Text()},
		{"duplicate error", "&error=access_denied"},
		{"invalid description", "&error_description=bad%0d%0aLocation%3A%20%2F"},
		{"invalid uri", "&error_uri=%2Ferrors"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := s.begin(t, nil)
			query := "?state=" + a.state + "&error=server_error" + tc.suffix
			result := s.rejected(t, query, a.cookie)
			reuse := s.rejected(t, a.codeQuery(), a.cookie)
			s.checkLoggedOut(t)
			a.checkCalls(t, 0, 0)
			s.checkPrivate(t, a, fmt.Sprint(result, reuse))
		})
	}
}

func TestInvalidReturnPathHasRoutingErrorAndNoRedirect(t *testing.T) {
	s := newSite(t, config.Config{AuthMode: "nanako", PublicURL: "https://example.org", NanakoBaseURL: "https://example.org", NanakoClientID: rand.Text(), NanakoClientSecret: rand.Text(), SessionSecret: rand.Text() + rand.Text()})
	for _, query := range []string{"?return_to=", "?return_to=%2F&return_to=%2F", "?return_to=%2F%252Fexample.org"} {
		r := s.request(t, browser{}, "login", query, "")
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, r)
		if w.Code != 400 || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "" {
			t.Fatal("invalid return path accepted")
		}
		s.queryError(t, w, "return_to")
	}
}

func (s *site) queryError(t *testing.T, w *httptest.ResponseRecorder, field string) {
	t.Helper()
	if w.Code != 400 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatal("missing query error")
	}
	_, ref := s.d.resolve(t, obj(t, obj(t, s.d.root["x-routing-errors"])["400"]), "")
	var body object
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	s.d.check(t, ref+"/content/application~1json/schema", body)
	details := obj(t, obj(t, body["error"])["details"])
	if !reflect.DeepEqual(details["fields"], []any{field}) {
		t.Fatalf("want invalid %s", field)
	}
}

func TestBookPagesRequireVisibleCursors(t *testing.T) {
	s := devSite(t)
	user := s.login(t, "阿树")
	first := s.call(t, user, "createBook", "", exampleBook, 201)
	second := s.call(t, user, "createBook", "", exampleBook, 201)
	list := s.call(t, user, "listBooks", "?limit=1", "", 200)
	if list.body["next_cursor"] != second.body["id"] {
		t.Fatal("wrong first page")
	}
	cursor, _ := list.body["next_cursor"].(string)
	tail := s.call(t, user, "listBooks", "?limit=1&cursor="+cursor, "", 200)
	rows, ok := tail.body["items"].([]any)
	if !ok || len(rows) != 1 || obj(t, rows[0])["id"] != first.body["id"] || tail.body["next_cursor"] != nil {
		t.Fatal("wrong last page")
	}
	for _, q := range []string{"cursor=" + rand.Text(), "limit=0", "limit=101", "limit=4&limit=1"} {
		r := s.request(t, user, "listBooks", "?"+q, "")
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, r)
		field, _, _ := strings.Cut(q, "=")
		s.queryError(t, w, field)
	}
}
