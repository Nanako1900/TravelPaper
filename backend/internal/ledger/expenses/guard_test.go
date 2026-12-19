package expenses

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestReferencesRequireLiveSharedTargetsInThisBook(t *testing.T) {
	for _, scenario := range []string{"foreign", "private", "deleted"} {
		t.Run(scenario, func(t *testing.T) {
			f := example()
			targets := map[string]string{}
			for _, kind := range []string{"member", "item", "booking"} {
				row := f.Seed(kind, "", core.Data{"status": "active", "order": 4})
				switch scenario {
				case "foreign":
					row.BookID = core.NewID()
				case "private":
					row.PrivateTo = f.Actor.UserID
				case "deleted":
					row.DeletedAt = &row.UpdatedAt
				}
				targets[kind] = row.ID
				f.Image.Records[row.Key] = row
			}
			member := targets["member"]
			base := core.Data{"split": split("subset", person(f.Actor.MemberID))}
			id := idOf(f.run(t, f.Actor, add(base)))
			for _, change := range []core.Data{
				{"item_id": targets["item"]}, {"booking_id": targets["booking"]},
				{"payers": []any{paid(member, 4620)}}, {"split": split("subset", person(member))}, {"tax_refund": refund(member)},
			} {
				f.reject(t, f.Actor, add(fields.Merge(base, change)), &core.Error{Code: core.NotFound})
				f.reject(t, f.Actor, patch(id, 1, change), &core.Error{Code: core.NotFound})
			}
		})
	}
}

func TestHistoricalMembersStayOnExistingExpensesButCannotBeAssigned(t *testing.T) {
	f := example()
	in := core.Data{
		"payers": []any{paid(f.guest, 4620)}, "split": split("subset", person(f.guest)), "tax_refund": refund(f.guest),
	}
	id := idOf(f.run(t, f.Actor, add(in)))
	f.Image.Records[core.Key{Kind: "member", ID: f.guest}].Data["status"] = "left"
	updated := f.run(t, f.Actor, patch(id, 1, core.Data{"description": "星原"}))
	same(t, core.Object(updated.Body)["payers"], in["payers"])
	same(t, core.Object(updated.Body)["split"], in["split"])
	same(t, core.Object(core.Object(updated.Body)["tax_refund"])["passport_member_id"], f.guest)
	for key, value := range in {
		f.reject(t, f.Actor, add(core.Data{key: value}), &core.Error{Code: core.NotFound})
	}
}

func TestBookingUniquenessRecheckedOnRestoreAndUndo(t *testing.T) {
	f := example()
	booking := f.Seed("booking", "", core.Data{"title": "雾川", "status": "booked"})
	linked := add(core.Data{"booking_id": booking.ID})
	first := f.run(t, f.Actor, linked)
	if len(f.Delta.Ops) != 2 || f.Delta.Ops[1].After.Key != booking.Key || f.Image.Records[booking.Key].Version != 2 {
		t.Fatalf("reverse link not journaled in this group: %+v", f.Delta.Ops)
	}
	field := f.Delta.Ops[1].Fields[0]
	if field["name"] != "expense_id" || field["before"] != nil || field["after"] != idOf(first) {
		t.Fatalf("wrong projected booking change: %+v", field)
	}
	f.reject(t, f.Actor, linked, core.Rule("already_exists"))
	id := idOf(first)
	f.run(t, f.Actor, patch(id, 1, core.Data{"description": "星原"}))
	same(t, f.Image.Records[booking.Key].Version, 2)
	deleted := f.run(t, f.peer, remove(id, 2))
	trash := f.Delta.AddTrash[0].ID
	same(t, f.Image.Records[booking.Key].Version, 3)
	next := f.run(t, f.Actor, linked)
	f.reject(t, f.Actor, changes.Command{Name: "restoreTrashEntry", Target: trash}, core.Rule("already_exists"))
	revert := f.run(t, f.peer, changes.Command{Name: "revertChangeSet", Target: deleted.GroupID})
	skipped := []core.Data{}
	for _, op := range f.Image.Groups[deleted.GroupID].Ops {
		skipped = append(skipped, core.Data{"op_id": op.ID, "outcome": "skipped", "reason": "changed_since"})
	}
	same(t, revert.Body, core.Data{"change_set": nil, "results": skipped})
	if f.row(id).DeletedAt == nil || revert.GroupID != "" {
		t.Fatal("undo overwrote a later booking claim")
	}
	f.run(t, f.Actor, patch(idOf(next), 1, core.Data{"booking_id": nil}))
	restored := f.run(t, f.Actor, changes.Command{Name: "restoreTrashEntry", Target: trash})
	same(t, core.Object(restored.Body)["booking_id"], booking.ID)
	same(t, f.Image.Records[booking.Key].Version, 6)
}

