package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func serveMCP(t *testing.T, g *testGrant, access *Access) (http.Handler, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	f := testkit.New()
	g.actor.UserID = f.Actor.UserID
	g.actor.Connection.BookIDs = []string{f.BookID}
	h := Handler(f.Engine, access, "https://example.org", nil)
	srv, err := server.New("", "", diagnostic.New(&logs, 0, "", ""), nil, func(r *server.Routes) {
		for _, method := range []string{"GET", "DELETE"} {
			r.HandleRaw(method, "/mcp", h, server.Limits{MaxBody: BodyLimit})
		}
		r.HandleRaw("POST", "/mcp", h, server.Limits{MaxBody: UploadBodyLimit, StreamBody: true})
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv.Handler, &logs
}

func send(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestToolInventoriesBuildOnceOnDemandAndFollowEachGrant(t *testing.T) {
	var regular, creator atomic.Int32
	ordinary, withCreate := new(sdk.Server), new(sdk.Server)
	selectServer := serverForGrant(func(canCreate bool) *sdk.Server {
		if canCreate {
			creator.Add(1)
			return withCreate
		}
		regular.Add(1)
		return ordinary
	})
	if regular.Load() != 0 || creator.Load() != 0 {
		t.Fatal("unused handler built an inventory")
	}
	g, r := authorized(t)
	check := func(write, create bool, want *sdk.Server) {
		t.Helper()
		g.actor.Connection = &core.Connection{Write: write, CanCreateBooks: create}
		req := r.WithContext(context.WithValue(r.Context(), authContext{}, &request{actor: g.actor}))
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				if selectServer(req) != want {
					t.Error("inventory does not match this request's grant")
				}
			})
		}
		wg.Wait()
	}
	check(true, false, ordinary)
	if regular.Load() != 1 || creator.Load() != 0 {
		t.Fatal("ordinary access should build only the ordinary inventory once")
	}
	check(true, true, withCreate)
	check(false, true, ordinary)
	check(true, false, ordinary)
	check(true, true, withCreate)
	if selectServer(r) != ordinary || regular.Load() != 1 || creator.Load() != 1 {
		t.Fatal("inventory reused the wrong grant or was rebuilt")
	}
}

func TestMetadataChallengeOriginAndQuotaHeaders(t *testing.T) {
	g, r := authorized(t)
	access := NewAccess(g)
	fixed := time.Now()
	access.now = func() time.Time { return fixed }
	h, _ := serveMCP(t, g, access)
	const challenge = `Bearer resource_metadata="https://example.org/.well-known/oauth-protected-resource/mcp", scope="mcp"`
	for _, bad := range []bool{false, true} {
		q := r.Clone(t.Context())
		q.Header.Del("Authorization")
		want := challenge
		if bad {
			q.Header.Set("Authorization", "Bearer "+core.NewID())
			want += `, error="invalid_token"`
		}
		w := send(h, q)
		if w.Code != 401 || w.Header().Get("WWW-Authenticate") != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("wrong discovery challenge")
		}
	}
	for _, origins := range [][]string{{"https://other.example.org"}, {"https://example.org", "https://example.org"}, {""}} {
		q := r.Clone(t.Context())
		q.Header["Origin"] = origins
		if w := send(h, q); w.Code != 403 || !strings.Contains(w.Body.String(), "forbidden") {
			t.Fatal("untrusted origin accepted")
		}
	}
	r.Header.Set("Origin", "https://example.org")
	for _, method := range []string{"GET", "DELETE"} {
		r.Method = method
		if w := send(h, r); w.Code != 405 || w.Header().Get("Allow") != "POST" {
			t.Fatal("stateless transports support only POST")
		}
	}
	for range 118 {
		if !access.allow(g.actor.AIConnectionID) {
			t.Fatal("invalid requests used connection quota")
		}
	}
	if w := send(h, r); w.Code != 429 || w.Header().Get("Retry-After") != "60" || !strings.Contains(w.Body.String(), "rate_limited") {
		t.Fatal("limit not reported")
	}
}

func TestStreamablePostUsesSSEAndRejectsAmbiguousArguments(t *testing.T) {
	g, r := authorized(t)
	h, logs := serveMCP(t, g, NewAccess(g))
	for _, tc := range []struct{ args, expected string }{
		{`{"country":"jp"}`, `"country":"jp"`},
		{`{"country":"jp","country":"jp"}`, `"invalid_request"`},
		{`{"country":"jp","_private":"雾川"}`, `"invalid_request"`},
	} {
		payload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_rules","arguments":` + tc.args + `}}`
		q := httptest.NewRequestWithContext(t.Context(), "POST", r.URL.String(), strings.NewReader(payload))
		q.Header.Set("Authorization", r.Header.Get("Authorization"))
		q.Header.Set("MCP-Protocol-Version", "2025-11-25")
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Accept", "application/json, text/event-stream")
		w := send(h, q)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store, no-transform" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") || !w.Flushed || !strings.Contains(w.Body.String(), tc.expected) || !strings.Contains(w.Body.String(), "structuredContent") {
			t.Fatalf("missing streamed result for %s, status %d", tc.expected, w.Code)
		}
	}
	if strings.Contains(logs.String(), "雾川") {
		t.Fatal("argument leaked into logs")
	}
}

