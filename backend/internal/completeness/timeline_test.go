package completeness

import (
	"fmt"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

func missingLeg(from, to any) core.Data {
	return core.Data{"code": "missing_leg", "from_item_id": from, "to_item_id": to}
}

func route(f *testkit.Fixture, date string, from, to any) core.Record {
	return f.Seed("leg", "", core.Data{
		"date": date, "from_item_id": from, "to_item_id": to, "mode": "walk",
		"minutes": nil, "cost": nil, "cost_per_person": false, "note": nil, "maps_url": nil,
	})
}

func stay(f *testkit.Fixture, start, end, sort string) core.Record {
	s := item(f, start, sort, core.Data{
		"type": "stay", "stay": core.Data{"check_in_date": start, "check_out_date": end},
	})
	photo(f, "item", s.ID)
	return s
}

func TestCheckOvernightLegsOnCheckInFollowingNightAndCheckOut(t *testing.T) {
	f := fixture(first, third)
	for _, date := range []string{first, second, third} {
		describeDay(f, date)
	}
	s := stay(f, first, third, "b")
	a := item(f, first, "a", nil)
	b := item(f, second, "a", nil)
	c := item(f, third, "a", nil)
	one := result(first, missingLeg(a.ID, s.ID))
	two := result(second, missingLeg(nil, b.ID), missingLeg(b.ID, nil))
	three := result(third, missingLeg(nil, c.ID))
	checkDays(t, f, "", one, two, three)
	for _, expected := range []core.Data{one, two, three} {
		checkDays(t, f, expected.String("date"), expected)
	}
	route(f, first, a.ID, s.ID)
	route(f, second, nil, b.ID)
	route(f, second, b.ID, nil)
	route(f, third, nil, c.ID)
	checkDays(t, f, "", result(first), result(second), result(third))
}

func TestCheckOverlappingStaysUseLatestArrivalAndKeepLongerStay(t *testing.T) {
	const fourth = "2026-12-04"
	f := fixture(first, fourth)
	for _, date := range []string{first, second, third, fourth} {
		describeDay(f, date)
	}
	stay(f, first, fourth, "a")
	later := stay(f, second, third, "b")
	earlier := stay(f, second, third, "a")
	a := item(f, third, "a", nil)
	change := result(second, missingLeg(nil, earlier.ID), missingLeg(earlier.ID, later.ID), missingLeg(later.ID, nil))
	checkDays(t, f, "", result(first), change,
		result(third, missingLeg(nil, a.ID), missingLeg(a.ID, nil)), result(fourth, core.Data{"code": "empty_day"}))
	checkDays(t, f, second, change)
	checkDays(t, f, third, result(third, missingLeg(nil, a.ID), missingLeg(a.ID, nil)))
}

func TestCheckSeparateNightsAcrossNewYearAndGap(t *testing.T) {
	const before, change, checkout, gap, next = "2026-12-31", "2027-01-01", "2027-01-02", "2027-01-03", "2027-01-04"
	f := fixture(before, next)
	for _, date := range []string{before, change, checkout, gap, next} {
		describeDay(f, date)
	}
	stay(f, before, change, "a")
	newHotel := stay(f, change, checkout, "a")
	firstStop := item(f, checkout, "a", nil)
	hotel := stay(f, gap, next, "a")
	lastStop := item(f, gap, "b", nil)
	route(f, gap, hotel.ID, lastStop.ID)
	want := []core.Data{
		result(before),
		result(change, missingLeg(nil, newHotel.ID)),
		result(checkout, missingLeg(nil, firstStop.ID)),
		result(gap, missingLeg(lastStop.ID, nil)),
		result(next, core.Data{"code": "empty_day"}),
	}
	checkDays(t, f, "", want...)
	for _, expected := range want {
		checkDays(t, f, expected.String("date"), expected)
	}
}

func TestCheckTransportOnlyExemptsItsOwnStayBoundary(t *testing.T) {
	for _, tc := range []struct {
		name               string
		arrival, departure bool
	}{
		{"arriving", true, false}, {"leaving", false, true}, {"both", true, true}, {"neither", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture(first, third)
			stay(f, first, third, "a")
			describeDay(f, second)
			a := item(f, second, "a", nil)
			b := item(f, second, "b", core.Data{"type": "transport"})
			c := item(f, second, "c", nil)
			var issues []core.Data
			if tc.arrival {
				a.Data["type"] = "transport"
				a.Data["transport"] = core.Data{"from": "雾川", "to": "星原", "service": "高铁", "pax": 2}
			} else {
				issues = append(issues, missingLeg(nil, a.ID))
			}
			issues = append(issues, missingLeg(a.ID, b.ID), missingLeg(b.ID, c.ID))
			if tc.departure {
				c.Data["type"] = "transport"
			} else {
				issues = append(issues, missingLeg(c.ID, nil))
			}
			checkDays(t, f, second, result(second, issues...))
		})
	}
}

