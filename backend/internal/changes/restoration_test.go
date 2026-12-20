package changes_test

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// The selected ledger row has not changed, but a new transfer can cause
// settlement after the user was first prompted to review a restore.
func TestHeldRestoreRechecksSettlementAndKeepsUnrelatedOperations(t *testing.T) {
	f, req := aiFixture()
	fixtureVersions(f)
	req.Actor.Connection.HoldChanges = true
	rate := f.Seed("rate", "", core.Data{"rate": "2"})
	saved := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "雾川"}})
	f.Engine.Register("editRate", changes.Policy{}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		_, err := ed.Update(rate, &rate.Version, core.Data{"rate": "3"})
		return changes.Result{}, err
	})
	success(t, f, f.Request(), changes.Command{Name: "editRate"})
	f.Engine.Register("restoreDifference", changes.Policy{NoAppend: true, Snapshots: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		_, err := ed.RestoreRecord(core.Object(saved.Body).String("id"), rate.Key, "rate")
		return changes.Result{}, err
	})
	g := heldResult(t, success(t, f, req, changes.Command{Name: "restoreDifference"}))
	original := f.Image.Groups[g].Pending[0].ID
	cmd := addItems(1)[0]
	if heldResult(t, success(t, f, req, cmd)) != g {
		t.Fatal("new proposal not linked")
	}
	fail := true
	f.Engine.CheckSettlement(func(v *changes.View) (bool, error) {
		if _, ok := v.Get("item", cmd.Target); ok {
			t.Fatal("checked the proposed state instead of the committed state")
		}
		if fail {
			return false, fs.ErrInvalid
		}
		return true, nil
	})
	confirm := changes.Command{Name: "confirmChangeSet", Target: g}
	_, err := f.Engine.Execute(t.Context(), f.Request(), confirm)
	if !errors.Is(err, fs.ErrInvalid) || f.Image.Groups[g].Status != "held" || f.Image.Records[rate.Key].Version != 2 {
		t.Fatal("settlement failure must roll back the whole decision")
	}
	fail = false
	answer := success(t, f, f.Request(), confirm)
	skipped, ok := core.Object(answer.Body)["skipped"].([]core.Data)
	if !ok || len(skipped) != 1 || skipped[0].String("op_id") != original || skipped[0].String("reason") != "settled" {
		t.Fatal("missing settlement skip reason")
	}
	if f.Image.Records[rate.Key].Data.String("rate") != "3" || len(f.Image.Groups[g].Ops) != 1 || f.Image.Groups[g].Ops[0].After.ID != cmd.Target {
		t.Fatal("wrong proposal applied")
	}
}

func TestSparseDayRestoresOnlyTheEditableField(t *testing.T) {
	f, _ := aiFixture()
	fixtureVersions(f)
	saved := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "雾川"}})
	row := f.Seed("day", "2026-12-01", core.Data{"city": "雾川", "title": "星原", "photo_id": nil})
	f.Engine.Register("restoreDifference", changes.Policy{NoAppend: true, Snapshots: true}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		_, err := ed.RestoreRecord(core.Object(saved.Body).String("id"), row.Key, c.Target)
		return changes.Result{}, err
	})
	c := changes.Command{Name: "restoreDifference", Target: "version"}
	_, err := f.Engine.Execute(t.Context(), f.Request(), c)
	if expect(t, err, core.InvalidRequest, "").Fields[0] != "field" {
		t.Fatal("invalid sparse field")
	}
	c.Target = "city"
	response := success(t, f, f.Request(), c)
	current := f.Image.Records[row.Key]
	if current.Data["city"] != nil || current.Data["title"] != "星原" || current.Version != 2 || response.GroupID == "" {
		t.Fatal("unrelated fields changed")
	}
	undo(t, f, response.GroupID)
	if f.Image.Records[row.Key].Data.String("city") != "雾川" {
		t.Fatal("field restore not reversible")
	}
}
