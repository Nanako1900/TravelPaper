//go:build integration

package contract_test

import (
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (v *sdkVisit) bearer() []string { return []string{"Authorization", "Bearer " + v.access} }

func (v *sdkVisit) edit(t *testing.T, id, body string, version int) object {
	t.Helper()
	response := v.call(t, v.owner, "patchAIConnection", id, body, 200, "If-Match", fmt.Sprintf(`"%d"`, version))
	wantFields(t, response.body, object{"id": id, "version": version + 1})
	if response.header.Get("X-Change-Set") != "" {
		t.Fatal("grant edit created a book change")
	}
	return response.body
}

func TestMCPConnectionEditingNeedsOwnerWebsiteCSRFAndCurrentVersion(t *testing.T) {
	v := visit(t)
	c := v.grant(t)
	id := textField(t, c, "id")
	if c["last_used_at"] == nil {
		t.Fatal("successful discovery should record use")
	}
	const body = `{"hold_changes":true}`
	for _, q := range []identityRequest{
		{"listAIConnections", "", "", ""},
		{"patchAIConnection", id, body, `"1"`},
		{"deleteAIConnection", id, "", `"1"`},
	} {
		q.checkAccess(t, v.site, v.owner, v.peer)
		headers := v.bearer()
		if q.version != "" {
			headers = append(headers, "If-Match", q.version)
			wantInvalid(t, v.call(t, v.owner, q.op, id, q.body, 400), "If-Match")
			wantProblem(t, v.call(t, v.peer, q.op, id, q.body, 404, "If-Match", q.version), "not_found", nil)
			wantInvalid(t, v.call(t, v.owner, q.op, id, q.body, 400, "If-Match", q.version, "X-Change-Set", core.NewID()), "X-Change-Set")
		}
		wantProblem(t, v.call(t, v.owner, q.op, q.ids, q.body, 403, headers...), "human_only", nil)
	}
	rowsOf(t, v.call(t, v.peer, "listAIConnections", "", "", 200).body, "items", 0)
	changed := v.edit(t, id, body, 1)
	wantFields(t, changed, object{"hold_changes": true, "access": "write", "book_ids": []any{v.book}})
	for _, q := range []identityRequest{{"patchAIConnection", id, body, `"1"`}, {"deleteAIConnection", id, "", `"1"`}} {
		conflict := v.call(t, v.owner, q.op, id, q.body, 409, "If-Match", q.version)
		wantProblem(t, conflict, "version_conflict", object{"current": changed})
	}
}

func TestMCPConnectionValidatesOneChangeAtATime(t *testing.T) {
	v := visit(t)
	initial := v.grant(t)
	id := textField(t, initial, "id")
	other := textField(t, v.call(t, v.peer, "createBook", "", exampleBook, 201).body, "id")
	for _, tc := range []struct{ body, field string }{
		{`{}`, "body"}, {`{"version":1}`, "body"}, {`{"access":null}`, "access"}, {`{"access":"admin"}`, "access"},
		{`{"hold_changes":1}`, "hold_changes"}, {`{"can_create_books":null}`, "can_create_books"},
		{`{"book_ids":null}`, "book_ids"}, {`{"book_ids":[4]}`, "book_ids"},
		{fmt.Sprintf(`{"book_ids":[%q,%q]}`, v.book, v.book), "book_ids"},
		{fmt.Sprintf(`{"book_ids":[%q]}`, other), "book_ids"},
		{fmt.Sprintf(`{"book_ids":[%q]}`, core.NewID()), "book_ids"},
	} {
		wantInvalid(t, v.call(t, v.owner, "patchAIConnection", id, tc.body, 400, "If-Match", `"1"`), tc.field)
	}
	wantInvalid(t, v.call(t, v.owner, "deleteAIConnection", id, `{"hold_changes":true}`, 400, "If-Match", `"1"`), "body")
	if !reflect.DeepEqual(initial, v.grant(t)) {
		t.Fatal("rejected edit changed the grant")
	}
}

func TestMCPLiveScopeDoesNotInheritCookieOrDiscloseUnselectedBooks(t *testing.T) {
	v := visit(t)
	id := textField(t, v.grant(t), "id")
	second := textField(t, v.call(t, v.owner, "createBook", "", exampleBook, 201).body, "id")
	hidden := v.tool(t, "get_book", object{"book_id": second}, "not_found")
	missing := v.tool(t, "get_book", object{"book_id": core.NewID()}, "not_found")
	if !reflect.DeepEqual(hidden, missing) {
		t.Fatal("unselected book leaked")
	}
	list := v.tool(t, "list_books", object{}, "")
	wantFields(t, rowsOf(t, list, "items", 1)[0], object{"id": v.book})
	wantProblem(t, v.call(t, v.owner, "getBook", second, "", 404, v.bearer()...), "not_found", nil)
	wantProblem(t, v.call(t, v.owner, "getBook", v.book, "", 401, "Authorization", "Bearer "+core.NewID()), "unauthenticated", nil)
	wantProblem(t, v.call(t, v.owner, "getBook", v.book, "", 401, append(v.bearer(), v.bearer()...)...), "unauthenticated", nil)
	wantInvalid(t, v.call(t, v.owner, "patchAIConnection", id, `{"access":"read","can_create_books":true}`, 400, "If-Match", `"1"`), "can_create_books")
	changed := v.edit(t, id, `{"access":"read","can_create_books":false}`, 1)
	wantFields(t, changed, object{"access": "read", "can_create_books": false})
	wantInvalid(t, v.call(t, v.owner, "patchAIConnection", id, `{"can_create_books":true}`, 400, "If-Match", `"2"`), "can_create_books")
	v.tools(t, false)
	v.tool(t, "get_book", object{"book_id": v.book}, "")
	v.tool(t, "add_item", object{"book_id": v.book, "date": "2026-12-01", "title": "雾川"}, "forbidden")
	v.tool(t, "create_book", object{}, "forbidden")
	wantProblem(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 403, v.bearer()...), "forbidden", nil)
	changed = v.edit(t, id, fmt.Sprintf(`{"book_ids":[%q],"access":"write","can_create_books":true}`, second), 2)
	wantInvalid(t, v.call(t, v.owner, "patchAIConnection", id, `{"access":"read"}`, 400, "If-Match", `"3"`), "can_create_books")
	wantFields(t, changed, object{"access": "write", "book_ids": []any{second}})
	v.tools(t, true)
	v.tool(t, "get_book", object{"book_id": v.book}, "not_found")
	v.tool(t, "get_book", object{"book_id": second}, "")
	written := v.call(t, browser{}, "createItem", second, itineraryItem, 201, v.bearer()...)
	group := v.call(t, v.owner, "getChangeSet", second+"/"+written.header.Get("X-Change-Set"), "", 200)
	wantFields(t, obj(t, group.body["actor"]), object{"via": "mcp", "ai_connection_id": id})
	changed = v.edit(t, id, `{"book_ids":[]}`, 3)
	wantFields(t, changed, object{"book_ids": []any{}})
	rowsOf(t, v.tool(t, "list_books", object{}, ""), "items", 0)
}

