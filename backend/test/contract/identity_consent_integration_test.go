//go:build integration

package contract_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func approvalAlert(book, kind, target, subject, actor string) object {
	return object{
		"kind": "approval_needed", "subject": subject, "actor_member_id": actor, "date": nil,
		"target": object{"book_id": book, "type": kind, "id": target},
	}
}

func wantAttention(t *testing.T, s *site, viewer browser, alerts ...object) {
	t.Helper()
	r := s.call(t, viewer, "listAttention", "", "", 200)
	items := make([]any, len(alerts))
	for i, alert := range alerts {
		items[i] = alert
	}
	wantFields(t, r.body, object{"next_cursor": nil, "items": items})
}

func TestIdentityRemovalRequiresThirdMemberAndRevokesOldInvitation(t *testing.T) {
	s := devSite(t)
	a, b, c := s.login(t, "阿树"), s.login(t, "小禾"), s.login(t, "团团")
	book := s.call(t, a, "createBook", "", exampleBook, 201)
	id, creator := textField(t, book.body, "id"), textField(t, book.body, "me")
	target := id + "/" + creator
	token := openInvite(t, s, a, id)
	author := textField(t, s.call(t, b, "acceptInvite", token, "", 201).body, "member_id")
	wantProblem(t, s.call(t, a, "requestMemberRemoval", target, "", 403, "If-Match", `"1"`), "forbidden", nil)
	wantProblem(t, s.call(t, b, "requestMemberRemoval", target, "", 409, "If-Match", `"1"`), "needs_second_approval", nil)
	approver := textField(t, s.call(t, c, "acceptInvite", token, "", 201).body, "member_id")
	pending := s.call(t, b, "requestMemberRemoval", target, "", 200, "If-Match", `"1"`)
	wantFields(t, pending.body, object{"id": creator, "version": 2, "status": "active", "updated_by_member_id": author})
	wantFields(t, obj(t, pending.body["pending_removal"]), object{"requested_by_member_id": author, "requested_at": pending.body["updated_at"]})
	wantFields(t, rowsOf(t, s.call(t, c, "listMembers", id, "", 200).body, "items", 3)[0], pending.body)
	wantAttention(t, s, a)
	wantAttention(t, s, b)
	wantAttention(t, s, c, approvalAlert(id, "member", creator, "阿树", author))
	wantRule(t, s.call(t, b, "requestMemberRemoval", target, "", 422, "If-Match", `"2"`), "pending_request_exists")
	for _, voter := range []browser{a, b} {
		wantProblem(t, s.call(t, voter, "approveMemberRemoval", target, "", 409, "If-Match", `"2"`), "needs_second_approval", nil)
	}
	wantProblem(t, s.call(t, c, "cancelMemberRemoval", target, "", 403, "If-Match", `"2"`), "forbidden", nil)
	wantProblem(t, s.call(t, c, "approveMemberRemoval", target, "", 409, "If-Match", `"1"`), "version_conflict", object{"current": pending.body})
	s.call(t, b, "cancelMemberRemoval", target, "", 204, "If-Match", `"2"`)
	wantAttention(t, s, c)
	canceled := rowsOf(t, s.call(t, c, "listMembers", id, "", 200).body, "items", 3)[0]
	wantFields(t, canceled, object{"id": creator, "version": 3, "pending_removal": nil, "status": "active"})
	wantRule(t, s.call(t, c, "approveMemberRemoval", target, "", 422, "If-Match", `"3"`), "no_pending_request")
	s.call(t, b, "requestMemberRemoval", target, "", 200, "If-Match", `"3"`)
	removed := s.call(t, c, "approveMemberRemoval", target, "", 200, "If-Match", `"4"`)
	wantFields(t, removed.body, object{"id": creator, "status": "removed", "version": 5, "pending_removal": nil, "updated_by_member_id": approver})
	wantFields(t, rowsOf(t, s.call(t, b, "listMembers", id, "", 200).body, "items", 3)[0], removed.body)
	rowsOf(t, s.call(t, b, "getBook", id, "", 200).body, "members", 2)
	wantProblem(t, s.call(t, a, "getBook", id, "", 404), "not_found", nil)
	rowsOf(t, s.call(t, a, "listBooks", "", "", 200).body, "items", 0)
	wantFields(t, s.call(t, b, "getInvite", id, "", 200).body, object{"enabled": false, "url": nil})
	rejectOldLink(t, s, a, token)
	wantAttention(t, s, c)
}

