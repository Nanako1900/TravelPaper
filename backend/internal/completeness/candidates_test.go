package completeness

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestCheckTitleFlagsStandaloneCityAndStatusWithoutQuotingTheTitle(t *testing.T) {
	for _, tc := range []struct {
		title        string
		city, status bool
	}{
		{"雾川·星原", true, false}, {"星原（雾川）", true, false}, {"星原　雾川", true, false},
		{"星原｜雾川 - 星原", true, false}, {"雾川站（雾川）", true, false},
		{"雾川", false, false}, {"雾川站", false, false}, {"星原·雾川站", false, false},
		{"星原雾川", false, false}, {"星原雾川站", false, false}, {"星原·团团", false, false},
		{"首选星原", false, true}, {"星原（备选）", false, true}, {"雾川·星原（候选）", true, true},
		{"雾川·雾川·星原（首选、推荐）", true, true}, {"星原（待定）", false, true},
		{"星原 已订", false, true}, {"星原 未订", false, true}, {"星原 待订", false, true},
		{"星原 已预订", false, true}, {"星原 未预订", false, true}, {"星原 待预订", false, true},
		{"星原 已确认", false, true}, {"星原 待确认", false, true}, {"星原（推荐）", false, true},
		{"星原 (Recommended)", false, true}, {"星原 - BACKUP", false, true}, {"星原 (unconfirmedly)", false, false},
		{"星原 alternate", false, true}, {"星原 Alternative", false, true}, {"星原 Preferred", false, true},
		{"星原 Candidate", false, true}, {"星原 Undecided", false, true}, {"星原 TBD", false, true},
		{"星原 Booked", false, true}, {"星原 Unbooked", false, true}, {"星原 Pending", false, true},
		{"星原 Confirmed", false, true}, {"星原 Unconfirmed", false, true},
	} {
		t.Run(tc.title, func(t *testing.T) {
			f := fixture(first, first)
			describeDay(f, first)
			r := item(f, first, "a", core.Data{"title": tc.title})
			var issues []core.Data
			if tc.city {
				issues = append(issues, core.Data{"code": "title_has_city", "item_id": r.ID})
			}
			if tc.status {
				issues = append(issues, core.Data{"code": "title_has_status", "item_id": r.ID})
			}
			checkDays(t, f, first, result(first, issues...))
		})
	}
}

func TestCheckStayNeedsPhotoEvenWithoutHighlight(t *testing.T) {
	f := fixture(first, second)
	describeDay(f, first)
	r := item(f, first, "a", core.Data{"type": "stay", "stay": core.Data{"check_in_date": first, "check_out_date": second}})
	want := result(first, core.Data{"code": "missing_item_photo", "item_id": r.ID})
	checkDays(t, f, first, want)
	r.Data["highlight"] = true
	checkDays(t, f, first, want)
	photo(f, "item", r.ID)
	checkDays(t, f, first, result(first))
}

func candidate(id string) core.Data {
	return core.Data{
		"id": id, "name": "星原", "place": core.Data{"name": "星原", "address": "雾川"},
		"estimate": core.Data{"min": 0, "max": 0, "currency": "JPY"}, "estimate_per_person": false,
		"links": []any{core.Data{"label": "星原", "url": "https://example.org/"}},
	}
}

func TestCheckUsesSlotDatesWithoutGuessingWhichHotelWillBeChosen(t *testing.T) {
	f := fixture(first, third)
	describeDay(f, first)
	describeDay(f, second)
	a, b := candidate(core.NewID()), candidate(core.NewID())
	a["stay"] = core.Data{"check_in_date": first, "check_out_date": second}
	b["stay"] = core.Data{"check_in_date": first, "check_out_date": third}
	for _, c := range []core.Data{a, b} {
		photo(f, "candidate", c.String("id"))
	}
	slot := item(f, first, "a", core.Data{"type": "stay", "place": nil, "candidates": []any{a, b}})
	stop := item(f, second, "a", nil)
	checkDays(t, f, first, result(first, core.Data{"code": "undecided_item", "item_id": slot.ID, "decide_by": nil}))
	checkDays(t, f, second, result(second))
	slot.Data["stay"] = a["stay"]
	checkDays(t, f, second, result(second, missingLeg(nil, stop.ID)))
	slot.Data["stay"], slot.Data["chosen_candidate_id"] = b["stay"], b["id"]
	checkDays(t, f, second, result(second, missingLeg(nil, stop.ID), missingLeg(stop.ID, nil)))
}

func TestCheckUndecidedTransportStillNeedsAllInternalConnections(t *testing.T) {
	f := fixture(first, third)
	describeDay(f, second)
	stay(f, first, third, "a")
	slot := func(sort string) core.Record {
		a, b := core.NewID(), core.NewID()
		photo(f, "candidate", a)
		photo(f, "candidate", b)
		return item(f, second, sort, core.Data{
			"type": "transport", "place": nil, "candidates": []any{candidate(a), candidate(b)},
		})
	}
	in, out := slot("a"), slot("c")
	stop := item(f, second, "b", nil)
	firstIssue := core.Data{"code": "undecided_item", "item_id": in.ID, "decide_by": nil}
	lastIssue := core.Data{"code": "undecided_item", "item_id": out.ID, "decide_by": nil}
	checkDays(t, f, second, result(second, firstIssue, lastIssue, missingLeg(in.ID, stop.ID), missingLeg(stop.ID, out.ID)))
	route(f, second, in.ID, stop.ID)
	route(f, second, stop.ID, out.ID)
	checkDays(t, f, second, result(second, firstIssue, lastIssue))
}

