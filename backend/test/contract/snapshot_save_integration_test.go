//go:build integration

package contract_test

import "testing"

const manualSnapshotInput = `{"name":"示例之旅"}`

func saveSnapshot(t *testing.T, s *site, viewer browser, book string) string {
	t.Helper()
	return textField(t, s.call(t, viewer, "createSnapshot", book, manualSnapshotInput, 201).body, "id")
}

func snapshotBaseline(t *testing.T, s *site, viewer browser, book string) object {
	t.Helper()
	overview := s.call(t, viewer, "getBook", book, "", 200).body
	baseline := obj(t, obj(t, overview["book"])["baseline"])
	card := rowsOf(t, s.call(t, viewer, "listBooks", "", "", 200).body, "items", 1)[0]
	wantFields(t, card, object{"id": book, "baseline": baseline})
	return baseline
}

func snapshotUndo(t *testing.T, s *site, viewer browser, book string, saved reply, count int) {
	t.Helper()
	snapshotUndoWithPre(t, s, viewer, book, saved, count, nil)
}

func snapshotUndoWithPre(t *testing.T, s *site, viewer browser, book string, saved reply, count int, pre any) {
	t.Helper()
	id := saved.header.Get("X-Change-Set")
	undo := s.call(t, viewer, "revertChangeSet", book+"/"+id, "", 200)
	for _, result := range rowsOf(t, undo.body, "results", count) {
		wantFields(t, result, object{"outcome": "reverted", "reason": nil})
	}
	inverse := obj(t, undo.body["change_set"])
	wantFields(t, inverse, object{"id": undo.header.Get("X-Change-Set"), "status": "applied", "op_count": count})
	if inverse["id"] == id {
		t.Fatal("undo must create a separate group")
	}
	original := s.call(t, viewer, "getChangeSet", book+"/"+id, "", 200).body
	wantFields(t, original, object{"status": "reverted", "book_id": book, "id": id, "summary": nil, "pre_snapshot_id": pre})
}

func TestSnapshotManualSaveCanBeReverted(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	saved := s.call(t, a, "createSnapshot", id, manualSnapshotInput, 201)
	source := textField(t, saved.body, "id")
	op := rowsOf(t, itineraryChange(t, s, b, id, saved), "ops", 1)[0]
	wantFields(t, op, object{"entity": "snapshot", "entity_id": source, "action": "create"})
	final := s.call(t, b, "setFinalSnapshot", id+"/"+source, "", 201)
	snapshotUndo(t, s, a, id, saved, 1)
	wantProblem(t, s.call(t, b, "compareVersions", id+"?from="+source, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, b, "listSnapshots", id+"?cursor="+source, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, b, "restoreSnapshot", id+"/"+source, "", 404), "not_found", nil)
	visible := rowsOf(t, s.call(t, b, "listSnapshots", id, "", 200).body, "items", 2)
	wantFields(t, visible[0], final.body)
	wantFields(t, visible[1], object{"kind": "auto_daily"})
	comparison := s.call(t, b, "compareVersions", id+"?from="+textField(t, final.body, "id"), "", 200).body
	rowsOf(t, comparison, "sections", 0)
	wantFields(t, snapshotBaseline(t, s, b, id), object{"snapshot_id": final.body["id"], "changes_since": 0})
}

