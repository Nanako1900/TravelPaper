//go:build integration

package contract_test

import (
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const b5Day = "2026-12-02"

func TestB5PageAndJournalAccessChecksCoverAllEightMethods(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	outsider := s.login(t, "团团")
	other := s.call(t, outsider, "createBook", "", exampleBook, 201)
	s.call(t, outsider, "getBook", textField(t, other.body, "id"), "", 200)
	first := s.call(t, a, "createPage", id, `{"title":"星原"}`, 201)
	page := id + "/" + textField(t, first.body, "id")
	day := id + "/" + b5Day
	s.call(t, a, "writeJournal", day, `{"body_md":"雾川"}`, 200)
	requests := []identityRequest{
		{"listPages", id, "", ""}, {"getPage", page, "", ""}, {"listJournals", day, "", ""},
		{"createPage", id, `{"title":"雾川"}`, ""}, {"patchPage", page, `{"title":"雾川"}`, `"1"`},
		{"movePage", page, `{"after_page_id":null}`, `"1"`}, {"deletePage", page, "", `"1"`},
		{"writeJournal", day, `{"body_md":"星原"}`, `"1"`},
	}
	for _, q := range requests {
		q.checkAccess(t, s, a, outsider)
		if q.version != "" && q.op != "writeJournal" {
			wantInvalid(t, s.call(t, a, q.op, q.ids, q.body, 400), "If-Match")
		}
	}
	s.call(t, a, "archiveBook", id, "", 200, "If-Match", `"1"`)
	for _, q := range requests {
		method, _ := s.route(t, q.op)
		if method == "GET" {
			s.call(t, a, q.op, q.ids, q.body, 200)
			continue
		}
		var headers []string
		if q.version != "" {
			headers = []string{"If-Match", q.version}
		}
		wantProblem(t, s.call(t, a, q.op, q.ids, q.body, 409, headers...), "book_archived", nil)
	}
}

func TestB5PagesRoundTripLiteralMarkdownReorderUndoAndRestore(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	const raw = `<script>1</script> **雾川** <b>星原</b> &`
	input := fmt.Sprintf(`{"title":"雾川","body_md":%q,"pinned_date":%q}`, raw, b5Day)
	first := s.call(t, a, "createPage", id, input, 201, "Idempotency-Key", "page")
	wantReplay(t, first, s.call(t, a, "createPage", id, input, 201, "Idempotency-Key", "page"))
	pid := textField(t, first.body, "id")
	path := id + "/" + pid
	wantFields(t, first.body, object{"kind": "page", "version": 1, "updated_by_member_id": me, "body_md": raw, "pinned_date": b5Day})
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, s.request(t, b, "getPage", path, ""))
	got := s.check(t, "getPage", w, 200)
	if got.header.Get("Content-Type") != "application/json" || !reflect.DeepEqual(got.body, first.body) || strings.Contains(w.Body.String(), "<script") || strings.Contains(w.Body.String(), "<b>") {
		t.Fatal("the stored text was rendered as markup or altered")
	}
	second := s.call(t, b, "createPage", id, `{"title":"星原","kind":"original"}`, 201)
	secondID := textField(t, second.body, "id")
	wantFields(t, second.body, object{"body_md": "", "kind": "original", "pinned_date": nil})
	list := func(left, right string) {
		t.Helper()
		all := s.call(t, b, "listPages", id, "", 200).body
		entries := rowsOf(t, all, "items", 2)
		if entries[0]["id"] != left || entries[1]["id"] != right || all["next_cursor"] != nil || textField(t, entries[0], "sort") >= textField(t, entries[1], "sort") {
			t.Fatal("wrong order or missing original page")
		}
	}
	list(pid, secondID)
	wantRule(t, s.call(t, b, "movePage", path, fmt.Sprintf(`{"after_page_id":%q}`, pid), 422, "If-Match", `"1"`), "invalid_move_target")
	after := fmt.Sprintf(`{"after_page_id":%q}`, secondID)
	move := func() reply {
		return s.call(t, b, "movePage", path, after, 200, "If-Match", `"1"`, "Idempotency-Key", "move")
	}
	moved := move()
	wantReplay(t, moved, move())
	wantFields(t, moved.body, object{"id": pid, "version": 2, "updated_by_member_id": peer})
	op := rowsOf(t, itineraryChange(t, s, a, id, moved), "ops", 1)[0]
	wantFields(t, op, object{"action": "move", "entity": "page", "entity_id": pid})
	list(secondID, pid)
	wantProblem(t, s.call(t, a, "patchPage", path, `{"title":"星原"}`, 409, "If-Match", `"1"`), "version_conflict", object{"current": moved.body})
	s.call(t, a, "revertChangeSet", id+"/"+moved.header.Get("X-Change-Set"), "", 200)
	list(pid, secondID)
	updated := s.call(t, a, "patchPage", path, `{"title":"星原","pinned_date":null}`, 200, "If-Match", `"3"`)
	wantFields(t, updated.body, object{"title": "星原", "pinned_date": nil, "body_md": raw, "version": 4})
	s.call(t, b, "deletePage", path, "", 204, "If-Match", `"4"`)
	wantProblem(t, s.call(t, a, "getPage", path, "", 404), "not_found", nil)
	trash := rowsOf(t, s.call(t, b, "listTrash", id, "", 200).body, "items", 1)[0]
	wantFields(t, trash, object{"entity": "page", "entity_id": pid, "deleted_by_member_id": peer})
	restored := s.call(t, a, "restoreTrashEntry", id+"/"+textField(t, trash, "id"), "", 200)
	wantFields(t, restored.body, object{"id": pid, "version": 6, "body_md": raw, "pinned_date": nil})
	if strings.Contains(s.logs.String(), raw) || strings.Contains(s.logs.String(), "<script") {
		t.Fatal("page text in log")
	}
}

