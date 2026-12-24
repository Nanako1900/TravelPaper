//go:build integration

package contract_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func (v *sdkVisit) inviteFromPeer(t *testing.T) string {
	t.Helper()
	link := v.call(t, v.peer, "setInvite", v.book, `{"enabled":true,"rotate":true}`, 200)
	return strings.TrimPrefix(textField(t, link.body, "url"), v.local.URL+"/join/")
}

func (v *sdkVisit) requireReselection(t *testing.T) {
	t.Helper()
	v.call(t, v.owner, "getBook", v.book, "", 200)
	t.Run("read", func(t *testing.T) {
		wantProblem(t, v.call(t, browser{}, "getBook", v.book, "", 404, v.bearer()...), "not_found", nil)
	})
	t.Run("write", func(t *testing.T) {
		wantProblem(t, v.call(t, browser{}, "createItem", v.book, itineraryItem, 404, v.bearer()...), "not_found", nil)
	})
	v.tool(t, "get_book", object{"book_id": v.book}, "not_found")
	v.tool(t, "add_item", object{"book_id": v.book, "date": "2026-12-01", "title": "雾川"}, "not_found")
	v.reselectBook(t)
	v.call(t, browser{}, "getBook", v.book, "", 200, v.bearer()...)
	v.call(t, browser{}, "createItem", v.book, itineraryItem, 201, v.bearer()...)
}

func (v *sdkVisit) reselectBook(t *testing.T) {
	t.Helper()
	c := v.grant(t)
	wantFields(t, c, object{"book_ids": []any{}, "version": 2, "access": "write"})
	scope := fmt.Sprintf(`{"book_ids":[%q]}`, v.book)
	id := textField(t, c, "id")
	stale := v.call(t, v.owner, "patchAIConnection", id, scope, 409, "If-Match", `"1"`)
	wantProblem(t, stale, "version_conflict", object{"current": c})
	v.edit(t, id, scope, 2)
}

func TestAIScopeAfterLeaveAndRejoin(t *testing.T) {
	v := visit(t)
	wantFields(t, v.grant(t), object{"book_ids": []any{v.book}, "access": "write", "version": 1})
	v.call(t, browser{}, "getBook", v.book, "", 200, v.bearer()...)
	v.call(t, v.owner, "leaveBook", v.book, "", 200, "If-Match", `"1"`)
	wantProblem(t, v.call(t, browser{}, "getBook", v.book, "", 404, v.bearer()...), "not_found", nil)
	v.call(t, v.owner, "acceptInvite", v.inviteFromPeer(t), "", 201)
	v.requireReselection(t)
}

func TestAIScopeAfterApprovedRemovalAndRejoin(t *testing.T) {
	v := visit(t)
	third := v.login(t, "团团")
	v.call(t, third, "acceptInvite", v.inviteFromPeer(t), "", 201)
	target := v.book + "/" + v.member
	v.call(t, v.peer, "requestMemberRemoval", target, "", 200, "If-Match", `"1"`)
	wantFields(t, v.grant(t), object{"book_ids": []any{v.book}, "version": 1})
	v.call(t, third, "approveMemberRemoval", target, "", 200, "If-Match", `"2"`)
	wantFields(t, v.grant(t), object{"book_ids": []any{}, "version": 2})
	v.call(t, v.owner, "acceptInvite", v.inviteFromPeer(t), "", 201)
	v.requireReselection(t)
}

func TestAIScopeAfterUndoRemovalAndReclaim(t *testing.T) {
	v := visit(t)
	// Only an unclaimed name can be restored by undo. Reclaim the same ID.
	target := v.book + "/" + v.member
	v.call(t, v.owner, "unclaimMember", target, "", 200, "If-Match", `"1"`)
	wantFields(t, v.grant(t), object{"book_ids": []any{}, "version": 2})
	removed := v.call(t, v.peer, "requestMemberRemoval", target, "", 200, "If-Match", `"2"`)
	undo := v.call(t, v.peer, "revertChangeSet", v.book+"/"+removed.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "reverted"})
	claim := fmt.Sprintf(`{"member_id":%q}`, v.member)
	v.call(t, v.owner, "acceptInvite", v.inviteFromPeer(t), claim, 200)
	v.requireReselection(t)
}

func TestAIScopeLeaveBetweenConsentAndExchange(t *testing.T) {
	v := visit(t)
	code, _ := v.pendingGrant(t, v.owner, textField(t, v.grant(t), "id"))
	v.call(t, v.owner, "leaveBook", v.book, "", 200, "If-Match", `"1"`)
	pair := v.tokenRequest(t, code, 200)
	for _, c := range rowsOf(t, v.call(t, v.owner, "listAIConnections", "", "", 200).body, "items", 2) {
		wantFields(t, c, object{"book_ids": []any{}})
	}
	v.call(t, v.owner, "acceptInvite", v.inviteFromPeer(t), "", 201)
	bearer := "Bearer " + textField(t, pair, "access_token")
	wantProblem(t, v.call(t, browser{}, "getBook", v.book, "", 404, "Authorization", bearer), "not_found", nil)
	wantProblem(t, v.call(t, browser{}, "createItem", v.book, itineraryItem, 404, "Authorization", bearer), "not_found", nil)
}

