//go:build integration

package contract_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func itineraryPair(t *testing.T, s *site, a browser, id string) (string, string) {
	t.Helper()
	const from = `{"date":"2026-12-01","title":"雾川","place":{"name":"雾川"},"time":{"kind":"range","start":"18:00","end":"20:00"}}`
	const to = `{"date":"2026-12-01","title":"星原","place":{"name":"星原"},"time":{"kind":"exact","start":"22:00"}}`
	first := s.call(t, a, "createItem", id, from, 201)
	last := s.call(t, a, "createItem", id, to, 201)
	return textField(t, first.body, "id"), textField(t, last.body, "id")
}

func wantDirections(t *testing.T, leg object, from, to, mode string) {
	t.Helper()
	u, err := url.Parse(textField(t, leg, "maps_url"))
	if err != nil || u.Scheme != "https" || u.Host != "www.google.com" || u.Path != "/maps/dir/" {
		t.Fatal("expected Google Maps directions")
	}
	q := u.Query()
	if q.Get("api") != "1" || q.Get("origin") != from || q.Get("destination") != to || q.Get("travelmode") != mode {
		t.Fatal("incorrect directions or travel mode")
	}
}

func TestItineraryLegUpsertPatchAndMapOverrides(t *testing.T) {
	s, a, id, me := newItinerary(t)
	from, to := itineraryPair(t, s, a, id)
	route := itineraryRoute(from, to)
	wantRule(t, s.call(t, a, "upsertLeg", id, itineraryRoute(to, from), 422), "invalid_leg_endpoints")
	wantProblem(t, s.call(t, a, "upsertLeg", id, route, 404, "If-Match", `"1"`), "not_found", nil)
	create := strings.TrimSuffix(route, "}") + `,"minutes":120,"note":"星原","maps_url":"https://example.com/","cost":{"amount":100,"currency":"JPY"},"cost_per_person":true}`
	first := s.call(t, a, "upsertLeg", id, create, 201)
	leg := id + "/" + textField(t, first.body, "id")
	wantFields(t, first.body, object{"from_item_id": from, "to_item_id": to, "version": 1, "mode": "walk", "updated_by_member_id": me})
	bus := strings.Replace(route, "walk", "bus", 1)
	wantInvalid(t, s.call(t, a, "upsertLeg", id, bus, 400), "If-Match")
	updated := s.call(t, a, "upsertLeg", id, bus, 200, "If-Match", `"1"`)
	wantFields(t, updated.body, object{
		"id": first.body["id"], "version": 2, "cost": first.body["cost"], "mode": "bus", "minutes": 120,
		"maps_url": "https://example.com/", "cost_per_person": true, "note": "星原",
	})
	wantProblem(t, s.call(t, a, "upsertLeg", id, route, 409, "If-Match", `"1"`), "version_conflict", object{"current": updated.body})
	const patch = `{"maps_url":null,"note":null,"cost":{"amount":150}}`
	saved := s.call(t, a, "patchLeg", leg, patch, 200, "If-Match", `"2"`)
	wantFields(t, saved.body, object{"version": 3, "minutes": 120, "cost_per_person": true, "note": nil})
	wantFields(t, obj(t, saved.body["cost"]), object{"amount": 150, "currency": "JPY"})
	wantDirections(t, saved.body, "雾川", "星原", "transit")
	s.call(t, a, "patchItem", id+"/"+from, `{"place":{"name":"示例之旅"}}`, 200, "If-Match", `"1"`)
	current := rowsOf(t, s.call(t, a, "getDay", id+"/2026-12-01", "", 200).body, "legs", 1)[0]
	wantDirections(t, current, "示例之旅", "星原", "transit")
	wantProblem(t, s.call(t, a, "patchLeg", leg, patch, 409, "If-Match", `"2"`), "version_conflict", object{"current": current})
	wantProblem(t, s.call(t, a, "deleteLeg", leg, "", 409, "If-Match", `"2"`), "version_conflict", object{"current": current})
	wantInvalid(t, s.call(t, a, "patchLeg", leg, `{"minutes":1441}`, 400, "If-Match", `"3"`), "minutes")
	s.call(t, a, "deleteLeg", leg, "", 204, "If-Match", `"3"`)
	day := s.call(t, a, "getDay", id+"/2026-12-01", "", 200)
	rowsOf(t, day.body, "legs", 0)
	rowsOf(t, day.body, "items", 2)
	trash := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	wantFields(t, trash, object{"entity": "leg", "entity_id": saved.body["id"], "title": nil})
	restored := s.call(t, a, "restoreTrashEntry", id+"/"+textField(t, trash, "id"), "", 200)
	wantFields(t, restored.body, object{"version": 5, "id": saved.body["id"], "cost": saved.body["cost"], "maps_url": current["maps_url"]})
	wantFields(t, rowsOf(t, s.call(t, a, "getDay", id+"/2026-12-01", "", 200).body, "legs", 1)[0], restored.body)
}

