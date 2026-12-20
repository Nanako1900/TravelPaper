package legs

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (f *trip) remove(t *testing.T, leg core.Record) (string, string) {
	t.Helper()
	res := f.write(t, erase(leg), 204)
	if res.Body != nil || len(f.Delta.AddTrash) != 1 || f.Delta.AddTrash[0].Key != leg.Key ||
		f.Image.Records[leg.Key].DeletedAt == nil || f.Image.Records[leg.Key].Version != leg.Version+1 {
		t.Fatalf("expected one leg tombstone and no body, got %+v", res)
	}
	for _, item := range []core.Record{f.first, f.last} {
		if !reflect.DeepEqual(f.Image.Records[item.Key], item) {
			t.Fatalf("modified item %+v", item.Key)
		}
	}
	return res.GroupID, f.Delta.AddTrash[0].ID
}

func restore(id string) changes.Command {
	return changes.Command{Name: "restoreTrashEntry", Target: id}
}

func undo(id string) changes.Command {
	return changes.Command{Name: "revertChangeSet", Target: id}
}

func TestDeleteUndoRedoAndRestoreKeepTheSameLegAndFreshVersions(t *testing.T) {
	f := example()
	row := f.add(t, f.route())
	deleted, trash := f.remove(t, row)
	restored := f.write(t, undo(deleted), 200)
	if r := f.Image.Records[row.Key]; r.DeletedAt != nil || r.Version != 3 || len(f.Image.Trash) != 0 || r.Data.String("_restored_from") != trash {
		t.Fatalf("after undo %+v", r)
	}
	f.write(t, undo(restored.GroupID), 200)
	if r := f.Image.Records[row.Key]; r.DeletedAt == nil || r.Version != 4 || len(f.Delta.AddTrash) != 1 {
		t.Fatalf("after redo %+v", r)
	}
	fresh := f.Delta.AddTrash[0].ID
	f.reject(t, f.Request(), restore(trash), core.Error{Code: core.NotFound})
	result := core.Object(f.write(t, restore(fresh), 200).Body)
	if _, leaked := result["_restored_from"]; leaked || result["id"] != row.ID || result["maps_url"] == nil ||
		result["version"] != json.Number("5") || len(f.Image.Trash) != 0 {
		t.Fatalf("restore %+v", result)
	}
}

func TestRestoreAndUndoRejectDuplicateAndDisplacedLegs(t *testing.T) {
	for _, reason := range []string{"already_exists", "invalid_leg_endpoints", "date_outside_book"} {
		t.Run(reason, func(t *testing.T) {
			f := example()
			cmd := put(nil, f.first.ID)
			leg := f.add(t, cmd)
			group, trash := f.remove(t, leg)
			switch reason {
			case "already_exists":
				newLeg := f.add(t, cmd)
				if newLeg.ID == leg.ID {
					t.Fatal("reused old tombstone")
				}
			case "invalid_leg_endpoints":
				f.Seed("item", "", core.Data{"date": date, "sort": "0"})
			case "date_outside_book":
				f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["end_date"] = firstDate
			}
			f.reject(t, f.Request(), restore(trash), core.Error{Code: core.RuleViolation, Rule: reason})
			res, err := f.Engine.Execute(t.Context(), f.Request(), undo(group))
			outcomes := []core.Data{{"op_id": f.Image.Groups[group].Ops[0].ID, "outcome": "skipped", "reason": "changed_since"}}
			if err != nil || res.GroupID != "" || !reflect.DeepEqual(res.Body, core.Data{"results": outcomes, "change_set": nil}) ||
				f.Image.Records[leg.Key].DeletedAt == nil || len(f.Image.Trash) != 1 {
				t.Fatalf("undo %+v, err %v", res, err)
			}
		})
	}
}

func TestHeldWritesMustPreserveEndpointIdentityAndValidPublicFields(t *testing.T) {
	f := example()
	row := f.add(t, f.route())
	for _, tc := range []struct {
		field string
		value any
	}{
		{"minutes", -1}, {"maps_url", "javascript:0"}, {"unrelated", 1}, {"mode", "drive"},
		{"from_item_id", nil}, {"to_item_id", ""}, {"date", firstDate},
	} {
		id := f.Propose(row, tc.field, tc.value)
		// Turn a proposed route into a different but still adjacent pair.
		if tc.field == "from_item_id" {
			f.Image.Groups[id].Pending[0].After.Data["to_item_id"] = f.first.ID
		}
		res := f.write(t, changes.Command{Name: "confirmChangeSet", Target: id}, 200)
		if body := core.Object(res.Body); body["status"] != "discarded" || body["skipped"] == nil || !reflect.DeepEqual(f.Image.Records[row.Key], row) {
			t.Fatalf("%s applied: %+v", tc.field, res)
		}
	}
	id := f.Propose(row, "minutes", 30)
	f.write(t, changes.Command{Name: "confirmChangeSet", Target: id}, 200)
	if r := f.Image.Records[row.Key]; r.Version != 2 || r.Data["minutes"] != json.Number("30") {
		t.Fatalf("valid proposal rejected: %+v", r)
	}
}

func TestRevertAndRedoPatchRecoverAutomaticAndManualDirections(t *testing.T) {
	f := example()
	leg := f.add(t, f.route())
	res := f.write(t, change(leg, core.Data{"maps_url": override}), 200)
	reverted := f.write(t, undo(res.GroupID), 200)
	if r := f.Image.Records[leg.Key]; r.Version != 3 || r.Data["maps_url"] != nil {
		t.Fatalf("undo %+v", r)
	}
	f.write(t, undo(reverted.GroupID), 200)
	if r := f.Image.Records[leg.Key]; r.Version != 4 || r.Data["maps_url"] != override {
		t.Fatalf("redo %+v", r)
	}
}

func TestHeldLegCannotBecomePrivateOrRewriteItsTombstone(t *testing.T) {
	f := example()
	row := f.add(t, f.route())
	for _, corruption := range []string{"private", "delete", "missing field", "invalid restoration"} {
		id := f.Propose(row, "minutes", 15)
		op := &f.Image.Groups[id].Pending[0]
		switch corruption {
		case "private":
			op.After.PrivateTo = f.Actor.UserID
		case "delete":
			op.Action = "delete"
		case "missing field":
			delete(op.After.Data, "note")
		case "invalid restoration":
			op.After.Data["_restored_from"] = "星原"
		}
		res := f.write(t, changes.Command{Name: "confirmChangeSet", Target: id}, 200)
		if body := core.Object(res.Body); body["status"] != "discarded" || body["skipped"] == nil || !reflect.DeepEqual(f.Image.Records[row.Key], row) {
			t.Fatalf("%s applied: %+v", corruption, res)
		}
	}
}
