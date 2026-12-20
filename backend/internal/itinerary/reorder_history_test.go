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
		id := s.execute(t, req, s.reorderRequest())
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
	id := s.execute(t, orderRequest(s.Fixture, false), s.reorderRequest())
	moveID := s.Image.Groups[id].Ops[3].ID
	result := run(t, s.Fixture, changes.Command{Name: "revertChangeSet", Target: id, Input: core.Data{"op_ids": []string{moveID}}})
	equalJSON(t, result.Body, core.Data{"results": []core.Data{{"op_id": moveID, "outcome": "skipped", "reason": "changed_since"}}, "change_set": nil})
	s.check(t, true, 2)
}

func TestHeldReorderDayRejectsChangedItemEvenWhenItsKeyWouldStay(t *testing.T) {
	s := newPairSwap(t)
	id := s.execute(t, orderRequest(s.Fixture, true), s.reorderRequest())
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

func (s pairSwap) reorderRequest() changes.Command {
	c := reorder(orderItems(s.Fixture, s.before...))
	var legs []core.Data
	for _, leg := range append(s.kept[:2:2], s.broken...) {
		legs = append(legs, core.Data{"leg_id": leg.ID, "version": leg.Version})
	}
	c.Input["legs"] = legs
	return c
}

func TestReorderRequiresExactRouteSetAndRejectsStaleRouteVersion(t *testing.T) {
	s := newPairSwap(t)
	req := s.reorderRequest()
	links, ok := req.Input["legs"].([]core.Data)
	if !ok {
		t.Fatal("missing leg constraints")
	}
	for _, input := range []any{nil, []any{nil}, []core.Data{{"leg_id": s.broken[0].ID, "version": 0}}, []core.Data{{"item_id": s.broken[0].ID, "version": 1}}} {
		cmd := s.reorderRequest()
		cmd.Input["legs"] = input
		reject(t, s.Fixture, cmd, core.Invalid("legs"))
	}
	missing := s.reorderRequest()
	delete(missing.Input, "legs")
	reject(t, s.Fixture, missing, &core.Error{Code: core.VersionConflict})
	for _, wrong := range []any{links[1:], append(links[:4:4], links[0]), append(links, core.Data{"leg_id": s.kept[2].ID, "version": 1})} {
		cmd := s.reorderRequest()
		cmd.Input["legs"] = wrong
		reject(t, s.Fixture, cmd, &core.Error{Code: core.VersionConflict})
	}
	s.check(t, false, 1)
	route := s.broken[1]
	run(t, s.Fixture, command("patchLeg", route.ID, 1, core.Data{"minutes": 25}))
	problem := reject(t, s.Fixture, req, &core.Error{Code: core.VersionConflict})
	current := core.Object(problem.Current)
	versions, ok := current["legs"].([]core.Data)
	if !ok || len(versions) != 5 {
		t.Fatal("conflict must include only the selected day's current leg versions")
	}
	read(t, s.Fixture, func(v *changes.View) {
		for _, d := range versions {
			row, live := v.Get("leg", d.String("leg_id"))
			if !live || row.Data.String("date") != first || row.Version != d["version"] {
				t.Fatal("wrong current leg version")
			}
		}
	})
	if r := s.Image.Records[route.Key]; r.DeletedAt != nil || r.Version != 2 || len(s.Image.Trash) > 0 {
		t.Fatal("edited leg was removed")
	}
	expectOrder(t, s.Fixture, first, s.before...)
	req.Input["legs"] = versions
	s.execute(t, orderRequest(s.Fixture, false), req)
	if r := s.Image.Records[route.Key]; r.DeletedAt == nil || r.Version != 3 {
		t.Fatal("fresh request did not remove displaced leg")
	}
}

func TestHeldReorderRechecksRetainedLegChangesBeforeConfirmation(t *testing.T) {
	s := newPairSwap(t)
	g := s.execute(t, orderRequest(s.Fixture, true), s.reorderRequest())
	route := s.kept[0]
	run(t, s.Fixture, command("patchLeg", route.ID, 1, core.Data{"minutes": 25}))
	res := run(t, s.Fixture, changes.Command{Name: "confirmChangeSet", Target: g})
	d := core.Object(res.Body)
	skipped, ok := d["skipped"].([]core.Data)
	if !ok || d["status"] != "discarded" || len(skipped) != 5 || len(s.Image.Trash) > 0 {
		t.Fatal("confirmation failed to protect an intervening edit")
	}
	expectOrder(t, s.Fixture, first, s.before...)
}

func TestDisplacedLegIsTheFifthDeletionOfTheCurrentAIGroup(t *testing.T) {
	f := fixture()
	legs.Register(f.Engine)
	a, b := at(t, f, first, "13:00"), at(t, f, first, "14:00")
	run(t, f, command("patchItem", a, 1, core.Data{"time": core.Data{"start": "15:00"}}))
	route, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "upsertLeg", Input: core.Data{"date": first, "from_item_id": a, "to_item_id": b, "mode": "walk"}})
	if err != nil || route.Status != 201 {
		t.Fatal("missing leg", err)
	}
	req := orderRequest(f, false)
	var deletions []changes.Command
	for range 4 {
		other := at(t, f, second, "")
		deletions = append(deletions, command("deleteItem", other, 1, nil))
	}
	prior, err := f.Engine.ApplyChanges(t.Context(), req, deletions, "")
	if err != nil || prior.Status != 200 || len(f.Image.Trash) != 4 {
		t.Fatal("unexpected initial deletions", err)
	}
	cmd := reorder(orderItems(f, a, b))
	cmd.Input["legs"] = []core.Data{{"leg_id": idOf(route), "version": 1}}
	held, err := f.Engine.Execute(t.Context(), req, cmd)
	if err != nil || held.Status != 202 || held.GroupID == prior.GroupID || len(f.Image.Trash) != 4 {
		t.Fatal("fifth deletion applied without review", err)
	}
	expectOrder(t, f, first, a, b)
	run(t, f, changes.Command{Name: "confirmChangeSet", Target: held.GroupID})
	if len(f.Image.Trash) != 5 {
		t.Fatal("approved leg not removed")
	}
	expectOrder(t, f, first, b, a)
}
