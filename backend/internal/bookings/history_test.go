package bookings

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func removeBooking(t *testing.T, f *testkit.Fixture, r core.Record) (string, changes.Command) {
	t.Helper()
	result := run(t, f, f.Request(), editCommand("deleteBooking", r, nil), 204)
	if result.Body != nil || !core.ValidID(result.GroupID) || len(f.Delta.Ops) != 1 || f.Delta.Ops[0].Action != "delete" ||
		len(f.Delta.AddTrash) != 1 || f.Image.Records[r.Key].DeletedAt == nil {
		t.Fatal("booking was not soft-deleted in a single operation")
	}
	trash := f.Delta.AddTrash[0]
	if trash.Key != r.Key || trash.Version != r.Version+1 || trash.ID == r.ID {
		t.Fatal("trash does not identify this deletion")
	}
	return result.GroupID, changes.Command{Name: "restoreTrashEntry", Target: trash.ID}
}

func TestIndependentBookingTrashRecoveryRetainsDetailsAndHidesMetadata(t *testing.T) {
	f := fixture()
	in := fullInput(f)
	in["item_id"] = nil
	r := save(t, f, in)
	_, restore := removeBooking(t, f, r)
	if len(list(t, f)) != 0 {
		t.Fatal("tombstone visible in list")
	}
	for _, cmd := range bookingEdits(r) {
		reject(t, f, f.Request(), cmd, core.NotFound, "")
	}
	got := run(t, f, f.Request(), restore, 200)
	want := r
	want.Version, want.UpdatedAt = 3, f.Last.Now
	if !reflect.DeepEqual(got.Body, want.Public()) || !reflect.DeepEqual(list(t, f), []core.Data{want.Public()}) ||
		len(f.Image.Trash) != 0 || f.Image.Records[r.Key].Data["_restored_from"] != restore.Target {
		t.Fatalf("recovered booking = %#v", got.Body)
	}
	reject(t, f, f.Request(), restore, core.RuleViolation, "already_exists")
}

func TestOneLiveLinkAcrossCreatePatchUndoAndRecovery(t *testing.T) {
	f := fixture()
	in := fullInput(f)
	linked := save(t, f, in)
	standalone := save(t, f, core.Data{"title": "示例之旅"})
	patch := editCommand("patchBooking", standalone, core.Data{"item_id": in["item_id"]})
	reject(t, f, f.Request(), changes.Command{Name: "createBooking", Input: in}, core.RuleViolation, "already_exists")
	reject(t, f, f.Request(), patch, core.RuleViolation, "already_exists")
	deleted, restore := removeBooking(t, f, linked)
	reassigned := run(t, f, f.Request(), patch, 200)
	reject(t, f, f.Request(), restore, core.RuleViolation, "already_exists")
	undo := run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: deleted}, 200)
	results, ok := core.Object(undo.Body)["results"].([]core.Data)
	if !ok || len(results) != 1 || results[0]["outcome"] != "skipped" || results[0]["reason"] != "changed_since" ||
		undo.GroupID != "" || len(f.Image.Trash) != 1 || !reflect.DeepEqual(list(t, f), []core.Data{core.Object(reassigned.Body)}) {
		t.Fatal("an older booking displaced the new link")
	}
	run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: reassigned.GroupID}, 200)
	got := run(t, f, f.Request(), restore, 200)
	if d := core.Object(got.Body); d["item_id"] != in["item_id"] || d["id"] != linked.ID || len(list(t, f)) != 2 {
		t.Fatal("could not restore released link")
	}
}

func TestRecoveryRechecksDeletedItemAndInactiveMember(t *testing.T) {
	for field, kind := range map[string]string{"item_id": "item", "assignee_member_id": "member"} {
		t.Run(field, func(t *testing.T) {
			f := fixture()
			r := save(t, f, fullInput(f))
			_, restore := removeBooking(t, f, r)
			key := core.Key{Kind: kind, ID: r.Data.String(field)}
			old := f.Image.Records[key]
			now := core.Clone(old)
			if kind == "member" {
				now.Data["status"] = "removed"
			} else {
				now.DeletedAt = &now.UpdatedAt
			}
			f.Image.Records[key] = now
			reject(t, f, f.Request(), restore, core.NotFound, "")
			f.Image.Records[key] = old
			run(t, f, f.Request(), restore, 200)
		})
	}
}

func TestUndoCreateStillDeletesAfterAssigneeLeavesButRedoRechecks(t *testing.T) {
	f := fixture()
	r := save(t, f, fullInput(f))
	created := f.Delta.Ops[0].GroupID
	member := f.Image.Records[core.Key{Kind: "member", ID: r.Data.String("assignee_member_id")}]
	member.Data["status"] = "left"
	deleted := run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: created}, 200)
	if deleted.GroupID == "" || len(f.Image.Trash) != 1 || len(list(t, f)) != 0 {
		t.Fatal("a former assignee prevented removal")
	}
	redo := run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: deleted.GroupID}, 200)
	if redo.GroupID != "" || len(f.Image.Trash) != 1 || len(list(t, f)) != 0 {
		t.Fatal("redo assigned the booking to a former member")
	}
}

