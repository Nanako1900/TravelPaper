//go:build integration

package contract_test

import (
	"fmt"
	"strings"
	"testing"
)

// The item ID is stable across decisions. An old reservation belongs to
// the choice it was made for, even after another member changes the slot.
func TestCandidateBookingCannotCrossDecisionsOnReplay(t *testing.T) {
	for _, scenario := range []string{"one_op", "later_edit", "later_choice", "bookings", "item_id", "itinerary", "one_item"} {
		t.Run(scenario, func(t *testing.T) {
			s, a, book, _ := newItinerary(t)
			peer, _ := itineraryPeer(t, s, a, book)
			path, ids := slotRequestIDs(t, s, a, book)
			item := strings.TrimPrefix(path, book+"/")
			choose := func(who browser, index, version int) reply {
				t.Helper()
				return s.call(t, who, "chooseCandidate", path, selectID(ids[index]), 200, "If-Match", fmt.Sprintf(`"%d"`, version))
			}
			reserve := func(name string) string {
				t.Helper()
				r := s.call(t, a, "createBooking", book, ledgerInput(t, object{"title": name, "item_id": item}), 201)
				return textField(t, r.body, "id")
			}
			choose(a, 1, 1)
			original := reserve("小禾")
			snap := saveSnapshot(t, s, a, book)
			change := choose(a, 0, 3)
			ops := rowsOf(t, itineraryChange(t, s, a, book, change), "ops", 2)
			wantFields(t, ops[0], object{"entity": "booking", "entity_id": original})
			wantFields(t, rowsOf(t, ops[0], "fields", 1)[0], object{"name": "item_id", "before": item, "after": nil})

			blocked := func(r reply, kind, id string) {
				t.Helper()
				wantFields(t, r.body, object{"restored": 0, "change_set_id": nil})
				wantFields(t, rowsOf(t, r.body, "skipped", 1)[0], object{"entity": kind, "entity_id": id, "reason": "referenced"})
			}
			selected, n := 0, 1
			var linked any
			switch scenario {
			case "itinerary", "one_item":
				linked, n = reserve("阿树"), 2
				if scenario == "itinerary" {
					blocked(s.call(t, peer, "restoreSnapshot", book+"/"+snap, `{"scopes":["itinerary"]}`, 200), "item", item)
				} else {
					blocked(s.call(t, peer, "restoreDifference", book, snapshotItemInput(snap, item), 200, "If-Match", `"5"`), "item", item)
				}
			case "bookings":
				blocked(s.call(t, peer, "restoreSnapshot", book+"/"+snap, `{"scopes":["bookings"]}`, 200), "booking", original)
			case "item_id":
				field := ledgerInput(t, object{"from": snap, "entity": "booking", "entity_id": original, "field": "item_id"})
				blocked(s.call(t, peer, "restoreDifference", book, field, 200, "If-Match", `"2"`), "booking", original)
			default:
				body, count := "", 2
				switch scenario {
				case "one_op":
					body, count = ledgerInput(t, object{"op_ids": []any{ops[0]["id"]}}), 1
				case "later_edit":
					s.call(t, peer, "patchItem", path, `{"highlight":true}`, 200, "If-Match", `"4"`)
				case "later_choice":
					selected = 2
					choose(peer, 2, 4)
				}
				result := s.call(t, a, "revertChangeSet", book+"/"+change.header.Get("X-Change-Set"), body, 200)
				wantFields(t, result.body, object{"change_set": nil})
				for _, row := range rowsOf(t, result.body, "results", count) {
					wantFields(t, row, object{"outcome": "skipped", "reason": "changed_since"})
				}
			}
			wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"chosen_candidate_id": ids[selected], "booking_id": linked})
			for _, b := range rowsOf(t, s.call(t, peer, "listBookings", book, "", 200).body, "items", n) {
				if b["id"] == original {
					wantFields(t, b, object{"title": "小禾", "item_id": nil, "version": 2})
				} else {
					wantFields(t, b, object{"title": "阿树", "item_id": item, "id": linked})
				}
			}
			// Restoring both scopes can remove the newer link first.
			wantSnapshotRestore(t, s.call(t, peer, "restoreSnapshot", book+"/"+snap, `{"scopes":["itinerary","bookings"]}`, 200), n+1)
			wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"chosen_candidate_id": ids[1], "booking_id": original})
			wantFields(t, rowsOf(t, s.call(t, a, "listBookings", book, "", 200).body, "items", 1)[0], object{"id": original, "item_id": item})
			wantSnapshotEqual(t, s, a, book, snap, "")
		})
	}
}

