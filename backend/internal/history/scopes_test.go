package history_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (f *trip) route(t *testing.T, from, title string) (string, string, string) {
	t.Helper()
	item := f.run(t, f.Request(), changes.Command{Name: "createItem", Input: core.Data{"title": title, "date": first, "needs_booking": true}})
	booking := core.Object(item.Body).String("booking_id")
	leg := f.run(t, f.Request(), changes.Command{Name: "upsertLeg", Input: core.Data{
		"date": first, "from_item_id": from, "to_item_id": id(item), "minutes": 10, "mode": "walk",
	}})
	return id(item), booking, id(leg)
}

func TestDefaultRestoreOrdersDependenciesAndCanBeUndone(t *testing.T) {
	f := setup()
	start := f.item(t, first, "团团")
	old, oldBooking, oldLeg := f.route(t, start, "雾川")
	page := id(f.run(t, f.Request(), changes.Command{Name: "createPage", Input: core.Data{"title": "雾川", "body_md": "示例之旅"}}))
	journal := id(f.run(t, f.Request(), changes.Command{Name: "writeJournal", Target: first, Input: core.Data{"body_md": "雾川"}}))
	source := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "deleteItem", Target: old, Version: number(1)})
	next, nextBooking, nextLeg := f.route(t, start, "星原")
	f.run(t, f.Request(), changes.Command{Name: "patchPage", Target: page, Version: number(1), Input: core.Data{"body_md": "星原"}})
	f.run(t, f.Request(), changes.Command{Name: "writeJournal", Target: first, Version: number(1), Input: core.Data{"body_md": "星原"}})
	theirs := id(f.run(t, f.peer, changes.Command{Name: "writeJournal", Target: first, Input: core.Data{"body_md": "团团"}}))
	expense := id(f.run(t, f.Request(), changes.Command{Name: "createExpense", Input: core.Data{"amount": core.Data{"currency": "CNY", "amount": 200}}}))
	r := f.run(t, f.Request(), changes.Command{Name: "restoreSnapshot", Target: source})
	checkRestore(t, r, 8, skipped("journal", theirs, "forbidden"))
	if len(f.Delta.AddSnapshots) != 1 || f.Delta.AddSnapshots[0].Kind != "auto_restore" {
		t.Fatal("missing pre-restore snapshot")
	}
	pre := f.Delta.AddSnapshots[0].ID
	if f.row("item", old).DeletedAt != nil || f.row("leg", oldLeg).DeletedAt != nil || f.row("booking", oldBooking).Data["item_id"] != old ||
		f.row("item", next).DeletedAt == nil || f.row("booking", nextBooking).DeletedAt == nil || f.row("leg", nextLeg).DeletedAt == nil {
		t.Fatal("item, leg and booking dependency order")
	}
	if f.row("journal", journal).Data["body_md"] != "雾川" || f.row("page", page).Data["body_md"] != "示例之旅" ||
		f.row("journal", theirs).DeletedAt != nil || f.row("expense", expense).DeletedAt != nil {
		t.Fatal("default scopes changed the ledger, another journal or missed own pages")
	}
	undo := f.run(t, f.Request(), changes.Command{Name: "revertChangeSet", Target: r.GroupID})
	for _, outcome := range array(t, core.Object(undo.Body), "results") {
		if outcome["outcome"] != "reverted" {
			t.Fatalf("failed inverse %v", outcome)
		}
	}
	same(t, f.diff(t, f.Actor, pre, "now", false)["sections"], []core.Data{})
}

func TestRestoreBeforeFirstAIGroupLeavesNoNetDifferencesAndNoOpCreatesNothing(t *testing.T) {
	f := setup()
	start := f.item(t, first, "星原")
	edit := f.run(t, f.ai, changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "雾川"}})
	f.run(t, f.ai, changes.Command{Name: "moveItem", Target: start, Version: number(1), Input: core.Data{"date": second}})
	source := f.Image.Groups[edit.GroupID].PreSnapshotID
	cmd := changes.Command{Name: "restoreSnapshot", Target: source}
	r := f.run(t, f.Request(), cmd)
	checkRestore(t, r, 2)
	same(t, f.diff(t, f.Actor, source, "", false)["sections"], []core.Data{})
	groups, snaps := len(f.Image.Groups), len(f.Image.Snapshots)
	checkRestore(t, f.run(t, f.Request(), cmd), 0)
	if len(f.Image.Groups) != groups || len(f.Image.Snapshots) != snaps {
		t.Fatal("no-op restore produced an extra group or auto snapshot")
	}
	f.run(t, f.Request(), changes.Command{Name: "revertChangeSet", Target: r.GroupID})
	if f.row("item", start).Data["date"] != second || f.row("day", first).Data["city"] != "雾川" {
		t.Fatal("failed to undo AI snapshot restore")
	}
}

