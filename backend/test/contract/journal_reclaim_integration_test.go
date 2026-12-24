//go:build integration

package contract_test

import (
	"fmt"
	"strings"
	"testing"
)

// The SDK belongs to owner (阿树). The original author is peer (小禾).
type reclaimedJournal struct {
	*sdkVisit
	token, authorMember, path, entryID, snapshot string
	last                                         reply
}

func newReclaimedJournal(t *testing.T, deleted bool) *reclaimedJournal {
	t.Helper()
	v := visit(t)
	invite := v.call(t, v.owner, "getInvite", v.book, "", 200)
	token, ok := strings.CutPrefix(textField(t, invite.body, "url"), v.local.URL+"/join/")
	if !ok || token == "" || strings.ContainsAny(token, "/?#") {
		t.Fatal("unexpected local invitation URL")
	}
	// Keep a claimed member in the book while the SDK user releases its
	// original name. Unclaiming leaves the invitation open.
	v.call(t, v.login(t, "团团"), "acceptInvite", token, "", 201)
	v.call(t, v.owner, "unclaimMember", v.book+"/"+v.member, "", 200, "If-Match", `"1"`)
	path := v.book + "/" + b5Day
	written := v.call(t, v.peer, "writeJournal", path, `{"body_md":"雾川"}`, 200)
	entry := rowsOf(t, written.body, "entries", 1)[0]
	member := textField(t, entry, "member_id")
	wantFields(t, entry, object{"body_md": "雾川", "version": 1, "date": b5Day})
	j := &reclaimedJournal{sdkVisit: v, token: token, authorMember: member, path: path, entryID: textField(t, entry, "id")}
	j.snapshot = saveSnapshot(t, v.site, v.peer, v.book)
	j.last = v.call(t, v.peer, "writeJournal", path, `{"body_md":"星原"}`, 200, "If-Match", `"1"`)
	wantFields(t, rowsOf(t, j.last.body, "entries", 1)[0], object{
		"id": j.entryID, "member_id": member, "body_md": "星原", "version": 2,
	})
	if deleted {
		j.last = v.call(t, v.peer, "writeJournal", path, `{"body_md":null}`, 200, "If-Match", `"2"`)
		rowsOf(t, j.last.body, "entries", 0)
	}
	j.reclaim(t, v.peer, v.owner, `"1"`)
	j.unchanged(t)
	return j
}

func (j *reclaimedJournal) reclaim(t *testing.T, previous, next browser, version string) {
	t.Helper()
	released := j.call(t, previous, "unclaimMember", j.book+"/"+j.authorMember, "", 200, "If-Match", version)
	wantFields(t, released.body, object{"id": j.authorMember, "claimed": false, "name": "小禾"})
	claim := fmt.Sprintf(`{"member_id":%q}`, j.authorMember)
	joined := j.call(t, next, "acceptInvite", j.token, claim, 200)
	wantFields(t, joined.body, object{"member_id": j.authorMember, "book_id": j.book})
	wantProblem(t, j.call(t, previous, "listJournals", j.path, "", 404), "not_found", nil)
}

func (j *reclaimedJournal) unchanged(t *testing.T) {
	t.Helper()
	got := j.call(t, j.owner, "listJournals", j.path, "", 200)
	wantFields(t, got.body, j.last.body)
}

func TestB5JournalReclaimWeb(t *testing.T) {
	j := newReclaimedJournal(t, false)
	for _, body := range []string{`{"body_md":"示例之旅"}`, `{"body_md":null}`, `{"body_md":""}`} {
		wantProblem(t, j.call(t, j.owner, "writeJournal", j.path, body, 403, "If-Match", `"2"`), "forbidden", nil)
		j.unchanged(t)
	}
	j.reclaim(t, j.owner, j.peer, `"3"`)
	edited := j.call(t, j.peer, "writeJournal", j.path, `{"body_md":"示例之旅"}`, 200, "If-Match", `"2"`)
	wantFields(t, rowsOf(t, edited.body, "entries", 1)[0], object{
		"id": j.entryID, "member_id": j.authorMember, "body_md": "示例之旅", "version": 3,
	})
	wantFields(t, j.call(t, j.peer, "listJournals", j.path, "", 200).body, edited.body)
}

func TestB5JournalReclaimMCP(t *testing.T) {
	j := newReclaimedJournal(t, false)
	j.tool(t, "get_day", object{"book_id": j.book, "date": b5Day}, "not_found")
	j.reselectBook(t)
	day := j.tool(t, "get_day", object{"book_id": j.book, "date": b5Day}, "")
	wantFields(t, day, object{"journals": j.last.body["entries"]})
	edit := object{"book_id": j.book, "date": b5Day, "body_md": "示例之旅", "version": 2}
	j.tool(t, "write_journal", edit, "forbidden")
	j.unchanged(t)
	const other = "2026-12-03"
	create := object{"book_id": j.book, "date": other, "body_md": "雾川"}
	j.tool(t, "apply_changes", object{"book_id": j.book, "ops": []object{
		{"tool": "write_journal", "arguments": create},
		{"tool": "write_journal", "arguments": edit},
	}}, "forbidden")
	j.unchanged(t)
	path := j.book + "/" + other
	rowsOf(t, j.call(t, j.owner, "listJournals", path, "", 200).body, "entries", 0)
	own := j.tool(t, "write_journal", create, "")
	wantFields(t, own, object{"member_id": j.authorMember, "date": other, "body_md": "雾川", "version": 1})
	edited := j.call(t, j.owner, "writeJournal", path, `{"body_md":"星原"}`, 200, "If-Match", `"1"`)
	wantFields(t, rowsOf(t, edited.body, "entries", 1)[0], object{"id": own["id"], "body_md": "星原", "version": 2})
	j.unchanged(t)
	j.reclaim(t, j.owner, j.peer, `"3"`)
	wantProblem(t, j.call(t, j.peer, "writeJournal", path, `{"body_md":null}`, 403, "If-Match", `"2"`), "forbidden", nil)
	wantFields(t, j.call(t, j.peer, "listJournals", path, "", 200).body, edited.body)
	j.cleanLogs(t)
}