func TestCheckDoesNotCreateLegsOnAnEmptyOvernightDay(t *testing.T) {
	f := fixture(first, third)
	stay(f, first, third, "a")
	describeDay(f, second)
	checkDays(t, f, second, result(second, core.Data{"code": "empty_day"}))
}

func TestCheckOnlyExplicitNullStandsForOvernightStay(t *testing.T) {
	f := fixture(first, third)
	stay(f, first, third, "a")
	describeDay(f, second)
	a := item(f, second, "a", nil)
	out := route(f, second, nil, a.ID)
	back := route(f, second, a.ID, nil)
	checkDays(t, f, second, result(second))
	delete(out.Data, "from_item_id")
	back.Data["to_item_id"] = ""
	checkDays(t, f, second, result(second, missingLeg(nil, a.ID), missingLeg(a.ID, nil)))
}

func TestCheckLegsFollowSortThenIDAndRequireMatchingDirectionAndDate(t *testing.T) {
	f := fixture(first, second)
	describeDay(f, first)
	c := item(f, first, "b", nil)
	a := item(f, first, "a", nil)
	b := item(f, first, "a", nil)
	if a.ID > b.ID {
		a, b = b, a
	}
	route(f, first, b.ID, a.ID)
	route(f, second, b.ID, c.ID)
	route(f, first, a.ID, c.ID)
	route(f, first, a.ID, core.NewID())
	for range 5 {
		checkDays(t, f, first, result(first, missingLeg(a.ID, b.ID), missingLeg(b.ID, c.ID)))
	}
	route(f, first, a.ID, b.ID)
	route(f, first, b.ID, c.ID)
	checkDays(t, f, first, result(first))
}

func TestCheckTimeConflictsUsePriorMaximumAndSkipUnknownAndEqualTimes(t *testing.T) {
	f := fixture(first, second)
	describeDay(f, first)
	describeDay(f, second)
	add := func(sort string, clock core.Data) string {
		return item(f, first, sort, core.Data{"time": clock}).ID
	}
	a := add("a", core.Data{"kind": "range", "start": "12:00", "end": "22:00"})
	b := add("b", core.Data{"kind": "period", "label": " DUSK "})
	c := add("c", core.Data{"kind": "period", "label": "星原"})
	d := add("d", core.Data{"kind": "none"})
	e := add("e", core.Data{"kind": "exact", "start": "08:00"})
	g := add("g", core.Data{"kind": "period", "label": "下午"})
	h := add("h", core.Data{"kind": "exact", "start": "18:00"})
	i := add("i", core.Data{"kind": "range", "start": "17:30", "end": "20:00"})
	item(f, second, "a", nil)
	ids := []string{a, b, c, d, e, g, h, i}
	for j := 1; j < len(ids); j++ {
		route(f, first, ids[j-1], ids[j])
	}
	checkDays(t, f, "", result(first,
		core.Data{"code": "missing_time", "item_id": d},
		core.Data{"code": "time_order_conflict", "previous_item_id": b, "item_id": e},
		core.Data{"code": "time_order_conflict", "previous_item_id": b, "item_id": g},
		core.Data{"code": "time_order_conflict", "previous_item_id": b, "item_id": i}), result(second))
}

func TestCheckMissingTimeIncludesLegacyRowsWithoutKind(t *testing.T) {
	for _, tc := range []struct {
		name  string
		clock any
	}{
		{"absent", nil}, {"null", nil}, {"no kind", core.Data{}},
		{"empty kind", core.Data{"kind": ""}}, {"blank kind", core.Data{"kind": "　"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture(first, first)
			describeDay(f, first)
			r := item(f, first, "a", core.Data{"time": tc.clock})
			if tc.name == "absent" {
				delete(r.Data, "time")
			}
			checkDays(t, f, "", result(first, core.Data{"code": "missing_time", "item_id": r.ID}))
		})
	}
}

func TestCheckAll300ItemsAndTheirAdjacentLegs(t *testing.T) {
	f := fixture(first, first)
	describeDay(f, first)
	var prev string
	var issues []core.Data
	for i := range schedule.MaxItems {
		r := item(f, first, fmt.Sprintf("%03d", i), nil)
		if i > 0 {
			issues = append(issues, missingLeg(prev, r.ID))
		}
		prev = r.ID
	}
	checkDays(t, f, first, result(first, issues...))
}