func TestCheckUndecidedSlotChecksEachCandidateInOrderInsteadOfPlaceholder(t *testing.T) {
	f := fixture(first, first)
	describeDay(f, first)
	a, b, c := core.NewID(), core.NewID(), core.NewID()
	secondChoice := candidate(b)
	secondChoice["place"] = core.Data{"name": "星原", "address": "　", "maps_url": "https://example.org/"}
	secondChoice["links"] = []any{}
	slot := item(f, first, "a", core.Data{
		"type": "stay", "title": "雾川·首选", "time": core.Data{"kind": "none"}, "place": nil,
		"highlight": true, "booking_requested": true, "decide_by": first, "chosen_candidate_id": nil,
		"candidates": []any{core.Data{"id": a, "name": "团团", "photo_ids": []any{core.NewID()}}, secondChoice, candidate(c)},
	})
	photo(f, "item", slot.ID)
	photo(f, "candidate", a).Data["visibility"] = "private"
	photo(f, "candidate", b)
	photo(f, "candidate", c).Data["photo"] = core.Data{"origin": "external"}
	checkDays(t, f, first, result(first,
		core.Data{"code": "missing_time", "item_id": slot.ID},
		core.Data{"code": "title_has_status", "item_id": slot.ID},
		core.Data{"code": "undecided_item", "item_id": slot.ID, "decide_by": first},
		core.Data{"code": "missing_candidate_estimate", "item_id": slot.ID, "candidate_id": a},
		core.Data{"code": "missing_candidate_link", "item_id": slot.ID, "candidate_id": a},
		core.Data{"code": "missing_candidate_address", "item_id": slot.ID, "candidate_id": a},
		core.Data{"code": "missing_candidate_photo", "item_id": slot.ID, "candidate_id": a},
		core.Data{"code": "missing_candidate_link", "item_id": slot.ID, "candidate_id": b},
		core.Data{"code": "missing_candidate_address", "item_id": slot.ID, "candidate_id": b}))
}

func TestCheckUndecidedSlotStaysOnTimelineAndReportsTooFewCandidates(t *testing.T) {
	f := fixture(first, first)
	describeDay(f, first)
	earlier := item(f, first, "a", nil)
	id := core.NewID()
	slot := item(f, first, "b", core.Data{
		"time": core.Data{"kind": "exact", "start": "08:00"}, "type": "transport",
		"place": nil, "highlight": true, "candidates": []any{candidate(id)},
	})
	photo(f, "candidate", id)
	checkDays(t, f, first, result(first,
		core.Data{"code": "undecided_item", "item_id": slot.ID, "decide_by": nil},
		core.Data{"code": "too_few_candidates", "item_id": slot.ID},
		missingLeg(earlier.ID, slot.ID),
		core.Data{"code": "time_order_conflict", "previous_item_id": earlier.ID, "item_id": slot.ID}))
	other := core.NewID()
	slot.Data["candidates"] = []any{candidate(id), candidate(other)}
	slot.Data["time"] = core.Data{"kind": "period", "label": "中午"}
	route(f, first, earlier.ID, slot.ID)
	photo(f, "candidate", other)
	checkDays(t, f, first, result(first, core.Data{"code": "undecided_item", "item_id": slot.ID, "decide_by": nil}))
}

func TestCheckSelectedContentUsesOnlyChosenPhotoAndIgnoresOtherCandidates(t *testing.T) {
	f := fixture(first, first)
	describeDay(f, first)
	a, b := core.NewID(), core.NewID()
	slot := item(f, first, "a", core.Data{
		"type": "transport", "title": "雾川·星原", "highlight": true, "place": nil,
		"transport": core.Data{"booking_rule": "jp.smartex"}, "chosen_candidate_id": b,
		"candidates": []any{core.Data{"id": a, "name": "团团"}, core.Data{"id": b, "name": "雾川·星原"}},
	})
	photo(f, "item", slot.ID)
	photo(f, "candidate", a)
	checkDays(t, f, first, result(first,
		core.Data{"code": "missing_address", "item_id": slot.ID},
		core.Data{"code": "missing_item_photo", "item_id": slot.ID},
		core.Data{"code": "missing_booking", "item_id": slot.ID},
		core.Data{"code": "title_has_city", "item_id": slot.ID}))
	photo(f, "candidate", b)
	f.Seed("booking", "", core.Data{"title": "星原", "status": "todo", "item_id": slot.ID})
	slot.Data["place"] = core.Data{"name": "星原", "address": "雾川"}
	slot.Data["title"] = "星原"
	checkDays(t, f, first, result(first))
}
