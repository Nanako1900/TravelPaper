package itinerary

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/bookings"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestConfirmBookingLinkIncludesItemOperationAndAdvancesVersion(t *testing.T) {
	f := fixture()
	bookings.Register(f.Engine)
	item := idOf(run(t, f, createInput(nil)))
	standalone := f.Seed("booking", "", core.Data{"title": "星原", "status": "todo", "item_id": nil})
	id := f.Propose(standalone, "item_id", item)
	if d := get(t, f, item); d.Bool("needs_booking") || itemRow(f, item).Version != 1 {
		t.Fatal("proposal wrote live data")
	}
	confirmed := run(t, f, changes.Command{Name: "confirmChangeSet", Target: id})
	d := core.Object(confirmed.Body)
	count, ok := core.Int64(d["op_count"])
	if !ok || count != 2 || d.String("status") != "applied" || itemRow(f, item).Version != 2 || get(t, f, item)["booking_id"] != standalone.ID {
		t.Fatalf("confirmation did not report and version both sides: %v", d)
	}
	run(t, f, changes.Command{Name: "revertChangeSet", Target: id})
	if d := get(t, f, item); d.Bool("needs_booking") || itemRow(f, item).Version != 3 {
		t.Fatal("undo did not invalidate linked version")
	}
}
