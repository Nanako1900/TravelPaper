//go:build integration

package contract_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestB6RemoveReferencedUnclaimedNameWithoutASecondVoter(t *testing.T) {
	s, owner, book, me := newItinerary(t)
	name := s.call(t, owner, "createMember", book, `{"name":"团团"}`, 201)
	id := textField(t, name.body, "id")
	item := s.call(t, owner, "createItem", book, fmt.Sprintf(`{"date":"2026-12-01","title":"雾川","participant_ids":[%q]}`, id), 201)
	cost := s.call(t, owner, "createExpense", book, ledgerExpense, 201)
	wantEqualExpense(t, cost.body, me, id, me, 200)
	checkHistory := func() {
		t.Helper()
		path := book + "/" + textField(t, item.body, "id")
		wantFields(t, s.call(t, owner, "getItem", path, "", 200).body, item.body)
		path = book + "/" + textField(t, cost.body, "id")
		wantFields(t, s.call(t, owner, "getExpense", path, "", 200).body, cost.body)
	}
	remove := func(who browser, status int) reply {
		t.Helper()
		return s.call(t, who, "requestMemberRemoval", book+"/"+id, "", status, "If-Match", `"1"`, "Idempotency-Key", "remove-placeholder")
	}
	other := s.login(t, "小禾")
	wantProblem(t, remove(other, 404), "not_found", nil)
	token := openInvite(t, s, owner, book)
	removed := remove(owner, 200)
	wantReplay(t, removed, remove(owner, 200))
	wantFields(t, removed.body, object{"status": "removed", "claimed": false, "version": 2, "pending_removal": nil})
	wantFields(t, rowsOf(t, itineraryChange(t, s, owner, book, removed), "ops", 1)[0], object{"action": "update", "entity": "member", "entity_id": id})
	rowsOf(t, s.call(t, owner, "getBook", book, "", 200).body, "members", 1)
	wantFields(t, rowsOf(t, s.call(t, owner, "listMembers", book, "", 200).body, "items", 2)[1], removed.body)
	rowsOf(t, s.call(t, other, "getInviteCover", token, "", 200).body, "unclaimed", 0)
	checkHistory()
	revert := func(change reply) reply {
		t.Helper()
		out := s.call(t, owner, "revertChangeSet", book+"/"+change.header.Get("X-Change-Set"), "", 200)
		wantFields(t, rowsOf(t, out.body, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
		return out
	}
	inverse := revert(removed)
	wantFields(t, rowsOf(t, s.call(t, owner, "getBook", book, "", 200).body, "members", 2)[1], object{"id": id, "status": "active", "claimed": false, "version": 3})
	checkHistory()
	revert(inverse)
	checkHistory()
	wantFields(t, rowsOf(t, s.call(t, owner, "listMembers", book, "", 200).body, "items", 2)[1], object{"id": id, "status": "removed", "version": 4})
	s.call(t, other, "acceptInvite", token, "", 201)
	added := s.call(t, owner, "createMember", book, `{"name":"团团"}`, 201)
	byPeer := s.call(t, other, "requestMemberRemoval", book+"/"+textField(t, added.body, "id"), "", 200, "If-Match", `"1"`)
	wantFields(t, byPeer.body, object{"pending_removal": nil, "status": "removed", "claimed": false})
	wantProblem(t, s.call(t, other, "requestMemberRemoval", book+"/"+me, "", 409, "If-Match", `"1"`), "needs_second_approval", nil)
	t.Log("single voter removed an unclaimed name in one operation, undo and redo kept item participants and expense shares. Another member removed a placeholder, but not a claimed account")
}

func TestB6MemberInputsTrimBeforeLengthAndRejectControls(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	name := strings.Repeat("小禾", 10)
	padded := "　" + name + " "
	member := s.call(t, owner, "createMember", book, fmt.Sprintf(`{"name":%q}`, padded), 201)
	wantFields(t, member.body, object{"name": name})
	target := book + "/" + textField(t, member.body, "id")
	for _, raw := range []string{"团\\n团", "团团\\t", "\\u200b团团", "团\\u2028团", "团团\\u2029",
		"\\u3164", "\\ufe0f", "\\u200d \\u034f\\u3000\\u200c",
		"\\u061c小禾", "小禾\\u200e", "团\\u202e团", "团团\\u2069", name + "树"} {
		input := `{"name":"` + raw + `"}`
		wantInvalid(t, s.call(t, browser{}, "devLogin", "", input, 400), "name")
		wantInvalid(t, s.call(t, owner, "patchMember", target, input, 400, "If-Match", `"1"`), "name")
		wantInvalid(t, s.call(t, owner, "createMember", book, input, 400), "name")
		in := strings.TrimSuffix(exampleBook, "}") + `,"member_names":["` + raw + `"]}`
		wantInvalid(t, s.call(t, owner, "createBook", "", in, 400), "member_names")
	}
	renamed := s.call(t, owner, "patchMember", target, `{"name":"  团团👩‍🚀  "}`, 200, "If-Match", `"1"`)
	wantFields(t, renamed.body, object{"version": 2, "name": "团团👩‍🚀"})
	created := s.call(t, owner, "createMember", book, `{"name":" 小禾❤️ "}`, 201)
	wantFields(t, created.body, object{"name": "小禾❤️"})
	rowsOf(t, s.call(t, owner, "listBooks", "", "", 200).body, "items", 1)
}

func TestB6MCPBookMemberNamesPreserveEmojiAndRejectControls(t *testing.T) {
	v := visit(t)
	v.edit(t, textField(t, v.grant(t), "id"), `{"can_create_books":true}`, 1)
	var input object
	if err := json.Unmarshal([]byte(exampleBook), &input); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"\t小禾", "团团\n", "小\u200b禾", "\u202e小禾", "\u3164", "\ufe0f", "\u200d \u034f\u3000\u200c"} {
		input["member_names"] = []string{name}
		v.tool(t, "create_book", input, "invalid_request")
	}
	input["member_names"] = []string{"团\u200c团", "团团"}
	wantRule(t, reply{body: v.tool(t, "create_book", input, "rule_violation")}, "member_name_taken")
	input["member_names"] = []string{" 小禾❤️ ", "团团👩‍🚀"}
	id := textField(t, v.tool(t, "create_book", input, ""), "id")
	members := rowsOf(t, v.tool(t, "get_book", object{"book_id": id}, ""), "members", 3)
	wantFields(t, members[1], object{"name": "小禾❤️", "claimed": false})
	wantFields(t, members[2], object{"name": "团团👩‍🚀", "claimed": false})
	rowsOf(t, v.call(t, v.owner, "listBooks", "", "", 200).body, "items", 2)
}

func TestB6LastDepartureIsRecoverableOnlyByThatAccountForSevenDays(t *testing.T) {
	v := visit(t)
	placeholder := v.call(t, v.owner, "createMember", v.book, `{"name":"团团"}`, 201)
	v.call(t, v.peer, "leaveBook", v.book, "", 200, "If-Match", `"1"`)
	rowsOf(t, v.call(t, v.owner, "getBook", v.book, "", 200).body, "members", 2)
	leave := func(key, version string, status int) reply {
		t.Helper()
		return v.call(t, v.owner, "leaveBook", v.book, "", status, "If-Match", version, "Idempotency-Key", key)
	}
	left := leave("last", `"1"`, 200)
	wantFields(t, left.body, object{"id": v.member, "status": "left", "version": 2, "claimed": true})
	wantReplay(t, left, leave("last", `"1"`, 200))
	wantProblem(t, leave("different", `"1"`, 404), "not_found", nil)
	for _, who := range []browser{v.owner, v.peer} {
		wantProblem(t, v.call(t, who, "getBook", v.book, "", 404), "not_found", nil)
		wantProblem(t, v.call(t, who, "listMembers", v.book, "", 404), "not_found", nil)
	}
	wantProblem(t, v.call(t, v.peer, "cancelBookDeletion", v.book, "", 404), "not_found", nil)
	rowsOf(t, v.call(t, v.peer, "listBooks", "", "", 200).body, "items", 0)
	rowsOf(t, v.call(t, v.owner, "listBooks", "", "", 200, v.bearer()...).body, "items", 0)
	wantProblem(t, v.call(t, v.owner, "getBook", v.book, "", 404, v.bearer()...), "not_found", nil)
	entry := rowsOf(t, v.call(t, v.owner, "listBooks", "", "", 200).body, "items", 1)[0]
	wantFields(t, entry, object{"id": v.book, "me": v.member, "version": 2, "deleted_at": left.body["updated_at"]})
	cards := rowsOf(t, entry, "members", 2)
	wantFields(t, cards[0], object{"id": v.member, "claimed": true})
	wantFields(t, cards[1], object{"id": placeholder.body["id"], "claimed": false})
	restored := v.call(t, v.owner, "cancelBookDeletion", v.book, "", 200)
	wantFields(t, restored.body, object{"id": v.book, "me": v.member, "version": 3, "pending_deletion": nil})
	wantFields(t, rowsOf(t, v.call(t, v.owner, "getBook", v.book, "", 200).body, "members", 2)[0], object{"id": v.member, "status": "active", "version": 3})
	wantProblem(t, v.call(t, v.peer, "getBook", v.book, "", 404), "not_found", nil)
	for _, change := range []reply{left, restored} {
		detail := itineraryChange(t, v.site, v.owner, v.book, change)
		ops := rowsOf(t, detail, "ops", 2)
		wantFields(t, ops[0], object{"entity": "member", "entity_id": v.member})
		wantFields(t, ops[1], object{"entity": "book", "entity_id": v.book})
	}
	leave("again", `"3"`, 200)
	tag, err := v.pool.Exec(t.Context(), `UPDATE tp_books SET deleted_at=now()-interval '168 hours' WHERE book_id=$1 AND deleted_at IS NOT NULL`, v.book)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("aging last departure: %v", err)
	}
	rowsOf(t, v.call(t, v.owner, "listBooks", "", "", 200).body, "items", 0)
	wantProblem(t, v.call(t, v.owner, "cancelBookDeletion", v.book, "", 404), "not_found", nil)
	wantProblem(t, leave("again", `"3"`, 404), "not_found", nil)
	purged, err := v.engine.Purge(t.Context())
	if err != nil || purged != 1 {
		t.Fatalf("purged %d after 168 hours: %v", purged, err)
	}
	var remaining int
	err = v.pool.QueryRow(t.Context(), `SELECT count(*) FROM tp_entities WHERE book_id=$1`, v.book).Scan(&remaining)
	if err != nil || remaining != 0 {
		t.Fatalf("found %d entities after purge: %v", remaining, err)
	}
	t.Log("last departure deleted book in the same group. Only the last web account recovered the original identity. At 168h restore and replay returned 404 and purge left zero entities")
	v.cleanLogs(t)
}
