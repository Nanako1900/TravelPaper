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
	claimed := s.call(t, a, "claimBooking", link, "", 200, "If-Match", `"1"`)
	skipped := s.call(t, b, "revertChangeSet", id+"/"+created.header.Get("X-Change-Set"), "", 200)
	wantFields(t, skipped.body, object{"change_set": nil})
	if skipped.header.Get("X-Change-Set") != "" {
		t.Fatal("stale booking created an inverse group")
	}
	for i, r := range rowsOf(t, skipped.body, "results", 2) {
		wantFields(t, r, object{"op_id": ops[i]["id"], "outcome": "skipped", "reason": "changed_since"})
	}
	wantFields(t, rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 1)[0], claimed.body)
	wantFields(t, itineraryChange(t, s, a, id, created), object{"status": "applied"})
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

func TestRevertAndRedoKeepIntermediateBookingLinks(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	makeItem := func() string { return textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id") }
	first, second := makeItem(), makeItem()
	created := s.call(t, a, "createBooking", id, fmt.Sprintf(`{"title":"星原","item_id":%q}`, first), 201)
	bid := textField(t, created.body, "id")
	group := created.header.Get("X-Change-Set")
	s.call(t, a, "patchBooking", id+"/"+bid, fmt.Sprintf(`{"item_id":%q}`, second), 200, "If-Match", `"1"`, "X-Change-Set", group)
	for i := range 3 {
		undo := s.call(t, a, "revertChangeSet", id+"/"+group, "", 200)
		for _, r := range rowsOf(t, undo.body, "results", 5) {
			wantFields(t, r, object{"outcome": "reverted", "reason": nil})
		}
		var transitions []object
		var projectionID string
		for _, op := range rowsOf(t, obj(t, undo.body["change_set"]), "ops", 5) {
			if op["entity_id"] == first {
				projectionID = textField(t, op, "id")
				transitions = append(transitions, rowsOf(t, op, "fields", 1)[0])
			}
		}
		if len(transitions) != 2 {
			t.Fatal("missing intermediate links")
		}
		wantFields(t, transitions[0], object{"name": "booking_id", "before": nil, "after": bid})
		wantFields(t, transitions[1], object{"name": "booking_id", "before": bid, "after": nil})
		group = undo.header.Get("X-Change-Set")
		skipped := s.call(t, a, "revertChangeSet", id+"/"+group, fmt.Sprintf(`{"op_ids":[%q]}`, projectionID), 200)
		wantFields(t, skipped.body, object{"change_set": nil})
		wantFields(t, rowsOf(t, skipped.body, "results", 1)[0], object{"outcome": "skipped"})
		wantFields(t, s.call(t, a, "getItem", id+"/"+first, "", 200).body, object{"booking_id": nil, "version": 5 + 2*i})
		var current any
		if i == 1 {
			current = bid
		}
		wantFields(t, s.call(t, a, "getItem", id+"/"+second, "", 200).body, object{"booking_id": current, "version": 3 + i})
	}
}

func TestBookingRenameCannotBecomeTheSourceOfAReassignment(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	makeItem := func() string { return textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id") }
	first, second := makeItem(), makeItem()
	created := s.call(t, a, "createBooking", id, fmt.Sprintf(`{"title":"星原","item_id":%q}`, first), 201)
	bid := textField(t, created.body, "id")
	path := id + "/" + bid
	renamed := s.call(t, a, "patchBooking", path, `{"title":"雾川"}`, 200, "If-Match", `"1"`)
	group := renamed.header.Get("X-Change-Set")
	s.call(t, a, "patchBooking", path, fmt.Sprintf(`{"item_id":%q}`, second), 200, "If-Match", `"2"`, "X-Change-Set", group)
	pick := func(one, two object) string { return fmt.Sprintf(`{"op_ids":[%q,%q]}`, one["id"], two["id"]) }
	ops := rowsOf(t, itineraryChange(t, s, a, id, renamed), "ops", 4)
	undo := s.call(t, a, "revertChangeSet", id+"/"+group, pick(ops[0], ops[1]), 200)
	current := s.call(t, a, "getItem", id+"/"+first, "", 200).body
	wantFields(t, current, object{"booking_id": bid, "version": 4})
	inverse := rowsOf(t, obj(t, undo.body["change_set"]), "ops", 4)
	wantFields(t, inverse[1], object{"entity_id": bid})
	wantFields(t, rowsOf(t, inverse[1], "fields", 1)[0], object{"name": "title"})
	wantFields(t, inverse[3], object{"entity_id": first})
	partial := s.call(t, a, "revertChangeSet", id+"/"+undo.header.Get("X-Change-Set"), pick(inverse[1], inverse[3]), 200)
	results := rowsOf(t, partial.body, "results", 2)
	wantFields(t, results[0], object{"outcome": "reverted"})
	wantFields(t, results[1], object{"outcome": "skipped", "reason": "changed_since"})
	wantFields(t, s.call(t, a, "getItem", id+"/"+first, "", 200).body, current)
	wantFields(t, rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 1)[0], object{"item_id": first, "title": "雾川", "version": 6})
}

func TestTwoBookingsOnOneItemHaveIndependentInverseFields(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	item := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	in := fmt.Sprintf(`{"title":"星原","item_id":%q}`, item)
	p := textField(t, s.call(t, a, "createBooking", id, in, 201).body, "id")
	detached := s.call(t, a, "patchBooking", id+"/"+p, `{"item_id":null}`, 200, "If-Match", `"1"`)
	group := detached.header.Get("X-Change-Set")
	q := textField(t, s.call(t, a, "createBooking", id, in, 201, "X-Change-Set", group).body, "id")
	pick := func(one, two object) string { return fmt.Sprintf(`{"op_ids":[%q,%q]}`, one["id"], two["id"]) }
	ops := rowsOf(t, itineraryChange(t, s, a, id, detached), "ops", 4)
	undo := s.call(t, a, "revertChangeSet", id+"/"+group, pick(ops[0], ops[2]), 200)
	inverse := rowsOf(t, obj(t, undo.body["change_set"]), "ops", 4)
	wantFields(t, rowsOf(t, inverse[2], "fields", 1)[0], object{"name": "booking_id", "before": q, "after": nil})
	wantFields(t, rowsOf(t, inverse[3], "fields", 1)[0], object{"name": "booking_id", "before": nil, "after": p})
	partial := s.call(t, a, "revertChangeSet", id+"/"+undo.header.Get("X-Change-Set"), pick(inverse[1], inverse[3]), 200)
	wantFields(t, rowsOf(t, rowsOf(t, obj(t, partial.body["change_set"]), "ops", 2)[1], "fields", 1)[0], object{"name": "booking_id", "before": p, "after": nil})
	wantFields(t, s.call(t, a, "getItem", id+"/"+item, "", 200).body, object{"booking_id": nil, "needs_booking": false})
}

func TestIndependentItemRenameBetweenLinkEditsKeepsItsOwnDiff(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	item := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	in := fmt.Sprintf(`{"title":"星原","item_id":%q}`, item)
	created := s.call(t, a, "createBooking", id, in, 201)
	bookingID := textField(t, created.body, "id")
	group := created.header.Get("X-Change-Set")
	s.call(t, a, "patchItem", id+"/"+item, `{"title":"示例之旅"}`, 200, "If-Match", `"2"`, "X-Change-Set", group)
	s.call(t, a, "patchBooking", id+"/"+bookingID, `{"item_id":null}`, 200, "If-Match", `"1"`, "X-Change-Set", group)
	undo := s.call(t, a, "revertChangeSet", id+"/"+group, "", 200)
	inverse := rowsOf(t, obj(t, undo.body["change_set"]), "ops", 5)
	wantFields(t, rowsOf(t, inverse[1], "fields", 1)[0], object{"name": "booking_id", "before": nil, "after": bookingID})
	wantFields(t, rowsOf(t, inverse[2], "fields", 1)[0], object{"name": "title", "before": "示例之旅", "after": "雾川"})
	wantFields(t, rowsOf(t, inverse[4], "fields", 1)[0], object{"name": "booking_id", "before": bookingID, "after": nil})
	wantFields(t, s.call(t, a, "getItem", id+"/"+item, "", 200).body, object{"booking_id": nil, "title": "雾川", "version": 7})
}
