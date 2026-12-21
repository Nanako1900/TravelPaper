package history_test

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

func (f *trip) connectedStops(t *testing.T) ([]string, []core.Data) {
	t.Helper()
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
	return ids, legs
}

func (f *trip) swapStops(t *testing.T, ids []string, legs []core.Data) changes.Result {
	t.Helper()
	for i, start := range []string{"13:00", "14:00"} {
		f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: ids[i], Version: number(f.row("item", ids[i]).Version), Input: core.Data{"time": core.Data{"start": start}}})
	}
	var order []core.Data
	for _, key := range ids {
		order = append(order, core.Data{"item_id": key, "version": f.row("item", key).Version})
	}
	return f.run(t, f.ai, changes.Command{Name: "reorderDay", Target: first, Input: core.Data{"items": order, "legs": legs}})
}

func TestSnapshotRestoresReorderedPairsWithTheirLegsAndSupportsUndo(t *testing.T) {
	for _, all := range []bool{false, true} {
		f := setup()
		ids, legs := f.connectedStops(t)
		beforeTimeChange := f.save(t)
		reordered := f.swapStops(t, ids, legs)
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

func TestSnapshotRestoresPairedMovesBeforeSelectingAvailablePhotos(t *testing.T) {
	for _, mode := range []string{"available", "expired", "item type changed"} {
		t.Run(mode, func(t *testing.T) {
			f := fileTrip()
			ids, legs := f.connectedStops(t)
			key := core.Key{Kind: "item", ID: ids[0]}
			parent := target(key.Kind, key.ID)
			want := upload(parent, true)
			if mode == "item type changed" {
				core.Object(want.Input["photo"])["origin"] = "ai_generated"
			}
			old := id(f.run(t, f.Request(), want))
			keep := id(f.run(t, f.Request(), upload(parent, true)))
			f.selectPhoto(t, key, old)
			src := f.save(t)
			f.run(t, f.Request(), changes.Command{Name: "removePhoto", Target: old, Version: number(1)})
			f.selectPhoto(t, key, keep)
			if mode == "item type changed" {
				f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: key.ID, Version: number(f.row("item", key.ID).Version), Input: core.Data{"type": "sight"}})
			}
			f.swapStops(t, ids, legs)
			if mode == "expired" {
				f.Now = f.Now.Add(30 * 24 * time.Hour)
			}
			after := f.save(t)
			res := f.run(t, f.Request(), restoreVersion(src))
			if mode == "expired" {
				checkRestore(t, res, 3, skipped("attachment", old, "referenced"))
				f.checkPhoto(t, key, keep)
			} else {
				checkRestore(t, res, 4)
				f.checkPhoto(t, key, old)
				same(t, f.diff(t, f.Actor, src, "now", false)["sections"], []core.Data{})
			}
			f.read(t, f.peer.Actor, func(v *changes.View) {
				var got []string
				for _, r := range schedule.Items(v, first) {
					got = append(got, r.ID)
				}
				same(t, got, ids)
				if len(v.List("leg")) != 3 || schedule.Start(f.row("item", key.ID)) != "09:00" || f.row("item", key.ID).Data.String("type") != "other" {
					t.Fatal("photo blocked the restored itinerary")
				}
			})
			recovered := f.save(t)
			undo := f.run(t, f.peer, changes.Command{Name: "revertChangeSet", Target: res.GroupID})
			same(t, f.diff(t, f.Actor, after, "now", false)["sections"], []core.Data{})
			f.run(t, f.Request(), changes.Command{Name: "revertChangeSet", Target: undo.GroupID})
			same(t, f.diff(t, f.Actor, recovered, "now", false)["sections"], []core.Data{})
			if mode == "expired" && f.row("attachment", old).DeletedAt == nil {
				t.Fatal("expired photo was restored")
			}
		})
	}
}