func TestUndoAndRedoPreservePaymentAssignmentAndLink(t *testing.T) {
	f := fixture()
	other := companion(f)
	r := save(t, f, fullInput(f))
	patch := core.Data{"assignee_member_id": other.Actor.MemberID, "status": "todo", "paid": core.Data{"amount": 0}}
	updated := run(t, f, f.Request(), editCommand("patchBooking", r, patch), 200)
	after := f.Image.Records[r.Key]
	if after.Data["assignee_member_id"] != other.Actor.MemberID {
		t.Fatal("patch failed to reassign the booking")
	}
	undo := run(t, f, other, changes.Command{Name: "revertChangeSet", Target: updated.GroupID}, 200)
	if back := f.Image.Records[r.Key]; !reflect.DeepEqual(back.Data, r.Data) || back.Version != 3 || back.By != other.Actor.MemberID {
		t.Fatal("reverting did not restore the full original document")
	}
	run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: undo.GroupID}, 200)
	if redo := f.Image.Records[r.Key]; !reflect.DeepEqual(redo.Data, after.Data) || redo.Version != 4 || redo.By != f.Actor.MemberID {
		t.Fatal("redo did not restore the edited booking")
	}
}

func TestHeldBookingRevalidatesPaymentReferencesAndServerFields(t *testing.T) {
	f := fixture()
	r := save(t, f, fullInput(f))
	for field, value := range (core.Data{
		"expense_id": core.NewID(), "other": "星原", "paid": core.Data{"amount": -1, "currency": "JPY"},
		"item_id": core.NewID(), "assignee_member_id": core.NewID(),
	}) {
		t.Run(field, func(t *testing.T) {
			id := f.Propose(r, field, value)
			got := run(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: id}, 200)
			body := core.Object(got.Body)
			skipped, ok := body["skipped"].([]core.Data)
			if body["status"] != "discarded" || !ok || len(skipped) != 1 || skipped[0]["reason"] != "changed_since" ||
				!reflect.DeepEqual(f.Image.Records[r.Key], r) {
				t.Fatalf("held %s was not rejected", field)
			}
		})
	}
	id := f.Propose(r, "note", "雾川")
	run(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: id}, 200)
	if next := f.Image.Records[r.Key]; next.Version != 2 || next.Data["note"] != "雾川" {
		t.Fatal("valid held update was lost")
	}
}

func TestHeldBookingDeletePreservesRestoredData(t *testing.T) {
	f := fixture()
	r := save(t, f, fullInput(f))
	_, restore := removeBooking(t, f, r)
	deleteFields := f.Delta.Ops[0].Fields
	run(t, f, f.Request(), restore, 200)
	r = f.Image.Records[r.Key]
	proposeDelete := func(title string) changes.Command {
		id := f.Propose(r, "title", title)
		op := &f.Image.Groups[id].Pending[0]
		op.Action, op.Fields = "delete", deleteFields
		return changes.Command{Name: "confirmChangeSet", Target: id}
	}

	bad := proposeDelete("星原")
	opID := f.Image.Groups[bad.Target].Pending[0].ID
	body := core.Object(run(t, f, f.Request(), bad, 200).Body)
	want := []core.Data{{"op_id": opID, "outcome": "skipped", "reason": "changed_since"}}
	if body["status"] != "discarded" || !reflect.DeepEqual(body["skipped"], want) ||
		len(f.Delta.Ops) != 0 || len(f.Image.Trash) != 0 || !reflect.DeepEqual(f.Image.Records[r.Key], r) {
		t.Fatalf("delete changed booking title: status=%v, skipped=%v, trash=%d", body["status"], body["skipped"], len(f.Image.Trash))
	}

	good := proposeDelete(r.Data.String("title"))
	body = core.Object(run(t, f, f.Request(), good, 200).Body)
	if body["status"] != "applied" || len(f.Delta.AddTrash) != 1 || !reflect.DeepEqual(f.Image.Records[r.Key].Data, r.Data) {
		t.Fatal("valid held delete failed to preserve booking data")
	}
	fresh := f.Delta.AddTrash[0].ID
	got := run(t, f, f.Request(), changes.Command{Name: "restoreTrashEntry", Target: fresh}, 200)
	next := f.Image.Records[r.Key]
	if fresh == restore.Target || next.Data["_restored_from"] != fresh || next.Version != r.Version+2 ||
		next.Data["title"] != r.Data["title"] || !reflect.DeepEqual(got.Body, next.Public()) {
		t.Fatal("restoring a second time lost the original title or exposed recovery metadata")
	}
}

func TestFailedMarkBookedDoesNotCommitOrReserveIdempotencyKey(t *testing.T) {
	f := fixture()
	r := save(t, f, core.Data{"title": "雾川"})
	req := f.Request()
	req.IdempotencyKey = core.NewID()
	cmd := editCommand("markBookingBooked", r, core.Data{"confirmation_no": "示例之旅"})
	before := f.Image
	f.Failure = fs.ErrPermission
	if _, err := f.Engine.Execute(t.Context(), req, cmd); !errors.Is(err, fs.ErrPermission) || f.Image != before {
		t.Fatalf("failed mark-booked did not roll back: %v", err)
	}
	f.Failure = nil
	saved := run(t, f, req, cmd, 200)
	replay := run(t, f, req, cmd, 200)
	if !core.ValidID(saved.GroupID) || replay.GroupID != saved.GroupID || !reflect.DeepEqual(core.Object(replay.Body), saved.Body) ||
		f.Image.Records[r.Key].Version != 2 || len(f.Image.Groups) != 2 {
		t.Fatal("mark-booked retry committed more than once or lost its response")
	}
}
