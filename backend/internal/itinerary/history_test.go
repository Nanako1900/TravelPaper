package itinerary

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func revert(t *testing.T, f *testkit.Fixture, group string, want ...string) changes.Result {
	t.Helper()
	r := run(t, f, changes.Command{Name: "revertChangeSet", Target: group})
	body := core.Object(r.Body)
	results, ok := body["results"].([]core.Data)
	if !ok || len(results) != len(want) {
		t.Fatalf("results %#v, want %v", results, want)
	}
	changed := false
	for i, outcome := range want {
		var reason any
		if outcome == "skipped" {
			reason = "changed_since"
		} else {
			changed = true
		}
		equalJSON(t, results[i], core.Data{"outcome": outcome, "reason": reason, "op_id": f.Image.Groups[group].Ops[i].ID})
	}
	if (r.GroupID != "") != changed || (body["change_set"] != nil) != changed {
		t.Fatal("incorrect inverse group")
	}
	return r
}

func leg(f *testkit.Fixture, date, from, to string) core.Record {
	d := core.Data{"date": date, "from_item_id": nil, "to_item_id": nil, "mode": "walk"}
	if from != "" {
		d["from_item_id"] = from
	}
	if to != "" {
		d["to_item_id"] = to
	}
	return f.Seed("leg", "", d)
}

func TestInsertDisplacesOnlyBrokenLegAndRevertsInReverseOrder(t *testing.T) {
	f := fixture()
	a, b := at(t, f, first, "09:00"), at(t, f, first, "11:00")
	old := leg(f, first, a, b)
	boundary := leg(f, first, "", a)
	result := run(t, f, createInput(core.Data{"time": core.Data{"kind": "exact", "start": "10:00"}, "needs_booking": true}))
	id := idOf(result)
	ops := f.Image.Groups[result.GroupID].Ops
	if len(ops) != 3 || ops[0].After.Key != old.Key || ops[0].Action != "delete" ||
		ops[1].After.ID != id || ops[1].Action != "create" || ops[2].After.Kind != "booking" || ops[2].Action != "create" {
		t.Fatal("wrong dependent operation order")
	}
	expectOrder(t, f, first, a, id, b)
	if len(f.Image.Trash) != 1 || f.Image.Records[old.Key].DeletedAt == nil || f.Image.Records[boundary.Key].Version != 1 {
		t.Fatal("wrong leg was trashed")
	}
	inverse := revert(t, f, result.GroupID, "reverted", "reverted", "reverted")
	expectOrder(t, f, first, a, b)
	if f.Image.Records[old.Key].DeletedAt != nil || f.Image.Records[ops[2].After.Key].DeletedAt == nil {
		t.Fatal("undo did not restore the route and remove the booking")
	}
	revert(t, f, inverse.GroupID, "reverted", "reverted", "reverted")
	expectOrder(t, f, first, a, id, b)
	if k := get(t, f, id)["booking_id"]; k != ops[2].After.ID || f.Image.Records[old.Key].DeletedAt == nil {
		t.Fatal("redo did not relink the original booking")
	}
}

func TestMoveCleansBothDaysBeforeChangingItem(t *testing.T) {
	f := fixture()
	a, b := at(t, f, first, ""), at(t, f, first, "")
	c, d := at(t, f, second, ""), at(t, f, second, "")
	one, two := leg(f, first, a, b), leg(f, second, c, d)
	keep := leg(f, second, d, "")
	moved := run(t, f, command("moveItem", b, 1, core.Data{"date": second, "after_item_id": c}))
	ops := f.Image.Groups[moved.GroupID].Ops
	if len(ops) != 3 || ops[0].After.Kind != "leg" || ops[1].After.Kind != "leg" || ops[2].Action != "move" ||
		f.Image.Records[one.Key].DeletedAt == nil || f.Image.Records[two.Key].DeletedAt == nil || f.Image.Records[keep.Key].Version != 1 {
		t.Fatal("move did not clean both days first")
	}
	revert(t, f, moved.GroupID, "reverted", "reverted", "reverted")
	if len(f.Image.Trash) != 0 || f.Image.Records[one.Key].DeletedAt != nil || f.Image.Records[two.Key].DeletedAt != nil {
		t.Fatal("failed to recover both days")
	}
	expectOrder(t, f, first, a, b)
	expectOrder(t, f, second, c, d)
}

