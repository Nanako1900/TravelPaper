//go:build integration

package contract_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIdentityBookCreationLibraryAndOverview(t *testing.T) {
	s := devSite(t)
	a := s.login(t, "阿树")
	body := strings.TrimSuffix(exampleBook, "}") + `,"member_names":["小禾","团团"]}`
	created := s.call(t, a, "createBook", "", body, 201, "Idempotency-Key", "new-book")
	wantReplay(t, created, s.call(t, a, "createBook", "", body, 201, "Idempotency-Key", "new-book"))
	wantRule(t, s.call(t, a, "createBook", "", exampleBook, 422, "Idempotency-Key", "new-book"), "idempotency_key_reused")
	id, me := textField(t, created.body, "id"), textField(t, created.body, "me")
	wantFields(t, created.body, object{
		"book_id": id, "title": "示例之旅", "start_date": "2026-12-01", "end_date": "2026-12-05",
		"timezone": "Asia/Tokyo", "local_currency": "JPY", "settle_currency": "CNY", "cover_photo_id": nil,
		"archived": false, "pending_deletion": nil, "baseline": nil, "version": 1, "updated_by_member_id": me,
	})
	list := s.call(t, a, "listBooks", "", "", 200)
	wantFields(t, list.body, object{"next_cursor": nil})
	entry := rowsOf(t, list.body, "items", 1)[0]
	wantFields(t, entry, created.body)
	wantFields(t, entry, object{"deleted_at": nil})
	overview := s.call(t, a, "getBook", id, "", 200)
	wantFields(t, obj(t, overview.body["book"]), created.body)
	wantFields(t, obj(t, overview.body["counts"]), object{"inbox": 0, "bookings_total": 0, "bookings_todo": 0})
	for i, day := range rowsOf(t, overview.body, "days", 5) {
		wantFields(t, day, object{"date": fmt.Sprintf("2026-12-%02d", i+1), "version": 0, "drift": 0, "item_count": 0})
	}
	members := rowsOf(t, overview.body, "members", 3)
	cards := rowsOf(t, entry, "members", 3)
	wantFields(t, members[0], object{"id": me})
	for i, name := range []string{"阿树", "小禾", "团团"} {
		wantFields(t, members[i], object{
			"name": name, "order": i + 1, "color": i, "claimed": i == 0, "avatar_url": nil, "book_id": id,
			"status": "active", "pending_removal": nil, "version": 1, "updated_by_member_id": me,
		})
		wantFields(t, members[i], cards[i])
	}
}

func TestIdentityBookPatchPreservesSettingsAndReportsLatestToPeer(t *testing.T) {
	s := devSite(t)
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	book := s.call(t, a, "createBook", "", exampleBook, 201)
	id := textField(t, book.body, "id")
	token := openInvite(t, s, a, id)
	joined := s.call(t, b, "acceptInvite", token, "", 201)
	const patch = `{"title":"示例之旅·雾川","end_date":"2026-12-03"}`
	wantInvalid(t, s.call(t, b, "patchBook", id, patch, 400), "If-Match")
	changed := s.call(t, b, "patchBook", id, patch, 200, "If-Match", `"1"`)
	wantFields(t, changed.body, object{
		"title": "示例之旅·雾川", "start_date": "2026-12-01", "end_date": "2026-12-03", "timezone": "Asia/Tokyo",
		"local_currency": "JPY", "settle_currency": "CNY", "version": 2,
		"me": joined.body["member_id"], "updated_by_member_id": joined.body["member_id"],
	})
	view := s.call(t, a, "getBook", id, "", 200)
	current := obj(t, view.body["book"])
	wantFields(t, current, object{"me": book.body["me"], "updated_by_member_id": joined.body["member_id"], "version": 2, "title": "示例之旅·雾川"})
	rowsOf(t, view.body, "days", 3)
	const another = `{"title":"示例之旅·星原"}`
	wantProblem(t, s.call(t, a, "patchBook", id, another, 409, "If-Match", `"1"`), "version_conflict", object{"current": current})
	group := changed.header.Get("X-Change-Set")
	foreign := s.call(t, a, "patchBook", id, another, 403, "If-Match", `"2"`, "X-Change-Set", group)
	wantProblem(t, foreign, "forbidden", nil)
	saved := s.call(t, b, "patchBook", id, another, 200, "If-Match", `"2"`, "X-Change-Set", group)
	if saved.header.Get("X-Change-Set") != group {
		t.Fatal("writer could not append the edit to their own change set")
	}
	wantFields(t, saved.body, object{"version": 3, "title": "示例之旅·星原"})
}

