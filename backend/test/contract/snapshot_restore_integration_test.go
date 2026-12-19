//go:build integration

package contract_test

import "testing"

func wantSnapshotRestore(t *testing.T, restored reply, count int) {
	t.Helper()
	wantFields(t, restored.body, object{"restored": count, "skipped": []any{}})
	group := restored.header.Get("X-Change-Set")
	if count == 0 {
		wantFields(t, restored.body, object{"change_set_id": nil})
		if group != "" {
			t.Fatal("no-op restore emitted a change header")
		}
	} else if group == "" || group != restored.body["change_set_id"] {
		t.Fatal("restore group does not match change header")
	}
}

func TestSnapshotDefaultRestorePreservesLedgerAndSavesExactBeforeImage(t *testing.T) {
	v := visit(t)
	from := saveSnapshot(t, v.site, v.owner, v.book)
	path := v.book + "/" + from
	item := v.call(t, v.owner, "createItem", v.book, itineraryItem, 201)
	v.call(t, v.owner, "createBooking", v.book, itineraryBooking, 201)
	page := v.tool(t, "upsert_page", object{"book_id": v.book, "title": "雾川", "body_md": "星原"}, "")
	expense := v.call(t, v.owner, "createExpense", v.book, ledgerExpense, 201)
	before := saveSnapshot(t, v.site, v.peer, v.book)
	restore := func() reply {
		t.Helper()
		return v.call(t, v.peer, "restoreSnapshot", path, "", 200, "Idempotency-Key", "restore")
	}
	saved := restore()
	wantSnapshotRestore(t, saved, 3)
	wantReplay(t, saved, restore())
	wantRule(t, v.call(t, v.peer, "restoreSnapshot", path, `{"scopes":["ledger"]}`, 422, "Idempotency-Key", "restore"), "idempotency_key_reused")
	versions := v.call(t, v.peer, "listSnapshots", v.book, "", 200).body
	auto := rowsOf(t, versions, "items", 5)[0]
	wantFields(t, auto, object{"kind": "auto_restore", "name": nil, "diff_to_now": 3, "change_set_id": saved.body["change_set_id"]})
	pre := textField(t, auto, "id")
	wantSnapshotEqual(t, v.site, v.owner, v.book, pre, before)
	wantProblem(t, v.call(t, v.owner, "getItem", v.book+"/"+textField(t, item.body, "id"), "", 404), "not_found", nil)
	rowsOf(t, v.call(t, v.owner, "listBookings", v.book, "", 200).body, "items", 0)
	v.tool(t, "get_page", object{"book_id": v.book, "page_id": page["id"]}, "not_found")
	wantFields(t, v.call(t, v.owner, "getExpense", v.book+"/"+textField(t, expense.body, "id"), "", 200).body, expense.body)
	report := snapshotReport(t, v.site, v.peer, v.book, from, "", false)
	wantFields(t, obj(t, report["summary"]), object{"total": 1, "via_ai": 0})
	entry := snapshotEntry(t, rowsOf(t, report, "sections", 1)[0], "ledger")
	wantFields(t, entry, object{"kind": "add", "entity_id": expense.body["id"]})
	wantSnapshotRestore(t, v.call(t, v.peer, "restoreSnapshot", path, `{}`, 200), 0)
	wantFields(t, v.call(t, v.owner, "listSnapshots", v.book, "", 200).body, versions)
	snapshotUndoWithPre(t, v.site, v.owner, v.book, saved, 3, pre)
	wantSnapshotEqual(t, v.site, v.peer, v.book, pre, "")
	wantFields(t, v.tool(t, "get_page", object{"book_id": v.book, "page_id": page["id"]}, ""), object{"body_md": "星原", "version": 3})
}

