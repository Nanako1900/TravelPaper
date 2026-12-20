package history_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/completeness"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (f *trip) missingBooking(t *testing.T, item string, want bool) {
	t.Helper()
	f.read(t, f.peer.Actor, func(v *changes.View) {
		report, err := completeness.Check(v, first)
		if err != nil {
			t.Fatal(err)
		}
		var missing []string
		day := array(t, report, "days")[0]
		for _, issue := range array(t, day, "issues") {
			if issue["code"] == "missing_booking" {
				missing = append(missing, issue.String("item_id"))
			}
		}
		if want && (len(missing) != 1 || missing[0] != item) || !want && len(missing) != 0 {
			t.Fatalf("unexpected missing bookings %v", missing)
		}
	})
}

func TestBookingRequestAppearsInHistoryAndRestoresIndependentlyOfDeletedBooking(t *testing.T) {
	f := setup()
	created := f.run(t, f.Request(), changes.Command{Name: "createItem", Input: core.Data{"date": first, "title": "雾川", "needs_booking": true}})
	key := id(created)
	booking := core.Object(created.Body).String("booking_id")
	f.run(t, f.Request(), changes.Command{Name: "deleteBooking", Target: booking, Version: number(1)})
	f.missingBooking(t, key, true)
	required := f.save(t)
	cleared := f.run(t, f.peer, changes.Command{Name: "patchItem", Target: key, Version: number(f.row("item", key).Version), Input: core.Data{"needs_booking": false}})
	f.missingBooking(t, key, false)
	notRequired := f.save(t)
	want := []core.Data{{"name": "booking_requested", "before": true, "after": nil}}
	same(t, entry(t, f.diff(t, f.Actor, required, "now", false), first, key)["fields"], want)
	f.read(t, f.Actor, func(v *changes.View) {
		g, err := v.Change(cleared.GroupID)
		if err != nil {
			t.Fatal(err)
		}
		same(t, array(t, g, "ops")[0]["fields"], want)
	})

	restored := f.run(t, f.Request(), changes.Command{Name: "restoreSnapshot", Target: required})
	checkRestore(t, restored, 1)
	f.missingBooking(t, key, true)
	f.run(t, f.Request(), changes.Command{Name: "revertChangeSet", Target: restored.GroupID})
	f.missingBooking(t, key, false)

	title := changes.Command{Name: "patchItem", Target: key, Version: number(f.row("item", key).Version), Input: core.Data{"title": "星原"}}
	f.run(t, f.peer, title)
	for _, source := range []string{required, notRequired} {
		cmd := single(source, "item", key, f.row("item", key).Version)
		cmd.Input["field"] = "booking_requested"
		checkRestore(t, f.run(t, f.ai, cmd), 1)
		f.missingBooking(t, key, source == required)
		if f.row("item", key).Data.String("title") != "星原" || f.row("booking", booking).DeletedAt == nil {
			t.Fatal("restoring the request changed a title or reinstated the deleted booking")
		}
	}
}

func TestSnapshotBeforeFirstBookingDoesNotLeaveARequestAfterRestore(t *testing.T) {
	f := setup()
	item := f.item(t, first, "星原")
	src := f.save(t)
	added := f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: item, Version: number(1), Input: core.Data{"needs_booking": true}})
	booking := core.Object(added.Body).String("booking_id")
	if !core.ValidID(booking) {
		t.Fatal("missing automatic booking")
	}
	checkRestore(t, f.run(t, f.Request(), changes.Command{Name: "restoreSnapshot", Target: src}), 2)
	if f.row("booking", booking).DeletedAt == nil {
		t.Fatal("booking was not removed")
	}
	f.missingBooking(t, item, false)
	same(t, f.diff(t, f.Actor, src, "now", false)["sections"], []core.Data{})
}
