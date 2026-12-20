package history_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func decisionOption(t *testing.T, d core.Data, index int) core.Data {
	t.Helper()
	rows, ok := d["candidates"].([]any)
	if !ok || len(rows) <= index || !core.ValidID(core.Object(rows[index]).String("id")) {
		t.Fatalf("missing candidate %d", index)
	}
	return core.Object(rows[index])
}

func (f *trip) slot(t *testing.T) (string, string) {
	t.Helper()
	item := id(f.run(t, f.Request(), changes.Command{Name: "createItem", Input: core.Data{
		"date": first, "type": "food", "title": "雾川", "candidates": []any{core.Data{"name": "小禾"}, core.Data{"name": "团团"}},
	}}))
	chosen := decisionOption(t, f.row("item", item).Data, 0).String("id")
	return item, chosen
}

func TestRestoreFieldKeepsChoiceAndItsContentTogether(t *testing.T) {
	f := setup()
	item, chosen := f.slot(t)
	slot := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "chooseCandidate", Target: item, Version: number(1), Input: core.Data{"candidate_id": chosen}})
	picked := f.save(t)
	f.run(t, f.peer, changes.Command{Name: "patchItem", Target: item, Version: number(2), Input: core.Data{"title": "星原", "decide_by": first}})
	field := func(snap, name string) changes.Result {
		t.Helper()
		c := single(snap, "item", item, f.row("item", item).Version)
		c.Input["field"] = name
		return f.run(t, f.Request(), c)
	}
	for _, tc := range []struct{ snap, name string }{{slot, "chosen_candidate_id"}, {picked, "candidates"}, {picked, "title"}} {
		checkRestore(t, field(tc.snap, tc.name), 0, skipped("item", item, "conflict"))
	}
	checkRestore(t, field(picked, "decide_by"), 1)
	d := f.row("item", item).Data
	if d["title"] != "星原" || d["chosen_candidate_id"] != chosen || d["decide_by"] != nil {
		t.Fatal("deadline changed the selection")
	}
	checkRestore(t, f.run(t, f.Request(), single(slot, "item", item, 4)), 1)
	checkRestore(t, field(picked, "title"), 0, skipped("item", item, "conflict"))
	if f.row("item", item).Data["title"] != "雾川" {
		t.Fatal("selected content became the placeholder")
	}
	checkRestore(t, f.run(t, f.Request(), single(picked, "item", item, 5)), 1)
	if f.row("item", item).Data["title"] != "小禾" {
		t.Fatal("whole selection was not restored")
	}
}

func TestRestoreFieldKeepsUnrelatedCandidateEditsIndependent(t *testing.T) {
	f := setup()
	item, chosen := f.slot(t)
	f.run(t, f.Request(), changes.Command{Name: "chooseCandidate", Target: item, Version: number(1), Input: core.Data{"candidate_id": chosen}})
	picked := f.save(t)
	other := decisionOption(t, f.row("item", item).Data, 1).String("id")
	f.run(t, f.peer, changes.Command{Name: "patchCandidate", Target: item, CandidateID: other, Version: number(2), Input: core.Data{"name": "星原"}})
	cmd := single(picked, "item", item, 3)
	cmd.Input["field"] = "candidates"
	checkRestore(t, f.run(t, f.Request(), cmd), 1)
	d := f.row("item", item).Data
	if d["title"] != "小禾" || d["chosen_candidate_id"] != chosen || decisionOption(t, d, 1).String("name") != "团团" {
		t.Fatal("edits to another option changed the selection")
	}
}

func TestBookingLinkRestoreChecksChoiceForAutomaticAndExplicitLinks(t *testing.T) {
	f := setup()
	item, chosen := f.slot(t)
	choose := func(key string) {
		t.Helper()
		f.run(t, f.Request(), changes.Command{Name: "chooseCandidate", Target: item, Version: number(f.row("item", item).Version), Input: core.Data{"candidate_id": key}})
	}
	choose(chosen)
	saved := f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: item, Version: number(2), Input: core.Data{"needs_booking": true}})
	booking := core.Object(saved.Body).String("booking_id")
	linked := f.save(t)
	other := decisionOption(t, f.row("item", item).Data, 1).String("id")
	choose(other)
	detached := f.save(t)
	restore := func(snap string) changes.Result {
		t.Helper()
		c := single(snap, "booking", booking, f.row("booking", booking).Version)
		c.Input["field"] = "item_id"
		return f.run(t, f.Request(), c)
	}
	checkRestore(t, restore(linked), 0, skipped("booking", booking, "referenced"))
	choose(chosen)
	checkRestore(t, restore(linked), 1)
	same(t, f.row("booking", booking).Data["item_id"], item)
	checkRestore(t, restore(detached), 1)
	same(t, f.row("booking", booking).Data["item_id"], nil)
	choose(other)
	f.run(t, f.peer, changes.Command{Name: "patchBooking", Target: booking, Version: number(4), Input: core.Data{"item_id": item}})
	relinked := f.save(t)
	choose(chosen)
	checkRestore(t, restore(relinked), 0, skipped("booking", booking, "referenced"))
	choose(other)
	checkRestore(t, restore(relinked), 1)
	choose(chosen)
	checkRestore(t, restore(linked), 1)
	same(t, f.row("booking", booking).Data["item_id"], item)
}

