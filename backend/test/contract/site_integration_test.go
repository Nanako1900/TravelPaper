//go:build integration

package contract_test

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/blob"
	filestore "github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/feedback"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
	"github.com/Nanako1900/TravelPaper/backend/internal/web"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Exercise the production route registrations, PostgreSQL and cookie
// resolution in one isolated schema. No authentication or book fixtures.
type site struct {
	d       document
	pool    *pgxpool.Pool
	engine  *changes.Engine
	dir     string
	store   filestore.Store
	files   *attachments.Service
	handler http.Handler
	logs    bytes.Buffer
	checks  sync.Mutex
}

func newSite(t *testing.T, cfg config.Config) *site {
	t.Helper()
	s := &site{d: load(t), pool: testdb.New(t)}
	s.engine = changes.New(s.pool, cfg.UploadQuotas)
	app := web.New(s.engine, session.New(s.pool, cfg.SessionSecret), cfg)
	log := diagnostic.New(&s.logs, 0, "", cfg.SessionSecret, cfg.NanakoClientID, cfg.NanakoClientSecret)
	s.dir = filepath.Join(t.TempDir(), "objects")
	store, err := blob.OpenLocal(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	s.store = store
	s.files = attachments.New(s.engine, store, log)
	s.files.SetLocalSpace(s.dir, cfg.StorageMinFree)
	app.Files = s.files
	app.Feedback = feedback.New(s.pool)
	srv, err := server.New("", "", log, s.pool, app.Register)
	if err != nil {
		t.Fatal(err)
	}
	s.handler = srv.Handler
	return s
}

func devSite(t *testing.T) *site {
	t.Helper()
	return newSite(t, config.Config{AuthMode: "dev", PublicURL: "http://127.0.0.1:8080", SessionSecret: rand.Text() + rand.Text()})
}

type browser struct {
	token, csrf string
}
type reply struct {
	body   object
	header http.Header
}

func (r reply) cookie(t *testing.T, name string) *http.Cookie {
	t.Helper()
	for _, line := range r.header.Values("Set-Cookie") {
		cookie, err := http.ParseSetCookie(line)
		if err != nil {
			t.Fatal("invalid Set-Cookie")
		}
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("missing %s cookie", name)
	return nil
}

func (s *site) login(t *testing.T, name string) browser {
	t.Helper()
	result := s.call(t, browser{}, "devLogin", "", fmt.Sprintf(`{"name":%q}`, name), 204)
	c := browser{token: result.cookie(t, session.Cookie).Value}
	me := s.call(t, c, "getMe", "", "", 200)
	c.csrf, _ = me.body["csrf_token"].(string)
	if c.csrf == "" || c.token == "" || me.body["display_name"] != name {
		t.Fatal("missing account or login credentials")
	}
	return c
}

func (s *site) route(t *testing.T, op string) (string, string) {
	t.Helper()
	for path, entry := range obj(t, s.d.root["paths"]) {
		for verb, v := range obj(t, entry) {
			if verb != "parameters" && obj(t, v)["operationId"] == op {
				return strings.ToUpper(verb), path
			}
		}
	}
	t.Fatalf("missing operation %s", op)
	return "", ""
}

// ids lists path parameters in order, separated by /. A query string may
// follow. Extra headers are name, value pairs, with no implicit If-Match.
func (s *site) request(t *testing.T, c browser, op, ids, body string, headers ...string) *http.Request {
	t.Helper()
	method, pattern := s.route(t, op)
	path := pattern
	values, query, hasQuery := strings.Cut(ids, "?")
	if values != "" {
		for _, v := range strings.Split(values, "/") {
			prefix, tail, found := strings.Cut(path, "{")
			_, suffix, closed := strings.Cut(tail, "}")
			if !found || !closed {
				t.Fatalf("extra path value for %s", op)
			}
			path = prefix + url.PathEscape(v) + suffix
		}
	}
	if strings.Contains(path, "{") {
		t.Fatalf("missing path value for %s", op)
	}
	if hasQuery {
		path += "?" + query
	}
	r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		r.AddCookie(&http.Cookie{Name: session.Cookie, Value: c.token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	if c.csrf != "" && method != "GET" {
		r.Header.Set("X-TP-CSRF", c.csrf)
	}
	for len(headers) >= 2 {
		r.Header.Add(headers[0], headers[1])
		headers = headers[2:]
	}
	if len(headers) != 0 {
		t.Fatal("missing test header value")
	}
	return r
}

func (s *site) call(t *testing.T, c browser, op, ids, body string, status int, headers ...string) reply {
	t.Helper()
	r := s.request(t, c, op, ids, body, headers...)
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return s.check(t, op, w, status)
}

func (s *site) check(t *testing.T, op string, w *httptest.ResponseRecorder, status int) reply {
	t.Helper()
	s.checks.Lock()
	defer s.checks.Unlock()
	method, pattern := s.route(t, op)
	if w.Code != status {
		// Only print the status. A failing test must not print session or invite data.
		t.Fatalf("%s status %d want %d", op, w.Code, status)
	}
	return reply{body: s.d.actual(t, method, pattern, w, status), header: w.Header()}
}

const exampleBook = `{"title":"示例之旅","start_date":"2026-12-01","end_date":"2026-12-05","timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY"}`