func TestExplicitBookingTogglePreservesPaidBookingAndProjectionUsesLiveLink(t *testing.T) {
	f := fixture()
	id := at(t, f, first, "")
	added := run(t, f, command("patchItem", id, 1, core.Data{"needs_booking": true, "title": "星原"}))
	bookingID := core.Object(added.Body).String("booking_id")
	key := core.Key{Kind: "booking", ID: bookingID}
	booked := core.Clone(f.Image.Records[key])
	if !core.ValidID(bookingID) || booked.Data["title"] != "星原" || booked.Data["status"] != "todo" ||
		len(f.Image.Groups[added.GroupID].Ops) != 2 {
		t.Fatal("missing automatic booking")
	}
	for _, property := range []string{"attachment_ids", "booking_id", "needs_booking"} {
		if _, stored := itemRow(f, id).Data[property]; stored {
			t.Fatal("stored computed field", property)
		}
	}
	paid := core.Data{"currency": "JPY", "amount": 2}
	booked.Data["status"], booked.Data["paid"] = "booked", paid
	f.Seed("booking", bookingID, booked.Data)
	for i, patch := range []core.Data{{"note": "星原"}, {"needs_booking": true}} {
		result := run(t, f, command("patchItem", id, int64(i+2), patch))
		if len(f.Image.Groups[result.GroupID].Ops) != 1 || core.Object(result.Body)["booking_id"] != bookingID {
			t.Fatal("booking was overwritten or duplicated")
		}
	}
	detached := run(t, f, command("patchItem", id, 4, core.Data{"needs_booking": false}))
	if d := core.Object(detached.Body); d["needs_booking"] != false || d["booking_id"] != nil {
		t.Fatal("stale linked projection")
	}
	if row := f.Image.Records[key]; row.DeletedAt != nil || row.Data["item_id"] != nil || row.Data["status"] != "booked" {
		t.Fatal("lost independent booking")
	}
	equalJSON(t, f.Image.Records[key].Data["paid"], paid)
	revert(t, f, detached.GroupID, "reverted", "reverted")
	if d := get(t, f, id); d["needs_booking"] != true || d["booking_id"] != bookingID {
		t.Fatal("link was not restored")
	}
	f.Image.Records[key].Data["item_id"] = nil
	if d := get(t, f, id); d["needs_booking"] != false || d["booking_id"] != nil {
		t.Fatal("stale projection after independent booking edit")
	}
}

func TestDeleteDetachesBookingAndRemovesLegBeforeItemUndoRestoresBoth(t *testing.T) {
	f := fixture()
	r := run(t, f, createInput(core.Data{"needs_booking": true}))
	id := idOf(r)
	booking := core.Key{Kind: "booking", ID: core.Object(r.Body).String("booking_id")}
	prev := leg(f, first, "", id)
	deleted := run(t, f, command("deleteItem", id, 1, nil))
	ops := f.Image.Groups[deleted.GroupID].Ops
	if len(ops) != 3 || ops[0].After.Key != prev.Key || ops[1].After.Key != booking || ops[2].After.ID != id ||
		ops[1].After.Data["item_id"] != nil || ops[1].Action != "update" || ops[2].Action != "delete" ||
		len(f.Image.Trash) != 2 || itemRow(f, id).DeletedAt == nil || f.Image.Records[prev.Key].DeletedAt == nil {
		t.Fatal("missing detach, trash or operation ordering")
	}
	read(t, f, func(v *changes.View) {
		_, err := Get(v, id)
		assertProblem(t, err, &core.Error{Code: core.NotFound})
	})
	revert(t, f, deleted.GroupID, "reverted", "reverted", "reverted")
	if len(f.Image.Trash) != 0 || f.Image.Records[prev.Key].DeletedAt != nil || get(t, f, id)["booking_id"] != booking.ID {
		t.Fatal("undo lost a dependency")
	}
}