func TestItineraryDayChecksUseRangeEndAndCombinedTravelTime(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	from, to := itineraryPair(t, s, a, id)
	day := id + "/2026-12-01"
	// Finish at 20:00. The next item starts at 22:00. Traveling 120 + 60
	// minutes meets both limits exactly, then adding one minute crosses both.
	back := fmt.Sprintf(`{"date":"2026-12-01","from_item_id":%q,"to_item_id":null,"mode":"bus","minutes":59}`, to)
	last := s.call(t, a, "upsertLeg", id, back, 201)
	wantFields(t, last.body, object{"maps_url": nil})
	route := strings.TrimSuffix(itineraryRoute(from, to), "}") + `,"minutes":120}`
	middle := s.call(t, a, "upsertLeg", id, route, 201)
	wantDirections(t, middle.body, "雾川", "星原", "walking")
	initial := s.call(t, a, "getDay", day, "", 200)
	legs := rowsOf(t, initial.body, "legs", 2)
	wantFields(t, legs[0], middle.body)
	wantFields(t, legs[1], last.body)
	rowsOf(t, initial.body, "checks", 0)
	s.call(t, a, "patchLeg", id+"/"+textField(t, last.body, "id"), `{"minutes":60}`, 200, "If-Match", `"1"`)
	exact := rowsOf(t, s.call(t, a, "getDay", day, "", 200).body, "checks", 1)[0]
	wantFields(t, exact, object{"kind": "late_return", "item_id": to, "minutes": nil})
	s.call(t, a, "patchLeg", id+"/"+textField(t, middle.body, "id"), `{"minutes":121}`, 200, "If-Match", `"1"`)
	checks := rowsOf(t, s.call(t, a, "getDay", day, "", 200).body, "checks", 3)
	byKind := map[string]object{}
	for _, c := range checks {
		byKind[textField(t, c, "kind")] = c
	}
	wantFields(t, byKind["tight_connection"], object{"item_id": to, "minutes": 1})
	wantFields(t, byKind["long_transit"], object{"item_id": nil, "minutes": 181})
	wantFields(t, byKind["late_return"], exact)
}

func TestItineraryMovingEndpointTrashesLegAndUndoRestoresBoth(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	from, to := itineraryPair(t, s, a, id)
	route := itineraryRoute(from, to)
	leg := s.call(t, a, "upsertLeg", id, route, 201)
	move := s.call(t, a, "moveItem", id+"/"+from, `{"date":"2026-12-02"}`, 200, "If-Match", `"1"`)
	day, next := id+"/2026-12-01", id+"/2026-12-02"
	wantTimeline(t, s, a, day, object{"id": to})
	wantTimeline(t, s, a, next, move.body)
	rowsOf(t, s.call(t, a, "getDay", day, "", 200).body, "legs", 0)
	ops := rowsOf(t, itineraryChange(t, s, a, id, move), "ops", 2)
	wantFields(t, ops[0], object{"entity": "leg", "action": "delete", "entity_id": leg.body["id"]})
	wantFields(t, ops[1], object{"entity": "item", "action": "move", "entity_id": from})
	trash := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	wantRule(t, s.call(t, a, "restoreTrashEntry", id+"/"+textField(t, trash, "id"), "", 422), "invalid_leg_endpoints")
	undo := s.call(t, a, "revertChangeSet", id+"/"+move.header.Get("X-Change-Set"), "", 200)
	for i, row := range rowsOf(t, undo.body, "results", 2) {
		wantFields(t, row, object{"op_id": ops[i]["id"], "outcome": "reverted", "reason": nil})
	}
	wantTimeline(t, s, a, day, object{"id": from, "version": 3}, object{"id": to})
	wantTimeline(t, s, a, next)
	restored := rowsOf(t, s.call(t, a, "getDay", day, "", 200).body, "legs", 1)[0]
	wantFields(t, restored, object{"id": leg.body["id"], "from_item_id": from, "to_item_id": to, "version": 3})
	rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 0)
	redo := s.call(t, a, "revertChangeSet", id+"/"+undo.header.Get("X-Change-Set"), "", 200)
	for _, row := range rowsOf(t, redo.body, "results", 2) {
		wantFields(t, row, object{"outcome": "reverted", "reason": nil})
	}
	wantTimeline(t, s, a, next, object{"id": from, "version": 4})
	rowsOf(t, s.call(t, a, "getDay", day, "", 200).body, "legs", 0)
	again := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	wantFields(t, again, object{"entity": "leg", "entity_id": leg.body["id"]})
}