func TestLegacyLegLineRestoresAsNullFromOlderSnapshot(t *testing.T) {
	f := setup()
	item := f.item(t, first, "雾川")
	leg := id(f.run(t, f.Request(), changes.Command{Name: "upsertLeg", Input: core.Data{"date": first, "mode": "metro", "from_item_id": nil, "to_item_id": item}}))
	delete(f.row("leg", leg).Data, "line")
	snap := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "patchLeg", Target: leg, Version: number(1), Input: core.Data{"line": "星原", "mode": "train"}})
	cmd := single(snap, "leg", leg, 2)
	cmd.Input["field"] = "line"
	checkRestore(t, f.run(t, f.Request(), cmd), 1)
	d := f.row("leg", leg).Data
	if d["line"] != nil || d["mode"] != "train" {
		t.Fatal("clearing an old line also changed the new mode")
	}
}
func TestCandidateListAndDeadlineCannotBeRestoredOntoAnOrdinaryItemAlone(t *testing.T) {
	f := setup()
	item := f.item(t, first, "雾川")
	plain := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: item, Version: number(1), Input: core.Data{
		"type": "food", "decide_by": first, "candidates": []any{core.Data{"name": "小禾"}, core.Data{"name": "团团"}},
	}})
	options := f.save(t)
	for i, source := range []string{plain, options} {
		for _, field := range []string{"decide_by", "candidates"} {
			cmd := single(source, "item", item, int64(i+2))
			cmd.Input["field"] = field
			checkRestore(t, f.run(t, f.Request(), cmd), 0, skipped("item", item, "conflict"))
		}
		checkRestore(t, f.run(t, f.Request(), single(source, "item", item, int64(i+2))), 1)
	}
}
func TestRestoreUndecidedAndBookedRequiresBothScopes(t *testing.T) {
	for _, restoreBooking := range []bool{true, false} {
		f := setup()
		item, chosen := f.slot(t)
		slot := f.save(t)
		f.run(t, f.Request(), changes.Command{Name: "chooseCandidate", Target: item, Version: number(1), Input: core.Data{"candidate_id": chosen}})
		bk := id(f.run(t, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"title": "小禾", "item_id": item}}))
		linked := f.save(t)
		key, target, source, scope := "item", item, slot, "itinerary"
		if restoreBooking {
			f.run(t, f.Request(), changes.Command{Name: "cancelChoice", Target: item, Version: number(3)})
			key, target, source, scope = "booking", bk, linked, "bookings"
		}
		c := changes.Command{Name: "restoreSnapshot", Target: source, Input: core.Data{"scopes": []any{scope}}}
		checkRestore(t, f.run(t, f.Request(), c), 0, skipped(key, target, "referenced"))
		c.Input = core.Data{"scopes": []any{"itinerary", "bookings"}}
		checkRestore(t, f.run(t, f.Request(), c), 2)
	}
}

func TestReboundSnapshotBookingDoesNotDetachIfSavedAssigneeHasLeft(t *testing.T) {
	f := setup()
	item, chosen := f.slot(t)
	other := decisionOption(t, f.row("item", item).Data, 1).String("id")
	f.run(t, f.Request(), changes.Command{Name: "chooseCandidate", Target: item, Version: number(1), Input: core.Data{"candidate_id": chosen}})
	booking := id(f.run(t, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"title": "小禾", "item_id": item, "assignee_member_id": f.peer.Actor.MemberID}}))
	old := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "chooseCandidate", Target: item, Version: number(3), Input: core.Data{"candidate_id": other}})
	f.run(t, f.Request(), changes.Command{Name: "patchBooking", Target: booking, Version: number(2), Input: core.Data{"title": "团团", "item_id": item, "assignee_member_id": nil}})
	f.row("member", f.peer.Actor.MemberID).Data["status"] = "left"
	before, link := f.row("item", item), f.row("booking", booking)
	out := f.run(t, f.Request(), changes.Command{Name: "restoreSnapshot", Target: old})
	checkRestore(t, out, 0, skipped("item", item, "referenced"), skipped("booking", booking, "referenced"))
	same(t, f.row("item", item), before)
	same(t, f.row("booking", booking), link)
}
