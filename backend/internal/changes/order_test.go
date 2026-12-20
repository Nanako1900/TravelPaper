package changes_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const orderDate = "2026-12-01"

// Model two stops joined by a retained leg crossing a third stop as one.
// The guard rejects either intermediate state, but accepts both endpoints.
func orderFixture() (*testkit.Fixture, changes.Request, []core.Record, changes.Command) {
	f, ai := aiFixture()
	var items []core.Record
	for _, sort := range []string{"a", "b", "m"} {
		items = append(items, f.Seed("item", "", core.Data{"date": orderDate, "sort": sort}))
	}
	f.Engine.Guard("item", func(v *changes.View, _ *core.Record, next core.Record) error {
		left, _ := v.Get("item", items[0].ID)
		right, _ := v.Get("item", items[1].ID)
		if next.ID == left.ID {
			left = next
		} else {
			right = next
		}
		a, b := left.Data.String("sort"), right.Data.String("sort")
		if a >= b || a < "m" && b > "m" {
			return core.Rule("invalid_leg_endpoints")
		}
		return nil
	})
	f.Engine.Register("reorderDay", changes.Policy{NoAppend: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		for i, key := range []string{"x", "y"} {
			r, _ := ed.Get("item", items[i].ID)
			r.Data["sort"] = key
			if _, err := ed.Move(r, &r.Version, r.Data); err != nil {
				return changes.Result{}, err
			}
		}
		return changes.Result{Status: 200}, nil
	})
	return f, ai, items, changes.Command{Name: "reorderDay", Target: orderDate}
}

func TestHeldReorderVerifiesStationaryAndNewItemsBeforeApproval(t *testing.T) {
	for _, change := range []string{"stationary", "new", "removed", "other day"} {
		t.Run(change, func(t *testing.T) {
			f, ai, rows, cmd := orderFixture()
			ai.Actor.Connection.HoldChanges = true
			id := heldResult(t, success(t, f, ai, cmd))
			stationary := rows[2]
			switch change {
			case "stationary":
				stationary.Version++
				f.Image.Records[stationary.Key] = stationary
			case "new":
				f.Seed("item", "", core.Data{"date": orderDate, "sort": "v"})
			case "removed":
				delete(f.Image.Records, stationary.Key)
			case "other day":
				f.Seed("item", "", core.Data{"date": "2026-12-02", "sort": "v"})
			}
			approved := success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: id})
			skipped, _ := core.Object(approved.Body)["skipped"].([]core.Data)
			if change == "other day" {
				if len(skipped) != 0 || f.Image.Groups[id].Status != "applied" || f.Image.Records[rows[0].Key].Data.String("sort") != "x" || f.Image.Records[rows[1].Key].Data.String("sort") != "y" {
					t.Fatal("unrelated edit blocked approval or retained leg failed")
				}
			} else if len(skipped) != 2 || skipped[0]["reason"] != "changed_since" || skipped[1]["reason"] != "changed_since" || f.Image.Groups[id].Status != "discarded" || f.Image.Records[rows[0].Key].Version != 1 || f.Image.Records[rows[1].Key].Version != 1 {
				t.Fatal("accepted a stale order")
			}
		})
	}
}

