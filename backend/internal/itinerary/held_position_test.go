package itinerary

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/bookings"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
)

func proposedPeriod(label string) changes.Command {
	input := createInput(core.Data{"time": core.Data{"kind": "period", "label": label}})
	input.ReservedID = core.NewID()
	return input
}

func TestHeldPeriodInsertsAtApprovalWithoutMovingOtherItems(t *testing.T) {
	for _, mode := range []string{"separate", "peer insertion", "peer move", "linked booking"} {
		t.Run(mode, func(t *testing.T) {
			f := fixture()
			bookings.Register(f.Engine)
			req := orderRequest(f, true)
			a, b := at(t, f, first, "08:00"), at(t, f, first, "22:00")
			evening, morning := proposedPeriod("晚上"), proposedPeriod("上午")
			batch := []changes.Command{evening}
			if mode == "linked booking" {
				batch = append(batch, changes.Command{Name: "createBooking", Input: core.Data{"item_id": evening.ReservedID, "title": "雾川"}})
			}
			proposal, err := f.Engine.ApplyChanges(t.Context(), req, batch, "")
			if err != nil || proposal.Status != 202 {
				t.Fatal("proposal was not held", err)
			}
			want := []string{a, morning.ReservedID, evening.ReservedID, b}
			switch mode {
			case "separate":
				next, callErr := f.Engine.Execute(t.Context(), req, morning)
				if callErr != nil || next.GroupID != proposal.GroupID || next.Status != 202 {
					t.Fatal("second proposal did not join", callErr)
				}
				expectOrder(t, f, first, a, b)
			case "peer move":
				run(t, f, command("moveItem", b, 1, core.Data{"date": first}))
				want = []string{evening.ReservedID, b, a}
			default:
				run(t, f, morning)
			}
			res := run(t, f, changes.Command{Name: "confirmChangeSet", Target: proposal.GroupID})
			if core.Object(res.Body)["skipped"] != nil {
				t.Fatal("skipped an eligible insertion")
			}
			expectOrder(t, f, first, want...)
			if mode == "linked booking" && !get(t, f, evening.ReservedID).Bool("needs_booking") {
				t.Fatal("lost linked booking while refreshing the item's position")
			}
		})
	}
}

func TestHeldPeriodCannotBreakNewLegOrDeleteLegAtOldPosition(t *testing.T) {
	for _, existed := range []bool{true, false} {
		f := fixture()
		legs.Register(f.Engine)
		a, b := at(t, f, first, "08:00"), at(t, f, first, "22:00")
		route := func() string {
			t.Helper()
			cmd := changes.Command{Name: "upsertLeg", Input: core.Data{"date": first, "from_item_id": a, "to_item_id": b, "mode": "walk"}}
			r, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
			if err != nil || r.Status != 201 {
				t.Fatal(err)
			}
			return idOf(r)
		}
		var link string
		if existed {
			link = route()
		}
		proposed, err := f.Engine.Execute(t.Context(), orderRequest(f, true), proposedPeriod("中午"))
		if err != nil || proposed.Status != 202 {
			t.Fatal("expected pending period", err)
		}
		if existed {
			// Changed times now put lunch after B, so the proposed
			// deletion of A -> B would be wrong.
			run(t, f, command("patchItem", b, 1, core.Data{"time": core.Data{"start": "11:00"}}))
		} else {
			link = route()
		}
		confirm := run(t, f, changes.Command{Name: "confirmChangeSet", Target: proposed.GroupID})
		out := core.Object(confirm.Body)
		skipped, ok := out["skipped"].([]core.Data)
		if !ok || out["status"] != "discarded" || len(skipped) != map[bool]int{true: 2, false: 1}[existed] {
			t.Fatal("stale route proposal applied")
		}
		for _, s := range skipped {
			if s["reason"] != "changed_since" {
				t.Fatal("unexpected skip reason")
			}
		}
		expectOrder(t, f, first, a, b)
		leg := f.Image.Records[core.Key{Kind: "leg", ID: link}]
		if leg.Version != 1 || leg.DeletedAt != nil {
			t.Fatal("unexpected route deletion")
		}
	}
}

func TestHeldInsertionRechecksLegEndpointsEvenWhenSortKeysCollide(t *testing.T) {
	for _, displaced := range []bool{false, true} {
		t.Run(map[bool]string{false: "different gap with same key", true: "same gap with different key"}[displaced], func(t *testing.T) {
			f := fixture()
			legs.Register(f.Engine)
			// This insertion sequence gives the old gap and the new gap
			// before D the same key after moving B, C, A behind E.
			c := at(t, f, first, "09:00")
			b := at(t, f, first, "08:00")
			d := at(t, f, first, "10:00")
			a := at(t, f, first, "07:00")
			e := at(t, f, first, "11:00")
			route, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "upsertLeg", Input: core.Data{
				"date": first, "from_item_id": b, "to_item_id": c, "mode": "walk",
			}})
			if err != nil || route.Status != 201 {
				t.Fatal("create B to C", err)
			}
			key := core.Key{Kind: "leg", ID: idOf(route)}
			add := createInput(core.Data{"time": core.Data{"kind": "exact", "start": "08:30"}})
			add.ReservedID = core.NewID()
			held, err := f.Engine.Execute(t.Context(), orderRequest(f, true), add)
			if err != nil || held.Status != 202 || len(f.Image.Groups[held.GroupID].Pending) != 2 {
				t.Fatal("expected a pending leg deletion and insertion", err)
			}
			edit := func(id, start string) {
				t.Helper()
				run(t, f, command("patchItem", id, 1, core.Data{"time": core.Data{"start": start}}))
			}
			if displaced {
				edit(d, "06:00")
				edit(e, "07:00")
			} else {
				edit(b, "12:00")
				edit(c, "13:00")
			}
			edit(a, "14:00")
			day := reorder(orderItems(f, a, b, c, d, e))
			day.Input["legs"] = []core.Data{{"leg_id": key.ID, "version": 1}}
			run(t, f, day)
			expectOrder(t, f, first, d, e, b, c, a)
			if f.Image.Records[key].DeletedAt != nil {
				t.Fatal("reordering should retain B to C")
			}
			confirmed := run(t, f, changes.Command{Name: "confirmChangeSet", Target: held.GroupID})
			out := core.Object(confirmed.Body)
			if displaced {
				if out["skipped"] != nil || f.Image.Records[key].DeletedAt == nil {
					t.Fatal("same B to C gap rejected after sort keys changed")
				}
				expectOrder(t, f, first, d, e, b, add.ReservedID, c, a)
				revert(t, f, held.GroupID, "reverted", "reverted")
			} else {
				skipped, ok := out["skipped"].([]core.Data)
				if !ok || out["status"] != "discarded" || len(skipped) != 2 || skipped[0]["reason"] != "changed_since" || skipped[1]["reason"] != "changed_since" || f.Image.Records[key].Version != 1 {
					t.Fatal("unrelated B to C route was not protected when the gap key was reused")
				}
			}
			expectOrder(t, f, first, d, e, b, c, a)
			if f.Image.Records[key].DeletedAt != nil {
				t.Fatal("B to C route missing")
			}
		})
	}
}
