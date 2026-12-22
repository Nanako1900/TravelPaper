package changes_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestRateAfterUndoAdvancesSameVersionLineAndChecksGuard(t *testing.T) {
	f := testkit.New()
	f.Engine.Register("rate", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		r, err := ed.CreateRate(c.Target, c.Input)
		return changes.Result{Body: r.Public()}, err
	})
	key := core.NewID()
	other := f.Seed("rate", key, core.Data{"currency": "JPY", "rate": "1"})
	other.BookID = core.NewID()
	f.Image.Records[other.Key] = other
	f.Seed("rate", "", core.Data{"currency": "USD", "rate": "1"})
	f.Seed("expense", "", core.Data{"currency": "JPY"})
	c := changes.Command{Name: "rate", Target: "JPY", Input: core.Data{"currency": "JPY", "rate": "0.0485"}}
	first := success(t, f, f.Request(), c)
	id := core.Object(first.Body).String("id")
	if !core.ValidID(id) || id == key || value(t, core.Object(first.Body)["version"]) != 1 {
		t.Fatal(first)
	}
	_, err := f.Engine.Execute(t.Context(), f.Request(), c)
	_ = expect(t, err, core.RuleViolation, "already_exists")
	undo(t, f, first.GroupID)
	allow := false
	f.Engine.Guard("rate", func(_ *changes.View, before *core.Record, after core.Record) error {
		if before == nil || before.DeletedAt == nil || before.Data.String("rate") != "0.0485" || after.DeletedAt != nil || after.Data.String("rate") != "0.05" {
			t.Fatal(before, after)
		}
		if !allow {
			return &core.Error{Code: core.Forbidden}
		}
		return nil
	})
	c.Input["rate"] = "0.05"
	_, err = f.Engine.Execute(t.Context(), f.Request(), c)
	_ = expect(t, err, core.Forbidden, "")
	allow = true
	saved := core.Object(success(t, f, f.Request(), c).Body)
	if saved.String("id") != id || saved.String("rate") != "0.05" || value(t, saved["version"]) != 3 || f.Delta.Ops[0].Action != "create" {
		t.Fatal(saved)
	}
	c.Target = "CNY"
	_, err = f.Engine.Execute(t.Context(), f.Request(), c)
	_ = expect(t, err, core.InvalidRequest, "")
}

func TestTransferMarkUsesOriginalAccountAndInitialStatus(t *testing.T) {
	f := testkit.New()
	f.Engine.Register("mark", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		r, err := ed.Create("transfer", "", c.Input, "")
		return changes.Result{Body: r.Public()}, err
	})
	check := func(id string, owner, oneStep bool) {
		t.Helper()
		err := f.Engine.ReadHistory(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			if byCaller, immediate := v.TransferMark(id); byCaller != owner || immediate != oneStep {
				t.Errorf("marker=%v one step=%v, want %v and %v", byCaller, immediate, owner, oneStep)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, status := range []string{"sent", "confirmed"} {
		result := success(t, f, f.Request(), changes.Command{Name: "mark", Input: core.Data{"status": status}})
		group := f.Image.Groups[result.GroupID]
		row := core.Clone(group.Ops[0].After)
		row.Version = 4
		row.Data["status"] = "confirmed"
		row.By = core.NewID()
		f.Image.Records[row.Key] = row
		check(row.ID, true, status == "confirmed")
		group.Via = core.MCP
		check(row.ID, status == "sent", status == "confirmed")
		group.Via = core.Web
		group.UserID = core.NewID()
		check(row.ID, false, status == "confirmed")
		group.BookID = core.NewID()
		check(row.ID, false, false)
		group.BookID, group.UserID = f.BookID, f.Actor.UserID
		group.Ops[0].Before = &row
		check(row.ID, false, false)
		group.Ops[0].Before = nil
		group.Ops[0].After.Version = 2
		check(row.ID, false, false)
	}
	check(f.Seed("transfer", "", core.Data{"status": "confirmed"}).ID, false, false)
}

func TestRecordedReceiptRequiresOriginalRecipientAndUnchangedTerms(t *testing.T) {
	f := testkit.New()
	f.Engine.Register("receive", changes.Policy{HumanOnly: true}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		r, err := ed.Create("transfer", "", c.Input, "")
		return changes.Result{Body: r.Public()}, err
	})
	payer := f.Seed("member", "", core.Data{"name": "阿树", "status": "active"})
	input := core.Data{"from_member_id": payer.ID, "to_member_id": f.Actor.MemberID, "status": "confirmed",
		"amount": core.Data{"amount": 100, "currency": "CNY"}}
	result := success(t, f, f.Request(), changes.Command{Name: "receive", Input: input})
	g := f.Image.Groups[result.GroupID]
	original := g.Ops[0].After
	check := func(want bool) {
		t.Helper()
		err := f.Engine.ReadHistory(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			if v.RecordedReceipt(original.ID) != want {
				t.Errorf("proof of a direct receipt = %v, want %v", !want, want)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check(true)
	g.Via = core.MCP
	check(false)
	g.Via, g.MemberID = core.Web, payer.ID
	check(false)
	g.MemberID, g.Ops[0].After.By = f.Actor.MemberID, payer.ID
	check(false)
	g.Ops[0].After = original
	row := core.Clone(original)
	row.By = payer.ID
	f.Image.Records[row.Key] = row
	check(true)
	row.Data["amount"] = core.Data{"amount": 99, "currency": "CNY"}
	check(false)
	f.Image.Records[row.Key] = original
	g.Ops[0].After.Data["to_member_id"] = payer.ID
	check(false)
}