func TestMCPAuthFailurePreservesStepAndRequestID(t *testing.T) {
	g, r := authorized(t)
	g.err = fs.ErrInvalid
	h, logs := serveMCP(t, g, NewAccess(g))
	w := send(h, r)
	requestID := w.Header().Get("X-Request-ID")
	if w.Code != 500 || requestID == "" || !strings.Contains(logs.String(), requestID) || !strings.Contains(logs.String(), `"step":"authenticate request"`) || !strings.Contains(logs.String(), `"module":"mcp"`) || strings.Contains(logs.String(), strings.TrimPrefix(r.Header.Get("Authorization"), "bEaRer ")) || strings.Contains(w.Body.String(), "invalid argument") {
		t.Fatal("wrong authentication diagnostics or exposed cause")
	}
}

func TestResultBudgetPreservesSuccessfulWriteIdentityAndHeldNotice(t *testing.T) {
	large := strings.Repeat("x", outputLimit)
	id, group := core.NewID(), core.NewID()
	source := core.Data{"version": 3, "id": id, "status": "held", "body": large}
	r := success(nil, changes.Result{Status: 200, GroupID: group, Body: source})
	reduced := core.Object(r.StructuredContent)
	if r.IsError || !reduced.Bool("truncated") || reduced.String("id") != id || reduced.String("status") != "held" || reduced["version"] != 3 || reduced.String("change_set_id") != group || reduced.String("instruction") != heldInstruction || reduced["body"] != nil {
		t.Fatal("missing bounded write receipt")
	}
	if len(source) != 4 {
		t.Fatal("mutated domain response")
	}
	for _, answer := range []*sdk.CallToolResult{
		success(nil, changes.Result{Body: source}),
		failure(nil, &core.Error{Code: core.VersionConflict, Current: source}),
	} {
		result := core.Object(answer.StructuredContent)
		if !answer.IsError || core.Object(result["error"])["code"] != core.InvalidRequest {
			t.Fatal("oversized read or error not rejected")
		}
		raw, err := json.Marshal(result)
		if err != nil || len(raw) > outputLimit || !bytes.Contains(raw, []byte("response_size")) {
			t.Fatal("unbounded or ambiguous error")
		}
	}
}

func TestOversizedBatchConflictKeepsOnlyIndexAndSizeFailure(t *testing.T) {
	source := core.Data{"version": 2, "body": strings.Repeat("x", outputLimit)}
	err := changes.AtOperation(3, &core.Error{Code: core.VersionConflict, Current: source})
	answer := toolFailure(nil, "apply_changes", err)
	problem := core.Object(core.Object(answer.StructuredContent)["error"])
	details := core.Object(problem["details"])
	keys, _ := details["fields"].([]string)
	if !answer.IsError || problem["code"] != core.InvalidRequest || len(details) != 2 ||
		details["op_index"] != 3 || len(keys) != 1 || keys[0] != "response_size" {
		t.Fatal("truncating an oversized current projection lost the operation or leaked other fields")
	}
}

func TestToolPanicIsRedactedAndBatchStillCharged(t *testing.T) {
	var logs bytes.Buffer
	access := NewAccess(nil)
	fixed := time.Now()
	access.now = func() time.Time { return fixed }
	state := &request{actor: core.Actor{AIConnectionID: core.NewID(), Connection: &core.Connection{}}, access: access, log: slog.New(slog.NewJSONHandler(&logs, nil))}
	ctx := context.WithValue(t.Context(), authContext{}, state)
	for range requestsPerMinute {
		access.allow(state.actor.AIConnectionID)
	}
	handler := intercept(func(context.Context, string, sdk.Request) (sdk.Result, error) { panic("雾川") })
	call := &sdk.CallToolRequest{Params: &sdk.CallToolParamsRaw{Name: "list_books"}}
	for _, want := range []core.Code{core.Internal, core.RateLimited} {
		result, err := handler(ctx, "tools/call", call)
		reply, ok := result.(*sdk.CallToolResult)
		if err != nil || !ok || !reply.IsError || core.Object(core.Object(reply.StructuredContent)["error"])["code"] != want {
			t.Fatalf("missing %s", want)
		}
	}
	if strings.Contains(logs.String(), "雾川") || !strings.Contains(logs.String(), `"panic_type":"string"`) || !strings.Contains(logs.String(), "service_test.go") {
		t.Fatal("panic log missing type/stack or discloses input")
	}
}
