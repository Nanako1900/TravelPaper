//go:build integration

package contract_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func itineraryChange(t *testing.T, s *site, viewer browser, id string, saved reply) object {
	t.Helper()
	group := saved.header.Get("X-Change-Set")
	detail := s.call(t, viewer, "getChangeSet", id+"/"+group, "", 200).body
	wantFields(t, detail, object{"book_id": id, "id": group, "summary": nil, "pre_snapshot_id": nil})
	return detail
}

func TestItineraryDayVersionsAndHistory(t *testing.T) {
	s, a, id, me := newItinerary(t)
	day := id + "/2026-12-01"
	first := s.call(t, a, "listDays", id+"?limit=2", "", 200).body
	start := rowsOf(t, first, "items", 2)
	wantFields(t, start[0], object{
		"date": "2026-12-01", "version": 0, "updated_by_member_id": nil, "title": nil, "city": nil,
		"stay_item_id": nil, "stay_title": nil, "photo_id": nil, "item_count": 0, "drift": 0,
	})
	wantFields(t, start[1], object{"date": "2026-12-02"})
	tail := s.call(t, a, "listDays", id+"?cursor="+textField(t, first, "next_cursor"), "", 200).body
	wantFields(t, tail, object{"next_cursor": nil})
	for i, row := range rowsOf(t, tail, "items", 3) {
		wantFields(t, row, object{"date": fmt.Sprintf("2026-12-%02d", i+3), "version": 0})
	}
	wantProblem(t, s.call(t, a, "getDay", id+"/2026-12-06", "", 404), "not_found", nil)
	const change = `{"city":"雾川","title":"示例之旅"}`
	saved := s.call(t, a, "patchDay", day, change, 200, "If-Match", `"0"`)
	wantFields(t, saved.body, object{"version": 1, "city": "雾川", "title": "示例之旅", "updated_by_member_id": me})
	group := itineraryChange(t, s, a, id, saved)
	wantFields(t, group, object{"status": "applied", "op_count": 1, "actor": object{"member_id": me, "via": "web", "ai_connection_id": nil, "client_name": nil}})
	op := rowsOf(t, group, "ops", 1)[0]
	wantFields(t, op, object{"entity": "day", "entity_id": nil, "date": "2026-12-01", "title": "示例之旅", "reverted": false})
	b, peer := itineraryPeer(t, s, a, id)
	const clearTitle = `{"title":null}`
	wantProblem(t, s.call(t, b, "patchDay", day, clearTitle, 409, "If-Match", `"0"`), "version_conflict", object{"current": saved.body})
	next := s.call(t, b, "patchDay", day, clearTitle, 200, "If-Match", `"1"`)
	wantFields(t, next.body, object{"version": 2, "city": "雾川", "title": nil, "updated_by_member_id": peer})
	wantFields(t, obj(t, s.call(t, a, "getDay", day, "", 200).body["day"]), next.body)
	wantFields(t, rowsOf(t, s.call(t, a, "listDays", id, "", 200).body, "items", 5)[0], next.body)
	updated := rowsOf(t, itineraryChange(t, s, a, id, next), "ops", 1)[0]
	wantFields(t, rowsOf(t, updated, "fields", 1)[0], object{"name": "title", "before": "示例之旅", "after": nil})
}

func wantTimeline(t *testing.T, s *site, viewer browser, day string, items ...object) {
	t.Helper()
	detail := s.call(t, viewer, "getDay", day, "", 200).body
	wantFields(t, obj(t, detail["day"]), object{"item_count": len(items)})
	actual := rowsOf(t, detail, "items", len(items))
	for i, item := range items {
		wantFields(t, actual[i], item)
	}
}

