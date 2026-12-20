//go:build integration

package contract_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Report field names only. Some responses contain credentials or user text.
func wantFields(t *testing.T, got, want object) {
	t.Helper()
	for name, expected := range want {
		if n, ok := expected.(int); ok {
			expected = float64(n) // actual unmarshals JSON numbers as float64.
		}
		if value, ok := got[name]; !ok || !reflect.DeepEqual(value, expected) {
			t.Fatalf("missing or unexpected %s", name)
		}
	}
}

func textField(t *testing.T, got object, key string) string {
	t.Helper()
	v, ok := got[key].(string)
	if !ok || v == "" {
		t.Fatalf("missing %s", key)
	}
	return v
}

func rowsOf(t *testing.T, got object, key string, count int) []object {
	t.Helper()
	items, ok := got[key].([]any)
	if !ok || len(items) != count {
		t.Fatalf("expected %d %s, got %d", count, key, len(items))
	}
	rows := make([]object, len(items))
	for i, item := range items {
		rows[i] = obj(t, item)
	}
	return rows
}

func wantProblem(t *testing.T, r reply, code string, details object) {
	t.Helper()
	if details == nil {
		details = object{}
	}
	want := object{"code": code, "message": strings.ReplaceAll(code, "_", " "), "details": details}
	if !reflect.DeepEqual(r.body, object{"error": want}) || r.header.Get("X-Change-Set") != "" {
		t.Fatalf("expected %s with only the documented details", code)
	}
}

func wantRule(t *testing.T, r reply, rule string) {
	t.Helper()
	wantProblem(t, r, "rule_violation", object{"rule": rule})
}

func wantInvalid(t *testing.T, r reply, field string) {
	t.Helper()
	wantProblem(t, r, "invalid_request", object{"fields": []any{field}})
}

func wantReplay(t *testing.T, first, next reply) {
	t.Helper()
	id := first.header.Get("X-Change-Set")
	if id == "" || next.header.Get("X-Change-Set") != id || !reflect.DeepEqual(first.body, next.body) {
		t.Fatal("retry did not return the original change set and response")
	}
}

type identityRequest struct {
	op, ids, body, version string
}

func (q identityRequest) checkAccess(t *testing.T, s *site, member, outsider browser) {
	t.Helper()
	t.Run(q.op, func(t *testing.T) {
		method, path := s.route(t, q.op)
		var headers []string
		if q.version != "" {
			headers = []string{"If-Match", q.version}
		}
		anon := browser{csrf: member.csrf}
		wantProblem(t, s.call(t, anon, q.op, q.ids, q.body, 401, headers...), "unauthenticated", nil)
		if method != "GET" {
			noCSRF := browser{token: member.token}
			wantProblem(t, s.call(t, noCSRF, q.op, q.ids, q.body, 403, headers...), "forbidden", nil)
		}
		if !strings.Contains(path, "{book_id}") {
			return
		}
		// Keep the member ID and all other inputs unchanged.
		id, _, _ := strings.Cut(q.ids, "/")
		missing := core.NewID() + strings.TrimPrefix(q.ids, id)
		for _, target := range []string{q.ids, missing} {
			wantProblem(t, s.call(t, outsider, q.op, target, q.body, 404, headers...), "not_found", nil)
		}
	})
}

func TestIdentitySessionCSRFAndCrossBookIsolation(t *testing.T) {
	s := devSite(t)
	a, b, outside := s.login(t, "阿树"), s.login(t, "小禾"), s.login(t, "团团")
	other := s.call(t, outside, "createBook", "", exampleBook, 201)
	s.call(t, outside, "getBook", textField(t, other.body, "id"), "", 200)
	book := s.call(t, a, "createBook", "", exampleBook, 201)
	id := textField(t, book.body, "id")
	group := id + "/" + book.header.Get("X-Change-Set")
	token := openInvite(t, s, a, id)
	for _, q := range []identityRequest{
		{"listAttention", "", "", ""}, {"listBooks", "", "", ""},
		{"createBook", "", exampleBook, ""}, {"getBook", id, "", ""},
		{"patchBook", id, `{"title":"雾川"}`, `"1"`}, {"archiveBook", id, "", `"1"`},
		{"listMembers", id, "", ""}, {"createMember", id, `{"name":"团团"}`, ""},
		{"getInvite", id, "", ""}, {"setInvite", id, `{"enabled":false}`, ""},
		{"patchMember", id + "/" + textField(t, book.body, "me"), `{"name":"星原"}`, `"1"`},
		{"revertChangeSet", group, "", ""}, {"confirmChangeSet", group, "", ""}, {"discardChangeSet", group, "", ""},
		{"unclaimMember", id + "/" + textField(t, book.body, "me"), "", `"1"`},
		{"leaveBook", id, "", `"1"`}, {"requestBookDeletion", id, "", `"1"`},
	} {
		q.checkAccess(t, s, a, outside)
	}
	identityRequest{"acceptInvite", token, "", ""}.checkAccess(t, s, b, outside)
	s.call(t, b, "acceptInvite", token, "", 201)
	// Exercise the approval routes with a claimed target and two voters.
	third := s.login(t, "星原")
	joined := s.call(t, third, "acceptInvite", token, "", 201)
	target := id + "/" + textField(t, joined.body, "member_id")
	identityRequest{"requestMemberRemoval", target, "", `"1"`}.checkAccess(t, s, a, outside)
	requested := s.call(t, a, "requestMemberRemoval", target, "", 200, "If-Match", `"1"`)
	wantFields(t, requested.body, object{"version": 2, "claimed": true, "status": "active"})
	wantFields(t, obj(t, requested.body["pending_removal"]), object{"requested_by_member_id": book.body["me"]})
	s.call(t, a, "requestBookDeletion", id, "", 200, "If-Match", `"1"`)
	identityRequest{"cancelMemberRemoval", target, "", `"2"`}.checkAccess(t, s, a, outside)
	identityRequest{"approveMemberRemoval", target, "", `"2"`}.checkAccess(t, s, b, outside)
	identityRequest{"cancelBookDeletion", id, "", `"2"`}.checkAccess(t, s, a, outside)
	identityRequest{"approveBookDeletion", id, "", `"2"`}.checkAccess(t, s, b, outside)
	s.call(t, a, "archiveBook", id, "", 200, "If-Match", `"2"`)
	identityRequest{"unarchiveBook", id, "", `"3"`}.checkAccess(t, s, a, outside)
	rowsOf(t, s.call(t, outside, "listBooks", "", "", 200).body, "items", 1)
	rowsOf(t, s.call(t, outside, "listAttention", "", "", 200).body, "items", 0)
}
