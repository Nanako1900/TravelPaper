//go:build integration

package contract_test

import "testing"

// Separate SDK calls see the same committed version. Each step crosses
// PostgreSQL, including the approval and the final peer read.
func TestHeldSequenceOverMCPKeepsLatestEditsAndUsesLiveAnchor(t *testing.T) {
	v := visit(t)
	v.holdEdits(t)
	add := func() string {
		t.Helper()
		return textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
	}
	item, anchor, third := add(), add(), add()
	group := v.held(t, "update_item", object{"book_id": v.book, "item_id": item, "version": 1, "title": "星原"})
	if v.held(t, "update_item", object{"book_id": v.book, "item_id": item, "version": 1, "note": "示例之旅"}) != group ||
		v.held(t, "move_item", object{"book_id": v.book, "item_id": item, "version": 1, "date": "2026-12-01", "after_item_id": anchor}) != group {
		t.Fatal("independent calls on the same live item must be grouped")
	}
	path := v.book + "/" + group
	pending := rowsOf(t, v.call(t, v.owner, "getChangeSet", path, "", 200).body, "ops", 3)
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+item, "", 200).body, object{"version": 1, "title": "雾川", "note": nil})
	v.call(t, v.peer, "moveItem", v.book+"/"+anchor, ledgerInput(t, object{"date": "2026-12-01", "after_item_id": third}), 200, "If-Match", `"1"`)
	wantProblem(t, v.call(t, v.peer, "confirmChangeSet", path, "", 403), "forbidden", nil)
	applied := v.call(t, v.owner, "confirmChangeSet", path, "", 200, "Idempotency-Key", "held-approval")
	wantFields(t, applied.body, object{"op_count": 3, "status": "applied"})
	for i, op := range rowsOf(t, applied.body, "ops", 3) {
		wantFields(t, op, object{"id": pending[i]["id"], "entity_id": item})
	}
	wantReplay(t, applied, v.call(t, v.owner, "confirmChangeSet", path, "", 200, "Idempotency-Key", "held-approval"))
	wantTimeline(t, v.site, v.peer, v.book+"/2026-12-01", object{"id": third}, object{"id": anchor},
		object{"id": item, "title": "星原", "note": "示例之旅", "version": 4})
}

func TestHeldMoveReportsDeletedAnchorAcrossMCPAndHTTP(t *testing.T) {
	v := visit(t)
	v.holdEdits(t)
	item := textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
	anchor := textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
	group := v.held(t, "move_item", object{"book_id": v.book, "item_id": item, "version": 1, "date": "2026-12-01", "after_item_id": anchor})
	path := v.book + "/" + group
	pending := rowsOf(t, v.call(t, v.owner, "getChangeSet", path, "", 200).body, "ops", 1)[0]
	v.call(t, v.peer, "deleteItem", v.book+"/"+anchor, "", 204, "If-Match", `"1"`)
	result := v.call(t, v.owner, "confirmChangeSet", path, "", 200)
	wantFields(t, rowsOf(t, result.body, "skipped", 1)[0], object{"op_id": pending["id"], "outcome": "skipped", "reason": "anchor_missing"})
	wantFields(t, v.call(t, v.peer, "getItem", v.book+"/"+item, "", 200).body, object{"version": 1})
}

func TestMCPDuplicateTransferReturnsCurrentAndBatchIndex(t *testing.T) {
	v := visit(t)
	peer := textField(t, obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"]), "me")
	input := ledgerTransfer(v.member, peer, 100)
	sent := v.call(t, v.owner, "markTransferSent", v.book, input, 201)
	args := object{"to_member_id": peer, "amount": object{"amount": 100, "currency": "CNY"}}
	batch := object{"book_id": v.book, "ops": []object{
		{"tool": "add_item", "arguments": object{"date": "2026-12-01", "title": "示例之旅"}},
		{"tool": "mark_transfer_sent", "arguments": args},
	}}
	out := v.tool(t, "apply_changes", batch, "transfer_already_sent")
	wantFields(t, obj(t, obj(t, out["error"])["details"]), object{"current": sent.body, "op_index": 1})
	wantTimeline(t, v.site, v.peer, v.book+"/2026-12-01")
	args["book_id"] = v.book
	one := v.tool(t, "mark_transfer_sent", args, "transfer_already_sent")
	wantFields(t, obj(t, one["error"]), object{"details": object{"current": sent.body}})
}