func TestItineraryTimeOrderOnlyChangesOnMove(t *testing.T) {
	s, a, id, me := newItinerary(t)
	day := id + "/2026-12-01"
	none := s.call(t, a, "createItem", id, itineraryItem, 201, "Idempotency-Key", "item")
	wantReplay(t, none, s.call(t, a, "createItem", id, itineraryItem, 201, "Idempotency-Key", "item"))
	wantFields(t, none.body, object{
		"book_id": id, "updated_by_member_id": me, "version": 1, "date": "2026-12-01", "type": "other", "title": "雾川", "time": object{"kind": "none"},
		"participant_ids": []any{}, "links": []any{}, "attachment_ids": []any{}, "needs_booking": false, "booking_id": nil,
		"place": nil, "stay": nil, "transport": nil, "estimate": nil, "note": nil, "highlight": false, "estimate_per_person": false,
	})
	timed := func(clock string) object {
		t.Helper()
		input := fmt.Sprintf(`{"date":"2026-12-01","title":"星原","time":%s}`, clock)
		return s.call(t, a, "createItem", id, input, 201).body
	}
	period := timed(`{"kind":"period","label":"上午"}`)
	late := timed(`{"kind":"exact","start":"15:00"}`)
	early := timed(`{"kind":"range","start":"09:00","end":"10:00"}`)
	equal := timed(`{"kind":"exact","start":"09:00"}`)
	wantTimeline(t, s, a, day, period, early, equal, late, none.body)
	path := id + "/" + textField(t, late, "id")
	revised := s.call(t, a, "patchItem", path, `{"time":{"start":"08:00"}}`, 200, "If-Match", `"1"`)
	wantFields(t, revised.body, object{"sort": late["sort"], "time": object{"kind": "exact", "start": "08:00"}, "version": 2})
	wantTimeline(t, s, a, day, period, early, equal, revised.body, none.body)
	target := fmt.Sprintf(`{"date":"2026-12-01","after_item_id":%q}`, none.body["id"])
	wantProblem(t, s.call(t, a, "moveItem", path, target, 409, "If-Match", `"1"`), "version_conflict", object{"current": revised.body})
	moved := s.call(t, a, "moveItem", path, target, 200, "If-Match", `"2"`)
	wantFields(t, moved.body, object{"version": 3, "time": revised.body["time"], "id": late["id"]})
	wantTimeline(t, s, a, day, period, early, equal, none.body, moved.body)
	op := rowsOf(t, itineraryChange(t, s, a, id, moved), "ops", 1)[0]
	wantFields(t, op, object{"action": "move", "entity_id": late["id"]})
	wantFields(t, rowsOf(t, op, "fields", 1)[0], object{"name": "sort", "before": late["sort"], "after": moved.body["sort"]})
	front := s.call(t, a, "moveItem", path, `{"date":"2026-12-01"}`, 200, "If-Match", `"3"`)
	wantTimeline(t, s, a, day, front.body, period, early, equal, none.body)
}

func TestItineraryNestedPatchAndTypeSwitch(t *testing.T) {
	s, a, id, me := newItinerary(t)
	input := fmt.Sprintf(`{
        "date":"2026-12-01","title":"星原","type":"transport","participant_ids":[%q],
        "time":{"kind":"range","start":"09:00","end":"10:00"},
        "transport":{"from":"雾川","to":"星原","service":"示例之旅","pax":2,"fare":{"amount":200,"currency":"JPY"}},
        "place":{"name":"雾川","address":"星原","maps_url":"https://example.com/"},
        "estimate":{"min":200,"max":300,"currency":"JPY"}
    }`, me)
	first := s.call(t, a, "createItem", id, input, 201)
	path := id + "/" + textField(t, first.body, "id")
	const patch = `{
        "time":{"kind":"exact"},"transport":{"fare":{"amount":250}},
        "place":{"address":null,"maps_url":null},"estimate":{"max":400}
    }`
	saved := s.call(t, a, "patchItem", path, patch, 200, "If-Match", `"1"`)
	wantFields(t, saved.body, object{"version": 2, "participant_ids": []any{me}, "time": object{"kind": "exact", "start": "09:00"}})
	transport := obj(t, saved.body["transport"])
	wantFields(t, transport, object{"from": "雾川", "to": "星原", "service": "示例之旅", "pax": 2})
	wantFields(t, obj(t, transport["fare"]), object{"amount": 250, "currency": "JPY"})
	wantFields(t, obj(t, saved.body["estimate"]), object{"min": 200, "max": 400, "currency": "JPY"})
	place := obj(t, saved.body["place"])
	wantFields(t, place, object{"name": "雾川", "address": nil})
	link, err := url.Parse(textField(t, place, "maps_url"))
	if err != nil || link.Scheme != "https" || link.Host != "www.google.com" || link.Path != "/maps/search/" || link.Query().Get("query") != "雾川" {
		t.Fatal("missing generated place search after clearing manual URL")
	}
	wantRule(t, s.call(t, a, "patchItem", path, `{"type":"other"}`, 422, "If-Match", `"2"`), "item_type_details_mismatch")
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, saved.body)
	cleared := s.call(t, a, "patchItem", path, `{"type":"other","transport":null,"place":null,"time":{"kind":"none"}}`, 200, "If-Match", `"2"`)
	wantFields(t, cleared.body, object{"version": 3, "type": "other", "transport": nil, "place": nil, "time": object{"kind": "none"}})
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, cleared.body)
}

