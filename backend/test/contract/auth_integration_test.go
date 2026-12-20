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

func TestNanakoHTTPFlowBindsBrowserAndKeepsOnlyProfile(t *testing.T) {
	client, secret, access, refresh, code := rand.Text(), rand.Text()+"=", rand.Text(), rand.Text(), rand.Text()+"+="
	public := "https://example.org"
	var exchanges, profiles atomic.Int32
	var challenge atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/oauth/token":
			exchanges.Add(1)
			if err := r.ParseForm(); err != nil {
				t.Error("invalid exchange")
				w.WriteHeader(400)
				return
			}
			proof := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
			if r.Method != "POST" || r.PostForm.Get("client_secret") != secret || r.PostForm.Get("client_id") != client || r.PostForm.Get("code") != code ||
				r.PostForm.Get("redirect_uri") != public+"/auth/callback" || base64.RawURLEncoding.EncodeToString(proof[:]) != challenge.Load() {
				t.Error("exchange mismatch")
				w.WriteHeader(400)
				return
			}
			_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","scope":"profile","refresh_token":%q}`, access, refresh)
		case "/oauth/userinfo":
			profiles.Add(1)
			if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer "+access {
				t.Error("invalid profile request")
				w.WriteHeader(400)
				return
			}
			_, _ = fmt.Fprint(w, `{"sub":9007199254740993,"name":"阿树","picture":""}`)
		default:
			t.Error("unexpected upstream route")
			w.WriteHeader(404)
		}
	}))
	defer upstream.Close()
	s := newSite(t, config.Config{AuthMode: "nanako", PublicURL: public, NanakoBaseURL: upstream.URL, NanakoClientID: client, NanakoClientSecret: secret, SessionSecret: rand.Text() + rand.Text()})
	s.call(t, browser{}, "devLogin", "", `{"name":"阿树"}`, 404)
	wantProblem(t, s.call(t, browser{}, "login", "", "", 403, "Authorization", "Bearer "+rand.Text()), "human_only", nil)
	begin := func() (string, string) {
		t.Helper()
		init := s.call(t, browser{}, "login", "?return_to=%2Fjoin%2Fsample%2Fclaim", "", 302)
		u, err := url.Parse(init.header.Get("Location"))
		if err != nil || u.Scheme+"://"+u.Host+u.Path != upstream.URL+"/oauth/authorize" || u.Query().Get("scope") != "profile" || u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("redirect_uri") != public+"/auth/callback" {
			t.Fatal("authorization request mismatch")
		}
		b := init.cookie(t, "tp_login")
		assertCookie(t, b, "/auth/callback", 600)
		challenge.Store(u.Query().Get("code_challenge"))
		return u.Query().Get("state"), "tp_login=" + b.Value
	}
	state, b := begin()
	var storedPath, storedVerifier string
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT return_to,verifier FROM tp_login_states").Scan(&storedPath, &storedVerifier))
	if storedPath == "" || strings.Contains(storedPath, "sample") || storedVerifier == "" {
		t.Fatal("unprotected or missing login state")
	}
	query := "?" + url.Values{"state": {state}, "code": {code}}.Encode()
	wantProblem(t, s.call(t, browser{}, "loginCallback", query, "", 403, "Cookie", b, "Authorization", "Bearer "+rand.Text()), "human_only", nil)
	s.call(t, browser{}, "loginCallback", query, "", 401, "Cookie", "tp_login="+rand.Text())
	result := s.call(t, browser{}, "loginCallback", query, "", 302, "Cookie", b)
	assertCookie(t, result.cookie(t, "tp_login"), "/auth/callback", -1)
	token := result.cookie(t, session.Cookie)
	assertCookie(t, token, "/", 30*24*3600)
	if result.header.Get("Location") != "/join/sample/claim" || result.header.Get("Referrer-Policy") != "no-referrer" || result.header.Get("Cache-Control") != "no-store" {
		t.Fatal("unsafe redirect")
	}
	me := s.call(t, browser{token: token.Value}, "getMe", "", "", 200)
	if me.body["display_name"] != "阿树" || me.body["avatar_url"] != nil {
		t.Fatal("unexpected profile")
	}
	s.call(t, browser{}, "loginCallback", query, "", 401, "Cookie", b)
	denied, second := begin()
	result = s.call(t, browser{}, "loginCallback", "?state="+denied+"&error=access_denied", "", 302, "Cookie", second)
	if result.header.Get("Location") != "/" || len(result.header.Values("Set-Cookie")) != 1 || exchanges.Load() != 1 || profiles.Load() != 1 {
		t.Fatal("denial or replay reached provider")
	}
	assertCookie(t, result.cookie(t, "tp_login"), "/auth/callback", -1)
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
	for _, sensitive := range []string{secret, client, access, refresh, code, token.Value, state, denied, strings.TrimPrefix(b, "tp_login=")} {
		if sensitive == "" || strings.Contains(s.logs.String(), sensitive) || strings.Contains(stored, sensitive) {
			t.Fatal("credential persisted or logged")
		}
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
