package expenses

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func holdExpenseEdits(t *testing.T, f *trip, id string, patches ...core.Data) string {
	t.Helper()
	ai := f.ai(f.Actor)
	ai.Connection.HoldChanges = true
	req := changes.Request{Actor: ai, BookID: f.BookID}
	var group string
	for i, input := range patches {
		r, err := f.Engine.Execute(t.Context(), req, patch(id, 1, input))
		if err != nil || r.Status != 202 || i > 0 && r.GroupID != group {
			t.Fatalf("edit %d: status %d, error %v", i, r.Status, err)
		}
		group = r.GroupID
	}
	return group
}

func TestHeldAmountUsesThePreviouslyApprovedSinglePayer(t *testing.T) {
	for _, scenario := range []string{"new payer", "reset amount", "explicit override", "legacy amount"} {
		t.Run(scenario, func(t *testing.T) {
			f := example()
			id := idOf(f.run(t, f.Actor, add(core.Data{"amount": yen(100)})))
			before := f.row(id)
			first := core.Data{"payers": []any{paid(f.peer.MemberID, 100)}}
			second := core.Data{"amount": core.Data{"amount": 200}}
			want, total := f.peer.MemberID, int64(200)
			switch scenario {
			case "reset amount":
				first, second = second, core.Data{"amount": yen(100)}
				want, total = f.Actor.MemberID, 100
			case "explicit override":
				second["payers"] = []any{paid(f.Actor.MemberID, 200)}
				want = f.Actor.MemberID
			}
			group := holdExpenseEdits(t, f, id, first, second)
			if scenario == "legacy amount" {
				// Old proposals contain only full before and after documents.
				for i := range f.Image.Groups[group].Pending {
					f.Image.Groups[group].Pending[i].Explicit = nil
				}
			}
			same(t, f.row(id), before)
			r := f.run(t, f.Actor, changes.Command{Name: "confirmChangeSet", Target: group})
			body := core.Object(r.Body)
			if body["skipped"] != nil || f.row(id).Version != 3 {
				t.Fatal("amount edit skipped", body["skipped"])
			}
			same(t, f.row(id).Data["amount"], yen(total))
			same(t, f.row(id).Data["payers"], []any{paid(want, total)})
			f.run(t, f.Actor, changes.Command{Name: "revertChangeSet", Target: group})
			same(t, f.row(id).Data, before.Data)
		})
	}
}

func TestHeldAmountDoesNotReplaceMultiplePayersOrExactSplits(t *testing.T) {
	for _, key := range []string{"payers", "split"} {
		t.Run(key, func(t *testing.T) {
			f := example()
			id := idOf(f.run(t, f.Actor, add(core.Data{"amount": yen(100)})))
			parts := []core.Data{paid(f.Actor.MemberID, 40), paid(f.peer.MemberID, 60)}
			first := core.Data{"payers": parts}
			if key == "split" {
				first = core.Data{"split": split("exact", parts...)}
			}
			group := holdExpenseEdits(t, f, id, first, core.Data{"amount": yen(200)})
			second := f.Image.Groups[group].Pending[1].ID
			r := f.run(t, f.Actor, changes.Command{Name: "confirmChangeSet", Target: group})
			same(t, core.Object(r.Body)["skipped"], []core.Data{{"op_id": second, "outcome": "skipped", "reason": "changed_since"}})
			same(t, f.row(id).Data[key], first[key])
			same(t, f.row(id).Data["amount"], yen(100))
			if f.row(id).Version != 2 {
				t.Fatal("invalid amount advanced the expense version")
			}
		})
	}
}