func TestItineraryInvalidItemFieldsLeaveNoPartialWrites(t *testing.T) {
	s, a, id, me := newItinerary(t)
	first := s.call(t, a, "createItem", id, itineraryItem, 201)
	path := id + "/" + textField(t, first.body, "id")
	for _, tc := range []struct{ field, body string }{
		{"title", fmt.Sprintf(`{"title":%q}`, strings.Repeat("雾川", 41))},
		{"participant_ids", fmt.Sprintf(`{"participant_ids":[%q,%q]}`, me, me)},
		{"time", `{"time":{"kind":"exact","start":"24:00"}}`},
		{"estimate", `{"estimate":{"min":10,"max":9,"currency":"JPY"}}`},
		{"place", `{"place":{"address":"星原"}}`},
		{"links", `{"links":[{"label":"雾川","url":"ftp://example.com/"}]}`},
		{"body", `{"date":"2026-12-02"}`},
	} {
		wantInvalid(t, s.call(t, a, "patchItem", path, tc.body, 400, "If-Match", `"1"`), tc.field)
	}
	invalid := `{"time":{"kind":"range","start":"10:00","end":"09:00"}}`
	wantRule(t, s.call(t, a, "patchItem", path, invalid, 422, "If-Match", `"1"`), "invalid_time_range")
	wantRule(t, s.call(t, a, "createItem", id, strings.Replace(itineraryItem, "12-01", "12-06", 1), 422), "date_outside_book")
	self := fmt.Sprintf(`{"date":"2026-12-01","after_item_id":%q}`, first.body["id"])
	wantRule(t, s.call(t, a, "moveItem", path, self, 422, "If-Match", `"1"`), "invalid_move_target")
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, first.body)
	rowsOf(t, s.call(t, a, "listChanges", id, "", 200).body, "items", 2)
}

func TestItineraryStayNightsFollowPatchedAndMovedDates(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	const input = `{"date":"2026-12-01","title":"雾川","type":"stay","stay":{"check_in_date":"2026-12-01","check_out_date":"2026-12-02","guests":2}}`
	stay := s.call(t, a, "createItem", id, input, 201)
	path := id + "/" + textField(t, stay.body, "id")
	wantRule(t, s.call(t, a, "patchItem", path, `{"stay":{"check_out_date":"2026-12-01"}}`, 422, "If-Match", `"1"`), "invalid_date_range")
	saved := s.call(t, a, "patchItem", path, `{"stay":{"check_out_date":"2026-12-03"}}`, 200, "If-Match", `"1"`)
	wantFields(t, obj(t, saved.body["stay"]), object{"check_in_date": "2026-12-01", "check_out_date": "2026-12-03", "guests": 2})
	check := func(start int) {
		t.Helper()
		days := rowsOf(t, s.call(t, a, "listDays", id, "", 200).body, "items", 5)
		overview := s.call(t, a, "getBook", id, "", 200).body
		wantFields(t, obj(t, overview["book"]), object{"baseline": nil})
		for i, summary := range rowsOf(t, overview, "days", 5) {
			var overnight, title any
			count := 0
			if i == start {
				count = 1
			}
			if i == start || i == start+1 {
				overnight, title = stay.body["id"], "雾川"
			}
			wantFields(t, days[i], object{"stay_item_id": overnight, "stay_title": title, "item_count": count, "drift": 0})
			wantFields(t, summary, days[i])
		}
	}
	check(0)
	wantRule(t, s.call(t, a, "moveItem", path, `{"date":"2026-12-04"}`, 422, "If-Match", `"2"`), "date_outside_book")
	moved := s.call(t, a, "moveItem", path, `{"date":"2026-12-03"}`, 200, "If-Match", `"2"`)
	wantFields(t, moved.body, object{"date": "2026-12-03", "version": 3})
	wantFields(t, obj(t, moved.body["stay"]), object{"check_in_date": "2026-12-03", "check_out_date": "2026-12-05", "guests": 2})
	check(2)
}
