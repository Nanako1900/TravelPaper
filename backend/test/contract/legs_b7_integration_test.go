//go:build integration

package contract_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestLegModeAndLineHTTPWritesAndHistory(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	from, to := itineraryPair(t, s, a, id)
	route := func(mode string) string {
		return strings.Replace(itineraryRoute(from, to), "walk", mode, 1)
	}
	for _, mode := range []string{"subway", "jr", "shinkansen", "drive"} {
		wantInvalid(t, s.call(t, a, "upsertLeg", id, route(mode), 400), "mode")
	}
	create := strings.TrimSuffix(route("metro"), "}") + `,"line":"雾川"}`
	first := s.call(t, a, "upsertLeg", id, create, 201)
	wantFields(t, first.body, object{"version": 1, "mode": "metro", "line": "雾川"})
	leg := id + "/" + textField(t, first.body, "id")
	for _, body := range []string{`{"line":""}`, `{"line":"  "}`, `{"line":false}`, `{"line":"` + strings.Repeat("雾", 101) + `"}`} {
		wantInvalid(t, s.call(t, a, "patchLeg", leg, body, 400, "If-Match", `"1"`), "line")
	}
	wantInvalid(t, s.call(t, a, "patchLeg", leg, `{"mode":"subway"}`, 400, "If-Match", `"1"`), "mode")

	// PUT and PATCH both preserve the line when the key is absent.
	version := 1
	match := func() string { return fmt.Sprintf(`"%d"`, version) }
	for _, mode := range []string{"walk", "train", "high_speed_rail", "bus", "tram", "taxi", "car", "ferry", "flight", "bike", "other"} {
		update := s.call(t, a, "upsertLeg", id, route(mode), 200, "If-Match", match())
		version++
		wantFields(t, update.body, object{"id": first.body["id"], "mode": mode, "line": "雾川", "version": version})
	}
	patched := s.call(t, a, "patchLeg", leg, `{"mode":"train","minutes":20}`, 200, "If-Match", match())
	version++
	wantFields(t, patched.body, object{"mode": "train", "line": "雾川", "minutes": 20})
	wantProblem(t, s.call(t, a, "patchLeg", leg, `{"line":null}`, 409, "If-Match", `"1"`), "version_conflict", object{"current": patched.body})

	cleared := s.call(t, a, "patchLeg", leg, `{"line":null}`, 200, "If-Match", match())
	wantFields(t, cleared.body, object{"mode": "train", "line": nil, "minutes": 20})
	op := rowsOf(t, itineraryChange(t, s, a, id, cleared), "ops", 1)[0]
	wantFields(t, rowsOf(t, op, "fields", 1)[0], object{"name": "line", "before": "雾川", "after": nil})
	undone := s.call(t, a, "revertChangeSet", id+"/"+cleared.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undone.body, "results", 1)[0], object{"op_id": op["id"], "outcome": "reverted", "reason": nil})
	day := s.call(t, a, "getDay", id+"/2026-12-01", "", 200)
	wantFields(t, rowsOf(t, day.body, "legs", 1)[0], object{"mode": "train", "line": "雾川", "version": version + 2, "minutes": 20})
}

func TestLegOnlyLineChangeComparesAndRestores(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	from, to := itineraryPair(t, s, a, id)
	route := strings.Replace(itineraryRoute(from, to), "walk", "train", 1)
	create := strings.TrimSuffix(route, "}") + `,"line":"雾川"}`
	leg := textField(t, s.call(t, a, "upsertLeg", id, create, 201).body, "id")
	snap := saveSnapshot(t, s, a, id)
	update := s.call(t, a, "patchLeg", id+"/"+leg, `{"line":"星原"}`, 200, "If-Match", `"1"`)
	report := snapshotReport(t, s, a, id, snap, "", false)
	entry := snapshotEntry(t, rowsOf(t, report, "sections", 1)[0], "2026-12-01")
	wantFields(t, entry, object{"entity": "leg", "entity_id": leg, "kind": "modify", "change_set_id": update.header.Get("X-Change-Set")})
	wantFields(t, rowsOf(t, entry, "fields", 1)[0], object{"name": "line", "before": "雾川", "after": "星原"})
	wantSnapshotRestore(t, s.call(t, a, "restoreSnapshot", id+"/"+snap, "", 200), 1)
	day := s.call(t, a, "getDay", id+"/2026-12-01", "", 200)
	wantFields(t, rowsOf(t, day.body, "legs", 1)[0], object{"mode": "train", "line": "雾川", "version": 3})
	wantSnapshotEqual(t, s, a, id, snap, "")
}