func TestDeletedTargetsPermitExistingLinkOnRecoveryButNotReassignment(t *testing.T) {
	for _, kind := range []string{"item", "booking"} {
		f := example()
		r := f.Seed(kind, "", core.Data{"title": "雾川"})
		field := kind + "_id"
		id := idOf(f.run(t, f.Actor, add(core.Data{field: r.ID})))
		r = f.Image.Records[r.Key]
		r.DeletedAt = &r.UpdatedAt
		f.Image.Records[r.Key] = r
		edited := f.run(t, f.Actor, patch(id, 1, core.Data{"category": "transport"}))
		same(t, core.Object(edited.Body)[field], r.ID)
		f.run(t, f.Actor, remove(id, 2))
		cmd := changes.Command{Name: "restoreTrashEntry", Target: f.Delta.AddTrash[0].ID}
		restored := f.run(t, f.Actor, cmd)
		same(t, core.Object(restored.Body)[field], r.ID)
		if f.Image.Records[r.Key].DeletedAt == nil {
			t.Fatal("expense recovery restored the target")
		}
		detached := f.run(t, f.Actor, patch(id, 4, core.Data{field: nil}))
		same(t, core.Object(detached.Body)[field], nil)
		f.reject(t, f.Actor, patch(id, 5, core.Data{field: r.ID}), &core.Error{Code: core.NotFound})
	}
}

func (f *trip) decide(t *testing.T, group string, apply bool) {
	t.Helper()
	op := f.Image.Groups[group].Pending[0]
	before := f.Image.Records
	res := f.run(t, f.Actor, changes.Command{Name: "confirmChangeSet", Target: group})
	body := core.Object(res.Body)
	if res.GroupID != group {
		t.Fatal("confirmed the wrong proposal")
	}
	if apply {
		if body["status"] != "applied" || body["skipped"] != nil || len(f.Delta.Ops) != 1 || f.Delta.Ops[0].ID != op.ID {
			t.Fatalf("proposal not applied exactly once: %+v", body)
		}
		same(t, f.row(op.After.ID).Data, op.After.Data)
		return
	}
	if body["status"] != "discarded" || !reflect.DeepEqual(before, f.Image.Records) {
		t.Fatalf("invalid proposal was accepted: %+v", body)
	}
	same(t, body["skipped"], []core.Data{{"op_id": op.ID, "outcome": "skipped", "reason": "changed_since"}})
}