func TestSnapshotRestoreScopesKeepUnselectedChanges(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	from := saveSnapshot(t, s, a, id)
	day := id + "/2026-12-01"
	s.call(t, a, "patchDay", day, `{"city":"星原"}`, 200, "If-Match", `"0"`)
	first := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	second := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	s.call(t, a, "upsertLeg", id, itineraryRoute(first, second), 201)
	booking := s.call(t, a, "createBooking", id, itineraryBooking, 201)
	expense := s.call(t, b, "createExpense", id, ledgerExpense, 201)
	path := id + "/" + from
	restore := func(scope string, count int) {
		t.Helper()
		input := ledgerInput(t, object{"scopes": []string{scope}})
		wantSnapshotRestore(t, s.call(t, b, "restoreSnapshot", path, input, 200), count)
	}
	restore("ledger", 1)
	wantProblem(t, s.call(t, a, "getExpense", id+"/"+textField(t, expense.body, "id"), "", 404), "not_found", nil)
	report := snapshotReport(t, s, a, id, from, "", false)
	wantFields(t, obj(t, report["summary"]), object{"total": 5})
	wantFields(t, obj(t, obj(t, report["summary"])["by_category"]), object{"ledger": 0, "items": 3, "legs": 1, "bookings": 1})
	restore("itinerary", 4)
	calendar := s.call(t, a, "getDay", day, "", 200).body
	wantFields(t, obj(t, calendar["day"]), object{"city": nil, "item_count": 0})
	rowsOf(t, calendar, "items", 0)
	rowsOf(t, calendar, "legs", 0)
	wantFields(t, rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 1)[0], booking.body)
	restore("bookings", 1)
	wantSnapshotEqual(t, s, a, id, from, "")
}

func TestSnapshotRestoreSkipsSettledExpensesAndConfirmedTransfers(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	from := saveSnapshot(t, s, b, id)
	expense := s.call(t, b, "createExpense", id, ledgerExpense, 201)
	sent := s.call(t, a, "markTransferSent", id, ledgerTransfer(me, peer, 100), 201)
	transfer := textField(t, sent.body, "id")
	confirmed := s.call(t, b, "confirmTransfer", id+"/"+transfer, "", 200, "If-Match", `"1"`)
	before := s.call(t, b, "listSnapshots", id, "", 200).body
	saved := s.call(t, a, "restoreSnapshot", id+"/"+from, `{"scopes":["ledger"]}`, 200)
	wantFields(t, saved.body, object{"change_set_id": nil, "restored": 0})
	if saved.header.Get("X-Change-Set") != "" {
		t.Fatal("all-skipped restoration created a change set")
	}
	skipped := rowsOf(t, saved.body, "skipped", 2)
	wantFields(t, skipped[0], object{"entity": "expense", "entity_id": expense.body["id"], "date": nil, "reason": "settled"})
	wantFields(t, skipped[1], object{"entity": "transfer", "entity_id": transfer, "date": nil, "reason": "settled"})
	wantFields(t, s.call(t, b, "listSnapshots", id, "", 200).body, before)
	wantFields(t, s.call(t, b, "getSettlement", id, "", 200).body, object{"settled": true, "transfers": []any{confirmed.body}})
	wantFields(t, s.call(t, a, "getExpense", id+"/"+textField(t, expense.body, "id"), "", 200).body, expense.body)
}

