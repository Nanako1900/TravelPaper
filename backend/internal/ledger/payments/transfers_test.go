package payments

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func (f *trip) mark() changes.Command {
	return changes.Command{Name: "markTransferSent", Input: core.Data{
		"from_member_id": f.Actor.MemberID, "to_member_id": f.peer.MemberID, "amount": money("CNY", 22000),
	}}
}

func (f *trip) send(t *testing.T) core.Record {
	t.Helper()
	res := f.write(t, f.Actor, f.mark(), 201)
	return f.Image.Groups[res.GroupID].Ops[0].After
}

func action(name string, row core.Record) changes.Command {
	return changes.Command{Name: name, Target: row.ID, Version: &row.Version}
}

func TestPayerMarksAndRecipientConfirmsWithSeparateJournalEntries(t *testing.T) {
	f := example()
	cmd := f.mark()
	cmd.Input["amount"] = money("CNY", fields.MaxAmount)
	res := f.write(t, f.Actor, cmd, 201)
	id := core.Object(res.Body).String("id")
	now := f.Last.Now
	want := core.Clone(core.Data{
		"id": id, "book_id": f.BookID, "version": 1, "created_at": now, "updated_at": now,
		"updated_by_member_id": f.Actor.MemberID, "from_member_id": f.Actor.MemberID,
		"to_member_id": f.peer.MemberID, "amount": money("CNY", fields.MaxAmount), "status": "sent",
	})
	g := f.Image.Groups[res.GroupID]
	if !core.ValidID(id) || !reflect.DeepEqual(res.Body, want) || len(g.Ops) != 1 ||
		g.Ops[0].Action != "create" || g.Ops[0].Before != nil || g.Ops[0].After.ID != id {
		t.Fatalf("mark got %+v and %+v, want %+v", res.Body, g, want)
	}
	sent := g.Ops[0].After
	confirmed := f.write(t, f.peer, action("confirmTransfer", sent), 200)
	want["version"], want["status"] = 2, "confirmed"
	want["updated_at"], want["updated_by_member_id"] = f.Last.Now, f.peer.MemberID
	ops := f.Image.Groups[confirmed.GroupID].Ops
	if confirmed.GroupID == res.GroupID || !reflect.DeepEqual(confirmed.Body, core.Clone(want)) ||
		len(ops) != 1 || ops[0].Action != "update" || !reflect.DeepEqual(ops[0].Before, &sent) ||
		!reflect.DeepEqual(ops[0].Fields, []core.Data{{"name": "status", "before": "sent", "after": "confirmed"}}) {
		t.Fatalf("confirm got %+v and %+v, want %+v", confirmed, ops, want)
	}
}

func TestMarkRequiresThePayerUnlessUnclaimed(t *testing.T) {
	f := example()
	cmd := f.mark()
	for _, peer := range []core.Actor{f.peer, f.ai(f.peer)} {
		peer.MemberID = f.Actor.MemberID // A caller-supplied ID grants nothing.
		f.reject(t, peer, cmd, core.Error{Code: core.Forbidden})
	}
	f.write(t, f.ai(f.Actor), cmd, 201)
	cmd.Input["from_member_id"] = f.guest
	for _, actor := range []core.Actor{f.Actor, f.peer} {
		res := f.write(t, actor, cmd, 201)
		row := f.Image.Groups[res.GroupID].Ops[0].After
		if row.Data.String("status") != "sent" || row.Data.String("from_member_id") != f.guest || row.By != actor.MemberID {
			t.Fatalf("proxy did not preserve payer and actor %+v", row)
		}
		f.reject(t, actor, action("cancelTransfer", row), core.Error{Code: core.Forbidden})
		f.undo(t, actor, res.GroupID, false)
	}
}

