//go:build integration

package contract_test

import (
	"fmt"
	"testing"
)

func (v *sdkVisit) holdEdits(t *testing.T) {
	t.Helper()
	v.edit(t, textField(t, v.grant(t), "id"), `{"hold_changes":true}`, 1)
}

func TestMCPHeldBookingKeepsItsOwnProjectionAfterIndependentRename(t *testing.T) {
	v := visit(t)
	v.holdEdits(t)
	id := textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
	group := v.held(t, "apply_changes", object{"book_id": v.book, "ops": []object{
		{"tool": "update_item", "arguments": object{"item_id": id, "version": 1, "title": "星原"}},
		{"tool": "upsert_booking", "arguments": object{"title": "雾川", "item_id": id}},
	}})
	path := v.book + "/" + group
	pending := rowsOf(t, v.call(t, v.owner, "getChangeSet", path, "", 200).body, "ops", 3)
	booking := textField(t, pending[1], "entity_id")
	wantFields(t, rowsOf(t, pending[0], "fields", 1)[0], object{"name": "title", "before": "雾川", "after": "星原"})
	wantFields(t, rowsOf(t, pending[2], "fields", 1)[0], object{"name": "booking_id", "before": nil, "after": booking})
	confirmed := rowsOf(t, v.call(t, v.owner, "confirmChangeSet", path, "", 200).body, "ops", 3)
	for i, part := range confirmed {
		wantFields(t, part, object{"id": pending[i]["id"], "entity_id": pending[i]["entity_id"], "fields": pending[i]["fields"]})
	}
	pick := func(i int) reply {
		t.Helper()
		return v.call(t, v.peer, "revertChangeSet", path, fmt.Sprintf(`{"op_ids":[%q]}`, confirmed[i]["id"]), 200)
	}
	alone := pick(2)
	wantFields(t, rowsOf(t, alone.body, "results", 1)[0], object{"outcome": "skipped", "op_id": confirmed[2]["id"], "reason": "changed_since"})
	if alone.body["change_set"] != nil || alone.header.Get("X-Change-Set") != "" {
		t.Fatal("projection-only undo wrote a version")
	}
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+id, "", 200).body, object{"title": "星原", "version": 3, "booking_id": booking})
	wantFields(t, rowsOf(t, pick(1).body, "results", 1)[0], object{"outcome": "reverted"})
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+id, "", 200).body, object{"title": "星原", "version": 4, "booking_id": nil})
}

func TestMCPHeldRemovalSkipsItsLegAndBookingTogetherButAppliesIndependentEdit(t *testing.T) {
	v := visit(t)
	v.holdEdits(t)
	first := v.call(t, v.owner, "createItem", v.book, itineraryItem, 201)
	linked := v.call(t, v.owner, "createItem", v.book, `{"date":"2026-12-01","title":"雾川","needs_booking":true}`, 201)
	id := textField(t, linked.body, "id")
	booking := textField(t, linked.body, "booking_id")
	leg := v.call(t, v.owner, "upsertLeg", v.book, itineraryRoute(textField(t, first.body, "id"), id), 201)
	group := v.held(t, "apply_changes", object{"book_id": v.book, "ops": []object{
		{"tool": "remove_item", "arguments": object{"item_id": id, "version": 1}},
		{"tool": "add_item", "arguments": object{"date": "2026-12-02", "title": "雾川"}},
	}})
	path := v.book + "/" + group
	pending := rowsOf(t, v.call(t, v.owner, "getChangeSet", path, "", 200).body, "ops", 4)
	wantFields(t, pending[0], object{"entity": "leg", "action": "delete"})
	wantFields(t, pending[1], object{"entity": "booking", "action": "update"})
	wantFields(t, pending[2], object{"entity": "item", "action": "delete"})
	changed := v.call(t, v.peer, "patchItem", v.book+"/"+id, `{"title":"星原"}`, 200, "If-Match", `"1"`)
	result := v.call(t, v.owner, "confirmChangeSet", path, "", 200)
	wantFields(t, result.body, object{"status": "applied", "op_count": 1})
	rows := rowsOf(t, result.body, "skipped", 3)
	for i, row := range rows {
		wantFields(t, row, object{"op_id": pending[i]["id"], "outcome": "skipped", "reason": "changed_since"})
	}
	wantFields(t, rowsOf(t, result.body, "ops", 1)[0], object{"id": pending[3]["id"]})
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+id, "", 200).body, changed.body)
	wantFields(t, rowsOf(t, v.call(t, v.peer, "listBookings", v.book, "", 200).body, "items", 1)[0], object{"id": booking, "version": 1, "item_id": id})
	day := v.call(t, v.peer, "getDay", v.book+"/2026-12-01", "", 200).body
	wantFields(t, rowsOf(t, day, "legs", 1)[0], leg.body)
	rowsOf(t, v.call(t, v.owner, "listTrash", v.book, "", 200).body, "items", 0)
	v.wantDay(t, "2026-12-02", 1)
}

func TestMCPHeldBookingFollowsOnlyAnAcceptedItemEdit(t *testing.T) {
	v := visit(t)
	v.holdEdits(t)
	ids := make([]string, 2)
	var group string
	for i := range ids {
		ids[i] = textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
		g := v.held(t, "update_item", object{"book_id": v.book, "item_id": ids[i], "version": 1, "needs_booking": true})
		if group != "" && g != group {
			t.Fatal("consecutive held writes split")
		}
		group = g
	}
	path := v.book + "/" + group
	pending := rowsOf(t, v.call(t, v.owner, "getChangeSet", path, "", 200).body, "ops", 4)
	changed := v.call(t, v.peer, "patchItem", v.book+"/"+ids[0], `{"title":"星原"}`, 200, "If-Match", `"1"`)
	result := v.call(t, v.owner, "confirmChangeSet", path, "", 200)
	wantFields(t, result.body, object{"status": "applied", "op_count": 2})
	for i, row := range rowsOf(t, result.body, "skipped", 2) {
		wantFields(t, row, object{"op_id": pending[i]["id"], "reason": "changed_since"})
	}
	booking := rowsOf(t, v.call(t, v.peer, "listBookings", v.book, "", 200).body, "items", 1)[0]
	wantFields(t, booking, object{"id": pending[3]["entity_id"], "item_id": ids[1], "version": 1})
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+ids[0], "", 200).body, changed.body)
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+ids[1], "", 200).body, object{"booking_id": booking["id"], "version": 2})
	undo := v.call(t, v.owner, "revertChangeSet", path, "", 200)
	for _, row := range rowsOf(t, undo.body, "results", 2) {
		wantFields(t, row, object{"outcome": "reverted"})
	}
	rowsOf(t, v.call(t, v.peer, "listBookings", v.book, "", 200).body, "items", 0)
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+ids[1], "", 200).body, object{"booking_id": nil, "version": 3})
}