func TestHistorySkipsDependentItemWhenBookingOrLegChanged(t *testing.T) {
	f := fixture()
	added := run(t, f, createInput(core.Data{"needs_booking": true}))
	id := idOf(added)
	bookingKey := core.Key{Kind: "booking", ID: core.Object(added.Body).String("booking_id")}
	booking := core.Clone(f.Image.Records[bookingKey])
	booking.Version++
	booking.Data["status"] = "booked"
	f.Image.Records[bookingKey] = booking
	revert(t, f, added.GroupID, "skipped", "skipped")
	if itemRow(f, id).DeletedAt != nil || !reflect.DeepEqual(f.Image.Records[bookingKey], booking) {
		t.Fatal("undo overwrote a later booking change")
	}
	moved := run(t, f, command("moveItem", id, 1, core.Data{"date": second}))
	newLeg := leg(f, second, "", id)
	revert(t, f, moved.GroupID, "skipped")
	if itemRow(f, id).Data["date"] != second || f.Image.Records[newLeg.Key].Version != 1 {
		t.Fatal("undo detached a new leg")
	}
}

func TestRestoreChecksCapacityCalendarAndDisplacedLeg(t *testing.T) {
	for _, scenario := range []string{"capacity", "calendar", "adjacency", "allowed"} {
		t.Run(scenario, func(t *testing.T) {
			f := fixture()
			id := at(t, f, first, "08:00")
			deleted := run(t, f, command("deleteItem", id, 1, nil))
			var trashID string
			for key := range f.Image.Trash {
				trashID = key
			}
			restore := changes.Command{Name: "restoreTrashEntry", Target: trashID}
			var want error
			switch scenario {
			case "capacity":
				fillDay(f, 300)
				want = core.Rule("day_item_limit")
			case "calendar":
				f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["start_date"] = second
				want = core.Rule("date_outside_book")
			case "adjacency":
				r := f.Seed("item", "", core.Data{"date": first, "sort": "z"})
				leg(f, first, "", r.ID)
				want = core.Rule("invalid_leg_endpoints")
			case "allowed":
				got := core.Object(run(t, f, restore).Body)
				if _, leaked := got["_restored_from"]; leaked || got["id"] != id || len(f.Image.Trash) != 0 {
					t.Fatal("restore body or tombstone")
				}
				return
			}
			reject(t, f, restore, want)
			revert(t, f, deleted.GroupID, "skipped")
			if itemRow(f, id).DeletedAt == nil || len(f.Image.Trash) != 1 {
				t.Fatal("conflicting replay consumed the tombstone")
			}
		})
	}
}

func TestHeldImagesRecheckReferencesCalendarAndFields(t *testing.T) {
	f := fixture()
	id := at(t, f, first, "")
	r := itemRow(f, id)
	other := f.Seed("member", "", core.Data{"status": "active", "name": "团团"})
	other.BookID = core.NewID()
	f.Image.Records[other.Key] = other
	for _, tc := range []struct {
		field string
		value any
	}{
		{"participant_ids", []string{other.ID}}, {"cover_photo_id", core.NewID()},
		{"booking_id", core.NewID()}, {"date", "2028-03-03"}, {"time", core.Data{"kind": "exact"}},
		{"type", "invalid"}, {"stay", nights()}, {"sort", ""}, {"_user_id", f.Actor.UserID},
		{"place", core.Data{"name": "星原"}},
	} {
		group := f.Propose(r, tc.field, tc.value)
		result := run(t, f, changes.Command{Name: "confirmChangeSet", Target: group})
		body := core.Object(result.Body)
		if body["status"] != "discarded" || !reflect.DeepEqual(itemRow(f, id), r) {
			t.Fatalf("applied invalid held %s", tc.field)
		}
		equalJSON(t, body["skipped"], []core.Data{{"op_id": f.Image.Groups[group].Pending[0].ID, "outcome": "skipped", "reason": "changed_since"}})
	}
	group := f.Propose(r, "title", "星原")
	run(t, f, changes.Command{Name: "confirmChangeSet", Target: group})
	if current := itemRow(f, id); current.Data["title"] != "星原" || current.Version != 2 {
		t.Fatal("valid proposal rejected")
	}
}
