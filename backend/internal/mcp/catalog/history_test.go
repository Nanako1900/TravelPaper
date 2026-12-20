package catalog_test

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestDescriptionClosesGroupAndUndoRequiresSameConnection(t *testing.T) {
	f := newTrip()
	firstWrite := f.call(t, f.me, "add_item", addItem(), 201)
	f.Now = f.Now.Add(time.Minute)
	secondWrite := f.call(t, f.me, "add_item", core.Data{"date": second, "title": "星原"}, 201)
	desc := f.call(t, f.me, "describe_change", core.Data{"summary": "示例之旅"}, 200)
	if firstWrite.GroupID != secondWrite.GroupID || firstWrite.GroupID != desc.GroupID || body(desc)["summary"] != "示例之旅" {
		t.Fatal("description did not apply to current group")
	}
	third := f.call(t, f.me, "add_item", addItem(), 201)
	if third.GroupID == firstWrite.GroupID {
		t.Fatal("described group still open")
	}
	group := core.Data{"change_set_id": firstWrite.GroupID}
	detail := f.ok(t, "get_activity", group, 200)
	operations := rows(t, detail, "ops", 2)
	if detail["summary"] != "示例之旅" || detail["pre_snapshot_id"] == nil || !f.Last.History {
		t.Fatal(detail)
	}
	group["op_ids"] = []string{operations[0].String("id")}
	sibling := core.Clone(f.me)
	sibling.AIConnectionID = core.NewID()
	f.refused(t, sibling, "undo_change", group, core.Forbidden)
	f.refused(t, f.peer, "undo_change", group, core.Forbidden)
	result := f.ok(t, "undo_change", group, 200)
	if row := rows(t, result, "results", 1)[0]; row["op_id"] != operations[0]["id"] || row["outcome"] != "reverted" {
		t.Fatal(row)
	}
	partial := f.ok(t, "get_activity", core.Data{"status": "partially_reverted"}, 200)
	if rows(t, partial, "items", 1)[0]["id"] != firstWrite.GroupID {
		t.Fatal(partial)
	}
	live := rows(t, f.ok(t, "get_day", core.Data{"date": first}, 200), "items", 1)[0]
	if live["id"] != body(third)["id"] {
		t.Fatal("undo removed the wrong item")
	}
	delete(group, "op_ids")
	f.ok(t, "undo_change", group, 200)
	rows(t, f.ok(t, "get_day", core.Data{"date": second}, 200), "items", 0)
}

func TestManualSnapshotCompareAndFieldRestoreCanBeUndone(t *testing.T) {
	f := newTrip()
	original := f.ok(t, "add_item", addItem(), 201)
	snap := f.ok(t, "create_snapshot", core.Data{"name": "雾川"}, 201)
	if snap["kind"] != "manual" || snap["name"] != "雾川" || !core.ValidID(snap.String("id")) {
		t.Fatal(snap)
	}
	f.ok(t, "update_item", core.Data{"item_id": original["id"], "version": 1, "title": "星原", "note": "雾川"}, 200)
	compare := core.Data{"from": snap["id"], "via_ai_only": true}
	difference := f.ok(t, "compare_versions", compare, 200)
	if difference["to"] != "now" || !f.Last.Snapshots || !f.Last.History {
		t.Fatal("comparison did not read the complete history")
	}
	number(t, core.Object(difference["summary"]), "via_ai", 1)
	section := rows(t, difference, "sections", 1)[0]
	entry := rows(t, section, "entries", 1)[0]
	if entry["entity_id"] != original["id"] || entry["kind"] != "modify" {
		t.Fatal(entry)
	}
	restore := core.Data{"from": snap["id"], "entity": "item", "entity_id": original["id"], "version": 1, "field": "title"}
	f.refused(t, f.me, "restore_change", restore, core.VersionConflict)
	restore["version"] = entry["version"]
	result := f.call(t, f.me, "restore_change", restore, 200)
	number(t, body(result), "restored", 1)
	item := rows(t, f.ok(t, "get_day", core.Data{"date": first}, 200), "items", 1)[0]
	if item["title"] != "雾川" || item["note"] != "雾川" {
		t.Fatal(item)
	}
	f.ok(t, "undo_change", core.Data{"change_set_id": result.GroupID}, 200)
	item = rows(t, f.ok(t, "get_day", core.Data{"date": first}, 200), "items", 1)[0]
	if item["title"] != "星原" {
		t.Fatal("restore was not reversible")
	}
	page := f.ok(t, "list_snapshots", core.Data{"limit": 1}, 200)
	if !f.Last.Snapshots || !f.Last.History || page["next_cursor"] != rows(t, page, "items", 1)[0]["id"] {
		t.Fatal(page)
	}
}

