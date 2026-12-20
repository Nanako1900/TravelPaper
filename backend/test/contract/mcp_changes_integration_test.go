//go:build integration

package contract_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func (v *sdkVisit) held(t *testing.T, tool string, args object) string {
	t.Helper()
	result := v.tool(t, tool, args, "")
	if result["status"] != "held" || !strings.Contains(textField(t, result, "instruction"), "website") || len(result) != 3 || result["version"] != nil || result["results"] != nil {
		t.Fatalf("%s should direct the user to review on the website without reporting a committed version", tool)
	}
	return textField(t, result, "change_set_id")
}

func TestMCPHeldConflictsSkipOnlyChangedItemsAndDiscardWritesNothing(t *testing.T) {
	v := visit(t)
	id := textField(t, v.grant(t), "id")
	v.edit(t, id, `{"hold_changes":true}`, 1)
	ids := make([]string, 2)
	for i := range ids {
		ids[i] = textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
	}
	update := func(target string) string {
		t.Helper()
		return v.held(t, "update_item", object{"book_id": v.book, "item_id": target, "version": 1, "title": "星原"})
	}
	group := update(ids[0])
	if update(ids[1]) != group {
		t.Fatal("consecutive pending edits split early")
	}
	path := v.book + "/" + group
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+ids[1], "", 200).body, object{"version": 1, "title": "雾川"})
	attention := rowsOf(t, v.call(t, v.owner, "listAttention", "", "", 200).body, "items", 1)[0]
	wantFields(t, attention, object{"kind": "held_change_set", "target": object{"book_id": v.book, "type": "change_set", "id": group}})
	rowsOf(t, v.call(t, v.peer, "listAttention", "", "", 200).body, "items", 0)
	pending := v.call(t, v.owner, "getChangeSet", path, "", 200)
	ops := rowsOf(t, pending.body, "ops", 2)
	wantFields(t, pending.body, object{"status": "held", "op_count": 2})
	wantProblem(t, v.call(t, v.peer, "confirmChangeSet", path, "", 403), "forbidden", nil)
	v.call(t, v.peer, "patchItem", v.book+"/"+ids[0], `{"title":"示例之旅"}`, 200, "If-Match", `"1"`)
	applied := v.call(t, v.owner, "confirmChangeSet", path, "", 200)
	wantFields(t, applied.body, object{"status": "applied", "id": group, "op_count": 1})
	wantFields(t, rowsOf(t, applied.body, "skipped", 1)[0], object{"op_id": ops[0]["id"], "outcome": "skipped", "reason": "changed_since"})
	wantFields(t, rowsOf(t, applied.body, "ops", 1)[0], object{"id": ops[1]["id"], "entity_id": ids[1]})
	for i, title := range []string{"示例之旅", "星原"} {
		wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+ids[i], "", 200).body, object{"title": title, "version": 2})
	}
	rowsOf(t, v.call(t, v.owner, "listAttention", "", "", 200).body, "items", 0)
	next := v.held(t, "remove_item", object{"book_id": v.book, "item_id": ids[1], "version": 2})
	if next == group {
		t.Fatal("reused approved group")
	}
	closed := v.held(t, "describe_change", object{"book_id": v.book, "summary": "示例之旅"})
	if closed != next {
		t.Fatal("description changed identity")
	}
	wantFields(t, v.call(t, v.owner, "getChangeSet", v.book+"/"+next, "", 200).body, object{"summary": "示例之旅"})
	if v.held(t, "add_item", object{"book_id": v.book, "date": "2026-12-01", "title": "雾川"}) == next {
		t.Fatal("a described proposal was extended")
	}
	discarded := v.call(t, v.owner, "discardChangeSet", v.book+"/"+next, "", 200)
	wantFields(t, discarded.body, object{"status": "discarded"})
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+ids[1], "", 200).body, object{"version": 2, "title": "星原"})
	rowsOf(t, v.call(t, v.owner, "listTrash", v.book, "", 200).body, "items", 0)
}

