package itinerary

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

func orderItems(f *testkit.Fixture, ids ...string) []core.Data {
	items := make([]core.Data, len(ids))
	for i, id := range ids {
		items[i] = core.Data{"item_id": id, "version": itemRow(f, id).Version}
	}
	return items
}

func reorder(input any) changes.Command {
	return changes.Command{Name: "reorderDay", Target: first, Input: core.Data{"items": input}}
}

func orderRequest(f *testkit.Fixture, held bool) changes.Request {
	req := f.Request()
	req.Actor.Via, req.Actor.AIConnectionID = core.MCP, core.NewID()
	req.Actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, Write: true, HoldChanges: held}
	return req
}

func TestReorderDayMovesOneLateItemWithoutRewritingTheShiftedRows(t *testing.T) {
	f := fixture()
	morning, noon := period(t, f, "早上"), period(t, f, "中午")
	late := at(t, f, first, "23:59")
	other := at(t, f, second, "09:00")
	run(t, f, command("moveItem", late, 1, core.Data{"date": first}))
	before := itemRow(f, late)
	untouched := []core.Record{itemRow(f, morning), itemRow(f, noon), itemRow(f, other)}
	result := run(t, f, reorder(orderItems(f, late, morning, noon)))
	ops := f.Image.Groups[result.GroupID].Ops
	if len(ops) != 1 || ops[0].Action != "move" || ops[0].After.ID != late || ops[0].After.Version != 3 ||
		!reflect.DeepEqual(*ops[0].Before, before) || len(ops[0].Fields) != 1 || ops[0].Fields[0]["name"] != "sort" {
		t.Fatalf("expected only the late item's sort key to change: %#v", ops)
	}
	equalJSON(t, result.Body, core.Data{"date": first, "items": []core.Data{
		{"item_id": morning, "version": 1}, {"item_id": noon, "version": 1}, {"item_id": late, "version": 3},
	}})
	expectOrder(t, f, first, morning, noon, late)
	for _, row := range untouched {
		if !reflect.DeepEqual(row, itemRow(f, row.ID)) {
			t.Fatal("unnecessary write", row.ID)
		}
	}
}

func TestReorderDayStablySortsClockPeriodRangeCustomAndUntimedTies(t *testing.T) {
	f := fixture()
	base := itemRow(f, at(t, f, second, "09:00")).Data
	var input []string
	var buckets [4][]string
	for i := range 24 {
		d := core.Clone(base)
		d["date"], d["sort"] = first, fmt.Sprintf("a%03d", i)
		bucket := 0
		switch i % 6 {
		case 0:
			bucket, d["time"] = 3, core.Data{"kind": "none"}
		case 1:
			bucket, d["time"] = 2, core.Data{"kind": "period", "label": []string{"雾川", "星原"}[i/6%2]}
		case 2:
			bucket, d["time"] = 1, core.Data{"kind": "period", "label": "上午"}
		case 3:
			bucket, d["time"] = 1, core.Data{"kind": "exact", "start": "09:00"}
		case 4:
			bucket, d["time"] = 1, core.Data{"kind": "range", "start": "09:00", "end": "12:00"}
		case 5:
			d["time"] = core.Data{"kind": "period", "label": " eaRly "}
		}
		id := f.Seed("item", "", d).ID
		input = append(input, id)
		buckets[bucket] = append(buckets[bucket], id)
	}
	want := slices.Concat(buckets[:]...)
	result := run(t, f, reorder(orderItems(f, input...)))
	expectOrder(t, f, first, want...)
	equalJSON(t, result.Body, core.Data{"date": first, "items": orderItems(f, want...)})
}

func TestReorderDaySortedAndEmptyHaveNoWritesEvenWhenHeld(t *testing.T) {
	f := fixture()
	morning := period(t, f, "上午")
	// Restoring a deleted record can leave tied keys. Already-sorted days
	// must keep even those keys and the ID tie-break used by normal reads.
	ties := []string{morning, f.Seed("item", "", itemRow(f, morning).Data).ID}
	slices.Sort(ties)
	sorted := append(ties, at(t, f, first, "09:00"), period(t, f, "星原"), at(t, f, first, ""))
	for _, ids := range [][]string{nil, sorted} {
		cmd := reorder(orderItems(f, ids...))
		if len(ids) == 0 {
			cmd.Target = second
		}
		res, err := f.Engine.Execute(t.Context(), orderRequest(f, true), cmd)
		if err != nil || res.Status != 200 || res.GroupID != "" {
			t.Fatalf("no-op result %#v, %v", res, err)
		}
		equalJSON(t, res.Body, core.Data{"date": cmd.Target, "items": cmd.Input["items"]})
		d := f.Delta
		if len(d.Groups)+len(d.Ops)+len(d.Records)+len(d.AddTrash)+len(d.AddSnapshots) != 0 {
			t.Fatal("no-op wrote a change set, record, snapshot or deletion")
		}
	}
}