func TestCompareTwoNamedVersionsAndRestoreVisibleGroup(t *testing.T) {
	f := newTrip()
	before := f.ok(t, "create_snapshot", core.Data{"name": "雾川"}, 201)
	peer := f.call(t, f.peer, "add_item", addItem(), 201)
	after := f.ok(t, "create_snapshot", core.Data{"name": "星原"}, 201)
	f.ok(t, "add_item", core.Data{"date": second, "title": "星原"}, 201)
	compare := f.ok(t, "compare_versions", core.Data{"from": before["id"], "to": after["id"]}, 200)
	number(t, core.Object(compare["summary"]), "total", 1)
	if compare["to"] != after["id"] {
		t.Fatal(compare)
	}
	restored := f.ok(t, "restore_change", core.Data{"change_set_id": peer.GroupID}, 200)
	number(t, restored, "restored", 1)
	rows(t, f.ok(t, "get_day", core.Data{"date": first}, 200), "items", 0)
	rows(t, f.ok(t, "get_day", core.Data{"date": second}, 200), "items", 1)
}

func TestCompareFilterOmitsWebChanges(t *testing.T) {
	f := newTrip()
	start := f.ok(t, "create_snapshot", core.Data{"name": "星原"}, 201)
	if _, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "createItem", Input: addItem()}); err != nil {
		t.Fatal(err)
	}
	before := core.Data{"from": start["id"]}
	number(t, core.Object(f.ok(t, "compare_versions", before, 200)["summary"]), "total", 1)
	before["via_ai_only"] = true
	ai := f.ok(t, "compare_versions", before, 200)
	number(t, core.Object(ai["summary"]), "total", 0)
	rows(t, ai, "sections", 0)
}

func TestBatchCommitsTogetherPreservesArgumentsAndCanBeUndone(t *testing.T) {
	f := newTrip()
	start := f.ok(t, "add_item", addItem(), 201)
	f.ok(t, "describe_change", core.Data{"summary": "雾川"}, 200)
	args := ops(
		op("remove_item", core.Data{"item_id": start["id"], "version": 1}),
		op("set_day", core.Data{"book_id": f.BookID, "date": first, "city": "星原", "version": 0}),
		op("upsert_page", core.Data{"title": "雾川", "body_md": "星原"}),
		op("add_expense", core.Data{"amount": cost(200)}),
	)
	args["summary"] = "示例之旅"
	before := core.Clone(args)
	res := f.call(t, f.me, "apply_changes", args, 200)
	if !reflect.DeepEqual(before, core.Clone(args)) {
		t.Fatal("modified caller's operation arguments")
	}
	results := rows(t, body(res), "results", 4)
	if !results[0].Bool("deleted") || results[0]["id"] != start["id"] || results[1]["city"] != "星原" || results[2]["title"] != "雾川" {
		t.Fatal(results)
	}
	number(t, results[0], "version", 2)
	number(t, core.Object(results[3]["amount"]), "amount", 200)
	group := f.ok(t, "get_activity", core.Data{"change_set_id": res.GroupID}, 200)
	if group["summary"] != "示例之旅" || len(f.Image.Groups[res.GroupID].Ops) != 4 {
		t.Fatal("batch was not one summarized change set")
	}
	rows(t, body(f.call(t, f.peer, "get_day", core.Data{"date": first}, 200)), "items", 0)
	f.ok(t, "undo_change", core.Data{"change_set_id": res.GroupID}, 200)
	rows(t, f.ok(t, "list_pages", nil, 200), "items", 0)
	rows(t, f.ok(t, "list_expenses", nil, 200), "items", 0)
	rows(t, f.ok(t, "get_day", core.Data{"date": first}, 200), "items", 1)
}

