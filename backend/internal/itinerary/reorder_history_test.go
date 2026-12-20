package itinerary

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
)

// Both pairs remain adjacent after swapping. No single move can swap
// the pairs without temporarily breaking one of the two retained legs.
type pairSwap struct {
	*testkit.Fixture
	before, after []string
	kept, broken  []core.Record
}

func newPairSwap(t *testing.T) pairSwap {
	t.Helper()
	f := fixture()
	legs.Register(f.Engine)
	a, b := at(t, f, first, "09:00"), at(t, f, first, "10:00")
	c, d := at(t, f, first, "11:00"), at(t, f, first, "12:00")
	other := at(t, f, second, "")
	run(t, f, command("patchItem", a, 1, core.Data{"time": core.Data{"start": "13:00"}}))
	run(t, f, command("patchItem", b, 1, core.Data{"time": core.Data{"start": "14:00"}}))
	route := func(date string, from, to any) core.Record {
		input := core.Data{"date": date, "from_item_id": from, "to_item_id": to, "mode": "walk", "minutes": 5}
		result, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "upsertLeg", Input: input})
		if err != nil || result.Status != 201 {
			t.Fatalf("create leg: %v %d", err, result.Status)
		}
		return f.Image.Records[core.Key{Kind: "leg", ID: idOf(result)}]
	}
	return pairSwap{
		Fixture: f, before: []string{a, b, c, d}, after: []string{c, d, a, b},
		kept:   []core.Record{route(first, a, b), route(first, c, d), route(second, nil, other)},
		broken: []core.Record{route(first, nil, a), route(first, b, c), route(first, d, nil)},
	}
}

func (s pairSwap) check(t *testing.T, swapped bool, legVersion int64) {
	t.Helper()
	want, trash := s.before, 0
	if swapped {
		want, trash = s.after, len(s.broken)
	}
	expectOrder(t, s.Fixture, first, want...)
	if len(s.Image.Trash) != trash {
		t.Fatalf("got %d tombstones, want %d", len(s.Image.Trash), trash)
	}
	for _, row := range s.kept {
		if !reflect.DeepEqual(row, s.Image.Records[row.Key]) {
			t.Fatal("retained leg changed", row.ID)
		}
	}
	for _, leg := range s.broken {
		got := core.Clone(s.Image.Records[leg.Key])
		delete(got.Data, "_restored_from")
		if (got.DeletedAt != nil) != swapped || got.Version != legVersion || !reflect.DeepEqual(got.Data, leg.Data) {
			t.Fatalf("wrong leg after swap=%t: %#v", swapped, got)
		}
	}
}

func (s pairSwap) execute(t *testing.T, req changes.Request, c changes.Command) string {
	t.Helper()
	result, err := s.Engine.Execute(t.Context(), req, c)
	if err != nil || !core.ValidID(result.GroupID) {
		t.Fatalf("%s: %v, %#v", c.Name, err, result)
	}
	if req.Actor.Connection.HoldChanges {
		if result.Status != 202 {
			t.Fatalf("%s did not wait for confirmation", c.Name)
		}
		equalJSON(t, result.Body, core.Data{"status": "held", "change_set_id": result.GroupID})
	} else if result.Status != 200 {
		t.Fatalf("%s returned %d", c.Name, result.Status)
	}
	return result.GroupID
}

func TestReorderDayKeepsFinalLegsThroughConfirmationUndoAndRedo(t *testing.T) {
	for _, held := range []bool{false, true} {
		s := newPairSwap(t)
		req := orderRequest(s.Fixture, held)
		id := s.execute(t, req, reorder(orderItems(s.Fixture, s.before...)))
		if held {
			s.check(t, false, 1)
			run(t, s.Fixture, changes.Command{Name: "confirmChangeSet", Target: id})
		}
		s.check(t, true, 2)
		ops := s.Image.Groups[id].Ops
		if len(ops) != 5 {
			t.Fatalf("want three leg removals and two moves, got %d", len(ops))
		}
		for i, op := range ops {
			if i < 3 && (op.Action != "delete" || op.After.Kind != "leg") ||
				i >= 3 && (op.Action != "move" || op.After.Kind != "item" || len(op.Fields) != 1 || op.Fields[0]["name"] != "sort") {
				t.Fatal("non-contiguous moves or extra fields")
			}
		}
		undo := s.execute(t, req, changes.Command{Name: "undoChange", Target: id})
		if held {
			s.check(t, true, 2)
			run(t, s.Fixture, changes.Command{Name: "confirmChangeSet", Target: undo})
		}
		s.check(t, false, 3)
		revert(t, s.Fixture, undo, "reverted", "reverted", "reverted", "reverted", "reverted")
		s.check(t, true, 4)
	}
}

func TestReorderDayPartialUndoCannotBreakRetainedPair(t *testing.T) {
	s := newPairSwap(t)
	id := s.execute(t, orderRequest(s.Fixture, false), reorder(orderItems(s.Fixture, s.before...)))
	moveID := s.Image.Groups[id].Ops[3].ID
	result := run(t, s.Fixture, changes.Command{Name: "revertChangeSet", Target: id, Input: core.Data{"op_ids": []string{moveID}}})
	equalJSON(t, result.Body, core.Data{"results": []core.Data{{"op_id": moveID, "outcome": "skipped", "reason": "changed_since"}}, "change_set": nil})
	s.check(t, true, 2)
}

func TestHeldReorderDayRejectsChangedItemEvenWhenItsKeyWouldStay(t *testing.T) {
	s := newPairSwap(t)
	id := s.execute(t, orderRequest(s.Fixture, true), reorder(orderItems(s.Fixture, s.before...)))
	pending := s.Image.Groups[id].Pending
	var skipped []core.Data
	moved := make(map[string]bool)
	for _, op := range pending {
		moved[op.After.ID] = true
		skipped = append(skipped, core.Data{"op_id": op.ID, "outcome": "skipped", "reason": "changed_since"})
	}
	for _, key := range s.before {
		if !moved[key] {
			run(t, s.Fixture, command("patchItem", key, itemRow(s.Fixture, key).Version, core.Data{"note": "星原"}))
			break
		}
	}
	result := run(t, s.Fixture, changes.Command{Name: "confirmChangeSet", Target: id})
	body := core.Object(result.Body)
	if body["status"] != "discarded" || len(skipped) != 5 {
		t.Fatalf("partially confirmed a stale order: %#v", body)
	}
	equalJSON(t, body["skipped"], skipped)
	s.check(t, false, 1)
}
