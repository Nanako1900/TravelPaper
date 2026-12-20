package history_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

func TestSnapshotRestoresReorderedPairsWithTheirLegsAndSupportsUndo(t *testing.T) {
	for _, all := range []bool{false, true} {
		f := setup()
		var ids []string
		for _, start := range []string{"09:00", "10:00", "11:00", "12:00"} {
			input := core.Data{"date": first, "title": "雾川", "time": core.Data{"kind": "exact", "start": start}}
			ids = append(ids, id(f.run(t, f.Request(), changes.Command{Name: "createItem", Input: input})))
		}
		var legs []core.Data
		for i := 1; i < len(ids); i++ {
			route := core.Data{"date": first, "from_item_id": ids[i-1], "to_item_id": ids[i], "mode": "walk"}
			saved := f.run(t, f.Request(), changes.Command{Name: "upsertLeg", Input: route})
			legs = append(legs, core.Data{"leg_id": id(saved), "version": 1})
		}
		beforeTimeChange := f.save(t)
		for i, start := range []string{"13:00", "14:00"} {
			f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: ids[i], Version: number(1), Input: core.Data{"time": core.Data{"start": start}}})
		}
		var order []core.Data
		for _, key := range ids {
			order = append(order, core.Data{"item_id": key, "version": f.row("item", key).Version})
		}
		reordered := f.run(t, f.ai, changes.Command{Name: "reorderDay", Target: first, Input: core.Data{"items": order, "legs": legs}})
		src := f.Image.Groups[reordered.GroupID].PreSnapshotID
		if all {
			src = beforeTimeChange
		}
		after := f.save(t)
		check := func(snapshot string, want []string, routes int) {
			t.Helper()
			same(t, f.diff(t, f.Actor, snapshot, "now", false)["sections"], []core.Data{})
			f.read(t, f.peer.Actor, func(v *changes.View) {
				var got []string
				items := schedule.Items(v, first)
				for _, r := range items {
					got = append(got, r.ID)
				}
				same(t, got, want)
				links := v.List("leg")
				if len(links) != routes {
					t.Fatal("wrong route count")
				}
				for _, leg := range links {
					if !schedule.Adjacent(items, leg.Data.String("from_item_id"), leg.Data.String("to_item_id")) {
						t.Fatal("displaced live route")
					}
				}
			})
		}
		restored := f.run(t, f.Request(), changes.Command{Name: "restoreSnapshot", Target: src})
		checkRestore(t, restored, 3)
		check(src, ids, len(legs))
		undo := f.run(t, f.peer, changes.Command{Name: "revertChangeSet", Target: restored.GroupID})
		check(after, []string{ids[2], ids[3], ids[0], ids[1]}, 2)
		f.run(t, f.Request(), changes.Command{Name: "revertChangeSet", Target: undo.GroupID})
		check(src, ids, len(legs))
	}
}
