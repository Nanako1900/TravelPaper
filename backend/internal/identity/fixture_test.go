package identity_test

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/identity"
)

const (
	clientID  = "example-client"
	publicURL = "https://Book.example.org:8443"
	callback  = publicURL + "/auth/callback"
	goodToken = `{"access_token":"mock-access=","token_type":"Bearer","scope":"profile","refresh_token":"mock-refresh=","expires_in":7200}`
	goodUser  = `{"sub":"0195f000-0000-7000-8000-000000009001","name":"阿树","picture":"https://cdn.example.org/avatar"}`
)

type fakeStore struct {
	attempt                  account.Attempt
	pending                  bool
	begins, consumes, issues int
	profile                  account.Profile
	key, previous            string
	failAt                   string
}

func (s *fakeStore) Begin(_ context.Context, a account.Attempt) error {
	s.begins++
	if s.failAt == "begin" {
		return context.DeadlineExceeded
	}
	s.attempt, s.pending = a, true
	return nil
}

func (s *fakeStore) Consume(_ context.Context, state, browser [32]byte) (account.Attempt, error) {
	s.consumes++
	if s.failAt == "consume" {
		return account.Attempt{}, context.DeadlineExceeded
	}
	if !s.pending || state != s.attempt.StateHash || browser != s.attempt.BrowserHash {
		return account.Attempt{}, &core.Error{Code: core.Unauthenticated}
	}
	s.pending = false
	return s.attempt, nil
}

func (s *fakeStore) Issue(_ context.Context, p account.Profile, key, previous string) (string, error) {
	s.issues++
	s.profile, s.key, s.previous = p, key, previous
	if s.failAt == "issue" {
		return "", context.DeadlineExceeded
	}
	return "mock-local-cookie", nil
}

func (*fakeStore) Revoke(context.Context, string, string, string) error {
	panic("unexpected revoke")
}

type request struct {
	method, uri, auth, media, body string
}

type login struct {
	flow               identity.Flow
	store              fakeStore
	host, secret, code string
	mu                 sync.Mutex
	requests           []request
}

type reply struct {
	status int
	body   string
}

func newLogin(t *testing.T, token, user reply) *login {
	t.Helper()
	l := &login{secret: rand.Text() + "=", code: rand.Text() + "+="}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error("request read failed")
		}
		l.mu.Lock()
		l.requests = append(l.requests, request{
			r.Method, r.RequestURI, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), string(body),
		})
		l.mu.Unlock()
		var response reply
		switch r.URL.Path {
		case "/oauth/token":
			response = token
		case "/oauth/userinfo":
			response = user
		default:
			t.Error("unexpected upstream endpoint")
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if response.status >= 300 && response.status < 400 {
			w.Header().Set("Location", "/other")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(response.status)
		_, _ = io.WriteString(w, response.body)
	}))
	t.Cleanup(server.Close)
	l.host = server.URL
	l.flow = identity.Flow{Store: &l.store, Provider: identity.NewNanako(l.host, clientID, l.secret, publicURL)}
	return l
}

func standard(t *testing.T) *login {
	t.Helper()
	return newLogin(t, reply{200, goodToken}, reply{200, goodUser})
}

func (l *login) calls() []request {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]request(nil), l.requests...)
}

func (l *login) begin(t *testing.T, path string) (url.Values, string) {
	t.Helper()
	location, browser, err := l.flow.Begin(t.Context(), path)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	u, err := url.Parse(location)
	if err != nil || u.Scheme+"://"+u.Host != l.host || u.Path != "/oauth/authorize" || u.Fragment != "" || u.User != nil {
		t.Fatal("wrong authorization endpoint")
	}
	q := u.Query()
	if q.Get("state") == "" || browser == "" {
		t.Fatal("missing browser binding")
	}
	return url.Values{"state": {q.Get("state")}, "code": {l.code}}, browser
}

func wantError(t *testing.T, err error, want core.Error) {
	t.Helper()
	got, ok := errors.AsType[*core.Error](err)
	if !ok || !reflect.DeepEqual(*got, want) {
		t.Fatalf("expected %s, got %v", want.Code, err)
	}
}

func (l *login) reject(t *testing.T, query url.Values, browser string) {
	t.Helper()
	location, cookie, err := l.flow.Callback(t.Context(), query, browser)
	wantError(t, err, core.Error{Code: core.Unauthenticated})
	if location != "" || cookie != "" {
		t.Fatal("failed callback exposed a redirect or cookie")
	}
}
