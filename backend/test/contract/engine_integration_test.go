//go:build integration

package contract_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
	"github.com/Nanako1900/TravelPaper/backend/internal/web"
)

type engineDB struct {
	pool             *pgxpool.Pool
	engine           *changes.Engine
	server           http.Handler
	d                document
	logs             bytes.Buffer
	secret, book, id string
	users            [3]string
	tokens           [3]string
	members          [3]string
}

func (s *engineDB) addTestBook(e *changes.Editor, _ changes.Command) (changes.Result, error) {
	_, err := e.Create("book", e.BookID, core.Data{"title": "示例之旅", "archived": false}, "")
	if err != nil {
		return changes.Result{}, err
	}
	s.book = e.BookID
	s.members[0] = e.Actor.MemberID
	for i, name := range []string{"阿树", "小禾", "团团"} {
		var binding any
		if i < 2 {
			binding = s.users[i]
		}
		r, createErr := e.Create("member", s.members[i], core.Data{"name": name, "order": i + 1, "color": i, "status": "active", "_user_id": binding, "avatar_url": nil, "pending_removal": nil}, "")
		if createErr != nil {
			return changes.Result{}, createErr
		}
		s.members[i] = r.ID
	}
	s.id = s.members[2]
	return changes.Result{Status: 201}, nil
}

func postgresEngine(t *testing.T) *engineDB {
	t.Helper()
	s := &engineDB{pool: testdb.New(t), d: load(t), secret: rand.Text() + rand.Text()}
	for i, name := range []string{"阿树", "小禾", "团团"} {
		s.users[i] = core.NewID()
		s.tokens[i] = rand.Text()
		digest := sha256.Sum256([]byte(s.tokens[i]))
		_, err := s.pool.Exec(t.Context(), "INSERT INTO tp_users(id,provider,subject,display_name) VALUES ($1,'dev',$2,$2)", s.users[i], name)
		testdb.Require(t, err)
		_, err = s.pool.Exec(t.Context(), "INSERT INTO tp_sessions(token_hash,user_id,expires_at) VALUES ($1,$2,now()+interval '1 day')", digest[:], s.users[i])
		testdb.Require(t, err)
	}
	s.engine = changes.New(s.pool)
	members.Register(s.engine)
	s.engine.Register("testSetup", changes.Policy{CreateBook: true, HumanOnly: true}, s.addTestBook)
	_, err := s.engine.Execute(t.Context(), changes.Request{Actor: core.Actor{UserID: s.users[0], Via: core.Web}}, changes.Command{Name: "testSetup"})
	testdb.Require(t, err)
	api := web.API{Engine: s.engine, Resolve: session.New(s.pool, s.secret).Resolve}
	h, err := server.New("", "", diagnostic.New(&s.logs, 0, "", s.secret), s.pool, api.Register)
	if err != nil {
		t.Fatal(err)
	}
	s.server = h.Handler
	return s
}

func (s *engineDB) request(t *testing.T, i int, op, target, body string) *http.Request {
	t.Helper()
	method := "POST"
	route := changeRoute + op
	if op == "rename" {
		method = "PATCH"
		route = memberRoute
	}
	path := strings.NewReplacer("{book_id}", s.book, "{member_id}", target, "{change_set_id}", target).Replace(route)
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: session.Cookie, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, Value: s.tokens[i]})
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-TP-CSRF", session.CSRF(s.secret, s.tokens[i]))
	if method == "PATCH" {
		req.Header.Set("If-Match", `"1"`)
	}
	return req
}

func (s *engineDB) send(req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.server.ServeHTTP(w, req)
	return w
}

func (s *engineDB) cleanLogs(t *testing.T) {
	t.Helper()
	for _, hidden := range []string{s.secret, s.tokens[0], s.tokens[1], s.tokens[2], session.CSRF(s.secret, s.tokens[0]), s.users[0], s.members[0], s.id, "雾川", "星原", "阿树", "小禾", "团团"} {
		if strings.Contains(s.logs.String(), hidden) {
			t.Fatal("found private data in HTTP logs")
		}
	}
}