func TestSnapshotFinalCopiesSavedContentAndUndoRestoresPreviousBaseline(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	from := saveSnapshot(t, s, a, id)
	created := s.call(t, a, "createItem", id, itineraryItem, 201)
	summary := obj(t, s.call(t, b, "getBook", id, "", 200).body["book"])
	wantFields(t, summary, object{"baseline": nil})
	first := s.call(t, b, "setFinalSnapshot", id+"/"+from, "", 201, "Idempotency-Key", "first")
	wantFields(t, first.body, object{"kind": "final", "is_current_final": true, "name": "示例之旅", "created_by_member_id": peer, "diff_to_now": 1})
	if first.body["id"] == from {
		t.Fatal("setting final must retain the source")
	}
	baseline := snapshotBaseline(t, s, a, id)
	wantFields(t, baseline, object{"snapshot_id": first.body["id"], "set_at": first.body["created_at"], "set_by_member_id": peer, "changes_since": 1, "ai_changes_since": 0})
	wantFields(t, rowsOf(t, baseline, "highlights", 1)[0], object{"change_set_id": created.header.Get("X-Change-Set"), "op_count": 1})
	current := saveSnapshot(t, s, a, id)
	second := s.call(t, a, "setFinalSnapshot", id+"/"+current, `{"name":"星原"}`, 201)
	wantFields(t, second.body, object{"name": "星原", "is_current_final": true, "diff_to_now": 0})
	wantReplay(t, first, s.call(t, b, "setFinalSnapshot", id+"/"+from, "", 201, "Idempotency-Key", "first"))
	wantFields(t, snapshotBaseline(t, s, b, id), object{"snapshot_id": second.body["id"], "changes_since": 0, "set_by_member_id": me, "highlights": []any{}})
	versions := rowsOf(t, s.call(t, b, "listSnapshots", id, "", 200).body, "items", 5)
	wantFields(t, versions[0], second.body)
	wantFields(t, versions[1], object{"id": current, "kind": "manual", "name": "示例之旅", "is_current_final": false})
	wantFields(t, versions[2], object{"id": first.body["id"], "kind": "final", "is_current_final": false})
	wantFields(t, versions[3], object{"id": from, "kind": "manual", "is_current_final": false, "diff_to_now": 1})
	snapshotUndo(t, s, b, id, second, 1)
	wantFields(t, snapshotBaseline(t, s, a, id), baseline)
	wantFields(t, rowsOf(t, s.call(t, a, "listSnapshots", id, "", 200).body, "items", 4)[1], first.body)
	snapshotUndo(t, s, a, id, first, 1)
	wantFields(t, obj(t, s.call(t, b, "getBook", id, "", 200).body["book"]), object{"baseline": nil})
}

func TestSnapshotDailyImageNamingAndPagination(t *testing.T) {
	s, a, id, me := newItinerary(t)
	s.call(t, a, "createItem", id, itineraryItem, 201)
	s.call(t, a, "createBooking", id, itineraryBooking, 201)
	daily := rowsOf(t, s.call(t, a, "listSnapshots", id, "", 200).body, "items", 1)[0]
	wantFields(t, daily, object{"kind": "auto_daily", "name": nil, "diff_to_now": 2, "is_current_final": false})
	path := id + "/" + textField(t, daily, "id")
	wantInvalid(t, s.call(t, a, "setFinalSnapshot", path, "", 400), "name")
	named := s.call(t, a, "setFinalSnapshot", path, `{"name":"雾川"}`, 201)
	wantFields(t, named.body, object{"name": "雾川", "kind": "final", "diff_to_now": 2, "created_by_member_id": me})
	manual := s.call(t, a, "createSnapshot", id, manualSnapshotInput, 201, "Idempotency-Key", "save")
	wantFields(t, manual.body, object{"kind": "manual", "name": "示例之旅", "created_by_member_id": me, "change_set_id": nil, "is_current_final": false, "diff_to_now": 0, "book_id": id})
	wantReplay(t, manual, s.call(t, a, "createSnapshot", id, manualSnapshotInput, 201, "Idempotency-Key", "save"))
	wantRule(t, s.call(t, a, "createSnapshot", id, `{"name":"星原"}`, 422, "Idempotency-Key", "save"), "idempotency_key_reused")
	page := s.call(t, a, "listSnapshots", id+"?limit=2", "", 200).body
	wantFields(t, page, object{"items": []any{manual.body, named.body}, "next_cursor": named.body["id"]})
	tail := s.call(t, a, "listSnapshots", id+"?limit=2&cursor="+textField(t, page, "next_cursor"), "", 200).body
	wantFields(t, tail, object{"items": []any{daily}, "next_cursor": nil})
}

