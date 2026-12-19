package catalog_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func forHoldModes(t *testing.T, run func(*testing.T, bool)) {
	t.Helper()
	t.Run("direct", func(t *testing.T) { run(t, false) })
	t.Run("held", func(t *testing.T) { run(t, true) })
}

func requireCurrent(t *testing.T, problem core.Error, visible core.Data, version int64) {
	t.Helper()
	number(t, visible, "version", version)
	if got := core.Clone[any](problem.Current); !reflect.DeepEqual(got, map[string]any(visible)) {
		t.Fatalf("conflict current = %#v, want committed projection %#v", got, visible)
	}
}

func (f *trip) checkCorrectedBatch(t *testing.T, batch core.Data, count int, version int64) {
	t.Helper()
	if f.me.Connection.HoldChanges {
		if held := f.ok(t, "apply_changes", batch, 202); held["status"] != "held" {
			t.Fatal(held)
		}
		return
	}
	results := rows(t, f.ok(t, "apply_changes", batch, 200), "results", count)
	number(t, results[count-1], "version", version)
}

func TestBatchConflictUsesCommittedProjection(t *testing.T) {
	forHoldModes(t, func(t *testing.T, hold bool) {
		t.Run("set_place", func(t *testing.T) {
			f := newTrip()
			item := f.ok(t, "add_item", addItem(), 201)
			f.me.Connection.HoldChanges = hold
			place := core.Data{"item_id": item["id"], "version": 1, "name": "雾川"}
			next := maps.Clone(place)
			next["name"] = "星原"
			batch := ops(op("set_place", place), op("set_place", next))
			problem := f.refused(t, f.me, "apply_changes", batch, core.VersionConflict)
			day := f.ok(t, "get_day", core.Data{"date": first}, 200)
			requireCurrent(t, problem, rows(t, day, "items", 1)[0], 1)
			next["version"] = 2
			f.checkCorrectedBatch(t, batch, 2, 3)
		})
		t.Run("set_day", func(t *testing.T) {
			f := newTrip()
			f.me.Connection.HoldChanges = hold
			day := core.Data{"date": first, "version": 0, "city": "雾川"}
			next := maps.Clone(day)
			next["city"] = "星原"
			// The derived item count must also exclude the rolled-back addition.
			batch := ops(op("add_item", addItem()), op("set_day", day), op("set_day", next))
			problem := f.refused(t, f.me, "apply_changes", batch, core.VersionConflict)
			visible := core.Object(f.ok(t, "get_day", core.Data{"date": first}, 200)["day"])
			number(t, visible, "item_count", 0)
			requireCurrent(t, problem, visible, 0)
			next["version"] = 1
			f.checkCorrectedBatch(t, batch, 3, 2)
		})
		t.Run("set_leg", func(t *testing.T) {
			f := newTrip()
			item := f.ok(t, "add_item", addItem(), 201)
			leg := core.Data{"date": first, "to_item_id": item["id"], "mode": "walk", "minutes": 20}
			current := f.ok(t, "set_leg", leg, 201)
			f.me.Connection.HoldChanges = hold
			leg["leg_id"], leg["version"], leg["minutes"] = current["id"], 1, 10
			next := maps.Clone(leg)
			next["version"], next["leg_id"], next["minutes"] = 2, core.NewID(), 5
			batch := ops(op("set_leg", leg), op("set_leg", next))
			problem := f.refused(t, f.me, "apply_changes", batch, core.VersionConflict)
			day := f.ok(t, "get_day", core.Data{"date": first}, 200)
			requireCurrent(t, problem, rows(t, day, "legs", 1)[0], 1)
			next["leg_id"] = current["id"]
			f.checkCorrectedBatch(t, batch, 2, 3)
		})
	})
}

func TestBatchConflictHidesUncommittedCreates(t *testing.T) {
	forHoldModes(t, func(t *testing.T, hold bool) {
		for _, tc := range []struct {
			tool, read, key       string
			create, update, query core.Data
		}{
			{
				"write_journal", "get_day", "journals",
				core.Data{"date": first, "body_md": "雾川"},
				core.Data{"date": first, "body_md": "星原", "version": 2},
				core.Data{"date": first},
			},
			{
				"set_rate", "get_balances", "rates",
				core.Data{"currency": "CNY", "rate": "20.05"},
				core.Data{"currency": "CNY", "rate": "20.06", "version": 2},
				nil,
			},
		} {
			t.Run(tc.tool, func(t *testing.T) {
				f := newTrip()
				f.me.Connection.HoldChanges = hold
				batch := ops(op(tc.tool, tc.create), op(tc.tool, tc.update))
				problem := f.refused(t, f.me, "apply_changes", batch, core.NotFound)
				if problem.Current != nil {
					t.Fatalf("uncommitted %s returned as current: %#v", tc.tool, problem.Current)
				}
				rows(t, f.ok(t, tc.read, tc.query, 200), tc.key, 0)

				// The same batch can use the first operation's version internally.
				tc.update["version"] = 1
				f.checkCorrectedBatch(t, batch, 2, 2)
			})
		}
	})
}