func TestPostgresHTTPConcurrentEditsConflictAndUndo(t *testing.T) {
	s := postgresEngine(t)
	requests := [2]*http.Request{s.request(t, 0, "rename", s.id, `{"name":"雾川"}`), s.request(t, 1, "rename", s.id, `{"name":"星原"}`)}
	type attempt struct {
		i int
		w *httptest.ResponseRecorder
	}
	start := make(chan struct{})
	done := make(chan attempt, 2)
	for i, request := range requests {
		go func() { <-start; done <- attempt{i, s.send(request)} }()
	}
	close(start)
	a, b := <-done, <-done
	if b.w.Code == 200 {
		a, b = b, a
	}
	changed := s.d.actual(t, "PATCH", memberRoute, a.w, 200)
	failed := s.d.actual(t, "PATCH", memberRoute, b.w, 409)
	errbody := obj(t, failed["error"])
	current := obj(t, obj(t, errbody["details"])["current"])
	if errbody["code"] != "version_conflict" || current["version"] != float64(2) || current["name"] != changed["name"] || current["updated_by_member_id"] != s.members[a.i] {
		t.Fatalf("latest visible record missing: %v", current)
	}
	group := a.w.Header().Get("X-Change-Set")
	req := s.request(t, b.i, "revert", group, "")
	req.Header.Set("Idempotency-Key", "same-undo")
	undo := s.send(req)
	result := s.d.actual(t, "POST", changeRoute+"revert", undo, 200)
	replay := s.send(req.Clone(t.Context()))
	s.d.actual(t, "POST", changeRoute+"revert", replay, 200)
	reversed := undo.Header().Get("X-Change-Set")
	if reversed == group || obj(t, result["change_set"])["id"] != reversed || replay.Header().Get("X-Change-Set") != reversed {
		t.Fatal("missing reversal or replay")
	}
	s.verifyMember(t, 3, "团团", s.members[b.i])
	redo := s.send(s.request(t, a.i, "revert", reversed, ""))
	s.d.actual(t, "POST", changeRoute+"revert", redo, 200)
	s.verifyMember(t, 4, changed["name"], s.members[a.i])
	var groups, ops, reversals, memos int
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM tp_change_sets),
 (SELECT count(*) FROM tp_operations),(SELECT count(*) FROM tp_reversals),(SELECT count(*) FROM tp_idempotency_keys)`).Scan(&groups, &ops, &reversals, &memos))
	if groups != 4 || ops != 7 || reversals != 2 || memos != 1 {
		t.Fatalf("groups=%d ops=%d reversals=%d memos=%d", groups, ops, reversals, memos)
	}
	t.Logf("PATCH %d + %d (%s v%.0f), undo %d, replay %d, redo %d, groups=%d ops=%d reversals=%d memos=%d", a.w.Code, b.w.Code, errbody["code"], current["version"], undo.Code, replay.Code, redo.Code, groups, ops, reversals, memos)
	s.cleanLogs(t)
}

func (s *engineDB) verifyMember(t *testing.T, version int64, name any, by string) {
	t.Helper()
	var n, writer string
	var v int64
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT data->>'name',version,updated_by_member_id::text FROM tp_members WHERE book_id=$1 AND entity_key=$2`, s.book, s.id).Scan(&n, &v, &writer))
	if v != version || n != name || by != writer {
		t.Fatalf("database version=%d, name=%v, author matches=%t", v, n, by == writer)
	}
}

func TestPostgresSessionAndCrossBookScope(t *testing.T) {
	s := postgresEngine(t)
	request := func() *http.Request { return s.request(t, 0, "rename", s.id, `{"name":"雾川"}`) }
	for _, tc := range []struct {
		mut    func(*http.Request)
		status int
	}{
		{func(r *http.Request) { r.Header.Del("Cookie") }, 401},
		{func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: session.Cookie, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, Value: s.tokens[1]})
		}, 401},
		{func(r *http.Request) { r.Header.Set("Cookie", session.Cookie+"="+rand.Text()) }, 401},
		{func(r *http.Request) { r.Header.Set("X-TP-CSRF", session.CSRF(s.secret, s.tokens[1])) }, 403},
		{func(r *http.Request) { r.Header.Set("X-TP-CSRF", session.CSRF(rand.Text(), s.tokens[0])) }, 403},
	} {
		req := request()
		tc.mut(req)
		s.d.actual(t, "PATCH", memberRoute, s.send(req), tc.status)
	}
	s.d.actual(t, "PATCH", memberRoute, s.send(s.request(t, 2, "rename", s.id, `{"name":"雾川"}`)), 404)
	_, err := s.pool.Exec(t.Context(), "UPDATE tp_sessions SET expires_at=now() WHERE user_id=$1", s.users[0])
	testdb.Require(t, err)
	s.d.actual(t, "PATCH", memberRoute, s.send(request()), 401)
	s.verifyMember(t, 1, "团团", s.members[0])
	s.cleanLogs(t)
}

