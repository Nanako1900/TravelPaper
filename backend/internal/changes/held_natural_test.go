package changes_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/payments"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
)

func naturalEdits(f *testkit.Fixture, kind string) (changes.Command, changes.Command, string) {
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "start_date": orderDate, "end_date": orderDate, "settle_currency": "CNY"})
	switch kind {
	case "rate":
		payments.Register(f.Engine)
		return changes.Command{Name: "setRate", Target: "JPY", Input: core.Data{"rate": "0.05"}},
			changes.Command{Name: "setRate", Target: "JPY", Input: core.Data{"rate": "0.06"}}, "rate"
	case "journal":
		book.Register(f.Engine)
		return changes.Command{Name: "writeJournal", Target: orderDate, Input: core.Data{"body_md": "示例之旅"}},
			changes.Command{Name: "writeJournal", Target: orderDate, Input: core.Data{"body_md": "示例备注"}}, "body_md"
	default:
		legs.Register(f.Engine)
		item := f.Seed("item", "", core.Data{"date": orderDate, "sort": "a", "title": "雾川"})
		route := func(mode string) changes.Command {
			return changes.Command{Name: "upsertLeg", Input: core.Data{
				"date": orderDate, "from_item_id": nil, "to_item_id": item.ID, "mode": mode,
			}}
		}
		first, second := route("walk"), route("bus")
		second.Input["note"] = "示例备注"
		return first, second, "mode"
	}
}

func TestHeldNaturalKeyEditsCanExplicitlyResetTheCommittedValue(t *testing.T) {
	for _, kind := range []string{"rate", "journal", "leg"} {
		t.Run(kind, func(t *testing.T) {
			f, ai := aiFixture()
			ai.Actor.Connection.HoldChanges = true
			initial, next, key := naturalEdits(f, kind)
			create := success(t, f, f.Request(), initial)
			row := f.Image.Groups[create.GroupID].Ops[0].After
			initial.Version, next.Version = &row.Version, &row.Version
			group := heldResult(t, success(t, f, ai, next))
			if heldResult(t, success(t, f, ai, initial)) != group {
				t.Fatal("reset did not join the held group")
			}
			answer := success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: group})
			saved := f.Image.Records[row.Key]
			if core.Object(answer.Body)["skipped"] != nil || saved.Version != 3 || saved.Data[key] != row.Data[key] {
				t.Fatalf("reset %v ended at %v, version %d", row.Data[key], saved.Data[key], saved.Version)
			}
			if kind == "leg" && saved.Data["note"] != "示例备注" {
				t.Fatal("mode reset erased the prior note")
			}
		})
	}
}

func TestHeldNaturalKeyFirstWritesStayInOneVersionChain(t *testing.T) {
	for _, kind := range []string{"rate", "journal", "leg"} {
		t.Run(kind, func(t *testing.T) {
			f, ai := aiFixture()
			ai.Actor.Connection.HoldChanges = true
			first, second, key := naturalEdits(f, kind)
			if kind == "leg" {
				first.Input["minutes"] = 20
			}
			id := heldResult(t, success(t, f, ai, first))
			if heldResult(t, success(t, f, ai, second)) != id {
				t.Fatal("separate calls did not join")
			}
			pending := f.Image.Groups[id].Pending
			answer := success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: id})
			ops := f.Image.Groups[id].Ops
			if skipped := core.Object(answer.Body)["skipped"]; skipped != nil || len(ops) != 2 {
				t.Fatal("incomplete approval", skipped)
			}
			if ops[0].After.Key != ops[1].After.Key || ops[1].Action != "update" || ops[1].Before == nil ||
				ops[1].Before.Version != 1 || ops[1].After.Version != 2 || ops[1].ID != pending[1].ID ||
				ops[1].After.Data[key] != second.Input[key] {
				t.Fatal("first writes did not target the same natural key")
			}
			if kind == "leg" && value(t, ops[1].After.Data["minutes"]) != 20 {
				t.Fatal("new route defaults clobbered an earlier field")
			}
			for _, result := range outcomes(t, undo(t, f, id)) {
				if result["outcome"] != "reverted" {
					t.Fatal("natural-key sequence not reversible")
				}
			}
		})
	}
}

func TestHeldNaturalKeyFirstWritesNeverAdoptAnExternalCreation(t *testing.T) {
	for _, kind := range []string{"rate", "journal", "leg"} {
		t.Run(kind, func(t *testing.T) {
			f, ai := aiFixture()
			ai.Actor.Connection.HoldChanges = true
			first, second, _ := naturalEdits(f, kind)
			id := heldResult(t, success(t, f, ai, first))
			heldResult(t, success(t, f, ai, second))
			committed := success(t, f, f.Request(), first)
			created := f.Image.Groups[committed.GroupID].Ops[0].After
			answer := success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: id})
			body := core.Object(answer.Body)
			skipped, _ := body["skipped"].([]core.Data)
			if body["status"] != "discarded" || len(skipped) != 2 || skipped[0]["reason"] != "changed_since" ||
				skipped[1]["reason"] != "changed_since" || f.Image.Records[created.Key].Version != 1 {
				t.Fatal("adopted the conflicting writer's row", body["skipped"])
			}
		})
	}
}