func TestIdentityInvalidBookFieldsAndRangesLeaveNoPartialWrites(t *testing.T) {
	s := devSite(t)
	a := s.login(t, "阿树")
	for _, tc := range []struct{ from, to, field string }{
		{"示例之旅", strings.Repeat("星原", 41), "title"},
		{"2026-12-01", "2026-11-31", "start_date"},
		{"Asia/Tokyo", "Local", "timezone"},
		{"JPY", "jpy", "local_currency"},
		{"CNY", "cny", "settle_currency"},
	} {
		body := strings.Replace(exampleBook, tc.from, tc.to, 1)
		wantInvalid(t, s.call(t, a, "createBook", "", body, 400), tc.field)
	}
	for _, date := range []string{"2026-11-30", "2027-12-02"} {
		body := strings.Replace(exampleBook, "2026-12-05", date, 1)
		wantRule(t, s.call(t, a, "createBook", "", body, 422), "invalid_date_range")
	}
	duplicates := strings.TrimSuffix(exampleBook, "}") + `,"member_names":["小禾"," 小禾 "]}`
	wantRule(t, s.call(t, a, "createBook", "", duplicates, 422), "member_name_taken")
	rowsOf(t, s.call(t, a, "listBooks", "", "", 200).body, "items", 0)
	book := s.call(t, a, "createBook", "", exampleBook, 201)
	id := textField(t, book.body, "id")
	wantInvalid(t, s.call(t, a, "patchBook", id, `{"title":null}`, 400, "If-Match", `"1"`), "title")
	wantRule(t, s.call(t, a, "patchBook", id, `{"end_date":"2026-11-30"}`, 422, "If-Match", `"1"`), "invalid_date_range")
	wantFields(t, obj(t, s.call(t, a, "getBook", id, "", 200).body["book"]), book.body)
}

func TestIdentityArchivedBookReadOnlyAndActionRetries(t *testing.T) {
	s := devSite(t)
	a, b, c := s.login(t, "阿树"), s.login(t, "小禾"), s.login(t, "团团")
	id := textField(t, s.call(t, a, "createBook", "", exampleBook, 201).body, "id")
	token := openInvite(t, s, a, id)
	member := textField(t, s.call(t, b, "acceptInvite", token, "", 201).body, "member_id")
	archive := func() reply {
		t.Helper()
		return s.call(t, a, "archiveBook", id, "", 200, "If-Match", `"1"`, "Idempotency-Key", "archive")
	}
	archived := archive()
	wantFields(t, archived.body, object{"archived": true, "version": 2})
	wantReplay(t, archived, archive())
	view := obj(t, s.call(t, b, "getBook", id, "", 200).body["book"])
	wantFields(t, view, object{"archived": true, "version": 2, "me": member})
	wantProblem(t, s.call(t, b, "patchBook", id, `{"title":"雾川"}`, 409, "If-Match", `"2"`), "book_archived", nil)
	wantProblem(t, s.call(t, b, "createMember", id, `{"name":"团团"}`, 409), "book_archived", nil)
	wantProblem(t, s.call(t, b, "setInvite", id, `{"enabled":false}`, 409), "book_archived", nil)
	wantProblem(t, s.call(t, c, "acceptInvite", token, "", 409), "book_archived", nil)
	wantProblem(t, s.call(t, b, "unarchiveBook", id, "", 409, "If-Match", `"1"`), "version_conflict", object{"current": view})
	unarchive := func() reply {
		t.Helper()
		return s.call(t, b, "unarchiveBook", id, "", 200, "If-Match", `"2"`, "Idempotency-Key", "unarchive")
	}
	live := unarchive()
	wantFields(t, live.body, object{"archived": false, "version": 3, "updated_by_member_id": member})
	wantReplay(t, live, unarchive())
	wantReplay(t, archived, archive())
	wantFields(t, obj(t, s.call(t, b, "getBook", id, "", 200).body["book"]), live.body)
	s.call(t, c, "acceptInvite", token, "", 201)
}