func TestReorderDayExhaustedGapWritesEachItemOnceAndUndoRestoresEveryKey(t *testing.T) {
	f := fixture()
	a, b := at(t, f, first, "08:00"), at(t, f, first, "10:00")
	c, d := at(t, f, first, "11:00"), at(t, f, first, "12:00")
	run(t, f, command("patchItem", d, 1, core.Data{"time": core.Data{"start": "09:00"}}))
	keys := map[string]string{a: "a", b: "a0", c: "b", d: "z"}
	for id, key := range keys {
		row := core.Clone(itemRow(f, id))
		row.Data["sort"] = key
		f.Image.Records[row.Key] = row
	}
	// The position between a and b has no representable key.
	result := run(t, f, reorder(orderItems(f, a, b, c, d)))
	expectOrder(t, f, first, a, d, b, c)
	equalJSON(t, result.Body, core.Data{"date": first, "items": orderItems(f, a, d, b, c)})
	seen := make(map[string]bool)
	var outcomes []string
	for _, op := range f.Image.Groups[result.GroupID].Ops {
		if op.Action != "move" || seen[op.After.ID] || op.Before.Data["sort"] != keys[op.After.ID] {
			t.Fatal("rewrote a position or lost its original key", op.After.ID)
		}
		seen[op.After.ID] = true
		outcomes = append(outcomes, "reverted")
	}
	revert(t, f, result.GroupID, outcomes...)
	expectOrder(t, f, first, a, b, c, d)
	for id, key := range keys {
		if itemRow(f, id).Data["sort"] != key {
			t.Fatal("undo lost a key", id)
		}
	}
}

func TestReorderDayRequiresEveryCurrentIDInOrderWithItsVersion(t *testing.T) {
	f := fixture()
	a, b := at(t, f, first, "08:00"), at(t, f, first, "09:00")
	other := at(t, f, second, "")
	foreign := f.Seed("item", "", itemRow(f, a).Data)
	foreign.BookID = core.NewID()
	f.Image.Records[foreign.Key] = foreign
	// The same versions on all items isolate ID and ordering conflicts.
	for name, items := range map[string][]core.Data{
		"missing": orderItems(f, a), "extra": orderItems(f, a, b, other),
		"swapped": orderItems(f, b, a), "duplicate": orderItems(f, a, a),
		"foreign book": orderItems(f, foreign.ID, b), "other date": orderItems(f, other, b),
	} {
		t.Run(name, func(t *testing.T) {
			problem := reject(t, f, reorder(items), &core.Error{Code: core.VersionConflict})
			equalJSON(t, problem.Current, core.Data{"date": first, "version": 0, "legs": []core.Data{}, "items": []core.Data{
				{"item_id": a, "version": 1}, {"item_id": b, "version": 1},
			}})
		})
	}
	t.Run("stale version", func(t *testing.T) {
		old := orderItems(f, a, b)
		run(t, f, command("patchItem", b, 1, core.Data{"title": "星原"}))
		problem := reject(t, f, reorder(old), &core.Error{Code: core.VersionConflict})
		equalJSON(t, problem.Current, core.Data{"date": first, "version": 0, "legs": []core.Data{}, "items": []core.Data{
			{"item_id": a, "version": 1}, {"item_id": b, "version": 2},
		}})
	})
}

func TestReorderDayValidatesDateBodyAndItemVersions(t *testing.T) {
	f := fixture()
	id := at(t, f, first, "08:00")
	valid := orderItems(f, id)
	c := reorder(valid)
	c.Target = "2028-02-30"
	reject(t, f, c, core.Invalid("date"))
	c.Target = "2028-03-03"
	reject(t, f, c, core.Rule("date_outside_book"))
	reject(t, f, command("reorderDay", first, 1, reorder(valid).Input), core.Invalid("If-Match"))
	c = reorder(valid)
	c.Input["date"] = first
	reject(t, f, c, core.Invalid("body"))
	for _, raw := range []any{
		nil, "雾川", valid[0], []any{nil}, []core.Data{{"item_id": id}}, []core.Data{{"version": 1}},
		[]core.Data{{"item_id": "雾川", "version": 1}}, []core.Data{{"item_id": id, "version": 1, "sort": "a"}},
		slices.Repeat(valid, schedule.MaxItems+1),
	} {
		reject(t, f, reorder(raw), core.Invalid("items"))
	}
	for _, v := range []any{nil, "1", 0, -1, 1.5, 1000000000000000} {
		reject(t, f, reorder([]core.Data{{"item_id": id, "version": v}}), core.Invalid("items"))
	}
}

func TestReorderDayRejectsForeignMemberReadOnlyConnectionAndBatch(t *testing.T) {
	f := fixture()
	a, b := at(t, f, first, "08:00"), at(t, f, first, "09:00")
	run(t, f, command("moveItem", b, 1, core.Data{"date": first}))
	c := reorder(orderItems(f, b, a))
	req := orderRequest(f, false)
	other := f.Seed("member", "", core.Data{"_user_id": core.NewID(), "name": "小禾", "status": "active"})
	other.BookID = core.NewID()
	f.Image.Records[other.Key] = other
	foreign := req
	foreign.Actor.UserID = other.Data.String("_user_id")
	_, err := f.Engine.Execute(t.Context(), foreign, c)
	if p := assertProblem(t, err, &core.Error{Code: core.NotFound}); p.Current != nil {
		t.Fatal("foreign actor learned the order")
	}
	_, err = f.Engine.ApplyChanges(t.Context(), req, []changes.Command{c}, "")
	assertProblem(t, err, core.Invalid("ops"))
	req.Actor.Connection.Write = false
	_, err = f.Engine.Execute(t.Context(), req, c)
	assertProblem(t, err, &core.Error{Code: core.Forbidden})
	expectOrder(t, f, first, b, a)
}
