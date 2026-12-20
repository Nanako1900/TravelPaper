//go:build integration

package contract_test

import (
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestB7CompletenessWholeBookAndDateHaveOnlyAppliedIssueIdentifiers(t *testing.T) {
	s, owner, id, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, id)
	const day = "2026-12-01"
	const input = `{"date":"2026-12-01","title":"星原","type":"sight","highlight":true,"needs_booking":true}`
	item := s.call(t, owner, "createItem", id, input, 201).body
	booking := textField(t, item, "booking_id")
	s.call(t, owner, "deleteBooking", id+"/"+booking, "", 204, "If-Match", `"1"`)
	before := s.call(t, owner, "listChanges", id, "", 200).body
	get := func(query string) object {
		t.Helper()
		r := s.call(t, peer, "getCompleteness", id+query, "", 200)
		if r.header.Get("X-Change-Set") != "" {
			t.Fatal("check modified the book")
		}
		return r.body
	}
	days := rowsOf(t, get(""), "days", 5)
	want := object{"date": day, "issues": []any{
		object{"code": "missing_day_city"}, object{"code": "missing_day_title"}, object{"code": "missing_day_photo"},
		object{"code": "missing_time", "item_id": item["id"]}, object{"code": "missing_address", "item_id": item["id"]},
		object{"code": "missing_item_photo", "item_id": item["id"]}, object{"code": "missing_booking", "item_id": item["id"]},
	}}
	if !reflect.DeepEqual(days[0], want) || !reflect.DeepEqual(get("?date="+day), object{"days": []any{want}}) {
		t.Fatal("missing issue, wrong order, or unexpected user content")
	}
	wantFields(t, days[4], object{"date": "2026-12-05", "issues": []any{object{"code": "missing_day_city"}, object{"code": "missing_day_title"}, object{"code": "empty_day"}, object{"code": "missing_day_photo"}}})
	for _, tc := range []struct{ query, field string }{
		{"?date=", "date"}, {"?date=2026-02-29", "date"}, {"?date=2026-12-01&date=2026-12-02", "date"}, {"?date=%xx", "query"},
	} {
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, s.request(t, owner, "getCompleteness", id+tc.query, ""))
		s.queryError(t, w, tc.field)
	}
	wantProblem(t, s.call(t, owner, "getCompleteness", id+"?date=2026-12-06", "", 404), "not_found", nil)
	if !reflect.DeepEqual(before, s.call(t, owner, "listChanges", id, "", 200).body) {
		t.Fatal("checks added activity")
	}
}

func TestB7PeriodLunchPrecedesDinnerWithoutTouchingManualOrder(t *testing.T) {
	s, owner, id, _ := newItinerary(t)
	day := id + "/2026-12-01"
	add := func(time string) object {
		t.Helper()
		return s.call(t, owner, "createItem", id, `{"date":"2026-12-01","title":"雾川","type":"food","time":`+time+"}", 201).body
	}
	none := add(`{"kind":"none"}`)
	dinner := add(`{"kind":"exact","start":"19:00"}`)
	lunch := add(`{"kind":"period","label":"中午"}`)
	wantFields(t, lunch, object{"time": object{"kind": "period", "label": "中午"}})
	wantTimeline(t, s, owner, day, lunch, dinner, none)
	moved := s.call(t, owner, "moveItem", id+"/"+textField(t, dinner, "id"), `{"date":"2026-12-01"}`, 200, "If-Match", `"1"`).body
	morning := add(`{"kind":"period","label":"上午"}`)
	wantTimeline(t, s, owner, day, morning, moved, lunch, none)
	report := s.call(t, owner, "getCompleteness", id+"?date=2026-12-01", "", 200).body
	issues := rowsOf(t, rowsOf(t, report, "days", 1)[0], "issues", 12)
	wantFields(t, issues[len(issues)-1], object{"code": "time_order_conflict", "previous_item_id": dinner["id"], "item_id": lunch["id"]})
	wantTimeline(t, s, owner, day, morning, moved, lunch, none)
}
