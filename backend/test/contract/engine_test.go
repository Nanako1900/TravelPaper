package contract_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/web"
)

const (
	routeBook   = "/api/v1/books/{book_id}"
	memberRoute = routeBook + "/members/{member_id}"
	changeRoute = routeBook + "/changes/{change_set_id}/"
)

type engineClient struct {
	f      *testkit.Fixture
	p      session.Principal
	d      document
	server http.Handler
	logs   bytes.Buffer
	csrf   []string
}

func engineFixture(t *testing.T) *engineClient {
	t.Helper()
	f := testkit.New()
	members.Register(f.Engine)
	c := &engineClient{f: f, d: load(t), p: session.Principal{Actor: f.Actor, CSRF: "test-proof"}, csrf: []string{"test-proof"}}
	api := web.API{Engine: f.Engine, Resolve: func(*http.Request) (session.Principal, error) { return c.p, nil }}
	s, err := server.New("", "", diagnostic.New(&c.logs, 0, "", ""), fakeDB{}, api.Register)
	if err != nil {
		t.Fatal(err)
	}
	c.server = s.Handler
	return c
}

func (c *engineClient) request(t *testing.T, route, target, body, version, key string, status int) (object, string) {
	t.Helper()
	method := "POST"
	if route == memberRoute {
		method = "PATCH"
	}
	path := strings.NewReplacer("{book_id}", c.f.BookID, "{member_id}", target, "{change_set_id}", target).Replace(route)
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, v := range c.csrf {
		req.Header.Add("X-TP-CSRF", v)
	}
	if version != "" {
		req.Header.Set("If-Match", version)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	c.server.ServeHTTP(w, req)
	data := c.d.actual(t, method, route, w, status)
	return data, w.Header().Get("X-Change-Set")
}

func TestMemberHTTPThroughRevertRedoAndReplayMatchesContract(t *testing.T) {
	c := engineFixture(t)
	id := c.f.Actor.MemberID
	member, group := c.request(t, memberRoute, id, `{"name":"小禾"}`, `"1"`, "", 200)
	if member["name"] != "小禾" || member["version"] != float64(2) || member["updated_by_member_id"] != id || !core.ValidID(group) {
		t.Fatal(member)
	}
	conflict, _ := c.request(t, memberRoute, id, `{"name":"团团"}`, `"1"`, "", 409)
	errbody := obj(t, conflict["error"])
	current := obj(t, obj(t, errbody["details"])["current"])
	if errbody["code"] != "version_conflict" || current["name"] != "小禾" || current["updated_by_member_id"] != id {
		t.Fatal(conflict)
	}
	undo, rev := c.request(t, changeRoute+"revert", group, "", "", "retry-one", 200)
	if rev == group || obj(t, undo["change_set"])["id"] != rev || c.f.Image.Records[core.Key{Kind: "member", ID: id}].Data["name"] != "阿树" {
		t.Fatal(undo)
	}
	replay, replayID := c.request(t, changeRoute+"revert", group, "", "", "retry-one", 200)
	if rev != replayID || obj(t, replay["change_set"])["id"] != rev || len(c.f.Image.Groups) != 2 {
		t.Fatal("replayed twice")
	}
	reused, _ := c.request(t, changeRoute+"revert", rev, "", "", "retry-one", 422)
	if obj(t, obj(t, reused["error"])["details"])["rule"] != "idempotency_key_reused" {
		t.Fatal(reused)
	}
	_, redo := c.request(t, changeRoute+"revert", rev, "", "", "", 200)
	final := c.f.Image.Records[core.Key{Kind: "member", ID: id}]
	if redo == rev || final.Data["name"] != "小禾" || final.Version != 4 {
		t.Fatal("redo failed")
	}
}

func TestHeldDecisionsAndAllStaleMatchContract(t *testing.T) {
	c := engineFixture(t)
	key := core.Key{Kind: "member", ID: c.f.Actor.MemberID}
	first := c.f.Image.Records[key]
	g1 := c.f.Propose(first, "name", "小禾")
	g2 := c.f.Propose(first, "name", "团团")
	g3 := c.f.Propose(first, "name", "团团")
	for _, tc := range []struct {
		action, id, state string
		skipped           bool
	}{
		{"discard", g3, "discarded", false}, {"confirm", g1, "applied", false}, {"confirm", g2, "discarded", true},
	} {
		got, group := c.request(t, changeRoute+tc.action, tc.id, "{}", "", "", 200)
		_, skip := got["skipped"]
		if group != tc.id || got["id"] != tc.id || got["status"] != tc.state || skip != tc.skipped {
			t.Fatal(got)
		}
		again, _ := c.request(t, changeRoute+tc.action, tc.id, "", "", "", 422)
		if obj(t, obj(t, again["error"])["details"])["rule"] != "not_held" {
			t.Fatal(again)
		}
	}
	if c.f.Image.Records[key].Data.String("name") != "小禾" || c.f.Image.Records[key].Version != 2 {
		t.Fatal("invalid decisions")
	}
}

func TestEngineRoutesRequireLoginCSRFAndBookMembership(t *testing.T) {
	c := engineFixture(t)
	held := c.f.Propose(c.f.Image.Records[core.Key{Kind: "member", ID: c.f.Actor.MemberID}], "name", "小禾")
	_, group := c.request(t, memberRoute, c.f.Actor.MemberID, `{"name":"小禾"}`, `"1"`, "", 200)
	foreign := core.Actor{UserID: core.NewID(), MemberID: c.f.Actor.MemberID, Via: core.Web}
	foreignRecord := c.f.Seed("member", "", core.Data{"status": "active", "_user_id": foreign.UserID})
	foreignRecord.BookID = core.NewID()
	c.f.Image.Records[foreignRecord.Key] = foreignRecord
	for _, r := range []struct{ route, id, body, version string }{
		{memberRoute, c.f.Actor.MemberID, `{"name":"团团"}`, `"2"`},
		{changeRoute + "revert", group, "", ""}, {changeRoute + "confirm", held, "", ""}, {changeRoute + "discard", held, "", ""},
	} {
		for _, tc := range []struct {
			actor  core.Actor
			csrf   []string
			status int
			code   string
		}{
			{core.Actor{}, nil, 401, "unauthenticated"}, {c.f.Actor, nil, 403, "forbidden"}, {c.f.Actor, []string{"wrong"}, 403, "forbidden"}, {c.f.Actor, []string{"test-proof", "test-proof"}, 403, "forbidden"}, {foreign, []string{"test-proof"}, 404, "not_found"},
		} {
			c.p.Actor = tc.actor
			c.csrf = tc.csrf
			out, g := c.request(t, r.route, r.id, r.body, r.version, "", tc.status)
			if obj(t, out["error"])["code"] != tc.code || g != "" {
				t.Fatalf("gate %s %v", r.route, out)
			}
		}
	}
	if len(c.f.Image.Groups) != 2 || c.f.Image.Groups[held].Status != "held" {
		t.Fatal("rejected request still wrote")
	}
}

func TestChangesHTTPFailureRedactsInputAndKeepsSteps(t *testing.T) {
	c := engineFixture(t)
	c.f.Failure = fs.ErrInvalid
	body, _ := c.request(t, memberRoute, c.f.Actor.MemberID, `{"name":"团团"}`, `"1"`, "", 500)
	if obj(t, body["error"])["code"] != "internal" {
		t.Fatal(body)
	}
	logs := c.logs.String()
	for _, text := range []string{"团团", "test-proof", c.f.Actor.UserID, c.f.Actor.MemberID} {
		if strings.Contains(logs, text) {
			t.Fatal("private log data")
		}
	}
	for line := range strings.SplitSeq(strings.TrimSpace(logs), "\n") {
		var entry object
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		if entry["module"] == "changes" && entry["step"] == "write book" && entry["reason"] == "invalid argument" && entry["error_type"] == "*errors.errorString" {
			t.Log(line)
			return
		}
	}
	t.Fatal("missing changes failure diagnostic")
}
