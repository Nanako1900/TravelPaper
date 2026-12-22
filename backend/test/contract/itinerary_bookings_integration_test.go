//go:build integration

package contract_test

import (
	"fmt"
	"testing"
	"time"
)

func TestItineraryBookingClaimPermissionsVersionsAndPayment(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	created := s.call(t, a, "createBooking", id, itineraryBooking, 201, "Idempotency-Key", "booking")
	wantReplay(t, created, s.call(t, a, "createBooking", id, itineraryBooking, 201, "Idempotency-Key", "booking"))
	wantFields(t, created.body, object{
		"version": 1, "updated_by_member_id": me, "book_id": id, "item_id": nil, "title": "星原", "status": "todo", "assignee_member_id": nil,
		"due_date": nil, "paid": nil, "note": nil, "free_cancel_until": nil, "confirmation_no": nil, "expense_id": nil,
	})
	path := id + "/" + textField(t, created.body, "id")
	claim := s.call(t, b, "claimBooking", path, "", 200, "If-Match", `"1"`, "Idempotency-Key", "claim")
	wantFields(t, claim.body, object{"assignee_member_id": peer, "updated_by_member_id": peer, "version": 2})
	wantReplay(t, claim, s.call(t, b, "claimBooking", path, "", 200, "If-Match", `"1"`, "Idempotency-Key", "claim"))
	for _, tc := range []struct{ op, body string }{
		{"claimBooking", ""}, {"unclaimBooking", ""}, {"markBookingBooked", ""},
		{"patchBooking", `{"title":"雾川"}`}, {"deleteBooking", ""},
	} {
		stale := s.call(t, a, tc.op, path, tc.body, 409, "If-Match", `"1"`)
		wantProblem(t, stale, "version_conflict", object{"current": claim.body})
	}
	wantRule(t, s.call(t, a, "claimBooking", path, "", 422, "If-Match", `"2"`), "booking_already_claimed")
	wantProblem(t, s.call(t, a, "unclaimBooking", path, "", 403, "If-Match", `"2"`), "forbidden", nil)
	// Marking an assigned reservation as booked must preserve its owner.
	byPeer := s.call(t, a, "markBookingBooked", path, "", 200, "If-Match", `"2"`)
	wantFields(t, byPeer.body, object{"status": "booked", "assignee_member_id": peer, "updated_by_member_id": me, "version": 3})
	released := s.call(t, b, "unclaimBooking", path, "", 200, "If-Match", `"3"`)
	wantFields(t, released.body, object{"assignee_member_id": nil, "version": 4})
	reopened := s.call(t, b, "patchBooking", path, `{"status":"todo"}`, 200, "If-Match", `"4"`)
	wantFields(t, reopened.body, object{"status": "todo", "version": 5})
	const payment = `{"paid":{"amount":200,"currency":"JPY"},"confirmation_no":"示例之旅"}`
	saved := s.call(t, a, "markBookingBooked", path, payment, 200, "If-Match", `"5"`, "Idempotency-Key", "booked")
	wantReplay(t, saved, s.call(t, a, "markBookingBooked", path, payment, 200, "If-Match", `"5"`, "Idempotency-Key", "booked"))
	wantFields(t, saved.body, object{"status": "booked", "assignee_member_id": me, "version": 6, "confirmation_no": "示例之旅", "expense_id": nil})
	wantFields(t, obj(t, saved.body["paid"]), object{"amount": 200, "currency": "JPY"})
	wantInvalid(t, s.call(t, a, "patchBooking", path, `{"paid":{"amount":-1}}`, 400, "If-Match", `"6"`), "paid")
	revised := s.call(t, a, "patchBooking", path, `{"paid":{"amount":250},"confirmation_no":null}`, 200, "If-Match", `"6"`)
	wantFields(t, obj(t, revised.body["paid"]), object{"amount": 250, "currency": "JPY"})
	wantFields(t, revised.body, object{"version": 7, "confirmation_no": nil, "assignee_member_id": me})
	wantFields(t, rowsOf(t, s.call(t, b, "listBookings", id, "", 200).body, "items", 1)[0], revised.body)
	wantFields(t, obj(t, s.call(t, b, "getBook", id, "", 200).body["counts"]), object{"bookings_todo": 0, "bookings_total": 1})
}