func TestIdentityDeletionCancellationAndApprovalRetryThenRestore(t *testing.T) {
	s := devSite(t)
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	book := s.call(t, a, "createBook", "", exampleBook, 201)
	id, author := textField(t, book.body, "id"), textField(t, book.body, "me")
	token := openInvite(t, s, a, id)
	peer := textField(t, s.call(t, b, "acceptInvite", token, "", 201).body, "member_id")
	pending := s.call(t, a, "requestBookDeletion", id, "", 200, "If-Match", `"1"`)
	wantFields(t, pending.body, object{"version": 2, "updated_by_member_id": author})
	wantFields(t, obj(t, pending.body["pending_deletion"]), object{"requested_by_member_id": author, "requested_at": pending.body["updated_at"]})
	view := obj(t, s.call(t, b, "getBook", id, "", 200).body["book"])
	wantFields(t, view, object{"pending_deletion": pending.body["pending_deletion"], "me": peer})
	wantAttention(t, s, a)
	wantAttention(t, s, b, approvalAlert(id, "book", id, "示例之旅", author))
	wantProblem(t, s.call(t, a, "approveBookDeletion", id, "", 409, "If-Match", `"2"`), "needs_second_approval", nil)
	wantProblem(t, s.call(t, b, "approveBookDeletion", id, "", 409, "If-Match", `"1"`), "version_conflict", object{"current": view})
	wantRule(t, s.call(t, a, "requestBookDeletion", id, "", 422, "If-Match", `"2"`), "pending_request_exists")
	wantInvalid(t, s.call(t, a, "cancelBookDeletion", id, "", 400), "If-Match")
	wantProblem(t, s.call(t, b, "cancelBookDeletion", id, "", 403, "If-Match", `"2"`), "forbidden", nil)
	canceled := s.call(t, a, "cancelBookDeletion", id, "", 200, "If-Match", `"2"`)
	wantFields(t, canceled.body, object{"pending_deletion": nil, "version": 3})
	wantAttention(t, s, b)
	wantRule(t, s.call(t, b, "approveBookDeletion", id, "", 422, "If-Match", `"3"`), "no_pending_request")
	s.call(t, a, "requestBookDeletion", id, "", 200, "If-Match", `"3"`)
	approve := func() reply {
		t.Helper()
		return s.call(t, b, "approveBookDeletion", id, "", 200, "If-Match", `"4"`, "Idempotency-Key", "approve")
	}
	deleted := approve()
	wantFields(t, deleted.body, object{"version": 5, "pending_deletion": nil, "updated_by_member_id": peer})
	wantReplay(t, deleted, approve())
	wantAttention(t, s, b)
	rejectOldLink(t, s, b, token)
	wantInvalid(t, s.call(t, a, "cancelBookDeletion", id, "", 400, "If-Match", `"4"`), "If-Match")
	for _, c := range []browser{a, b} {
		wantProblem(t, s.call(t, c, "getBook", id, "", 404), "not_found", nil)
		entry := rowsOf(t, s.call(t, c, "listBooks", "", "", 200).body, "items", 1)[0]
		wantFields(t, entry, object{"id": id, "deleted_at": deleted.body["updated_at"], "pending_deletion": nil, "version": 5})
	}
	restored := s.call(t, b, "cancelBookDeletion", id, "", 200)
	wantFields(t, restored.body, object{"pending_deletion": nil, "version": 6, "me": peer, "updated_by_member_id": peer})
	wantFields(t, obj(t, s.call(t, b, "getBook", id, "", 200).body["book"]), restored.body)
	wantFields(t, rowsOf(t, s.call(t, a, "listBooks", "", "", 200).body, "items", 1)[0], object{"id": id, "deleted_at": nil})
}

