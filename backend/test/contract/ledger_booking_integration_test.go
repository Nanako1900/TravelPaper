//go:build integration

package contract_test

import (
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestLedgerBookingAndExpenseAreRecordedAndRevertedTogether(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	const plan = `{"date":"2026-12-01","title":"雾川","type":"sight","needs_booking":true}`
	item := s.call(t, a, "createItem", id, plan, 201)
	booking := textField(t, item.body, "booking_id")
	path := id + "/" + booking
	current := func() object {
		t.Helper()
		return rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 1)[0]
	}
	before := current()
	missing := s.call(t, b, "markBookingBooked", path, `{"record_expense":true}`, 422, "If-Match", `"1"`)
	wantRule(t, missing, "booking_payment_required")
	wantFields(t, current(), before)
	rowsOf(t, s.call(t, a, "listExpenses", id, "", 200).body, "items", 0)
	const payment = `{"record_expense":true,"paid":{"amount":3200,"currency":"JPY"}}`
	save := func() reply {
		t.Helper()
		return s.call(t, b, "markBookingBooked", path, payment, 200, "If-Match", `"1"`, "Idempotency-Key", "booked")
	}
	booked := save()
	wantReplay(t, booked, save())
	wantFields(t, booked.body, object{"id": booking, "status": "booked", "version": 2, "assignee_member_id": peer, "updated_by_member_id": peer})
	wantRule(t, s.call(t, b, "markBookingBooked", path, payment, 422, "If-Match", `"2"`), "already_exists")
	wantFields(t, current(), booked.body)
	key := textField(t, booked.body, "expense_id")
	expense := rowsOf(t, s.call(t, a, "listExpenses", id, "", 200).body, "items", 1)[0]
	wantFields(t, expense, object{
		"id": key, "item_id": item.body["id"], "booking_id": booking, "category": "sight", "description": "雾川",
		"updated_by_member_id": peer, "amount": booked.body["paid"], "version": 1,
	})
	wantMoney(t, expense, "amount", "JPY", 3200)
	wantEqualExpense(t, expense, me, peer, peer, 3200)
	ops := rowsOf(t, itineraryChange(t, s, a, id, booked), "ops", 2)
	wantFields(t, ops[0], object{"entity": "booking", "entity_id": booking, "action": "update"})
	wantFields(t, ops[1], object{"entity": "expense", "entity_id": key, "action": "create"})
	undo := s.call(t, a, "revertChangeSet", id+"/"+booked.header.Get("X-Change-Set"), "", 200)
	for i, result := range rowsOf(t, undo.body, "results", 2) {
		wantFields(t, result, object{"op_id": ops[i]["id"], "outcome": "reverted", "reason": nil})
	}
	wantFields(t, current(), object{"status": "todo", "paid": nil, "expense_id": nil, "assignee_member_id": nil, "version": 3, "updated_by_member_id": me})
	wantProblem(t, s.call(t, b, "getExpense", id+"/"+key, "", 404), "not_found", nil)
	wantFields(t, rowsOf(t, s.call(t, b, "listTrash", id, "", 200).body, "items", 1)[0], object{"entity": "expense", "entity_id": key})
}

func TestLedgerBookingLinkTracksDeletionAndRestoration(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	booking := s.call(t, a, "createBooking", id, itineraryBooking, 201)
	key := textField(t, booking.body, "id")
	current := func() object {
		t.Helper()
		return rowsOf(t, s.call(t, b, "listBookings", id, "", 200).body, "items", 1)[0]
	}
	in := object{"amount": object{"amount": 300, "currency": "CNY"}, "booking_id": key}
	add := func() reply {
		t.Helper()
		return s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	}
	expense := add()
	linked := current()
	wantFields(t, linked, object{"expense_id": expense.body["id"], "version": 2})
	stale := s.call(t, b, "patchBooking", id+"/"+key, `{"title":"雾川"}`, 409, "If-Match", `"1"`)
	wantProblem(t, stale, "version_conflict", object{"current": linked})
	path := id + "/" + textField(t, expense.body, "id")
	s.call(t, b, "deleteExpense", path, "", 204, "If-Match", `"1"`)
	wantFields(t, current(), object{"expense_id": nil, "version": 3, "updated_by_member_id": peer})
	trash := rowsOf(t, s.call(t, b, "listTrash", id, "", 200).body, "items", 1)[0]
	entry := id + "/" + textField(t, trash, "id")
	restored := s.call(t, b, "restoreTrashEntry", entry, "", 200)
	wantFields(t, restored.body, object{"id": expense.body["id"], "booking_id": key, "version": 3})
	wantFields(t, current(), object{"expense_id": expense.body["id"], "version": 4})
	s.call(t, b, "deleteExpense", path, "", 204, "If-Match", `"3"`)
	second := rowsOf(t, s.call(t, b, "listTrash", id, "", 200).body, "items", 1)[0]
	other := add()
	wantRule(t, s.call(t, b, "restoreTrashEntry", id+"/"+textField(t, second, "id"), "", 422), "already_exists")
	wantFields(t, current(), object{"expense_id": other.body["id"], "version": 6})
}