func TestPostgresInternalFailureRollbackAndDiagnostics(t *testing.T) {
	s := postgresEngine(t)
	for _, tc := range []struct{ sql, step, state, message string }{
		{"ALTER TABLE tp_operations RENAME COLUMN before_version TO test_missing", "append operation", "42703", "undefined column"},
		{"ALTER TABLE tp_operations RENAME TO tp_test_operations", "load snapshots", "42P01", "undefined table"},
		{"ALTER TABLE tp_sessions RENAME TO tp_test_sessions", "resolve account", "42P01", "undefined table"},
	} {
		s.logs.Reset()
		_, err := s.pool.Exec(t.Context(), tc.sql)
		testdb.Require(t, err)
		w := s.send(s.request(t, 0, "rename", s.id, `{"name":"雾川"}`))
		failure := s.d.actual(t, "PATCH", memberRoute, w, 500)
		if obj(t, failure["error"])["code"] != "internal" {
			t.Fatal(failure)
		}
		s.verifyMember(t, 1, "团团", s.members[0])
		s.cleanLogs(t)
		var found bool
		for line := range strings.SplitSeq(strings.TrimSpace(s.logs.String()), "\n") {
			var event object
			if err = json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatal(err)
			}
			if event["sqlstate"] == tc.state && event["request_id"] == w.Header().Get("X-Request-ID") && strings.Contains(line, tc.step) && event["db_message"] == tc.message {
				found = true
				t.Log(line)
			}
		}
		if !found {
			t.Fatalf("missing diagnostic step %q: %s", tc.step, s.logs.String())
		}
	}
}

func TestPostgresHTTPHeldDecisions(t *testing.T) {
	s := postgresEngine(t)
	for _, action := range []string{"discard", "confirm"} {
		g := core.NewID()
		var current core.Record
		actor := core.Actor{UserID: s.users[0], Via: core.Web}
		err := s.engine.Read(t.Context(), actor, s.book, func(v *changes.View) error { current, _ = v.Get("member", s.id); return nil })
		testdb.Require(t, err)
		next := core.Clone(current)
		next.Data["name"] = "雾川"
		next.Version = 999
		proposed := []core.Data{{"ID": core.NewID(), "GroupID": g, "Seq": 1, "Action": "update", "Before": current, "After": next, "Fields": []core.Data{{"name": "name", "before": "团团", "after": "雾川"}}}}
		_, err = s.pool.Exec(t.Context(), `INSERT INTO tp_change_sets
 (id,book_id,user_id,member_id,via,ai_connection_id,client_name,status,created_at,updated_at,pending)
 VALUES ($1,$2,$3,$4,'mcp',$5,'mock','held',$6,$6,$7)`, g, s.book, s.users[0], s.members[0], core.NewID(), time.Now(), proposed)
		testdb.Require(t, err)
		s.d.actual(t, "POST", changeRoute+action, s.send(s.request(t, 1, action, g, "")), 403)
		w := s.send(s.request(t, 0, action, g, ""))
		got := s.d.actual(t, "POST", changeRoute+action, w, 200)
		if got["id"] != g || w.Header().Get("X-Change-Set") != g {
			t.Fatal("did not keep held ID")
		}
		if action == "discard" {
			s.verifyMember(t, 1, "团团", s.members[0])
		} else {
			s.verifyMember(t, 2, "雾川", s.members[0])
		}
		s.d.actual(t, "POST", changeRoute+action, s.send(s.request(t, 0, action, g, "")), 422)
	}
}
