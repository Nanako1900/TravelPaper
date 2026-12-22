package itinerary

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
)

func TestHeldMoveFollowsAnchorAtApprovalAndReverts(t *testing.T) {
	f := fixture()
	a, b, c := at(t, f, first, "08:00"), at(t, f, first, "12:00"), at(t, f, first, "18:00")
	group := holdCalls(t, f, orderRequest(f, true), command("moveItem", c, 1, core.Data{"date": first, "after_item_id": a}))
	run(t, f, command("moveItem", a, 1, core.Data{"date": first, "after_item_id": b}))
	expectOrder(t, f, first, b, a, c)
	approveAll(t, f, group)
	expectOrder(t, f, first, b, a, c)
	if itemRow(f, c).Data["sort"] != between(itemRow(f, a).Data.String("sort"), "") {
		t.Fatal("moved item counted as its own right-hand neighbor")
	}
	revert(t, f, group, "reverted")
	expectOrder(t, f, first, b, a, c)
}

func TestHeldMoveStoresEveryPlacementInOneBatchIncludingFirstPosition(t *testing.T) {
	f := fixture()
	a, b, c := at(t, f, first, "08:00"), at(t, f, first, "12:00"), at(t, f, second, "")
	cmds := []changes.Command{
		command("moveItem", c, 1, core.Data{"date": first, "after_item_id": a}),
		command("moveItem", c, 2, core.Data{"date": first, "after_item_id": nil}),
		command("patchItem", c, 3, core.Data{"note": "示例备注"}),
	}
	group, err := f.Engine.ApplyChanges(t.Context(), orderRequest(f, true), cmds, "")
	if err != nil || group.Status != 202 {
		t.Fatal("expected held moves", err)
	}
	insert := at(t, f, first, "09:00")
	early := at(t, f, first, "07:00")
	approveAll(t, f, group.GroupID)
	ops := f.Image.Groups[group.GroupID].Ops
	for i, neighbors := range [][2]string{{a, insert}, {"", early}} {
		left, right := itemRow(f, neighbors[0]), itemRow(f, neighbors[1])
		key := ops[i].After.Data.String("sort")
		if key <= left.Data.String("sort") || key >= right.Data.String("sort") {
			t.Fatalf("move %d used stale sort %q, expected a key between %q and %q", i+1, key, left.Data["sort"], right.Data["sort"])
		}
	}
	expectOrder(t, f, first, c, early, a, insert, b)
	if itemRow(f, c).Data["note"] != "示例备注" || itemRow(f, c).Version != 4 {
		t.Fatal("following edit lost")
	}
	revert(t, f, group.GroupID, "reverted", "reverted", "reverted")
	expectOrder(t, f, first, early, a, insert, b)
	expectOrder(t, f, second, c)
}

func TestHeldMoveMissingAnchorSkipsMoveAndKeepsSourceLeg(t *testing.T) {
	for _, scenario := range []string{"deleted", "different day", "deleted with source leg"} {
		t.Run(scenario, func(t *testing.T) {
			f := fixture()
			legs.Register(f.Engine)
			a, b := at(t, f, first, "08:00"), at(t, f, first, "12:00")
			target := at(t, f, second, "09:00")
			var source core.Record
			if scenario == "deleted with source leg" {
				source = afterRoute(t, f, a, b)
			}
			group := holdCalls(t, f, orderRequest(f, true),
				command("moveItem", b, 1, core.Data{"date": second, "after_item_id": target}))
			if scenario == "different day" {
				run(t, f, command("moveItem", target, 1, core.Data{"date": third}))
			} else {
				run(t, f, command("deleteItem", target, 1, nil))
			}
			previous := itemRow(f, b)
			removed := len(f.Image.Trash)
			pending := f.Image.Groups[group].Pending
			body := core.Object(run(t, f, changes.Command{Name: "confirmChangeSet", Target: group}).Body)
			skips, _ := body["skipped"].([]core.Data)
			if body["status"] != "discarded" || len(skips) != len(pending) {
				t.Fatalf("missing anchor: status %v, skipped %#v", body["status"], body["skipped"])
			}
			equalJSON(t, skips[len(skips)-1], core.Data{"op_id": pending[len(pending)-1].ID, "outcome": "skipped", "reason": "anchor_missing"})
			if !reflect.DeepEqual(itemRow(f, b), previous) || len(f.Image.Trash) != removed ||
				source.ID != "" && !reflect.DeepEqual(f.Image.Records[source.Key], source) {
				t.Fatal("skipped move changed the source item or its route")
			}
		})
	}
}