func TestMCPWholeBatchHeldAndWebUndoPreservesPreviousLiveGroup(t *testing.T) {
	v := visit(t)
	args := object{"book_id": v.book, "date": "2026-12-01", "title": "星原"}
	live := v.tool(t, "add_item", args, "")
	old := textField(t, live, "change_set_id")
	if textField(t, v.tool(t, "add_item", args, ""), "change_set_id") != old {
		t.Fatal("continuous edits did not join")
	}
	ops := make([]object, 31)
	for i := range ops {
		ops[i] = object{"tool": "add_item", "arguments": object{"date": "2026-12-02", "title": "雾川"}}
	}
	deferred := v.held(t, "apply_changes", object{"book_id": v.book, "ops": ops})
	if deferred == old || v.held(t, "add_item", args) != deferred {
		t.Fatal("wrong group for crossing batch or its successor")
	}
	v.wantDay(t, "2026-12-01", 2)
	v.wantDay(t, "2026-12-02", 0)
	pending := v.call(t, v.owner, "getChangeSet", v.book+"/"+deferred, "", 200).body
	wantFields(t, pending, object{"op_count": 32, "status": "held"})
	rowsOf(t, pending, "ops", 32)
	confirmed := v.call(t, v.owner, "confirmChangeSet", v.book+"/"+deferred, "", 200)
	wantFields(t, confirmed.body, object{"status": "applied", "op_count": 32})
	v.wantDay(t, "2026-12-01", 3)
	v.wantDay(t, "2026-12-02", 31)
	undo := v.call(t, v.owner, "revertChangeSet", v.book+"/"+deferred, "", 200)
	for _, outcome := range rowsOf(t, undo.body, "results", 32) {
		wantFields(t, outcome, object{"outcome": "reverted"})
	}
	v.wantDay(t, "2026-12-01", 2)
	v.wantDay(t, "2026-12-02", 0)
	wantFields(t, v.call(t, v.peer, "getChangeSet", v.book+"/"+old, "", 200).body, object{"status": "applied", "op_count": 2})
}

func (v *sdkVisit) wantDay(t *testing.T, date string, n int) {
	t.Helper()
	day := v.call(t, v.peer, "getDay", v.book+"/"+date, "", 200).body
	rowsOf(t, day, "items", n)
}

func TestMCPHeldOpeningNotifiesOnlyOwnerAndGrantsScopeAfterApproval(t *testing.T) {
	v := visit(t)
	id := textField(t, v.grant(t), "id")
	v.edit(t, id, `{"can_create_books":true,"hold_changes":true}`, 1)
	v.tools(t, true)
	var input object
	testdb.Require(t, json.Unmarshal([]byte(exampleBook), &input))
	input["member_names"] = []string{"团团"}
	group := v.held(t, "create_book", input)
	rowsOf(t, v.call(t, v.owner, "listBooks", "", "", 200).body, "items", 1)
	rowsOf(t, v.call(t, v.peer, "listAttention", "", "", 200).body, "items", 0)
	notice := rowsOf(t, v.call(t, v.owner, "listAttention", "", "", 200).body, "items", 1)[0]
	target := obj(t, notice["target"])
	wantFields(t, target, object{"id": group, "type": "change_set"})
	book := textField(t, target, "book_id")
	if !core.ValidID(book) || book == v.book {
		t.Fatal("opening needs its own book id")
	}
	filtered := v.call(t, v.owner, "listAttention", "?book_id="+book, "", 200)
	wantFields(t, rowsOf(t, filtered.body, "items", 1)[0], notice)
	rowsOf(t, v.call(t, v.owner, "listAttention", "?book_id="+v.book, "", 200).body, "items", 0)
	wantProblem(t, v.call(t, v.peer, "listAttention", "?book_id="+book, "", 404), "not_found", nil)
	path := book + "/" + group
	wantFields(t, v.call(t, v.owner, "getChangeSet", path, "", 200).body, object{"op_count": 3, "status": "held"})
	wantProblem(t, v.call(t, v.owner, "getBook", book, "", 404), "not_found", nil)
	wantProblem(t, v.call(t, v.peer, "getChangeSet", path, "", 404), "not_found", nil)
	wantProblem(t, v.call(t, v.peer, "confirmChangeSet", path, "", 404), "not_found", nil)
	result := v.call(t, v.owner, "confirmChangeSet", path, "", 200)
	wantFields(t, result.body, object{"id": group, "status": "applied", "op_count": 3})
	version := textField(t, result.body, "pre_snapshot_id")
	after := v.tool(t, "get_book", object{"book_id": book}, "")
	wantFields(t, rowsOf(t, after, "members", 2)[1], object{"name": "团团", "claimed": false})
	v.call(t, v.owner, "compareVersions", book+"?from="+version, "", 200)
	wantFields(t, v.grant(t), object{"version": 3, "book_ids": []any{v.book, book}})
	rowsOf(t, v.call(t, v.owner, "listAttention", "", "", 200).body, "items", 0)
}

