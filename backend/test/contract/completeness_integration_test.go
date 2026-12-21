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
	all := get("")
	wantFields(t, all, object{"issue_count": 23})
	days := rowsOf(t, all, "days", 5)
	want := object{"date": day, "issues": []any{
		object{"code": "missing_day_city"}, object{"code": "missing_day_title"}, object{"code": "missing_day_photo"},
		object{"code": "missing_time", "item_id": item["id"]}, object{"code": "missing_address", "item_id": item["id"]},
		object{"code": "missing_item_photo", "item_id": item["id"]}, object{"code": "missing_booking", "item_id": item["id"]},
	}}
	if !reflect.DeepEqual(days[0], want) || !reflect.DeepEqual(get("?date="+day), object{"days": []any{want}, "issue_count": float64(7)}) {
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

func TestCandidateCompletenessOnWebAndSDKAfterChoiceAndPhotoRemoval(t *testing.T) {
	v := visit(t)
	const date = "2026-12-01"
	v.call(t, v.owner, "patchDay", v.book+"/"+date, `{"city":"雾川","title":"示例之旅"}`, 200, "If-Match", `"0"`)
	uploadSharePhoto(t, v.site, v.owner, v.book, "day", date, "external", 1)
	slot := v.call(t, v.owner, "createItem", v.book, `{
		"date":"2026-12-01","type":"food","title":"雾川·备选","highlight":true,"time":{"kind":"exact","start":"12:00"},
		"candidates":[{"name":"团团"},{"name":"星原","place":{"name":"星原","address":"雾川"},
		"estimate":{"min":0,"max":0,"currency":"JPY"},"links":[{"label":"星原","url":"https://example.org/"}]}]
	}`, 201).body
	id := textField(t, slot, "id")
	candidates := rowsOf(t, slot, "candidates", 2)
	a, b := textField(t, candidates[0], "id"), textField(t, candidates[1], "id")
	photo := uploadSharePhoto(t, v.site, v.owner, v.book, "candidate", b, "external", 2)
	check := func(expected []any) {
		t.Helper()
		want := object{"issue_count": float64(len(expected)), "days": []any{object{"date": date, "issues": expected}}}
		web := v.call(t, v.peer, "getCompleteness", v.book+"?date="+date, "", 200).body
		sdk := v.tool(t, "check_book", object{"book_id": v.book, "date": date}, "")
		if !reflect.DeepEqual(web, want) || !reflect.DeepEqual(sdk, want) {
			t.Fatal("web and SDK must only report the currently applicable candidate issues")
		}
	}
	open := []any{
		object{"code": "title_has_status", "item_id": id},
		object{"code": "undecided_item", "item_id": id, "decide_by": nil},
	}
	for _, code := range []string{"missing_candidate_estimate", "missing_candidate_link", "missing_candidate_address", "missing_candidate_photo"} {
		open = append(open, object{"code": code, "item_id": id, "candidate_id": a})
	}
	check(open)
	v.call(t, v.peer, "chooseCandidate", v.book+"/"+id, ledgerInput(t, object{"candidate_id": b}), 200, "If-Match", `"1"`)
	check([]any{})
	v.call(t, v.owner, "deleteAttachment", v.book+"/"+photo.id, "", 204, "If-Match", `"1"`)
	check([]any{object{"code": "missing_item_photo", "item_id": id}})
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