func TestB5JournalVersionOwnershipAcrossSDKAndWeb(t *testing.T) {
	v := visit(t)
	path := v.book + "/" + b5Day
	peer := v.call(t, v.peer, "writeJournal", path, `{"body_md":"星原"}`, 200)
	row := rowsOf(t, peer.body, "entries", 1)[0]
	forbidden := fmt.Sprintf(`{"body_md":"雾川","member_id":%q}`, row["member_id"])
	wantInvalid(t, v.call(t, v.owner, "writeJournal", path, forbidden, 400), "body_md")
	wantProblem(t, v.call(t, v.owner, "writeJournal", path, `{"body_md":"雾川"}`, 404, "If-Match", `"1"`), "not_found", nil)
	own := v.tool(t, "write_journal", object{"book_id": v.book, "date": b5Day, "body_md": "雾川"}, "")
	wantFields(t, own, object{"member_id": v.member, "version": 1})
	day := v.call(t, v.peer, "listJournals", path, "", 200).body
	entries := rowsOf(t, day, "entries", 2)
	if !reflect.DeepEqual(entries[1], row) || entries[0]["id"] != own["id"] || entries[0]["body_md"] != "雾川" {
		t.Fatal("AI wrote for another member or join order changed")
	}
	for _, headers := range [][]string{nil, {"If-Match", `"0"`}} {
		wantProblem(t, v.call(t, v.owner, "writeJournal", path, `{"body_md":null}`, 409, headers...), "version_conflict", object{"current": entries[0]})
	}
	deleted := v.call(t, v.owner, "writeJournal", path, `{"body_md":null}`, 200, "If-Match", `"1"`)
	if !reflect.DeepEqual(deleted.body, peer.body) || deleted.header.Get("X-Change-Set") == "" {
		t.Fatal("wrong journal deleted")
	}
	noop := v.call(t, v.owner, "writeJournal", path, `{"body_md":""}`, 200)
	if noop.header.Get("X-Change-Set") != "" || !reflect.DeepEqual(noop.body, peer.body) {
		t.Fatal("clearing absent entry created a group")
	}
	undo := v.book + "/" + deleted.header.Get("X-Change-Set")
	other := v.call(t, v.peer, "revertChangeSet", undo, "", 200)
	wantFields(t, rowsOf(t, other.body, "results", 1)[0], object{"outcome": "skipped"})
	v.call(t, v.owner, "revertChangeSet", undo, "", 200)
	seen := v.tool(t, "get_day", object{"book_id": v.book, "date": b5Day}, "")
	wantFields(t, rowsOf(t, seen, "journals", 2)[0], object{"id": own["id"], "body_md": "雾川", "member_id": v.member, "version": 3})
	v.cleanLogs(t)
}

func TestB5SDKPageToolsAndRESTUseOneVersionedRecord(t *testing.T) {
	v := visit(t)
	created := v.tool(t, "upsert_page", object{"book_id": v.book, "title": "雾川", "body_md": "# 星原"}, "")
	id := textField(t, created, "id")
	wantFields(t, v.call(t, v.peer, "getPage", v.book+"/"+id, "", 200).body, object{"body_md": "# 星原", "version": 1})
	v.call(t, v.peer, "patchPage", v.book+"/"+id, `{"title":"示例之旅"}`, 200, "If-Match", `"1"`)
	listed := rowsOf(t, v.tool(t, "list_pages", object{"book_id": v.book}, ""), "items", 1)[0]
	wantFields(t, listed, object{"title": "示例之旅", "version": 2})
	if _, hasBody := listed["body_md"]; hasBody {
		t.Fatal("list_pages should omit full text")
	}
	updated := v.tool(t, "upsert_page", object{"book_id": v.book, "page_id": id, "version": 2, "body_md": "**雾川**"}, "")
	wantFields(t, updated, object{"id": id, "version": 3})
	read := v.tool(t, "get_page", object{"book_id": v.book, "page_id": id}, "")
	if !reflect.DeepEqual(read, v.call(t, v.peer, "getPage", v.book+"/"+id, "", 200).body) {
		t.Fatal("tool and web read different page data")
	}
	v.cleanLogs(t)
}