func TestAIScopeLegacyDeparture(t *testing.T) {
	v := visit(t)
	// Simulate a pre-fix departure with both a connection and an unspent code.
	code, _ := v.pendingGrant(t, v.owner, textField(t, v.grant(t), "id"))
	_, err := v.pool.Exec(t.Context(), `UPDATE tp_members SET data = jsonb_set(data, '{status}', '"left"')
		WHERE book_id=$1 AND entity_key=$2`, v.book, v.member)
	testdb.Require(t, err)
	wantProblem(t, v.call(t, browser{}, "getBook", v.book, "", 404, v.bearer()...), "not_found", nil)
	wantFields(t, v.grant(t), object{"book_ids": []any{v.book}, "version": 1})
	v.call(t, v.owner, "acceptInvite", v.inviteFromPeer(t), "", 201)
	v.requireReselection(t)
	pair := v.tokenRequest(t, code, 200)
	bearer := "Bearer " + textField(t, pair, "access_token")
	wantProblem(t, v.call(t, browser{}, "getBook", v.book, "", 404, "Authorization", bearer), "not_found", nil)
}

func TestAIScopeOnlyRemovesDepartedBookFromThatUsersConnections(t *testing.T) {
	v := visit(t)
	id := textField(t, v.grant(t), "id")
	other := textField(t, v.call(t, v.owner, "createBook", "", exampleBook, 201).body, "id")
	v.edit(t, id, fmt.Sprintf(`{"book_ids":[%q,%q],"can_create_books":true}`, v.book, other), 1)
	second, _ := v.pendingGrant(t, v.owner, id)
	peer, _ := v.pendingGrant(t, v.peer, id)
	extraToken := "Bearer " + textField(t, v.tokenRequest(t, second, 200), "access_token")
	peerToken := "Bearer " + textField(t, v.tokenRequest(t, peer, 200), "access_token")
	v.call(t, v.owner, "leaveBook", v.book, "", 200, "If-Match", `"1"`)
	for _, c := range rowsOf(t, v.call(t, v.owner, "listAIConnections", "", "", 200).body, "items", 2) {
		if c["id"] == id {
			wantFields(t, c, object{"version": 3, "book_ids": []any{other}, "can_create_books": true})
		} else {
			wantFields(t, c, object{"version": 2, "book_ids": []any{}})
		}
	}
	v.call(t, v.owner, "acceptInvite", v.inviteFromPeer(t), "", 201)
	wantProblem(t, v.call(t, browser{}, "getBook", v.book, "", 404, "Authorization", extraToken), "not_found", nil)
	v.call(t, browser{}, "getBook", other, "", 200, v.bearer()...)
	v.call(t, browser{}, "createItem", other, itineraryItem, 201, v.bearer()...)
	v.call(t, browser{}, "getBook", v.book, "", 200, "Authorization", peerToken)
	v.call(t, browser{}, "createItem", v.book, itineraryItem, 201, "Authorization", peerToken)
	untouched := rowsOf(t, v.call(t, v.peer, "listAIConnections", "", "", 200).body, "items", 1)[0]
	wantFields(t, untouched, object{"version": 1, "book_ids": []any{v.book}})
}

func TestAIScopePreservedAcrossBookDeletionAndRestore(t *testing.T) {
	v := visit(t)
	before := v.grant(t)
	v.call(t, v.owner, "requestBookDeletion", v.book, "", 200, "If-Match", `"1"`)
	v.call(t, v.peer, "approveBookDeletion", v.book, "", 200, "If-Match", `"2"`)
	wantFields(t, v.grant(t), before)
	v.call(t, v.peer, "cancelBookDeletion", v.book, "", 200)
	wantFields(t, v.grant(t), before)
	v.call(t, browser{}, "getBook", v.book, "", 200, v.bearer()...)
	v.call(t, browser{}, "createItem", v.book, itineraryItem, 201, v.bearer()...)
}

func TestAIScopeLastMemberLeaveAndRestore(t *testing.T) {
	v := visit(t)
	v.call(t, v.peer, "leaveBook", v.book, "", 200, "If-Match", `"1"`)
	v.call(t, v.owner, "leaveBook", v.book, "", 200, "If-Match", `"1"`)
	v.call(t, v.owner, "cancelBookDeletion", v.book, "", 200)
	v.requireReselection(t)
}

func TestAIScopeFailureRollsBackDepartureAndPendingCode(t *testing.T) {
	v := visit(t)
	code, _ := v.pendingGrant(t, v.owner, textField(t, v.grant(t), "id"))
	_, err := v.pool.Exec(t.Context(), "ALTER TABLE tp_ai_connections ADD CHECK (cardinality(book_ids) > 0)")
	testdb.Require(t, err)
	v.call(t, v.owner, "leaveBook", v.book, "", 500, "If-Match", `"1"`)
	wantFields(t, v.grant(t), object{"version": 1, "book_ids": []any{v.book}})
	v.call(t, browser{}, "getBook", v.book, "", 200, v.bearer()...)
	pair := v.tokenRequest(t, code, 200)
	v.call(t, browser{}, "getBook", v.book, "", 200, "Authorization", "Bearer "+textField(t, pair, "access_token"))
}
