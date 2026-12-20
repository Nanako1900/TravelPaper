package itinerary

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestPreserveExplicitBookingIntentSeparateFromCurrentLink(t *testing.T) {
	f := fixture()
	created := run(t, f, createInput(core.Data{"needs_booking": true}))
	id := idOf(created)
	check := func(want bool) {
		t.Helper()
		r := itemRow(f, id)
		if r.Data.Bool("_booking_requested") != want {
			t.Fatalf("wrong intent after version %d", r.Version)
		}
		if _, leaked := get(t, f, id)["_booking_requested"]; leaked {
			t.Fatal("planning hint leaked into the item response")
		}
	}
	check(true)
	run(t, f, command("patchItem", id, 1, core.Data{"note": "星原"}))
	check(true)
	cleared := run(t, f, command("patchItem", id, 2, core.Data{"needs_booking": false}))
	check(false)
	revert(t, f, cleared.GroupID, "reverted", "reverted")
	check(true)
	reject(t, f, createInput(core.Data{"_booking_requested": true}), core.Invalid("body"))
	read(t, f, func(v *changes.View) {
		row := itemRow(f, id)
		row.Data["_booking_requested"] = "true"
		assertProblem(t, guard(v, nil, row), &core.Error{Code: core.Forbidden})
	})
}

func TestBatchReservedItemIDIsInternal(t *testing.T) {
	f := fixture()
	c := createInput(nil)
	c.NewItemID = core.NewID()
	if id := idOf(run(t, f, c)); id != c.NewItemID {
		t.Fatal("did not use the ID reserved for batch links")
	}
	reject(t, f, createInput(core.Data{"id": core.NewID()}), core.Invalid("body"))
	reject(t, f, createInput(core.Data{"ref": "visit"}), core.Invalid("body"))
}
