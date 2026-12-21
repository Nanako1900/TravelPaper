package itinerary

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

func expectOrder(t *testing.T, f *testkit.Fixture, date string, want ...string) {
	t.Helper()
	read(t, f, func(v *changes.View) {
		var got []string
		var previous string
		for _, r := range schedule.Items(v, date) {
			key := r.Data.String("sort")
			if !fields.String(key, 256) || key <= previous {
				t.Fatal("invalid or non-increasing key", previous, key)
			}
			got = append(got, r.ID)
			previous = key
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: got %v, want %v", date, got, want)
		}
	})
}

func at(t *testing.T, f *testkit.Fixture, date, start string) string {
	t.Helper()
	input := core.Data{"date": date}
	if start != "" {
		input["time"] = core.Data{"kind": "exact", "start": start}
	}
	return idOf(run(t, f, createInput(input)))
}

func period(t *testing.T, f *testkit.Fixture, label string) string {
	t.Helper()
	return idOf(run(t, f, createInput(core.Data{"time": core.Data{"kind": "period", "label": label}})))
}

func TestTimedInsertionStableTiesUntimedLastAndClockEditPreservesPosition(t *testing.T) {
	f := fixture()
	untimed := at(t, f, first, "")
	clock := at(t, f, first, "12:00")
	early := at(t, f, first, "08:00")
	period := idOf(run(t, f, createInput(core.Data{"time": core.Data{"kind": "period", "label": "雾川"}})))
	tie := idOf(run(t, f, createInput(core.Data{"time": core.Data{"kind": "range", "start": "12:00", "end": "13:00"}})))
	other := at(t, f, second, "00:00")
	expectOrder(t, f, first, early, clock, tie, period, untimed)
	expectOrder(t, f, second, other)
	key := itemRow(f, early).Data["sort"]
	run(t, f, command("patchItem", early, 1, core.Data{"time": core.Data{"start": "23:00"}}))
	if itemRow(f, early).Data["sort"] != key {
		t.Fatal("clock edit shifted the item")
	}
	expectOrder(t, f, first, early, clock, tie, period, untimed)
}

func TestInsertAfterLastTieEvenWhenTheClockOrderWasOverridden(t *testing.T) {
	f := fixture()
	early := at(t, f, first, "09:00")
	peer := at(t, f, first, "09:00")
	late := at(t, f, first, "11:00")
	run(t, f, command("moveItem", late, 1, core.Data{"date": first}))
	middle := at(t, f, first, "")
	run(t, f, command("moveItem", middle, 1, core.Data{"date": first, "after_item_id": early}))
	added := at(t, f, first, "09:00")
	expectOrder(t, f, first, late, early, middle, peer, added)
}

func TestPeriodInsertionUsesLocalHintsWithoutSavingAClockAndFollowsLastManualTie(t *testing.T) {
	f := fixture()
	none := at(t, f, first, "")
	custom := period(t, f, "雾川")
	late := at(t, f, first, "23:59")
	noon := period(t, f, " NoON ")
	morning := period(t, f, "上午")
	exact := at(t, f, first, "09:00")
	span := idOf(run(t, f, createInput(core.Data{"time": core.Data{"kind": "range", "start": "09:00", "end": "13:00"}})))
	early := period(t, f, "早上")
	expectOrder(t, f, first, early, morning, exact, span, noon, late, custom, none)
	equalJSON(t, itemRow(f, noon).Data["time"], core.Data{"kind": "period", "label": " NoON "})
	run(t, f, command("moveItem", noon, 1, core.Data{"date": first, "after_item_id": exact}))
	tie := period(t, f, "MORNING")
	expectOrder(t, f, first, early, morning, exact, noon, span, tie, late, custom, none)
}

