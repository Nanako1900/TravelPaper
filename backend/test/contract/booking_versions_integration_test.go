//go:build integration

package contract_test

import (
	"fmt"
	"testing"
)

func TestIndependentBookingEditsInvalidateOnlyAffectedItems(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	makeItem := func() string { return textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id") }
	first, second := makeItem(), makeItem()
	firstPath, secondPath := id+"/"+first, id+"/"+second
	created := s.call(t, b, "createBooking", id, fmt.Sprintf(`{"title":"星原","item_id":%q}`, first), 201)
	booking := textField(t, created.body, "id")
	link := id + "/" + booking
	check := func(path string, version int, by string, bookingID any) object {
		t.Helper()
		current := s.call(t, a, "getItem", path, "", 200).body
		wantFields(t, current, object{"title": "雾川", "version": version, "updated_by_member_id": by, "needs_booking": bookingID != nil, "booking_id": bookingID})
		return current
	}
	conflict := func(path, tag string, want bool, latest object) {
		t.Helper()
		r := s.call(t, a, "patchItem", path, fmt.Sprintf(`{"title":"星原","needs_booking":%t}`, want), 409, "If-Match", tag)
		wantProblem(t, r, "version_conflict", object{"current": latest})
	}
	current := check(firstPath, 2, peer, booking)
	check(secondPath, 1, me, nil)
	conflict(firstPath, `"1"`, false, current)
	ops := rowsOf(t, itineraryChange(t, s, a, id, created), "ops", 2)
	wantFields(t, ops[1], object{"entity": "item", "entity_id": first, "action": "update"})
	wantFields(t, rowsOf(t, ops[1], "fields", 1)[0], object{"name": "booking_id", "before": nil, "after": booking})
	isolated := s.call(t, a, "revertChangeSet", id+"/"+created.header.Get("X-Change-Set"), fmt.Sprintf(`{"op_ids":[%q]}`, ops[1]["id"]), 200)
	wantFields(t, isolated.body, object{"change_set": nil})
	wantFields(t, rowsOf(t, isolated.body, "results", 1)[0], object{"outcome": "skipped", "reason": "changed_since"})
	check(firstPath, 2, peer, booking)
	s.call(t, b, "claimBooking", link, "", 200, "If-Match", `"1"`)
	check(firstPath, 2, peer, booking)
	moved := s.call(t, b, "patchBooking", link, fmt.Sprintf(`{"item_id":%q}`, second), 200, "If-Match", `"2"`)
	conflict(firstPath, `"2"`, true, check(firstPath, 3, peer, nil))
	conflict(secondPath, `"1"`, false, check(secondPath, 2, peer, booking))
	undo := s.call(t, a, "revertChangeSet", id+"/"+moved.header.Get("X-Change-Set"), "", 200)
	for _, r := range rowsOf(t, undo.body, "results", 3) {
		wantFields(t, r, object{"outcome": "reverted", "reason": nil})
	}
	check(firstPath, 4, me, booking)
	check(secondPath, 3, me, nil)
	s.call(t, b, "deleteBooking", link, "", 204, "If-Match", `"4"`)
	conflict(firstPath, `"4"`, true, check(firstPath, 5, peer, nil))
	trash := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	restored := s.call(t, b, "restoreTrashEntry", id+"/"+textField(t, trash, "id"), "", 200)
	conflict(firstPath, `"5"`, false, check(firstPath, 6, peer, booking))
	// Undo only the booking, leaving the separate projected item operation unselected.
	op := rowsOf(t, itineraryChange(t, s, a, id, restored), "ops", 2)[0]
	undo = s.call(t, a, "revertChangeSet", id+"/"+restored.header.Get("X-Change-Set"), fmt.Sprintf(`{"op_ids":[%q]}`, op["id"]), 200)
	wantFields(t, obj(t, undo.body["change_set"]), object{"op_count": 2})
	check(firstPath, 7, me, nil)
	check(secondPath, 3, me, nil)
}
