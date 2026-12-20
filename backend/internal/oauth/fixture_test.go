package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const (
	issuer   = "https://travel.example"
	resource = issuer + "/mcp"
	callback = "https://client.example/return?from=%2F"
)

// A single-grant store checks the inputs of the HTTP adapter. The real
// transactional store and expiry rules are tested in the session package.
type grantStore struct {
	Store
	client Client
	grant  Grant
	code   [32]byte
	pair   Pair
	saves  int
	fail   error
}

func (s *grantStore) RegisterClient(_ context.Context, c Client) error {
	if s.fail == nil {
		s.client = c
	}
	return s.fail
}

func (s *grantStore) FindClient(_ context.Context, id string) (Client, error) {
	if id != s.client.ID {
		return Client{}, &core.Error{Code: core.NotFound}
	}
	return s.client, s.fail
}

func (s *grantStore) SaveCode(_ context.Context, hash [32]byte, g Grant) error {
	if s.fail == nil {
		s.grant, s.code = g, hash
		s.saves++
	}
	return s.fail
}

func (s *grantStore) Exchange(_ context.Context, c Code, pair Pair) (string, error) {
	if s.code == [32]byte{} || c.Hash != s.code || c.ClientID != s.grant.ClientID ||
		c.Challenge != s.grant.Challenge || c.RedirectURI != "" && c.RedirectURI != s.grant.RedirectURI {
		return "", &core.Error{Code: core.Unauthenticated}
	}
	if s.fail != nil {
		return "", s.fail
	}
	s.code = [32]byte{}
	s.pair = pair
	if s.grant.Scope == "mcp" {
		s.pair.Refresh = [32]byte{}
	}
	return s.grant.Scope, s.fail
}

func (s *grantStore) Rotate(_ context.Context, id string, hash [32]byte, pair Pair) (string, error) {
	if id != s.grant.ClientID || hash != s.pair.Refresh || hash == [32]byte{} {
		return "", &core.Error{Code: core.Unauthenticated}
	}
	if s.fail != nil {
		return "", s.fail
	}
	s.pair = pair
	return s.grant.Scope, nil
}

func (s *grantStore) RevokeToken(_ context.Context, id string, hash [32]byte) error {
	if s.fail == nil && id == s.grant.ClientID && (s.pair.Access == hash || s.pair.Refresh == hash) {
		s.pair = Pair{}
	}
	return s.fail
}

type flow struct {
	*testkit.Fixture
	store   *grantStore
	server  *Server
	handler http.Handler
	cookie  *http.Cookie
	csrf    string
	proof   string
	query   url.Values
}

func sessionCookie() *http.Cookie {
	return &http.Cookie{Name: "tp_session", Value: rand.Text(), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func setup() *flow {
	c := Client{ID: core.NewID(), Name: "示例之旅", RedirectURIs: []string{callback}, Refresh: true}
	f := &flow{
		Fixture: testkit.New(), store: &grantStore{client: c}, csrf: rand.Text(), proof: rand.Text() + rand.Text(),
		cookie: sessionCookie(),
	}
	f.server = &Server{
		Store: f.store, Engine: f.Engine, PublicURL: issuer,
		Session: func(r *http.Request) (core.Actor, string, error) {
			if cs := r.CookiesNamed(f.cookie.Name); len(cs) != 1 || cs[0].Value != f.cookie.Value {
				return core.Actor{}, "", &core.Error{Code: core.Unauthenticated}
			}
			return f.Actor, f.csrf, nil
		},
	}
	f.handler = f.server.Handler()
	sum := sha256.Sum256([]byte(f.proof))
	f.query = url.Values{
		"client_id": {c.ID}, "redirect_uri": {callback}, "response_type": {"code"}, "state": {rand.Text() + "+/="},
		"resource": {resource}, "code_challenge_method": {"S256"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	return f
}

func (f *flow) run(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w
}

func (f *flow) authorize(t *testing.T) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/oauth/authorize?"+f.query.Encode(), nil)
	r.AddCookie(f.cookie)
	return f.run(r)
}

func postRequest(t *testing.T, path, media, body string) *http.Request {
	r := httptest.NewRequestWithContext(t.Context(), "POST", path, strings.NewReader(body))
	r.Header.Set("Content-Type", media)
	return r
}

func (f *flow) decision(t *testing.T, form url.Values) *http.Request {
	r := postRequest(t, "/oauth/authorize", formType, form.Encode())
	r.AddCookie(f.cookie)
	r.Header.Set("X-TP-CSRF", f.csrf)
	return r
}

func (f *flow) token(t *testing.T, form url.Values) *httptest.ResponseRecorder {
	return f.run(postRequest(t, "/oauth/token", formType, form.Encode()))
}

func object(t *testing.T, w *httptest.ResponseRecorder, status int) core.Data {
	t.Helper()
	if w.Code != status || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %s, want %d JSON", w.Code, w.Header().Get("Content-Type"), status)
	}
	var d core.Data
	if json.Unmarshal(w.Body.Bytes(), &d) != nil || d == nil {
		t.Fatal("expected a JSON object")
	}
	return d
}

func expectError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	d := object(t, w, status)
	if d.String("error") != code || len(d) != 1 || w.Header().Get("Location") != "" {
		t.Fatalf("expected only the OAuth error %q and no redirect", code)
	}
}

func stringJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var requestID = regexp.MustCompile(`name="request_id" value="([a-zA-Z0-9_-]+)"`)

func formFor(t *testing.T, w *httptest.ResponseRecorder) url.Values {
	t.Helper()
	match := requestID.FindStringSubmatch(w.Body.String())
	if len(match) != 2 || w.Code != 200 {
		t.Fatalf("consent missing, status %d", w.Code)
	}
	return url.Values{"request_id": {match[1]}, "decision": {"allow"}}
}

func callbackQuery(t *testing.T, w *httptest.ResponseRecorder, redirect string) url.Values {
	t.Helper()
	d := object(t, w, 200)
	raw := d.String("redirect_to")
	u, err := url.Parse(raw)
	if err != nil || !strings.HasPrefix(raw, redirect) || len(d) != 1 || u.Query().Get("iss") != issuer {
		t.Fatal("wrong callback or issuer")
	}
	return u.Query()
}

func (f *flow) approve(t *testing.T) url.Values {
	t.Helper()
	choice := formFor(t, f.authorize(t))
	res := callbackQuery(t, f.run(f.decision(t, choice)), callback)
	if res.Get("code") == "" || res.Get("state") != f.query.Get("state") {
		t.Fatal("missing code or mismatched state")
	}
	return url.Values{
		"client_id": {f.query.Get("client_id")}, "code": {res.Get("code")}, "redirect_uri": {callback},
		"grant_type": {"authorization_code"}, "code_verifier": {f.proof}, "resource": {resource},
	}
}