func TestUnclaimedRecipientConfirmsImmediatelyAndCannotBeUndone(t *testing.T) {
	f := example()
	cmd := f.mark()
	cmd.Input["to_member_id"] = f.guest
	res := f.write(t, f.Actor, cmd, 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	if row.Version != 1 || row.Data.String("status") != "confirmed" || !reflect.DeepEqual(res.Body, row.Public()) {
		t.Fatalf("expected one-step confirmation %+v", res)
	}
	f.reject(t, f.Actor, action("cancelTransfer", row), core.Error{Code: core.RuleViolation, Rule: "already_confirmed"})
	f.undo(t, f.Actor, res.GroupID, false)
}

func TestOnlyHumanRecipientCanConfirmAndOnlyHumanPayerCanCancel(t *testing.T) {
	for _, name := range []string{"confirmTransfer", "cancelTransfer"} {
		t.Run(name, func(t *testing.T) {
			f := example()
			sent := f.send(t)
			cmd := action(name, sent)
			right, wrong := f.peer, f.Actor
			if name == "cancelTransfer" {
				right, wrong = wrong, right
			}
			f.reject(t, wrong, cmd, core.Error{Code: core.Forbidden})
			f.reject(t, f.ai(right), cmd, core.Error{Code: core.HumanOnly})
			bad := cmd
			bad.Input = core.Data{"status": "sent"}
			f.reject(t, right, bad, invalid("body"))
			bad = cmd
			bad.Target = core.NewID()
			f.reject(t, right, bad, core.Error{Code: core.NotFound})
			bad = cmd
			bad.Version = nil
			f.reject(t, right, bad, invalid("If-Match"))
			bad.Version = new(int64(2))
			f.reject(t, right, bad, core.Error{Code: core.VersionConflict, Current: sent.Public()})
			f.reject(t, wrong, bad, core.Error{Code: core.Forbidden})
		})
	}
}

func TestConfirmedTransferHasNoReturnToSent(t *testing.T) {
	f := example()
	sent := f.send(t)
	res := f.write(t, f.peer, action("confirmTransfer", sent), 200)
	current := f.Image.Records[sent.Key]
	for _, actor := range []core.Actor{f.Actor, f.peer, f.ai(f.peer)} {
		f.undo(t, actor, res.GroupID, false)
	}
	f.reject(t, f.peer, action("confirmTransfer", current), core.Error{Code: core.RuleViolation, Rule: "not_sent"})
	f.reject(t, f.Actor, action("cancelTransfer", current), core.Error{Code: core.RuleViolation, Rule: "already_confirmed"})
	f.reject(t, f.Actor, action("cancelTransfer", sent), core.Error{Code: core.VersionConflict, Current: current.Public()})
	f.decide(t, f.Propose(current, "status", "sent"), false)
}

func TestCancelRemovesOnlyPendingTransferWithoutTrash(t *testing.T) {
	f := example()
	sent := f.send(t)
	cancel := action("cancelTransfer", sent)
	res := f.write(t, f.Actor, cancel, 204)
	row := f.Image.Records[sent.Key]
	ops := f.Image.Groups[res.GroupID].Ops
	if res.Body != nil || len(f.Image.Trash) != 0 || row.DeletedAt == nil || row.Version != 2 ||
		len(ops) != 1 || ops[0].Action != "delete" || !reflect.DeepEqual(ops[0].Before, &sent) {
		t.Fatalf("expected deletion without a trash entry, got %+v and %+v", res, row)
	}
	f.reject(t, f.Actor, cancel, core.Error{Code: core.NotFound})
	f.reject(t, f.peer, action("confirmTransfer", sent), core.Error{Code: core.NotFound})
	f.undo(t, f.peer, res.GroupID, false)
	f.undo(t, f.ai(f.Actor), res.GroupID, false)
	f.undo(t, f.Actor, res.GroupID, true)
	restored := f.Image.Records[sent.Key]
	if restored.DeletedAt != nil || restored.Version != 3 || !reflect.DeepEqual(restored.Data, sent.Data) {
		t.Fatalf("expected original sent transfer at version 3, got %+v", restored)
	}
	f.reject(t, f.Actor, cancel, core.Error{Code: core.VersionConflict, Current: restored.Public()})
}

func TestUndoMarkEnforcesCancellationRightsAndRechecksRecipientOnRedo(t *testing.T) {
	f := example()
	res := f.write(t, f.Actor, f.mark(), 201)
	f.undo(t, f.peer, res.GroupID, false)
	f.undo(t, f.ai(f.Actor), res.GroupID, false)
	del := f.undo(t, f.Actor, res.GroupID, true)
	key := f.Image.Groups[res.GroupID].Ops[0].After.Key
	if f.Image.Records[key].DeletedAt == nil {
		t.Fatal("payer's undo left a live mark")
	}
	f.Image.Records[core.Key{Kind: "member", ID: f.peer.MemberID}].Data["_user_id"] = nil
	f.undo(t, f.Actor, del, false)
}

func TestTransferRejectsInvalidInputs(t *testing.T) {
	f := example()
	for _, tc := range []struct {
		field string
		value any
		want  core.Error
	}{
		{"status", "confirmed", invalid("body")},
		{"to_member_id", f.Actor.MemberID, invalid("to_member_id")},
		{"to_member_id", nil, invalid("to_member_id")},
		{"from_member_id", "bad", invalid("from_member_id")},
		{"from_member_id", core.NewID(), core.Error{Code: core.NotFound}},
		{"to_member_id", core.NewID(), core.Error{Code: core.NotFound}},
		{"amount", nil, invalid("amount")},
		{"amount", money("JPY", 1), invalid("amount")},
		{"amount", money("CNY", 0), invalid("amount")},
		{"amount", money("CNY", -1), invalid("amount")},
		{"amount", money("CNY", fields.MaxAmount+1), invalid("amount")},
		{"amount", core.Data{"amount": json.Number("1.5"), "currency": "CNY"}, invalid("amount")},
		{"amount", core.Data{"amount": 1, "currency": "CNY", "extra": nil}, invalid("amount")},
	} {
		cmd := f.mark()
		cmd.Input[tc.field] = tc.value
		f.reject(t, f.Actor, cmd, tc.want)
	}
}

func TestMarkRequiresActiveNamesOnBothSides(t *testing.T) {
	for _, role := range []string{"from_member_id", "to_member_id"} {
		f := example()
		cmd := f.mark()
		cmd.Input[role] = f.guest
		f.write(t, f.Actor, cmd, 201)
		for _, status := range []string{"left", "removed"} {
			f.Image.Records[core.Key{Kind: "member", ID: f.guest}].Data["status"] = status
			f.reject(t, f.Actor, cmd, core.Error{Code: core.NotFound})
		}
	}
}

func TestNewlyClaimedPayerCanCancelAProxyMark(t *testing.T) {
	f := example()
	cmd := f.mark()
	cmd.Input["from_member_id"] = f.guest
	res := f.write(t, f.Actor, cmd, 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	claimant := core.Actor{Via: core.Web, UserID: core.NewID(), MemberID: f.guest}
	f.Image.Records[core.Key{Kind: "member", ID: f.guest}].Data["_user_id"] = claimant.UserID
	f.reject(t, f.Actor, cmd, core.Error{Code: core.Forbidden})
	f.reject(t, f.Actor, action("cancelTransfer", row), core.Error{Code: core.Forbidden})
	f.write(t, claimant, action("cancelTransfer", row), 204)
	if f.Image.Records[row.Key].DeletedAt == nil {
		t.Fatal("new payer could not cancel the existing mark")
	}
}

func TestMarkWithOmittedPayerBindsCurrentMCPActorOnly(t *testing.T) {
	f := example()
	cmd := f.mark()
	delete(cmd.Input, "from_member_id")
	f.reject(t, f.Actor, cmd, invalid("from_member_id"))
	ai := f.ai(f.Actor)
	ai.MemberID = f.guest
	row := core.Object(f.write(t, ai, cmd, 201).Body)
	if row["from_member_id"] != f.Actor.MemberID || row["status"] != "sent" || cmd.Input["from_member_id"] != nil {
		t.Fatal("payer must be resolved from the book")
	}
}