func TestLedgerRecoveryAfterReferencedItemAndBookingWerePurged(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	item := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	booking := textField(t, s.call(t, a, "createBooking", id, itineraryBooking, 201).body, "id")
	in := object{"amount": object{"amount": 300, "currency": "CNY"}, "item_id": item, "booking_id": booking}
	created := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	path := id + "/" + textField(t, created.body, "id")
	s.call(t, a, "deleteItem", id+"/"+item, "", 204, "If-Match", `"1"`)
	s.call(t, a, "deleteBooking", id+"/"+booking, "", 204, "If-Match", `"2"`)
	// Advance the age of only the two linked tombstones in the test schema.
	_, err := s.pool.Exec(t.Context(), `UPDATE tp_entities SET deleted_at=now()-interval '31 days'
 WHERE book_id=$1 AND deleted_at IS NOT NULL AND kind IN ('item','booking')`, id)
	testdb.Require(t, err)
	n, err := s.engine.Purge(t.Context())
	testdb.Require(t, err)
	if n != 2 {
		t.Fatal("expected two expired targets")
	}
	s.call(t, a, "deleteExpense", path, "", 204, "If-Match", `"1"`)
	trash := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	restored := s.call(t, a, "restoreTrashEntry", id+"/"+textField(t, trash, "id"), "", 200)
	wantFields(t, restored.body, object{"amount": created.body["amount"], "version": 3, "item_id": item, "booking_id": booking})
	wantProblem(t, s.call(t, a, "getItem", id+"/"+item, "", 404), "not_found", nil)
	rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 0)
	detached := s.call(t, a, "patchExpense", path, `{"item_id":null,"booking_id":null}`, 200, "If-Match", `"3"`)
	wantFields(t, detached.body, object{"item_id": nil, "booking_id": nil, "version": 4})
	for field, target := range map[string]string{"item_id": item, "booking_id": booking} {
		wantProblem(t, s.call(t, a, "patchExpense", path, ledgerInput(t, object{field: target}), 404, "If-Match", `"4"`), "not_found", nil)
	}
}

func TestLedgerBudgetCombinesItemRangePerPersonLegAndActualShares(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	s.call(t, a, "setRate", id+"/JPY", ledgerRate, 201)
	const input = `{"date":"2026-12-01","title":"星原","type":"food","estimate":{"min":101,"max":201,"currency":"JPY"}}`
	from := textField(t, s.call(t, a, "createItem", id, input, 201).body, "id")
	to := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	leg := strings.TrimSuffix(itineraryRoute(from, to), "}") + `,"cost":{"amount":50,"currency":"JPY"},"cost_per_person":true}`
	s.call(t, b, "upsertLeg", id, leg, 201)
	in := object{"date": "2026-12-01", "item_id": from, "category": "food", "amount": object{"amount": 151, "currency": "JPY"}}
	s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	report := s.call(t, b, "getBudget", id, "", 200).body
	check := func(line object, low, high, spent int) {
		t.Helper()
		wantFields(t, obj(t, line["estimate"]), object{"min": low, "max": high, "currency": "CNY"})
		wantMoney(t, line, "actual", "CNY", spent)
	}
	check(obj(t, report["total"]), 1005, 1505, 755)
	days := rowsOf(t, report, "by_day", 5)
	wantFields(t, days[0], object{"date": "2026-12-01"})
	check(days[0], 1005, 1505, 755)
	for _, d := range days[1:] {
		wantFields(t, d, object{"estimate": nil})
		wantMoney(t, d, "actual", "CNY", 0)
	}
	categories := map[string]object{}
	for _, row := range rowsOf(t, report, "by_category", 2) {
		categories[textField(t, row, "category")] = row
	}
	check(categories["food"], 505, 1005, 755)
	check(categories["transport"], 500, 500, 0)
	members := rowsOf(t, report, "by_member", 2)
	wantFields(t, members[0], object{"member_id": me})
	wantFields(t, members[1], object{"member_id": peer})
	check(members[0], 503, 753, 378)
	check(members[1], 502, 752, 377)
}