func TestDayReadsAndInsertionPreserveLegacyUntimedAndManualOrder(t *testing.T) {
	f := fixture()
	none := at(t, f, first, "")
	custom := at(t, f, first, "")
	late := at(t, f, first, "")
	// Reproduce a stored timeline from before periods had ordering hints.
	run(t, f, command("patchItem", custom, 1, core.Data{"time": core.Data{"kind": "period", "label": "雾川"}}))
	run(t, f, command("patchItem", late, 1, core.Data{"time": core.Data{"kind": "period", "label": "晚上"}}))
	read(t, f, func(v *changes.View) {
		day, err := Day(v, first)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		items, ok := day["items"].([]core.Data)
		if !ok {
			t.Fatal("day omitted items")
		}
		for _, row := range items {
			ids = append(ids, row.String("id"))
		}
		if !slices.Equal(ids, []string{none, custom, late}) {
			t.Fatalf("read changed the stored order: %v", ids)
		}
	})
	next := period(t, f, "星原")
	added := at(t, f, first, "")
	run(t, f, command("moveItem", added, 1, core.Data{"date": first}))
	lastNone := at(t, f, first, "")
	expectOrder(t, f, first, added, none, custom, late, next, lastNone)
}

func TestMoveAfterOrFirstAcrossDaysAndRevertBothWays(t *testing.T) {
	f := fixture()
	a := at(t, f, first, "08:00")
	b := at(t, f, first, "09:00")
	c := at(t, f, second, "10:00")
	d := at(t, f, second, "11:00")
	key := itemRow(f, a).Data["sort"]
	moved := run(t, f, command("moveItem", a, 1, core.Data{"date": second, "after_item_id": c}))
	group := f.Image.Groups[moved.GroupID]
	movedKey := core.Object(moved.Body)["sort"]
	if len(group.Ops) != 1 || group.Ops[0].Action != "move" || group.Ops[0].Before.Data["sort"] != key ||
		group.Ops[0].After.Data["sort"] != movedKey || group.Ops[0].After.Version != 2 || key == movedKey {
		t.Fatal("missing move history")
	}
	expectOrder(t, f, first, b)
	expectOrder(t, f, second, c, a, d)
	undone := revert(t, f, moved.GroupID, "reverted")
	if itemRow(f, a).Data["sort"] != key {
		t.Fatal("old position lost")
	}
	expectOrder(t, f, first, a, b)
	expectOrder(t, f, second, c, d)
	revert(t, f, undone.GroupID, "reverted")
	if itemRow(f, a).Data["sort"] != movedKey {
		t.Fatal("new position lost")
	}
	expectOrder(t, f, second, c, a, d)
	run(t, f, command("moveItem", d, 1, core.Data{"date": second, "after_item_id": nil}))
	expectOrder(t, f, second, d, c, a)
	run(t, f, command("moveItem", a, 4, core.Data{"date": second}))
	expectOrder(t, f, second, a, d, c)
}

func TestMoveRejectsInvalidDayOrPredecessor(t *testing.T) {
	f := fixture()
	a, b := at(t, f, first, ""), at(t, f, second, "")
	foreign := f.Seed("item", "", core.Data{"date": first, "sort": "a"})
	foreign.BookID = core.NewID()
	f.Image.Records[foreign.Key] = foreign
	for _, id := range []string{a, b, foreign.ID, core.NewID()} {
		reject(t, f, command("moveItem", a, 1, core.Data{"date": first, "after_item_id": id}), core.Rule("invalid_move_target"))
	}
	for _, val := range []any{"", 1, "雾川"} {
		reject(t, f, command("moveItem", a, 1, core.Data{"date": first, "after_item_id": val}), core.Invalid("after_item_id"))
	}
	for _, raw := range []core.Data{{}, {"date": nil}, {"date": "2028-02-30"}} {
		reject(t, f, command("moveItem", a, 1, raw), core.Invalid("date"))
	}
	reject(t, f, command("moveItem", a, 1, core.Data{"date": "2028-02-26"}), core.Rule("date_outside_book"))
}

func fillDay(f *testkit.Fixture, count int) {
	for i := range count {
		f.Seed("item", "", core.Data{"date": first, "sort": fmt.Sprintf("a%03d", i)})
	}
}