func TestSnapshotFinalRequiresWebIncludingUndoAndRedo(t *testing.T) {
	v := visit(t)
	from := saveSnapshot(t, v.site, v.owner, v.book)
	path := v.book + "/" + from
	for _, op := range []string{"setFinalSnapshot", "restoreSnapshot"} {
		wantProblem(t, v.call(t, v.owner, op, path, "", 403, v.bearer()...), "human_only", nil)
	}
	final := v.call(t, v.owner, "setFinalSnapshot", path, "", 201)
	original := v.book + "/" + final.header.Get("X-Change-Set")
	wantProblem(t, v.call(t, v.owner, "revertChangeSet", original, "", 403, v.bearer()...), "human_only", nil)
	base := snapshotBaseline(t, v.site, v.peer, v.book)
	wantFields(t, base, object{"snapshot_id": final.body["id"]})
	undo := v.call(t, v.peer, "revertChangeSet", original, "", 200)
	inverse := v.book + "/" + undo.header.Get("X-Change-Set")
	wantProblem(t, v.call(t, v.owner, "revertChangeSet", inverse, "", 403, v.bearer()...), "human_only", nil)
	wantFields(t, obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"]), object{"baseline": nil})
	snapshotUndo(t, v.site, v.owner, v.book, undo, 1)
	wantFields(t, snapshotBaseline(t, v.site, v.peer, v.book), base)
	versions := rowsOf(t, v.call(t, v.peer, "listSnapshots", v.book, "", 200).body, "items", 3)
	wantFields(t, versions[0], final.body)
}

func TestSnapshotWebCanSaveCurrentAsOneFinalAndUndoIt(t *testing.T) {
	v := visit(t)
	const input = `{"name":"星原","final":true}`
	other := v.login(t, "团团")
	wantProblem(t, v.call(t, other, "createSnapshot", v.book, input, 404), "not_found", nil)
	wantProblem(t, v.call(t, v.owner, "createSnapshot", v.book, input, 403, v.bearer()...), "human_only", nil)
	v.tool(t, "create_snapshot", object{"book_id": v.book, "name": "星原", "final": true}, "human_only")
	for _, invalid := range []string{`{"name":"星原","final":null}`, `{"name":"星原","final":"true"}`} {
		wantInvalid(t, v.call(t, v.owner, "createSnapshot", v.book, invalid, 400), "final")
	}
	manual := v.call(t, v.owner, "createSnapshot", v.book, `{"name":"雾川","final":false}`, 201)
	wantFields(t, manual.body, object{"kind": "manual", "is_current_final": false})
	rowsOf(t, v.call(t, v.owner, "listSnapshots", v.book, "", 200).body, "items", 2)
	v.call(t, v.peer, "createItem", v.book, itineraryItem, 201)
	final := v.call(t, v.owner, "createSnapshot", v.book, input, 201, "Idempotency-Key", "current-final")
	wantReplay(t, final, v.call(t, v.owner, "createSnapshot", v.book, input, 201, "Idempotency-Key", "current-final"))
	group := final.header.Get("X-Change-Set")
	wantFields(t, final.body, object{"kind": "final", "name": "星原", "is_current_final": true, "created_by_member_id": v.member, "diff_to_now": 0, "change_set_id": nil})
	activity := v.call(t, v.peer, "getChangeSet", v.book+"/"+group, "", 200).body
	wantFields(t, activity, object{"id": group, "status": "applied", "op_count": 1})
	wantFields(t, rowsOf(t, activity, "ops", 1)[0], object{"entity": "snapshot", "entity_id": final.body["id"], "action": "create"})
	versions := rowsOf(t, v.call(t, v.peer, "listSnapshots", v.book, "", 200).body, "items", 3)
	wantFields(t, versions[0], final.body)
	wantFields(t, versions[1], object{"id": manual.body["id"], "kind": "manual", "diff_to_now": 1})
	wantFields(t, snapshotBaseline(t, v.site, v.peer, v.book), object{"snapshot_id": final.body["id"], "set_by_member_id": v.member, "changes_since": 0})
	snapshotUndo(t, v.site, v.owner, v.book, final, 1)
	wantFields(t, obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"]), object{"baseline": nil})
	rowsOf(t, v.call(t, v.peer, "listSnapshots", v.book, "", 200).body, "items", 2)
	t.Log("POST /snapshots final=true returned 201 and one operation, replay created no copy, peer saw baseline, undo cleared it")
	v.cleanLogs(t)
}