func TestBatchRejectsMixedBooksRecursionAndInvalidAdapters(t *testing.T) {
	f := newTrip()
	initial := op("add_item", addItem())
	other := addItem()
	other["book_id"] = core.NewID()
	err := f.refused(t, f.me, "apply_changes", ops(initial, op("add_item", other)), core.InvalidRequest)
	if !slices.Equal(err.Fields, []string{"book_id"}) {
		t.Fatal(err.Fields)
	}
	for _, nested := range []string{"apply_changes", "describe_change", "undo_change", "create_book", "create_snapshot", "restore_change", "get_book", "patchBook", "invalid"} {
		f.refused(t, f.me, "apply_changes", ops(initial, op(nested, core.Data{})), core.InvalidRequest)
	}
	for _, bad := range []core.Data{
		{"tool": "add_item", "arguments": nil},
		{"tool": "add_item", "arguments": addItem(), "extra": false},
		op("set_place", core.Data{"item_id": core.NewID(), "version": 1, "address": "雾川"}),
		op("set_tax_refund", core.Data{"expense_id": core.NewID(), "version": 1, "amount": cost(10)}),
		op("update_item", core.Data{"item_id": core.NewID(), "note": "星原"}),
	} {
		f.refused(t, f.me, "apply_changes", ops(initial, bad), core.InvalidRequest)
	}
	rows(t, f.ok(t, "get_day", core.Data{"date": first}, 200), "items", 0)
}

func TestBatchDomainFailureRollsBackAndLargeBatchIsHeld(t *testing.T) {
	f := newTrip()
	add := op("add_item", addItem())
	invalid := op("add_item", core.Data{"date": "2026-12-30", "title": "星原"})
	if problem := f.refused(t, f.me, "apply_changes", ops(add, invalid), core.RuleViolation); problem.Rule != "date_outside_book" {
		t.Fatal(problem)
	}
	var many []core.Data
	for range 31 {
		many = append(many, add)
	}
	held := f.call(t, f.me, "apply_changes", ops(many...), 202)
	if data := body(held); data["status"] != "held" || data["change_set_id"] != held.GroupID || len(data) != 2 || len(f.Image.Groups[held.GroupID].Pending) != 31 {
		t.Fatal("batch was partially committed")
	}
	rows(t, body(f.call(t, f.peer, "get_day", core.Data{"date": first}, 200)), "items", 0)
	after := f.call(t, f.me, "add_item", addItem(), 202)
	if after.GroupID != held.GroupID {
		t.Fatal("held group did not capture following write")
	}
}

func TestBatchUsesSameVersionAndPlaceMapping(t *testing.T) {
	f := newTrip()
	item := f.ok(t, "add_item", addItem(), 201)
	place := core.Data{"item_id": item["id"], "version": 1, "name": "雾川"}
	next := maps.Clone(place)
	next["name"] = "星原"
	f.refused(t, f.me, "apply_changes", ops(op("set_place", place), op("set_place", next)), core.VersionConflict)
	next["version"] = 2
	batch := f.ok(t, "apply_changes", ops(op("set_place", place), op("set_place", next)), 200)
	results := rows(t, batch, "results", 2)
	if core.Object(results[0]["place"])["name"] != "雾川" || core.Object(results[1]["place"])["name"] != "星原" {
		t.Fatal(results)
	}
	number(t, results[1], "version", 3)
}

func TestHeldDeletesDoNotReportProvisionalVersions(t *testing.T) {
	f := newTrip()
	a := f.ok(t, "add_item", addItem(), 201)
	b := f.ok(t, "add_expense", core.Data{"amount": cost(100)}, 201)
	f.me.Connection.HoldChanges = true
	deleteItem := core.Data{"item_id": a["id"], "version": 1}
	deleteExpense := core.Data{"expense_id": b["id"], "version": 1}
	for name, args := range map[string]core.Data{"remove_item": deleteItem, "apply_changes": ops(op("remove_expense", deleteExpense))} {
		held := f.ok(t, name, args, 202)
		if len(held) != 2 || held["status"] != "held" || !core.ValidID(held.String("change_set_id")) || len(f.Image.Trash) != 0 {
			t.Fatalf("unexpected pending delete result %#v", held)
		}
	}
	rows(t, f.ok(t, "get_day", core.Data{"date": first}, 200), "items", 1)
	rows(t, f.ok(t, "list_expenses", nil, 200), "items", 1)
}

func TestReservedActionsCannotBeNestedInBatches(t *testing.T) {
	f := newTrip()
	confirm := op("confirm_transfer", core.Data{})
	f.refused(t, f.me, "apply_changes", ops(op("apply_changes", ops(confirm))), core.HumanOnly)
	restore := core.Data{"from": core.NewID(), "entity": "transfer", "entity_id": core.NewID(), "field": "status", "version": 1}
	f.refused(t, f.me, "restore_change", restore, core.HumanOnly)
}
