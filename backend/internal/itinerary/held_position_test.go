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
	input.NewItemID = core.NewID()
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
				batch = append(batch, changes.Command{Name: "createBooking", Input: core.Data{"item_id": evening.NewItemID, "title": "雾川"}})
			}
			proposal, err := f.Engine.ApplyChanges(t.Context(), req, batch, "")
			if err != nil || proposal.Status != 202 {
				t.Fatal("proposal was not held", err)
			}
			want := []string{a, morning.NewItemID, evening.NewItemID, b}
			switch mode {
			case "separate":
				next, callErr := f.Engine.Execute(t.Context(), req, morning)
				if callErr != nil || next.GroupID != proposal.GroupID || next.Status != 202 {
					t.Fatal("second proposal did not join", callErr)
				}
				expectOrder(t, f, first, a, b)
			case "peer move":
				run(t, f, command("moveItem", b, 1, core.Data{"date": first}))
				want = []string{evening.NewItemID, b, a}
			default:
				run(t, f, morning)
			}
			res := run(t, f, changes.Command{Name: "confirmChangeSet", Target: proposal.GroupID})
			if core.Object(res.Body)["skipped"] != nil {
				t.Fatal("skipped an eligible insertion")
			}
			expectOrder(t, f, first, want...)
			if mode == "linked booking" && !get(t, f, evening.NewItemID).Bool("needs_booking") {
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