func TestDayLimitCountsLiveDestinationExceptSelf(t *testing.T) {
	f := fixture()
	other := at(t, f, second, "")
	fillDay(f, 299)
	final := at(t, f, first, "")
	reject(t, f, createInput(nil), core.Rule("day_item_limit"))
	reject(t, f, command("moveItem", other, 1, core.Data{"date": first}), core.Rule("day_item_limit"))
	run(t, f, command("moveItem", final, 1, core.Data{"date": first}))
	read(t, f, func(v *changes.View) {
		rows := schedule.Items(v, first)
		if len(rows) != 300 || rows[0].ID != final {
			t.Fatal("same-day move at capacity")
		}
	})
	run(t, f, command("deleteItem", final, 2, nil))
	run(t, f, command("moveItem", other, 1, core.Data{"date": first}))
}

func TestBetweenStaysStrictAtBothEdgesAndSignalsExhaustion(t *testing.T) {
	for _, initial := range [][2]string{{"", ""}, {"", "0001"}, {"a", "b"}, {"a", "a001"}, {"zz", ""}} {
		for _, left := range []bool{true, false} {
			lo, hi := initial[0], initial[1]
			for i := 0; ; i++ {
				if i > 2048 {
					t.Fatal("repeated insertions did not reach bounded key length")
				}
				k := between(lo, hi)
				if k == "" {
					if i < 300 {
						t.Fatal("exhausted too early", i)
					}
					break
				}
				if len(k) > 256 || k <= lo || hi != "" && k >= hi {
					t.Fatal("non-interior key", lo, k, hi)
				}
				if left {
					hi = k
				} else {
					lo = k
				}
			}
		}
	}
	for _, pair := range [][2]string{{"a", "a"}, {"a", "a0"}, {"", "0"}} {
		if between(pair[0], pair[1]) != "" {
			t.Fatal("unrepresentable gap", pair)
		}
	}
}

func TestExhaustedGapRespacesWithoutLosingLegsOrOriginalKeysOnUndo(t *testing.T) {
	for _, right := range []string{"a", "a" + strings.Repeat("0", 254) + "1"} {
		f := fixture()
		a, b, c := at(t, f, first, ""), at(t, f, first, ""), at(t, f, first, "")
		before := map[string]string{a: "a", b: right, c: "z"}
		for id, key := range before {
			r := core.Clone(itemRow(f, id))
			r.Data["sort"] = key
			f.Image.Records[r.Key] = r
		}
		keep := leg(f, first, "", a)
		displaced := leg(f, first, a, b)
		moved := run(t, f, command("moveItem", c, 1, core.Data{"date": first, "after_item_id": a}))
		expectOrder(t, f, first, a, c, b)
		if f.Image.Records[keep.Key].Version != 1 || f.Image.Records[displaced.Key].DeletedAt == nil {
			t.Fatal("re-spacing lost a boundary leg or retained the broken leg")
		}
		revert(t, f, moved.GroupID, "reverted", "reverted", "reverted", "reverted", "reverted")
		for id, key := range before {
			if itemRow(f, id).Data.String("sort") != key {
				t.Error("lost original position on undo", id)
			}
		}
		if f.Image.Records[displaced.Key].DeletedAt != nil || f.Image.Records[keep.Key].Version != 1 {
			t.Fatal("leg undo")
		}
	}
}

func TestMealLabelsSortWithTheirPeriodsWithoutMatchingFreeText(t *testing.T) {
	f := fixture()
	none := at(t, f, first, "")
	custom := period(t, f, "午饭后")
	dinner := at(t, f, first, "19:00")
	tea := period(t, f, "下午茶")
	lunch := period(t, f, "午饭")
	noon := period(t, f, "noon")
	breakfast := period(t, f, "BREAKFAST")
	expectOrder(t, f, first, breakfast, lunch, noon, tea, dinner, custom, none)
	equalJSON(t, itemRow(f, lunch).Data["time"], core.Data{"kind": "period", "label": "午饭"})

	run(t, f, command("moveItem", dinner, 1, core.Data{"date": first}))
	reordered := run(t, f, reorder(orderItems(f, dinner, breakfast, lunch, noon, tea, custom, none)))
	expectOrder(t, f, first, breakfast, lunch, noon, tea, dinner, custom, none)
	revert(t, f, reordered.GroupID, "reverted")
	expectOrder(t, f, first, dinner, breakfast, lunch, noon, tea, custom, none)
}