func TestMCPDisconnectRevokesBothTokensAndStillAllowsWebUse(t *testing.T) {
	v := visit(t)
	id := textField(t, v.grant(t), "id")
	v.call(t, browser{}, "getBook", v.book, "", 200, v.bearer()...)
	v.call(t, v.owner, "deleteAIConnection", id, "", 204, "If-Match", `"1"`)
	rowsOf(t, v.call(t, v.owner, "listAIConnections", "", "", 200).body, "items", 0)
	wantProblem(t, v.call(t, v.owner, "getBook", v.book, "", 401, v.bearer()...), "unauthenticated", nil)
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/mcp", nil)
	r.Header.Set("Authorization", "Bearer "+v.access)
	w := httptest.NewRecorder()
	v.handler.ServeHTTP(w, r)
	if w.Code != 401 || !strings.Contains(w.Header().Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Fatal("MCP accepted a disconnected grant")
	}
	var n int
	err := v.pool.QueryRow(t.Context(), `SELECT count(*) FROM tp_oauth_tokens WHERE connection_id=$1`, id).Scan(&n)
	if err != nil || n != 0 {
		t.Fatal("access or refresh credential persisted after disconnect")
	}
	v.call(t, v.owner, "getBook", v.book, "", 200)
	v.cleanLogs(t)
}

func TestMCPHumanOnlyCallsFailInProtocolAndREST(t *testing.T) {
	v := visit(t)
	for _, name := range strings.Fields("confirm_transfer set_final_snapshot restore_snapshot invite_member close_invite set_share revoke_share remove_member delete_book list_ai_connections patch_ai_connection delete_ai_connection confirm_change_set discard_change_set") {
		v.tool(t, name, object{"book_id": v.book}, "human_only")
	}
	saved := v.call(t, v.owner, "createSnapshot", v.book, `{"name":"雾川"}`, 201)
	snap := v.book + "/" + textField(t, saved.body, "id")
	for _, q := range []identityRequest{
		{"getMe", "", "", ""}, {"listAttention", "", "", ""},
		{"devLogin", "", `{"name":"团团"}`, ""}, {"logout", "", "", ""},
		{"getInvite", v.book, "", ""}, {"setInvite", v.book, `{"enabled":false}`, ""},
		{"setFinalSnapshot", snap, "", ""}, {"restoreSnapshot", snap, "", ""},
		{"requestBookDeletion", v.book, "", `"1"`}, {"requestMemberRemoval", v.book + "/" + v.member, "", `"1"`},
		{"confirmTransfer", v.book + "/" + core.NewID(), "", `"1"`},
		{"confirmChangeSet", v.book + "/" + saved.header.Get("X-Change-Set"), "", ""},
		{"discardChangeSet", v.book + "/" + saved.header.Get("X-Change-Set"), "", ""},
	} {
		headers := v.bearer()
		if q.version != "" {
			headers = append(headers, "If-Match", q.version)
		}
		wantProblem(t, v.call(t, v.owner, q.op, q.ids, q.body, 403, headers...), "human_only", nil)
	}
}
