package changes_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestLatestVisibleExpenseEditBeforeImageOnly(t *testing.T) {
	f := testkit.New()
	f.Engine.Register("edit", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		if ed.Reverting() {
			t.Fatal("command mistaken for inverse")
		}
		old, err := ed.Check("expense", c.Target, c.Version)
		if err != nil {
			return changes.Result{}, err
		}
		_, err = ed.Update(old, c.Version, c.Input)
		return changes.Result{Status: 204}, err
	})
	f.Engine.Guard("expense", func(v *changes.View, _ *core.Record, _ core.Record) error {
		if !v.Reverting() {
			t.Fatal("missing inverse context")
		}
		return nil
	})
	r := f.Seed("expense", "", core.Data{"description": "雾川"})
	private := f.Seed("expense", "", core.Data{"description": "小禾"})
	private.PrivateTo = f.Actor.UserID
	f.Image.Records[private.Key] = private
	edit := func(row core.Record, version int64, title string) changes.Result {
		return success(t, f, f.Request(), changes.Command{Name: "edit", Target: row.ID, Version: &version, Input: core.Data{"description": title}})
	}
	edit(private, 1, "阿树")
	edit(r, 1, "星原")
	latest := edit(r, 2, "示例之旅")
	check := func(title string) {
		t.Helper()
		if err := f.Engine.ReadHistory(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			prev := v.PreviousExpenses()
			if title == "" {
				if len(prev) != 0 {
					t.Fatal(prev)
				}
				return nil
			}
			if len(prev) != 1 || prev[r.ID].String("description") != title {
				t.Fatalf("want previous %s, got %v", title, prev)
			}
			prev[r.ID]["description"] = nil
			if v.PreviousExpenses()[r.ID].String("description") != title {
				t.Fatal("mutable previous record")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	check("星原")
	undo(t, f, latest.GroupID)
	check("示例之旅")
	current := f.Image.Records[r.Key]
	current.DeletedAt = &current.UpdatedAt
	f.Image.Records[r.Key] = current
	check("")
}
