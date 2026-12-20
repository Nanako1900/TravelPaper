//go:build integration

package contract_test

import "testing"

func TestSnapshotBaselineFollowsEntityVersionAcrossInterleavedGroups(t *testing.T) {
	v := visit(t)
	item := textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
	source := saveSnapshot(t, v.site, v.owner, v.book)
	first := v.call(t, v.owner, "setFinalSnapshot", v.book+"/"+source, "", 201)
	ai := v.tool(t, "update_item", object{"book_id": v.book, "item_id": item, "version": 1, "title": "星原"}, "")
	group := textField(t, ai, "change_set_id")
	path := v.book + "/" + item
	web := v.call(t, v.peer, "patchItem", path, `{"note":"示例之旅"}`, 200, "If-Match", `"2"`)
	between := snapshotBaseline(t, v.site, v.owner, v.book)
	wantFields(t, between, object{"ai_changes_since": 0, "changes_since": 1})
	wantFields(t, rowsOf(t, between, "highlights", 1)[0], object{"change_set_id": web.header.Get("X-Change-Set")})
	// This group was opened before the peer's edit but it owns version four.
	last := v.tool(t, "update_item", object{"book_id": v.book, "item_id": item, "version": 3, "note": "雾川"}, "")
	wantFields(t, last, object{"change_set_id": group, "version": 4})
	v.tool(t, "describe_change", object{"book_id": v.book, "summary": "星原"}, "")
	base := snapshotBaseline(t, v.site, v.peer, v.book)
	wantFields(t, base, object{"snapshot_id": first.body["id"], "ai_changes_since": 1, "changes_since": 1})
	wantFields(t, rowsOf(t, base, "highlights", 1)[0], object{"change_set_id": group, "summary": "星原"})
	latest := saveSnapshot(t, v.site, v.peer, v.book)
	second := v.call(t, v.peer, "setFinalSnapshot", v.book+"/"+latest, "", 201)
	snapshotUndo(t, v.site, v.owner, v.book, second, 1)
	// Ordinary writes load snapshot metadata, unlike getBook or compare.
	updated := v.call(t, v.peer, "patchBook", v.book, `{"title":"星原"}`, 200, "If-Match", `"1"`)
	wantFields(t, updated.body, object{"baseline": base})
	wantFields(t, snapshotBaseline(t, v.site, v.owner, v.book), base)
}

func TestSnapshotHeldSaveAndRestoreUseTheSameVisibilityBoundary(t *testing.T) {
	v := visit(t)
	v.edit(t, textField(t, v.grant(t), "id"), `{"hold_changes":true}`, 1)
	item := textField(t, v.call(t, v.peer, "createItem", v.book, itineraryItem, 201).body, "id")
	path := v.book + "/" + item
	held := v.call(t, browser{}, "createSnapshot", v.book, manualSnapshotInput, 202, v.bearer()...)
	group := textField(t, held.body, "change_set_id")
	wantFields(t, held.body, object{"status": "held", "change_set_id": held.header.Get("X-Change-Set")})
	before := rowsOf(t, v.call(t, v.peer, "listSnapshots", v.book, "", 200).body, "items", 2)
	wantFields(t, before[0], object{"kind": "auto_ai", "change_set_id": group})
	wantFields(t, before[1], object{"kind": "auto_daily"})
	confirmed := v.call(t, v.owner, "confirmChangeSet", v.book+"/"+group, "", 200)
	op := rowsOf(t, confirmed.body, "ops", 1)[0]
	wantFields(t, op, object{"action": "create", "entity": "snapshot"})
	snapshot := textField(t, op, "entity_id")
	after := rowsOf(t, v.call(t, v.peer, "listSnapshots", v.book, "", 200).body, "items", 3)
	wantFields(t, after[0], object{"id": snapshot, "kind": "manual", "diff_to_now": 0})
	edited := v.call(t, v.peer, "patchItem", path, `{"title":"星原"}`, 200, "If-Match", `"1"`)
	headers := append(v.bearer(), "If-Match", `"2"`)
	proposed := v.call(t, browser{}, "restoreDifference", v.book, snapshotItemInput(snapshot, item), 202, headers...)
	wantFields(t, proposed.body, object{"status": "held", "change_set_id": proposed.header.Get("X-Change-Set")})
	wantFields(t, v.call(t, v.peer, "getItem", path, "", 200).body, edited.body)
	v.call(t, v.owner, "confirmChangeSet", v.book+"/"+textField(t, proposed.body, "change_set_id"), "", 200)
	wantFields(t, v.call(t, v.peer, "getItem", path, "", 200).body, object{"title": "雾川", "version": 3})
	wantSnapshotEqual(t, v.site, v.peer, v.book, snapshot, "")
}