func TestItineraryOnlyRespectsBookingReferenceAndSkipsInvalidScopes(t *testing.T) {
	f := setup()
	source := f.save(t)
	created := f.run(t, f.Request(), changes.Command{Name: "createItem", Input: core.Data{"date": first, "title": "星原", "needs_booking": true}})
	item, booking := id(created), core.Object(created.Body).String("booking_id")
	cmd := changes.Command{Name: "restoreSnapshot", Target: source}
	for _, raw := range []any{nil, "ledger", []any{}, []any{1}, []string{"ledger", "ledger"}, []string{"items"}, []string{"pages", "itinerary", "ledger", "bookings", "day"}} {
		cmd.Input = core.Data{"scopes": raw}
		f.reject(t, f.Request(), cmd, core.InvalidRequest, "scopes")
	}
	cmd.Input = core.Data{"scope": []string{"ledger"}}
	f.reject(t, f.Request(), cmd, core.InvalidRequest, "body")
	cmd.Input = core.Data{"scopes": []string{"itinerary"}}
	checkRestore(t, f.run(t, f.Request(), cmd), 0, skipped("item", item, "referenced"))
	checkRestore(t, f.run(t, f.Request(), single(source, "item", item, 1)), 0, skipped("item", item, "referenced"))
	if f.row("booking", booking).Data["item_id"] != item || f.row("item", item).DeletedAt != nil {
		t.Fatal("deleted item despite unselected booking")
	}
	cmd.Input = core.Data{"scopes": []string{"bookings"}}
	checkRestore(t, f.run(t, f.Request(), cmd), 1)
	if f.row("booking", booking).DeletedAt == nil || f.row("item", item).DeletedAt != nil {
		t.Fatal("booking-only scope crossed into itinerary")
	}
	cmd.Input = core.Data{"scopes": []any{"itinerary"}}
	checkRestore(t, f.run(t, f.Request(), cmd), 1)
	if f.row("item", item).DeletedAt == nil {
		t.Fatal("failed to remove unreferenced item")
	}
}

func TestReassignedBookingIsRestoredBeforeRemovingItsReplacementItem(t *testing.T) {
	f := setup()
	a := f.item(t, first, "雾川")
	reservation := id(f.run(t, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"item_id": a, "title": "星原"}}))
	src := f.save(t)
	b := f.item(t, first, "星原")
	f.run(t, f.Request(), changes.Command{Name: "patchBooking", Target: reservation, Version: number(1), Input: core.Data{"item_id": b}})
	f.run(t, f.Request(), changes.Command{Name: "deleteItem", Target: a, Version: number(3)})
	r := f.run(t, f.Request(), changes.Command{Name: "restoreSnapshot", Target: src})
	checkRestore(t, r, 3)
	same(t, f.diff(t, f.Actor, src, "", false)["sections"], []core.Data{})
}

func TestOtherJournalAndAttachmentRemainUntouched(t *testing.T) {
	f := setup()
	src := f.save(t)
	j := f.run(t, f.peer, changes.Command{Name: "writeJournal", Target: first, Input: core.Data{"body_md": "星原"}})
	checkRestore(t, f.run(t, f.Request(), single(src, "journal", id(j), 1)), 0, skipped("journal", id(j), "forbidden"))
	checkRestore(t, f.run(t, f.ai, changes.Command{Name: "restoreDifference", Input: core.Data{"change_set_id": j.GroupID}}), 0, skipped("journal", id(j), "forbidden"))
	attachment := f.Seed("attachment", "", core.Data{"role": "photo", "visibility": "book"})
	checkRestore(t, f.run(t, f.Request(), single(src, "attachment", attachment.ID, 1)), 0, skipped("attachment", attachment.ID, "forbidden"))
	if f.row("journal", id(j)).DeletedAt != nil || f.row("attachment", attachment.ID).DeletedAt != nil {
		t.Fatal("a protected record was changed")
	}
}