func TestHeldRechecksCompleteDocumentsVisibilityAndTransitions(t *testing.T) {
	f := example()
	tr := fields.Merge(refund(f.Actor.MemberID), received("customs_confirmed"))
	id := idOf(f.run(t, f.Actor, add(core.Data{"tax_refund": tr})))
	row := f.row(id)
	tax := core.Object(row.Data["tax_refund"])
	for _, trial := range []struct {
		key   string
		value any
	}{
		{"item_id", core.NewID()},
		{"effective", yen(1)},
		{"description", ""},
		{"payers", []any{paid(f.Actor.MemberID, 1)}},
		{"split", split("personal", person(f.Actor.MemberID))},
		{"split", split("equal")},
		{"tax_refund", fields.Merge(tax, core.Data{"status": "pending_customs"})},
		{"tax_refund", fields.Merge(tax, core.Data{"hints": []any{}})},
		{"_restored_from", core.NewID()},
	} {
		f.decide(t, f.Propose(row, trial.key, trial.value), false)
	}
	for _, change := range []func(*core.Record){
		func(r *core.Record) { delete(r.Data, "charged") },
		func(r *core.Record) { delete(r.Data, "charged"); r.Data["extra"] = "雾川" },
		func(r *core.Record) { delete(core.Object(r.Data["tax_refund"]), "refund_method") },
		func(r *core.Record) { r.PrivateTo = f.Actor.UserID },
	} {
		group := f.Propose(row, "description", "星原")
		change(&f.Image.Groups[group].Pending[0].After)
		f.decide(t, group, false)
	}
	group := f.Propose(row, "description", "星原")
	f.Image.Groups[group].Pending[0].Action = "delete"
	f.decide(t, group, false)
	f.decide(t, f.Propose(row, "tax_refund", fields.Merge(tax, received("refunded"))), true)
	same(t, f.row(id).Version, 2)
}

func TestHeldPrivateDoesNotTransferOwnershipOrChangeScope(t *testing.T) {
	f := example()
	id := idOf(f.run(t, f.Actor, f.private()))
	r := f.row(id)
	f.decide(t, f.Propose(r, "payers", []any{paid(f.peer.MemberID, 4620)}), false)
	group := f.Propose(r, "split", split("equal", person(f.Actor.MemberID)))
	f.Image.Groups[group].Pending[0].After.PrivateTo = ""
	f.decide(t, group, false)
	f.decide(t, f.Propose(r, "description", "雾川"), true)
	same(t, f.row(id).PrivateTo, f.Actor.UserID)
}

func TestUndoCreateAndUndoDeletionPreserveAccountOwnership(t *testing.T) {
	f := example()
	created := f.run(t, f.Actor, f.private())
	id := idOf(created)
	deleted := f.run(t, f.Actor, changes.Command{Name: "revertChangeSet", Target: created.GroupID})
	if f.row(id).DeletedAt == nil || f.row(id).Version != 2 || len(f.Image.Trash) != 1 || !core.ValidID(deleted.GroupID) {
		t.Fatal("reverting creation did not record one soft deletion")
	}
	restored := f.run(t, f.Actor, changes.Command{Name: "revertChangeSet", Target: deleted.GroupID})
	if !core.ValidID(restored.GroupID) || len(f.Image.Trash) != 0 || f.row(id).PrivateTo != f.Actor.UserID {
		t.Fatal("inverse deletion failed to restore the original private record")
	}
	want := core.Object(created.Body)
	want["version"], want["updated_at"] = 3, f.row(id).UpdatedAt
	same(t, f.get(t, f.Actor, id), want)
}

func TestHeldNewPersonalExpenseStillChecksAccountAndPayer(t *testing.T) {
	f := example()
	template := f.row(idOf(f.run(t, f.Actor, f.private())))
	propose := func() string {
		newRow := core.Clone(template)
		newRow.ID = core.NewID()
		group := f.Propose(newRow, "description", "雾川")
		op := &f.Image.Groups[group].Pending[0]
		op.Before, op.Action = nil, "create"
		return group
	}
	group := propose()
	f.Image.Groups[group].Pending[0].After.PrivateTo = ""
	f.decide(t, group, false)
	group = propose()
	f.Image.Groups[group].Pending[0].After.Data["payers"] = []any{paid(f.guest, 4620)}
	f.decide(t, group, false)
	group = propose()
	id := f.Image.Groups[group].Pending[0].After.ID
	f.decide(t, group, true)
	if row := f.row(id); row.PrivateTo != f.Actor.UserID || row.Version != 1 {
		t.Fatalf("invalid applied private row: %+v", row)
	}
}