func TestMCPPurgedTombstoneRestoreUsesOriginalLineageEvenWhenHeld(t *testing.T) {
	v := visit(t)
	id := textField(t, v.grant(t), "id")
	for i, hold := range []bool{false, true} {
		if hold {
			v.edit(t, id, `{"hold_changes":true}`, 1)
		}
		item := v.call(t, v.owner, "createItem", v.book, itineraryItem, 201)
		key := textField(t, item.body, "id")
		path := v.book + "/" + key
		save := v.call(t, v.owner, "createSnapshot", v.book, `{"name":"星原"}`, 201)
		v.call(t, v.owner, "deleteItem", path, "", 204, "If-Match", `"1"`)
		_, err := v.pool.Exec(t.Context(), `UPDATE tp_entities SET deleted_at=now()-interval '31 days' WHERE kind='item' AND book_id=$1 AND entity_key=$2`, v.book, key)
		testdb.Require(t, err)
		count, err := v.engine.Purge(t.Context())
		testdb.Require(t, err)
		if count != 1 {
			t.Fatal("tombstone not purged")
		}
		args := object{"book_id": v.book, "from": save.body["id"], "entity": "item", "entity_id": key, "version": 0}
		if hold {
			g := v.held(t, "restore_change", args)
			wantProblem(t, v.call(t, v.owner, "getItem", path, "", 404), "not_found", nil)
			wantFields(t, v.call(t, v.owner, "confirmChangeSet", v.book+"/"+g, "", 200).body, object{"status": "applied", "op_count": 1})
		} else {
			wantFields(t, v.tool(t, "restore_change", args, ""), object{"restored": 1})
		}
		current := v.call(t, v.peer, "getItem", path, "", 200).body
		wantFields(t, current, object{"title": "雾川", "version": 3})
		conflict := v.call(t, v.owner, "patchItem", path, `{"title":"星原"}`, 409, "If-Match", `"1"`)
		wantProblem(t, conflict, "version_conflict", object{"current": current})
		v.wantDay(t, "2026-12-01", i+1)
	}
}

func TestMCPRealSettlementBlocksHeldRestoreAndRequiresReviewOfNewEdits(t *testing.T) {
	v := visit(t)
	peerID := textField(t, obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"]), "me")
	purchase := v.call(t, v.owner, "createExpense", v.book, ledgerExpense, 201)
	expense := textField(t, purchase.body, "id")
	saved := v.call(t, v.owner, "createSnapshot", v.book, `{"name":"星原"}`, 201)
	path := v.book + "/" + expense
	v.call(t, v.owner, "patchExpense", path, `{"description":"雾川"}`, 200, "If-Match", `"1"`)
	id := textField(t, v.grant(t), "id")
	v.edit(t, id, `{"hold_changes":true}`, 1)
	group := v.held(t, "restore_change", object{"book_id": v.book, "from": saved.body["id"], "entity": "expense", "entity_id": expense, "version": 2})
	payment := v.call(t, v.peer, "markTransferSent", v.book, ledgerTransfer(peerID, v.member, 100), 201)
	v.call(t, v.owner, "confirmTransfer", fmt.Sprint(v.book, "/", payment.body["id"]), "", 200, "If-Match", `"1"`)
	wantFields(t, v.call(t, v.owner, "getSettlement", v.book, "", 200).body, object{"settled": true})
	decided := v.call(t, v.owner, "confirmChangeSet", v.book+"/"+group, "", 200)
	wantFields(t, decided.body, object{"status": "discarded"})
	wantFields(t, rowsOf(t, decided.body, "skipped", 1)[0], object{"outcome": "skipped", "reason": "settled"})
	v.edit(t, id, `{"hold_changes":false}`, 2)
	next := v.held(t, "update_expense", object{"book_id": v.book, "expense_id": expense, "version": 2, "description": "星原"})
	if next == group {
		t.Fatal("old decision reused")
	}
	wantFields(t, v.call(t, v.peer, "getExpense", path, "", 200).body, object{"version": 2, "description": "雾川"})
}