func TestSnapshotRestoreDayFieldChecksCurrentVersionAndPreservesOtherFields(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	path := id + "/2026-12-01"
	s.call(t, a, "patchDay", path, `{"city":"雾川","title":"示例之旅"}`, 200, "If-Match", `"0"`)
	from := saveSnapshot(t, s, b, id)
	s.call(t, b, "patchDay", path, `{"city":"星原","title":"雾川"}`, 200, "If-Match", `"1"`)
	input := ledgerInput(t, object{"from": from, "entity": "day", "date": "2026-12-01", "field": "city"})
	conflict := s.call(t, a, "restoreDifference", id, input, 409, "If-Match", `"1"`)
	wantProblem(t, conflict, "version_conflict", object{"current": object{
		"entity": "day", "entity_id": nil, "date": "2026-12-01", "version": float64(2), "updated_by_member_id": peer,
		"fields": []any{object{"name": "city", "before": nil, "after": "星原"}, object{"name": "title", "before": nil, "after": "雾川"}},
	}})
	retry := func() reply {
		t.Helper()
		return s.call(t, a, "restoreDifference", id, input, 200, "If-Match", `"2"`, "Idempotency-Key", "field")
	}
	restored := retry()
	wantSnapshotRestore(t, restored, 1)
	wantReplay(t, restored, retry())
	wantSnapshotRestore(t, s.call(t, a, "restoreDifference", id, input, 200, "If-Match", `"3"`), 0)
	day := obj(t, s.call(t, b, "getDay", path, "", 200).body["day"])
	wantFields(t, day, object{"version": 3, "city": "雾川", "title": "雾川", "updated_by_member_id": me})
	entry := snapshotEntry(t, rowsOf(t, snapshotReport(t, s, b, id, from, "", false), "sections", 1)[0], "2026-12-01")
	wantFields(t, entry, object{"entity": "day", "entity_id": nil, "date": "2026-12-01", "version": 3})
	wantFields(t, rowsOf(t, entry, "fields", 1)[0], object{"name": "title", "before": "示例之旅", "after": "雾川"})
	snapshotUndo(t, s, b, id, restored, 1)
	wantFields(t, obj(t, s.call(t, a, "getDay", path, "", 200).body["day"]), object{"version": 4, "city": "星原", "title": "雾川"})
}

func TestSnapshotRestoreDeletedItemNeedsZeroAndKeepsVersionHistory(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	item := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	from := saveSnapshot(t, s, a, id)
	path := id + "/" + item
	s.call(t, a, "deleteItem", path, "", 204, "If-Match", `"1"`)
	input := snapshotItemInput(from, item)
	conflict := s.call(t, b, "restoreDifference", id, input, 409, "If-Match", `"1"`)
	wantProblem(t, conflict, "version_conflict", object{"current": object{
		"entity": "item", "entity_id": item, "date": nil, "version": float64(0), "updated_by_member_id": nil, "fields": []any{},
	}})
	restored := s.call(t, b, "restoreDifference", id, input, 200, "If-Match", `"0"`)
	wantSnapshotRestore(t, restored, 1)
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"id": item, "title": "雾川", "version": 3, "updated_by_member_id": peer})
	rowsOf(t, s.call(t, b, "listTrash", id, "", 200).body, "items", 0)
	wantSnapshotEqual(t, s, a, id, from, "")
	snapshotUndo(t, s, a, id, restored, 1)
	wantProblem(t, s.call(t, b, "getItem", path, "", 404), "not_found", nil)
}

func TestSnapshotRestoreGroupRevertsOnlySelectedGroupAndCanBeUndone(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	item := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	path := id + "/" + item
	edit := s.call(t, a, "patchItem", path, `{"title":"星原"}`, 200, "If-Match", `"1"`)
	group := edit.header.Get("X-Change-Set")
	s.call(t, a, "createBooking", id, itineraryBooking, 201, "X-Change-Set", group)
	other := s.call(t, b, "createExpense", id, ledgerExpense, 201)
	before := saveSnapshot(t, s, a, id)
	body := snapshotGroupInput(group)
	result := s.call(t, b, "restoreDifference", id, body, 200)
	wantSnapshotRestore(t, result, 2)
	wantFields(t, itineraryChange(t, s, a, id, edit), object{"status": "reverted", "op_count": 2})
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"version": 3, "title": "雾川"})
	rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 0)
	wantFields(t, s.call(t, a, "getExpense", id+"/"+textField(t, other.body, "id"), "", 200).body, other.body)
	wantRule(t, s.call(t, b, "restoreDifference", id, body, 422), "not_applied")
	snapshotUndo(t, s, a, id, result, 2)
	wantSnapshotEqual(t, s, b, id, before, "now")
}