func TestCandidateHistoryRestoresDeletedOptionBeforeItsCover(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	path, ids := slotRequestIDs(t, s, a, book)
	// Two photos so a fallback to the first one cannot pass as a restored cover.
	uploadSharePhoto(t, s, a, book, "candidate", ids[0], "own", 1)
	original := uploadSharePhoto(t, s, a, book, "candidate", ids[0], "own", 2)
	replacement := uploadSharePhoto(t, s, a, book, "candidate", ids[1], "own", 3)
	chooseWithCover := func(index, version int, photo string) {
		t.Helper()
		s.call(t, a, "chooseCandidate", path, selectID(ids[index]), 200, "If-Match", fmt.Sprintf(`"%d"`, version))
		s.call(t, a, "patchItem", path, ledgerInput(t, object{"cover_photo_id": photo}), 200, "If-Match", fmt.Sprintf(`"%d"`, version+1))
	}
	chooseWithCover(0, 1, original.id)
	snap := saveSnapshot(t, s, a, book)
	chooseWithCover(1, 3, replacement.id)
	s.call(t, a, "removeCandidate", path+"/"+ids[0], "", 200, "If-Match", `"5"`)
	restored := s.call(t, a, "restoreSnapshot", book+"/"+snap, `{"scopes":["itinerary"]}`, 200)
	wantSnapshotRestore(t, restored, 3)
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"chosen_candidate_id": ids[0], "cover_photo_id": original.id})
	wantSnapshotEqual(t, s, a, book, snap, "")
	undo := s.call(t, a, "revertChangeSet", book+"/"+restored.header.Get("X-Change-Set"), "", 200)
	for _, r := range rowsOf(t, undo.body, "results", 4) {
		wantFields(t, r, object{"outcome": "reverted", "reason": nil})
	}
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"chosen_candidate_id": ids[1], "cover_photo_id": replacement.id})
	s.call(t, a, "getAttachment", book+"/"+original.id, "", 404)
}

// Selecting a different option detaches the booking. A member may then
// explicitly repurpose that very same booking, even without renaming it.
func TestCandidateSnapshotRebindsTheSameBookingAndUndoRestoresTheNewChoice(t *testing.T) {
	for _, scenario := range []string{"original_title", "rename", "restore_photo"} {
		t.Run(scenario, func(t *testing.T) {
			s, a, book, _ := newItinerary(t)
			path, ids := slotRequestIDs(t, s, a, book)
			item := strings.TrimPrefix(path, book+"/")
			s.call(t, a, "chooseCandidate", path, selectID(ids[1]), 200, "If-Match", `"1"`)
			version, restoredCount, ops := 3, 2, 4
			if scenario == "restore_photo" {
				photo := uploadSharePhoto(t, s, a, book, "candidate", ids[1], "own", 1)
				s.call(t, a, "patchItem", path, ledgerInput(t, object{"cover_photo_id": photo.id}), 200, "If-Match", `"2"`)
				version, restoredCount, ops = 4, 3, 5
			}
			r := s.call(t, a, "createBooking", book, ledgerInput(t, object{"title": "小禾", "item_id": item}), 201)
			booking := textField(t, r.body, "id")
			snap := saveSnapshot(t, s, a, book)
			s.call(t, a, "chooseCandidate", path, selectID(ids[0]), 200, "If-Match", fmt.Sprintf(`"%d"`, version))
			if scenario == "restore_photo" {
				s.call(t, a, "removeCandidate", path+"/"+ids[1], "", 200, "If-Match", `"5"`)
			}
			payload := object{"item_id": item}
			title := "小禾"
			if scenario == "rename" {
				title = "阿树"
				payload["title"] = title
			}
			s.call(t, a, "patchBooking", book+"/"+booking, ledgerInput(t, payload), 200, "If-Match", `"2"`)
			later := saveSnapshot(t, s, a, book)
			check := func(option, name, snapshot string) {
				t.Helper()
				wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"chosen_candidate_id": option, "booking_id": booking})
				wantFields(t, rowsOf(t, s.call(t, a, "listBookings", book, "", 200).body, "items", 1)[0], object{"title": name, "id": booking, "item_id": item})
				wantSnapshotEqual(t, s, a, book, snapshot, "")
			}
			restore := s.call(t, a, "restoreSnapshot", book+"/"+snap, `{"scopes":["itinerary","bookings"]}`, 200)
			wantSnapshotRestore(t, restore, restoredCount)
			check(ids[1], "小禾", snap)
			undo := s.call(t, a, "revertChangeSet", book+"/"+restore.header.Get("X-Change-Set"), "", 200)
			for _, r := range rowsOf(t, undo.body, "results", ops) {
				wantFields(t, r, object{"outcome": "reverted", "reason": nil})
			}
			check(ids[0], title, later)
		})
	}
}