func TestIdentitySingleVoterDeletionRetryAndSevenDayExpiry(t *testing.T) {
	s := devSite(t)
	a := s.login(t, "阿树")
	body := strings.TrimSuffix(exampleBook, "}") + `,"member_names":["团团"]}`
	id := textField(t, s.call(t, a, "createBook", "", body, 201).body, "id")
	request := func(status int) reply {
		t.Helper()
		return s.call(t, a, "requestBookDeletion", id, "", status, "If-Match", `"1"`, "Idempotency-Key", "delete")
	}
	deleted := request(200)
	wantFields(t, deleted.body, object{"id": id, "version": 2, "pending_deletion": nil})
	wantReplay(t, deleted, request(200))
	wantProblem(t, s.call(t, a, "getBook", id, "", 404), "not_found", nil)
	entry := rowsOf(t, s.call(t, a, "listBooks", "", "", 200).body, "items", 1)[0]
	wantFields(t, entry, object{"deleted_at": deleted.body["updated_at"], "version": 2})
	// Age only this test's already-deleted row. Keep the replay live to
	// check that it cannot return the book once the recovery window closes.
	age := func(hours int) {
		t.Helper()
		tag, err := s.pool.Exec(t.Context(), `UPDATE tp_books SET deleted_at=now()-$2::int*interval '1 hour'
 WHERE book_id=$1 AND deleted_at IS NOT NULL`, id, hours)
		testdb.Require(t, err)
		if tag.RowsAffected() != 1 {
			t.Fatal("expected one deleted book")
		}
	}
	age(167)
	wantFields(t, rowsOf(t, s.call(t, a, "listBooks", "", "", 200).body, "items", 1)[0], object{"id": id})
	wantReplay(t, deleted, request(200))
	age(168)
	rowsOf(t, s.call(t, a, "listBooks", "", "", 200).body, "items", 0)
	wantProblem(t, s.call(t, a, "cancelBookDeletion", id, "", 404), "not_found", nil)
	wantProblem(t, request(404), "not_found", nil)
}

func TestIdentityApprovalPagesRequireCurrentlyVisibleCursor(t *testing.T) {
	s := devSite(t)
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	var ids, authors [2]string
	for i := range ids {
		book := s.call(t, a, "createBook", "", exampleBook, 201)
		ids[i], authors[i] = textField(t, book.body, "id"), textField(t, book.body, "me")
		token := openInvite(t, s, a, ids[i])
		s.call(t, b, "acceptInvite", token, "", 201)
		s.call(t, a, "requestBookDeletion", ids[i], "", 200, "If-Match", `"1"`)
	}
	if ids[0] > ids[1] {
		ids[0], ids[1] = ids[1], ids[0]
		authors[0], authors[1] = authors[1], authors[0]
	}
	first := s.call(t, b, "listAttention", "?limit=1", "", 200)
	wantFields(t, rowsOf(t, first.body, "items", 1)[0], approvalAlert(ids[0], "book", ids[0], "示例之旅", authors[0]))
	query := "?limit=1&cursor=" + textField(t, first.body, "next_cursor")
	last := s.call(t, b, "listAttention", query, "", 200)
	wantFields(t, rowsOf(t, last.body, "items", 1)[0], approvalAlert(ids[1], "book", ids[1], "示例之旅", authors[1]))
	wantFields(t, last.body, object{"next_cursor": nil})
	invalidCursor := func(viewer browser) {
		t.Helper()
		r := s.request(t, viewer, "listAttention", query, "")
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, r)
		s.queryError(t, w, "cursor")
	}
	invalidCursor(a)
	s.call(t, a, "cancelBookDeletion", ids[0], "", 200, "If-Match", `"2"`)
	invalidCursor(b)
	wantAttention(t, s, b, approvalAlert(ids[1], "book", ids[1], "示例之旅", authors[1]))
}
