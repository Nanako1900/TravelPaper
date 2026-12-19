//go:build integration

package contract_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestRecreatedLegNeedsAnUnambiguousPrecondition(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	from, to := itineraryPair(t, s, a, id)
	route := itineraryRoute(from, to)
	withID := func(legID any) string {
		return strings.TrimSuffix(route, "}") + fmt.Sprintf(`,"leg_id":%q,"minutes":15}`, legID)
	}
	old := s.call(t, a, "upsertLeg", id, route, 201)
	original := textField(t, old.body, "id")
	s.call(t, b, "deleteLeg", id+"/"+original, "", 204, "If-Match", `"1"`)
	wantProblem(t, s.call(t, a, "upsertLeg", id, withID(original), 404), "not_found", nil)
	fresh := s.call(t, b, "upsertLeg", id, route, 201)
	next := textField(t, fresh.body, "id")
	if original == next {
		t.Fatal("reused leg identifier")
	}
	wantInvalid(t, s.call(t, a, "upsertLeg", id, withID(""), 400, "If-Match", `"1"`), "leg_id")
	for _, input := range []string{route, withID(original)} {
		wantProblem(t, s.call(t, a, "upsertLeg", id, input, 409, "If-Match", `"1"`), "version_conflict", object{"current": fresh.body})
	}
	updated := s.call(t, a, "upsertLeg", id, withID(next), 200, "If-Match", `"1"`)
	wantFields(t, updated.body, object{"id": next, "minutes": 15, "version": 2})
	// The predecessor's second version was a tombstone, never a live match.
	revised := s.call(t, b, "upsertLeg", id, route, 200, "If-Match", `"2"`)
	wantFields(t, revised.body, object{"id": next, "version": 3})
}

func TestUndoMemberAndNewItemTogetherKeepsOlderTrashProtected(t *testing.T) {
	for _, prior := range []bool{false, true} {
		t.Run(fmt.Sprintf("previousDeletion=%t", prior), func(t *testing.T) {
			s, a, id, _ := newItinerary(t)
			member := s.call(t, a, "createMember", id, `{"name":"团团"}`, 201)
			mid := textField(t, member.body, "id")
			group := member.header.Get("X-Change-Set")
			in := fmt.Sprintf(`{"title":"雾川","date":"2026-12-01","participant_ids":[%q]}`, mid)
			if prior {
				other := s.call(t, a, "createItem", id, in, 201)
				s.call(t, a, "deleteItem", id+"/"+textField(t, other.body, "id"), "", 204, "If-Match", `"1"`)
			}
			item := s.call(t, a, "createItem", id, in, 201, "X-Change-Set", group)
			path := id + "/" + textField(t, item.body, "id")
			undo := s.call(t, a, "revertChangeSet", id+"/"+group, "", 200)
			results := rowsOf(t, undo.body, "results", 2)
			wantFields(t, results[1], object{"outcome": "reverted", "reason": nil})
			wantProblem(t, s.call(t, a, "getItem", path, "", 404), "not_found", nil)
			if prior {
				wantFields(t, results[0], object{"outcome": "skipped", "reason": "changed_since"})
				rowsOf(t, s.call(t, a, "listMembers", id, "", 200).body, "items", 2)
				return
			}
			wantFields(t, results[0], object{"outcome": "reverted", "reason": nil})
			rowsOf(t, s.call(t, a, "listMembers", id, "", 200).body, "items", 1)
			trash := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
			wantProblem(t, s.call(t, a, "restoreTrashEntry", id+"/"+textField(t, trash, "id"), "", 404), "not_found", nil)
			redo := s.call(t, a, "revertChangeSet", id+"/"+undo.header.Get("X-Change-Set"), "", 200)
			for _, out := range rowsOf(t, redo.body, "results", 2) {
				wantFields(t, out, object{"outcome": "reverted", "reason": nil})
			}
			wantFields(t, rowsOf(t, s.call(t, a, "listMembers", id, "", 200).body, "items", 2)[1], object{"id": mid, "name": "团团"})
			wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"participant_ids": []any{mid}, "version": 3})
		})
	}
}
