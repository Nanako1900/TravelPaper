package completeness

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/bookings"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/itinerary"
)

func TestCheckBookingIntentRequiresARealLinkAndIgnoresStaleBookingIDs(t *testing.T) {
	ticket := func(rule any) core.Data {
		return core.Data{"type": "transport", "transport": core.Data{
			"from": "雾川", "to": "星原", "service": "星原", "pax": 2, "booking_rule": rule,
		}}
	}
	for _, tc := range []struct {
		name    string
		patch   core.Data
		missing bool
	}{
		{"explicit", core.Data{"_booking_requested": true}, true},
		{"legacy", core.Data{"needs_booking": true}, true},
		{"legacy false", core.Data{"needs_booking": false}, false},
		{"old link only", core.Data{"booking_id": core.NewID()}, false},
		{"stale link", core.Data{"booking_id": core.NewID(), "_booking_requested": true}, true},
		{"ticket rule", ticket("jp.smartex"), true},
		{"ticket without rule", ticket(nil), false},
		{"blank rule", ticket("　"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture(first, second)
			describeDay(f, first)
			r := item(f, first, "a", tc.patch)
			other := item(f, second, "a", nil)
			f.Seed("booking", "", core.Data{"title": "雾川", "status": "booked", "item_id": other.ID})
			if tc.missing {
				checkDays(t, f, first, result(first, core.Data{"code": "missing_booking", "item_id": r.ID}))
			} else {
				checkDays(t, f, first, result(first))
			}
			linked := f.Seed("booking", "", core.Data{"title": "星原", "status": "todo", "item_id": r.ID})
			for _, status := range []string{"todo", "booked", "dropped"} {
				linked.Data["status"] = status
				checkDays(t, f, first, result(first))
			}
		})
	}
}

func TestCheckFollowsAppliedBookingDeletionAndExplicitClear(t *testing.T) {
	f := fixture(first, first)
	describeDay(f, first)
	itinerary.Register(f.Engine)
	bookings.Register(f.Engine)
	exec := func(cmd changes.Command) core.Data {
		t.Helper()
		saved, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
		if err != nil {
			t.Fatal(err)
		}
		return core.Object(saved.Body)
	}
	saved := exec(changes.Command{Name: "createItem", Input: core.Data{
		"date": first, "title": "雾川", "needs_booking": true, "time": core.Data{"kind": "period", "label": "上午"},
		"place": core.Data{"name": "雾川", "address": "雾川"},
	}})
	id, bookingID := saved.String("id"), saved.String("booking_id")
	if !core.ValidID(id) || !core.ValidID(bookingID) {
		t.Fatal("expected an automatically linked reservation")
	}
	checkDays(t, f, first, result(first))
	version := int64(1)
	exec(changes.Command{Name: "deleteBooking", Target: bookingID, Version: &version})
	missing := result(first, core.Data{"code": "missing_booking", "item_id": id})
	checkDays(t, f, first, missing)
	row := f.Image.Records[core.Key{Kind: "item", ID: id}]
	exec(changes.Command{Name: "patchItem", Target: id, Version: &row.Version, Input: core.Data{"needs_booking": false}})
	checkDays(t, f, first, result(first))
}

func TestCheckIgnoresDeletedPrivateAndForeignRowsOfEveryRelevantKind(t *testing.T) {
	for _, scope := range []string{"deleted", "other book", "other member", "own private"} {
		t.Run(scope, func(t *testing.T) {
			f := fixture(first, second)
			a := item(f, first, "a", core.Data{"_booking_requested": true, "highlight": true})
			b := item(f, first, "b", nil)
			hidden := []core.Record{
				f.Seed("day", first, core.Data{"city": "雾川", "title": "示例之旅"}),
				stay(f, first, second, "c"),
				photo(f, "day", first), photo(f, "item", a.ID),
				f.Seed("booking", "", core.Data{"title": "雾川", "status": "booked", "item_id": a.ID}),
				route(f, first, a.ID, b.ID),
			}
			other := core.NewID()
			for _, r := range hidden {
				switch scope {
				case "deleted":
					r.DeletedAt = &r.UpdatedAt
				case "other book":
					r.BookID = other
				case "other member":
					r.PrivateTo = other
				case "own private":
					r.PrivateTo = f.Actor.UserID
				}
				f.Image.Records[r.Key] = r
			}
			checkDays(t, f, first, result(first,
				core.Data{"code": "missing_day_city"}, core.Data{"code": "missing_day_title"}, core.Data{"code": "missing_day_photo"},
				core.Data{"code": "missing_item_photo", "item_id": a.ID}, core.Data{"code": "missing_booking", "item_id": a.ID},
				missingLeg(a.ID, b.ID)))
		})
	}
}