func TestItineraryAutomaticBookingDetachAndRelink(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	const input = `{"date":"2026-12-01","title":"雾川","needs_booking":true}`
	item := s.call(t, a, "createItem", id, input, 201)
	itemID := textField(t, item.body, "id")
	bookingID := textField(t, item.body, "booking_id")
	path := id + "/" + itemID
	booking := id + "/" + bookingID
	ops := rowsOf(t, itineraryChange(t, s, a, id, item), "ops", 2)
	wantFields(t, ops[0], object{"entity": "item", "entity_id": itemID, "action": "create"})
	wantFields(t, ops[1], object{"entity": "booking", "entity_id": bookingID, "action": "create"})
	only := func() object {
		t.Helper()
		return rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 1)[0]
	}
	wantFields(t, only(), object{"title": "雾川", "status": "todo", "version": 1, "item_id": itemID, "id": bookingID})
	wantFields(t, obj(t, s.call(t, a, "getBook", id, "", 200).body["counts"]), object{"bookings_todo": 1, "bookings_total": 1})
	duplicate := fmt.Sprintf(`{"title":"星原","item_id":%q}`, itemID)
	wantRule(t, s.call(t, a, "createBooking", id, duplicate, 422), "already_exists")
	saved := s.call(t, a, "markBookingBooked", booking, `{"paid":{"amount":200,"currency":"JPY"}}`, 200, "If-Match", `"1"`)
	closed := s.call(t, a, "patchItem", path, `{"needs_booking":false}`, 200, "If-Match", `"1"`)
	wantFields(t, closed.body, object{"version": 2, "needs_booking": false, "booking_id": nil})
	wantFields(t, only(), object{"id": bookingID, "status": "booked", "paid": saved.body["paid"], "version": 3, "item_id": nil})
	linked := s.call(t, a, "patchBooking", booking, fmt.Sprintf(`{"item_id":%q}`, itemID), 200, "If-Match", `"3"`)
	wantFields(t, linked.body, object{"version": 4, "item_id": itemID})
	current := s.call(t, a, "getItem", path, "", 200).body
	wantFields(t, current, object{"needs_booking": true, "booking_id": bookingID})
	s.call(t, a, "deleteBooking", booking, "", 204, "If-Match", `"4"`)
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"needs_booking": false, "booking_id": nil})
	rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 0)
	other := s.call(t, a, "createBooking", id, duplicate, 201)
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"needs_booking": true, "booking_id": other.body["id"]})
	trash := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	wantRule(t, s.call(t, a, "restoreTrashEntry", id+"/"+textField(t, trash, "id"), "", 422), "already_exists")
	wantFields(t, only(), other.body)
}

func TestItineraryDeletingItemKeepsReservationAndUndoRestoresLink(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	item := s.call(t, a, "createItem", id, itineraryItem, 201)
	path := id + "/" + textField(t, item.body, "id")
	linked := s.call(t, a, "patchItem", path, `{"needs_booking":true}`, 200, "If-Match", `"1"`)
	bookingID := textField(t, linked.body, "booking_id")
	wantFields(t, linked.body, object{"version": 2, "needs_booking": true})
	removed := s.call(t, a, "deleteItem", path, "", 204, "If-Match", `"2"`)
	separate := rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 1)[0]
	wantFields(t, separate, object{"id": bookingID, "item_id": nil, "version": 2, "title": "雾川"})
	wantProblem(t, s.call(t, a, "getItem", path, "", 404), "not_found", nil)
	ops := rowsOf(t, itineraryChange(t, s, a, id, removed), "ops", 2)
	wantFields(t, ops[0], object{"entity": "booking", "entity_id": bookingID, "action": "update"})
	wantFields(t, ops[1], object{"entity": "item", "entity_id": item.body["id"], "action": "delete"})
	undo := s.call(t, a, "revertChangeSet", id+"/"+removed.header.Get("X-Change-Set"), "", 200)
	for _, row := range rowsOf(t, undo.body, "results", 2) {
		wantFields(t, row, object{"outcome": "reverted", "reason": nil})
	}
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"needs_booking": true, "booking_id": bookingID, "version": 4})
	restored := rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 1)[0]
	wantFields(t, restored, object{"id": bookingID, "item_id": item.body["id"], "version": 3})
	rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 0)
}

func TestItineraryBookingPagesAndRemindersFollowAssigneeAndStatus(t *testing.T) {
	s, a, id := openTrip(t)
	b, _ := itineraryPeer(t, s, a, id)
	undated := s.call(t, a, "createBooking", id, itineraryBooking, 201)
	// Both dates remain in the alert window if midnight passes during this test.
	now := time.Now().UTC()
	due, cancel := now.AddDate(0, 0, 1).Format(time.DateOnly), now.AddDate(0, 0, 2).Format(time.DateOnly)
	input := fmt.Sprintf(`{"title":"雾川","due_date":%q,"free_cancel_until":%q}`, due, cancel)
	created := s.call(t, a, "createBooking", id, input, 201)
	booking := textField(t, created.body, "id")
	first := s.call(t, b, "listBookings", id+"?limit=1", "", 200).body
	wantFields(t, rowsOf(t, first, "items", 1)[0], created.body)
	tail := s.call(t, b, "listBookings", id+"?cursor="+textField(t, first, "next_cursor"), "", 200).body
	wantFields(t, tail, object{"next_cursor": nil})
	wantFields(t, rowsOf(t, tail, "items", 1)[0], undated.body)
	reminder := object{"kind": "booking_due", "overdue": false, "assignee_member_id": nil, "date": due, "subject": "雾川", "actor_member_id": nil, "target": object{"book_id": id, "type": "booking", "id": booking}}
	wantAttention(t, s, a, reminder)
	wantAttention(t, s, b, reminder)
	path := id + "/" + booking
	s.call(t, b, "claimBooking", path, "", 200, "If-Match", `"1"`)
	wantAttention(t, s, a)
	delete(reminder, "assignee_member_id")
	wantAttention(t, s, b, reminder)
	s.call(t, b, "markBookingBooked", path, "", 200, "If-Match", `"2"`)
	delete(reminder, "overdue")
	reminder["kind"], reminder["date"] = "free_cancel_due", cancel
	wantAttention(t, s, a)
	wantAttention(t, s, b, reminder)
	s.call(t, b, "patchBooking", path, `{"status":"dropped"}`, 200, "If-Match", `"3"`)
	wantAttention(t, s, b)
}
