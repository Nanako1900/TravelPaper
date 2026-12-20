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
