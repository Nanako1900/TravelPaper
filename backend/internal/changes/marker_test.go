package changes_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestNamedSaveCanBeHiddenAndRestoredWithoutReplacingItsContents(t *testing.T) {
	f, req := aiFixture()
	fixtureVersions(f)
	row, move := moving(f)
	manual := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "示例之旅"}})
	saved := core.Object(manual.Body).String("id")
	first := success(t, f, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: saved})
	next := success(t, f, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: saved, Input: core.Data{"name": "星原"}})
	current := core.Object(next.Body).String("id")
	success(t, f, f.Request(), move)
	check := func(hidden bool, id string) {
		t.Helper()
		err := f.Engine.ReadSnapshots(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			_, err := v.Snapshot(saved)
			if hidden {
				_ = expect(t, err, core.NotFound, "")
			} else if err != nil {
				t.Fatal(err)
			}
			for _, s := range v.Snapshots() {
				if hidden && s.ID == saved {
					t.Fatal("hidden version listed")
				}
			}
			final, ok := v.Final()
			if !ok || final.ID != id || final.View.Revision(row.Key) != 1 {
				t.Fatal("wrong baseline or stored content")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	inverse := undo(t, f, manual.GroupID)
	if inverse.GroupID == "" || f.Delta.Ops[0].Action != "delete" || len(f.Delta.RemoveSnapshots) != 0 || f.Image.Snapshots[saved].Records[row.Key].Version != 1 {
		t.Fatal("replaced immutable data")
	}
	check(true, current)
	undo(t, f, inverse.GroupID)
	check(false, current)
	_, err := f.Engine.Execute(t.Context(), req, changes.Command{Name: "revertChangeSet", Target: next.GroupID})
	_ = expect(t, err, core.HumanOnly, "")
	check(false, current)
	former := undo(t, f, next.GroupID)
	check(false, core.Object(first.Body).String("id"))
	undo(t, f, former.GroupID)
	check(false, current)
}

func TestHeldSnapshotUndoAffectsVisibilityOnlyOnApproval(t *testing.T) {
	f, req := aiFixture()
	fixtureVersions(f)
	result := success(t, f, req, changes.Command{Name: "createSnapshot", Input: core.Data{"name": "星原"}})
	saved := core.Object(result.Body).String("id")
	req.Actor.Connection.HoldChanges = true
	hide := changes.Command{Name: "undoChange", Target: result.GroupID}
	for _, decision := range []string{"discardChangeSet", "confirmChangeSet"} {
		id := heldResult(t, success(t, f, req, hide))
		if f.Image.Snapshots[saved].Hidden || f.Image.Groups[result.GroupID].Status != "applied" {
			t.Fatal("hidden before confirmation")
		}
		success(t, f, f.Request(), changes.Command{Name: decision, Target: id})
		if f.Image.Snapshots[saved].Hidden != (decision == "confirmChangeSet") {
			t.Fatal("incorrect visibility after decision")
		}
		if decision == "confirmChangeSet" && (f.Image.Groups[result.GroupID].Status != "reverted" || f.Image.Groups[id].Status != "applied") {
			t.Fatal("marker reversal association lost")
		}
	}
}