func TestIdentityMemberCapacityAndPageBoundaries(t *testing.T) {
	s := devSite(t)
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	names := []string{`"小禾"`}
	for i := 2; i <= 12; i++ {
		names = append(names, fmt.Sprintf(`"团团·%d"`, i))
	}
	input := func(n int) string {
		return strings.TrimSuffix(exampleBook, "}") + `,"member_names":[` + strings.Join(names[:n], ",") + "]}"
	}
	wantInvalid(t, s.call(t, a, "createBook", "", input(12), 400), "member_names")
	book := s.call(t, a, "createBook", "", input(11), 201)
	id := textField(t, book.body, "id")
	token := openInvite(t, s, a, id)
	wantRule(t, s.call(t, a, "createMember", id, `{"name":"团团"}`, 422), "member_limit")
	wantRule(t, s.call(t, b, "acceptInvite", token, "", 422), "member_limit")
	first := s.call(t, a, "listMembers", id+"?limit=2", "", 200)
	rows := rowsOf(t, first.body, "items", 2)
	member := textField(t, rows[1], "id")
	wantFields(t, rows[0], object{"id": book.body["me"], "order": 1})
	wantFields(t, rows[1], object{"name": "小禾", "claimed": false, "order": 2})
	tail := s.call(t, a, "listMembers", id+"?cursor="+textField(t, first.body, "next_cursor"), "", 200)
	wantFields(t, tail.body, object{"next_cursor": nil})
	for i, m := range rowsOf(t, tail.body, "items", 10) {
		wantFields(t, m, object{"order": i + 3, "claimed": false})
	}
	r := s.request(t, a, "listMembers", id+"?cursor="+id, "")
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	s.queryError(t, w, "cursor")
	claim := s.call(t, b, "acceptInvite", token, fmt.Sprintf(`{"member_id":%q}`, member), 200)
	wantFields(t, claim.body, object{"book_id": id, "member_id": member})
	rowsOf(t, s.call(t, b, "listMembers", id, "", 200).body, "items", 12)
}

func TestIdentityRejoiningCannotReplayPreviousMembersBookOrNameCreation(t *testing.T) {
	s := devSite(t)
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	create := func(status int) reply {
		t.Helper()
		return s.call(t, a, "createBook", "", exampleBook, status, "Idempotency-Key", "open")
	}
	first := create(201)
	id := textField(t, first.body, "id")
	token := openInvite(t, s, a, id)
	s.call(t, b, "acceptInvite", token, "", 201)
	add := func(status int) reply {
		t.Helper()
		return s.call(t, a, "createMember", id, `{"name":"团团"}`, status, "Idempotency-Key", "add")
	}
	name := add(201)
	wantReplay(t, first, create(201))
	wantReplay(t, name, add(201))
	s.call(t, a, "leaveBook", id, "", 200, "If-Match", `"1"`)
	wantProblem(t, create(404), "not_found", nil)
	wantProblem(t, add(404), "not_found", nil)
	rejoined := s.call(t, a, "acceptInvite", token, "", 201)
	if rejoined.body["member_id"] == first.body["me"] {
		t.Fatal("rejoined account retained its departed member identity")
	}
	wantProblem(t, create(404), "not_found", nil)
	wantProblem(t, add(404), "not_found", nil)
	overview := s.call(t, a, "getBook", id, "", 200)
	wantFields(t, obj(t, overview.body["book"]), object{"me": rejoined.body["member_id"]})
	wantFields(t, rowsOf(t, overview.body, "members", 3)[1], name.body)
	rowsOf(t, s.call(t, a, "listBooks", "", "", 200).body, "items", 1)
}