func TestHeldMoveRechecksDisplacedLegsAsOneCommand(t *testing.T) {
	for _, scenario := range []string{"new leg", "edited leg", "same legs"} {
		t.Run(scenario, func(t *testing.T) {
			f := fixture()
			legs.Register(f.Engine)
			a, b := at(t, f, first, "08:00"), at(t, f, first, "12:00")
			c, d := at(t, f, first, "16:00"), at(t, f, first, "18:00")
			source := afterRoute(t, f, c, d)
			var dest core.Record
			if scenario != "new leg" {
				dest = afterRoute(t, f, a, b)
			}
			group := holdCalls(t, f, orderRequest(f, true), command("moveItem", d, 1, core.Data{"date": first, "after_item_id": a}))
			switch scenario {
			case "new leg":
				dest = afterRoute(t, f, a, b)
			case "edited leg":
				run(t, f, command("patchLeg", dest.ID, 1, core.Data{"note": "示例备注"}))
				dest = f.Image.Records[dest.Key]
			default:
				approveAll(t, f, group)
				expectOrder(t, f, first, a, d, b, c)
				if f.Image.Records[source.Key].DeletedAt == nil || f.Image.Records[dest.Key].DeletedAt == nil {
					t.Fatal("move did not retire both displaced legs")
				}
				revert(t, f, group, "reverted", "reverted", "reverted")
				expectOrder(t, f, first, a, b, c, d)
				return
			}
			pending := f.Image.Groups[group].Pending
			body := core.Object(run(t, f, changes.Command{Name: "confirmChangeSet", Target: group}).Body)
			skips, _ := body["skipped"].([]core.Data)
			if body["status"] != "discarded" || len(skips) != len(pending) || len(f.Image.Trash) != 0 ||
				!reflect.DeepEqual(f.Image.Records[source.Key], source) || !reflect.DeepEqual(f.Image.Records[dest.Key], dest) {
				t.Fatal("leg conflict did not roll back the entire move")
			}
			for _, skipped := range skips {
				if skipped["reason"] != "changed_since" {
					t.Fatal("unexpected route conflict", skipped)
				}
			}
			expectOrder(t, f, first, a, b, c, d)
		})
	}
}

func TestHeldMoveWithoutPlacementMetadataKeepsLegacyBehavior(t *testing.T) {
	f := fixture()
	a, b := at(t, f, first, "08:00"), at(t, f, second, "12:00")
	group := holdCalls(t, f, orderRequest(f, true), command("moveItem", b, 1, core.Data{"date": first, "after_item_id": a}))
	op := &f.Image.Groups[group].Pending[0]
	op.InsertAfter = nil
	approveAll(t, f, group)
	if itemRow(f, b).Data["sort"] != op.After.Data["sort"] {
		t.Fatal("old proposal was mistaken for a move to the beginning")
	}
	expectOrder(t, f, first, a, b)
}

func TestHeldMoveCannotDeleteSourceLegStillNeededAtNewGap(t *testing.T) {
	f := fixture()
	legs.Register(f.Engine)
	a, b := at(t, f, first, "08:00"), at(t, f, first, "12:00")
	c, d := at(t, f, first, "16:00"), at(t, f, first, "18:00")
	route := afterRoute(t, f, c, d)
	group := holdCalls(t, f, orderRequest(f, true), command("moveItem", c, 1, core.Data{"date": first, "after_item_id": a}))
	// A peer moves the anchor just before C. C -> D now stays adjacent.
	run(t, f, command("moveItem", a, 1, core.Data{"date": first, "after_item_id": b}))
	body := core.Object(run(t, f, changes.Command{Name: "confirmChangeSet", Target: group}).Body)
	skips, _ := body["skipped"].([]core.Data)
	if body["status"] != "discarded" || len(skips) != 2 || skips[1]["reason"] != "changed_since" ||
		!reflect.DeepEqual(f.Image.Records[route.Key], route) || len(f.Image.Trash) != 0 {
		t.Fatal("approval removed a retained source leg", body)
	}
	expectOrder(t, f, first, b, a, c, d)
}