func (j *reclaimedJournal) checkRestore(t *testing.T, op, ids, body string, headers ...string) {
	t.Helper()
	result := j.call(t, j.owner, op, ids, body, 200, headers...)
	if result.header.Get("X-Change-Set") != "" {
		t.Fatal("skipped journal restore emitted a change set")
	}
	j.wantSkipped(t, result.body)
}

func (j *reclaimedJournal) wantSkipped(t *testing.T, body object) {
	t.Helper()
	wantFields(t, body, object{"change_set_id": nil, "restored": 0})
	wantFields(t, rowsOf(t, body, "skipped", 1)[0], object{
		"entity": "journal", "entity_id": j.entryID, "date": nil, "reason": "forbidden",
	})
	j.unchanged(t)
}

func (j *reclaimedJournal) checkUndo(t *testing.T, change object) {
	t.Helper()
	op := rowsOf(t, change, "ops", 1)[0]
	group := textField(t, change, "id")
	undo := j.call(t, j.owner, "revertChangeSet", j.book+"/"+group, "", 200)
	wantFields(t, undo.body, object{"change_set": nil})
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{
		"op_id": op["id"], "outcome": "skipped", "reason": "changed_since",
	})
	if undo.header.Get("X-Change-Set") != "" {
		t.Fatal("skipped journal undo emitted a change set")
	}
	j.unchanged(t)
	j.checkRestore(t, "restoreDifference", j.book, snapshotGroupInput(group))
}

func TestB5JournalReclaimHistory(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		deleted                  bool
		version, restoredVersion int
	}{
		{"edited", false, 2, 3}, {"deleted", true, 0, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := newReclaimedJournal(t, tc.deleted)
			change := itineraryChange(t, j.site, j.owner, j.book, j.last)
			j.checkUndo(t, change)
			item := object{"from": j.snapshot, "entity": "journal", "entity_id": j.entryID}
			match := fmt.Sprintf(`"%d"`, tc.version)
			j.checkRestore(t, "restoreDifference", j.book, ledgerInput(t, item), "If-Match", match)
			if !tc.deleted {
				item["field"] = "body_md"
			}
			item["book_id"], item["version"] = j.book, tc.version
			j.tool(t, "restore_change", item, "not_found")
			j.reselectBook(t)
			j.wantSkipped(t, j.tool(t, "restore_change", item, ""))
			snapshotPath := j.book + "/" + j.snapshot
			const scopes = `{"scopes":["pages"]}`
			j.checkRestore(t, "restoreSnapshot", snapshotPath, scopes)
			wantFields(t, itineraryChange(t, j.site, j.owner, j.book, j.last), change)

			j.reclaim(t, j.owner, j.peer, `"3"`)
			wantSnapshotRestore(t, j.call(t, j.peer, "restoreSnapshot", snapshotPath, scopes, 200), 1)
			day := j.call(t, j.peer, "listJournals", j.path, "", 200)
			wantFields(t, rowsOf(t, day.body, "entries", 1)[0], object{
				"id": j.entryID, "member_id": j.authorMember, "body_md": "雾川", "version": tc.restoredVersion,
			})
		})
	}
}

func TestB5JournalReclaimDeletedEntryKeepsSeparateAuthors(t *testing.T) {
	j := newReclaimedJournal(t, true)
	created := j.call(t, j.owner, "writeJournal", j.path, `{"body_md":"示例之旅"}`, 200)
	entry := rowsOf(t, created.body, "entries", 1)[0]
	wantFields(t, entry, object{"member_id": j.authorMember, "body_md": "示例之旅", "version": 1})
	if entry["id"] == j.entryID {
		t.Fatal("new author inherited the original journal identity")
	}
	cleared := j.call(t, j.owner, "writeJournal", j.path, `{"body_md":null}`, 200, "If-Match", `"1"`)
	rowsOf(t, cleared.body, "entries", 0)
	j.unchanged(t)
	j.reclaim(t, j.owner, j.peer, `"3"`)
	recreated := j.call(t, j.peer, "writeJournal", j.path, `{"body_md":"雾川"}`, 200)
	wantFields(t, rowsOf(t, recreated.body, "entries", 1)[0], object{
		"id": j.entryID, "member_id": j.authorMember, "body_md": "雾川", "version": 4,
	})
	wantFields(t, j.call(t, j.peer, "listJournals", j.path, "", 200).body, recreated.body)
}