func TestReorderGuardChecksSelectedMovesOnUndoAndHeldRedo(t *testing.T) {
	f, ai, rows, cmd := orderFixture()
	id := success(t, f, ai, cmd).GroupID
	ops := f.Image.Groups[id].Ops
	part := outcomes(t, undo(t, f, id, ops[0].ID))
	if len(part) != 1 || part[0]["reason"] != "changed_since" || f.Image.Records[rows[0].Key].Version != 2 {
		t.Fatal("partial undo displaced a retained leg")
	}
	ai.Actor.Connection.HoldChanges = true
	inverse := heldResult(t, success(t, f, ai, changes.Command{Name: "undoChange", Target: id}))
	if f.Image.Records[rows[0].Key].Version != 2 || f.Image.Records[rows[1].Key].Version != 2 {
		t.Fatal("approval was bypassed")
	}
	approved := success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: inverse})
	if core.Object(approved.Body)["skipped"] != nil || f.Image.Records[rows[0].Key].Data.String("sort") != "a" || f.Image.Records[rows[1].Key].Data.String("sort") != "b" {
		t.Fatal("failed to approve moves together")
	}
	redo := outcomes(t, undo(t, f, inverse))
	if len(redo) != 2 || redo[0]["outcome"] != "reverted" || redo[1]["outcome"] != "reverted" || f.Image.Records[rows[0].Key].Data.String("sort") != "x" || f.Image.Records[rows[1].Key].Data.String("sort") != "y" {
		t.Fatal("redo lost the internal order dependency")
	}
}

func TestStaleReorderPeerCannotAuthorizeBreakingALegDuringUndo(t *testing.T) {
	f, ai, rows, cmd := orderFixture()
	id := success(t, f, ai, cmd).GroupID
	edited := f.Image.Records[rows[1].Key]
	edited.Version++
	f.Image.Records[edited.Key] = edited
	results := outcomes(t, undo(t, f, id))
	if len(results) != 2 || results[0]["reason"] != "changed_since" || results[1]["reason"] != "changed_since" || f.Image.Records[rows[0].Key].Version != 2 {
		t.Fatal("guard relied on a move that was stale")
	}
}

func TestReorderCountsConsecutiveEditsTowardApprovalThreshold(t *testing.T) {
	for _, prior := range []int{28, 29, 30} {
		f, ai, rows, cmd := orderFixture()
		prev, err := f.Engine.ApplyChanges(t.Context(), ai, addItems(prior), "")
		if err != nil || prev.Status != 200 || len(f.Image.Groups[prev.GroupID].Ops) != prior {
			t.Fatal("bad applied group", err)
		}
		step := success(t, f, ai, cmd)
		if prior == 28 {
			if step.Status != 200 || step.GroupID != prev.GroupID || len(f.Image.Groups[prev.GroupID].Ops) != 30 {
				t.Fatal("the 29th and 30th changes must join the active group")
			}
			continue
		}
		group := heldResult(t, step)
		if group == prev.GroupID || len(f.Image.Groups[group].Pending) != 2 || len(f.Image.Groups[prev.GroupID].Ops) != prior || f.Image.Records[rows[0].Key].Version != 1 {
			t.Fatal("threshold must hold only the reorder")
		}
	}
}

func TestRetriedHeldUndoDoesNotInvalidateFirstSetOfRelatedMoves(t *testing.T) {
	f, ai, rows, cmd := orderFixture()
	original := success(t, f, ai, cmd).GroupID
	ai.Actor.Connection.HoldChanges = true
	undoCmd := changes.Command{Name: "undoChange", Target: original}
	g := heldResult(t, success(t, f, ai, undoCmd))
	if heldResult(t, success(t, f, ai, undoCmd)) != g || len(f.Image.Groups[g].Pending) != 4 {
		t.Fatal("expected both requests to wait in the same group")
	}
	pending := f.Image.Groups[g].Pending
	res := success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: g})
	body := core.Object(res.Body)
	skipped, ok := body["skipped"].([]core.Data)
	if body["status"] != "applied" || len(f.Image.Groups[g].Ops) != 2 || !ok || len(skipped) != 2 {
		t.Fatal("confirmation should only skip the duplicate request")
	}
	for i := range skipped {
		if skipped[i]["op_id"] != pending[i+2].ID || skipped[i]["reason"] != "changed_since" || f.Image.Records[rows[i].Key].Data.String("sort") != rows[i].Data.String("sort") {
			t.Fatal("invalidated the original request")
		}
	}
	for _, op := range outcomes(t, undo(t, f, g)) {
		if op["outcome"] != "reverted" {
			t.Fatal("undo did not preserve the move relationship")
		}
	}
}
