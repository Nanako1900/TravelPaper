package payments

import (
	"encoding/json"
	"errors"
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
		other := f.peer
		if actor == f.peer {
			other = f.Actor
		}
		f.reject(t, other, action("cancelTransfer", row), core.Error{Code: core.Forbidden})
		f.undo(t, other, res.GroupID, false)
		f.undo(t, f.ai(actor), res.GroupID, false)
		f.undo(t, actor, res.GroupID, true)
	}
}

func TestUnclaimedRecipientConfirmsImmediatelyAndOnlyMarkerMayUndo(t *testing.T) {
	f := example()
	cmd := f.mark()
	cmd.Input["to_member_id"] = f.guest
	res := f.write(t, f.Actor, cmd, 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	if row.Version != 1 || row.Data.String("status") != "confirmed" || !reflect.DeepEqual(res.Body, row.Public()) {
		t.Fatalf("expected one-step confirmation %+v", res)
	}
	f.reject(t, f.peer, action("cancelTransfer", row), core.Error{Code: core.Forbidden})
	f.reject(t, f.ai(f.Actor), action("cancelTransfer", row), core.Error{Code: core.HumanOnly})
	f.undo(t, f.peer, res.GroupID, false)
	f.undo(t, f.ai(f.Actor), res.GroupID, false)
	deleted := f.undo(t, f.Actor, res.GroupID, true)
	f.undo(t, f.peer, deleted, false)
	f.undo(t, f.Actor, deleted, true)
	restored := f.Image.Records[row.Key]
	if restored.Version != 3 || restored.DeletedAt != nil || !reflect.DeepEqual(restored.Data, row.Data) {
		t.Fatalf("expected the same one-step mark after redo, got %+v", restored)
	}
	f.reject(t, f.Actor, action("cancelTransfer", row), core.Error{Code: core.VersionConflict, Current: restored.Public()})
	cancel := f.write(t, f.Actor, action("cancelTransfer", restored), 204)
	op := f.Image.Groups[cancel.GroupID].Ops[0]
	if !f.Last.History || op.Action != "delete" || !reflect.DeepEqual(op.Before, &restored) || op.After.DeletedAt == nil || len(f.Image.Trash) != 0 {
		t.Fatalf("missing versioned cancellation or unexpected trash: %+v", op)
	}
	f.Image.Records[core.Key{Kind: "member", ID: f.guest}].Data["_user_id"] = core.NewID()
	f.undo(t, f.Actor, cancel.GroupID, false)
}

func TestClaimedPartiesRequireWebAuthorityBeforeVersionChecks(t *testing.T) {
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

func TestPendingCancellationSkipsTrashAndAllowsVersionedUndo(t *testing.T) {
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

func (f *trip) depart(id, change string) {
	member := f.Image.Records[core.Key{Kind: "member", ID: id}].Data
	if change == "unclaimed" {
		member["_user_id"] = nil
	} else {
		member["status"] = change // Departures keep their historical account binding.
	}
}

func TestDepartureAllowsProxyMarkAndWebReceiptButDoesNotRestoreAccess(t *testing.T) {
	for _, change := range []string{"unclaimed", "left", "removed"} {
		t.Run(change, func(t *testing.T) {
			f := example()
			f.depart(f.peer.MemberID, change)
			toPeer := f.mark()
			f.reject(t, f.peer, toPeer, core.Error{Code: core.NotFound})
			immediate := f.write(t, f.Actor, toPeer, 201)
			row := f.Image.Groups[immediate.GroupID].Ops[0].After
			if row.Data.String("status") != "confirmed" || row.Data.String("to_member_id") != f.peer.MemberID {
				t.Fatalf("expected a one-step mark for the former recipient, got %+v", row)
			}
			f.write(t, f.Actor, action("cancelTransfer", row), 204)
			proxy := f.mark()
			proxy.Input["from_member_id"], proxy.Input["to_member_id"] = f.peer.MemberID, f.Actor.MemberID
			res := f.write(t, f.Actor, proxy, 201)
			sent := f.Image.Groups[res.GroupID].Ops[0].After
			if sent.Data.String("status") != "sent" || sent.Data.String("from_member_id") != f.peer.MemberID {
				t.Fatalf("lost historical payer or skipped confirmation: %+v", sent)
			}
			f.write(t, f.Actor, action("confirmTransfer", sent), 200)
			f.reject(t, f.Actor, action("cancelTransfer", f.Image.Records[sent.Key]), core.Error{Code: core.RuleViolation, Rule: "already_confirmed"})
		})
	}
}

func TestInFlightTransferAfterRecipientDepartureRequiresHumanConfirmation(t *testing.T) {
	for _, change := range []string{"unclaimed", "left", "removed"} {
		t.Run(change, func(t *testing.T) {
			f := example()
			third := core.Actor{Via: core.Web, UserID: core.NewID(), MemberID: f.guest}
			f.Image.Records[core.Key{Kind: "member", ID: f.guest}].Data["_user_id"] = third.UserID
			sent := f.send(t)
			cmd := action("confirmTransfer", sent)
			f.reject(t, third, cmd, core.Error{Code: core.Forbidden})
			f.depart(f.peer.MemberID, change)
			f.reject(t, f.ai(third), cmd, core.Error{Code: core.HumanOnly})
			f.reject(t, third, action("cancelTransfer", sent), core.Error{Code: core.Forbidden})
			confirmed := f.write(t, third, cmd, 200)
			row := f.Image.Records[sent.Key]
			if row.Version != 2 || row.By != third.MemberID || row.Data["status"] != "confirmed" || row.Data["to_member_id"] != f.peer.MemberID {
				t.Fatalf("expected a second step on behalf of the recipient, got %+v", row)
			}
			f.reject(t, f.Actor, action("cancelTransfer", row), core.Error{Code: core.RuleViolation, Rule: "already_confirmed"})
			f.undo(t, third, confirmed.GroupID, false)
			f.undo(t, f.Actor, confirmed.GroupID, false)
		})
	}
}

func TestPayerDepartureUnlocksOnlySentMarksForWebPeers(t *testing.T) {
	for _, state := range []string{"unclaimed", "left", "removed"} {
		t.Run(state, func(t *testing.T) {
			f := example()
			sent := f.write(t, f.Actor, f.mark(), 201)
			immediate := f.mark()
			immediate.Input["to_member_id"] = f.guest
			oneStep := f.write(t, f.Actor, immediate, 201)
			f.depart(f.Actor.MemberID, state)
			cancel := func(group string) changes.Command {
				return action("cancelTransfer", f.Image.Groups[group].Ops[0].After)
			}
			f.reject(t, f.peer, cancel(oneStep.GroupID), core.Error{Code: core.Forbidden})
			f.undo(t, f.peer, oneStep.GroupID, false)
			f.reject(t, f.ai(f.peer), cancel(sent.GroupID), core.Error{Code: core.HumanOnly})
			f.undo(t, f.ai(f.peer), sent.GroupID, false)
			if state == "unclaimed" {
				f.reject(t, f.peer, cancel(sent.GroupID), core.Error{Code: core.Forbidden})
				f.undo(t, f.peer, sent.GroupID, false)
				return
			}
			f.undo(t, f.peer, sent.GroupID, true)
		})
	}
}

func TestAIMayNeverMarkAnUnclaimedOrDepartedRecipient(t *testing.T) {
	for _, change := range []string{"unclaimed", "left", "removed"} {
		t.Run(change, func(t *testing.T) {
			f := example()
			f.depart(f.peer.MemberID, change)
			ai := f.ai(f.Actor)
			cmd := f.mark()
			f.reject(t, ai, cmd, core.Error{Code: core.HumanOnly})
			delete(cmd.Input, "from_member_id")
			for _, hold := range []bool{true, false} {
				ai.Connection.HoldChanges = hold
				f.reject(t, ai, cmd, core.Error{Code: core.HumanOnly})
				before := f.Image
				req := changes.Request{Actor: ai, BookID: f.BookID}
				result, err := f.Engine.ApplyChanges(t.Context(), req, []changes.Command{quote("JPY", "0.05"), cmd}, "")
				if problem, ok := errors.AsType[*core.Error](err); !ok || problem.Code != core.HumanOnly || result != (changes.Result{}) || f.Image != before {
					t.Fatalf("batch must reject the receipt and roll back the rate, got %+v and %v", result, err)
				}
			}
		})
	}
}

func TestOriginalMarkerAndNewlyClaimedPayerCanCancelAProxyMark(t *testing.T) {
	f := example()
	cmd := f.mark()
	cmd.Input["from_member_id"] = f.guest
	res := f.write(t, f.Actor, cmd, 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	claimant := core.Actor{Via: core.Web, UserID: core.NewID(), MemberID: f.guest}
	f.Image.Records[core.Key{Kind: "member", ID: f.guest}].Data["_user_id"] = claimant.UserID
	f.reject(t, f.Actor, cmd, core.Error{Code: core.Forbidden})
	deleted := f.write(t, claimant, action("cancelTransfer", row), 204)
	if f.Image.Records[row.Key].DeletedAt == nil {
		t.Fatal("new payer could not cancel the existing mark")
	}
	f.undo(t, f.Actor, deleted.GroupID, false)
	f.undo(t, claimant, deleted.GroupID, true)
	restored := f.Image.Records[row.Key]
	if restored.By != claimant.MemberID || restored.Version != 3 {
		t.Fatal("expected the new payer to be the latest editor")
	}
	f.write(t, f.Actor, action("cancelTransfer", restored), 204)
	if !f.Last.History || f.Image.Records[row.Key].DeletedAt == nil {
		t.Fatal("original marker lost cancellation rights after a different editor restored the mark")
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

func TestOneStepProxyCancellationBelongsToOriginalAccountOnly(t *testing.T) {
	f := example()
	f.depart(f.peer.MemberID, "left")
	cmd := f.mark()
	cmd.Input["from_member_id"] = f.guest
	res := f.write(t, f.Actor, cmd, 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	if row.Data["status"] != "confirmed" {
		t.Fatal("expected one-step confirmation")
	}
	// Claim the payer, reassign the marker's old name, and let the marker
	// join under a new name. Only the original account can cancel.
	payer := core.Actor{Via: core.Web, UserID: core.NewID(), MemberID: f.guest}
	other := core.Actor{Via: core.Web, UserID: core.NewID(), MemberID: f.Actor.MemberID}
	for _, a := range []core.Actor{payer, other} {
		f.Image.Records[core.Key{Kind: "member", ID: a.MemberID}].Data["_user_id"] = a.UserID
	}
	f.Seed("member", "", core.Data{"name": "星原", "status": "active", "order": 4, "_user_id": f.Actor.UserID})
	for _, actor := range []core.Actor{payer, other} {
		f.reject(t, actor, action("cancelTransfer", row), core.Error{Code: core.Forbidden})
		stale := action("cancelTransfer", row)
		stale.Version = new(int64(2))
		f.reject(t, actor, stale, core.Error{Code: core.Forbidden})
		f.undo(t, actor, res.GroupID, false)
	}
	f.write(t, f.Actor, action("cancelTransfer", row), 204)
}

func TestMissingMarkHistoryCannotGrantOneStepCancellation(t *testing.T) {
	f := example()
	d := f.mark().Input
	d["status"], d["to_member_id"] = "confirmed", f.guest
	row := f.Seed("transfer", "", d)
	f.reject(t, f.Actor, action("cancelTransfer", row), core.Error{Code: core.RuleViolation, Rule: "already_confirmed"})
}

// Exercise the change engine independently of the PostgreSQL prefilter.
func TestWithdrawalChecksOriginalAndCurrentMarkBeforeCallingPayments(t *testing.T) {
	for _, test := range []string{"marker", "member", "original payer", "original status", "current payer", "current status", "stale", "mixed", "reversed", "closed", "deleted", "ai", "body", "version", "valid"} {
		t.Run(test, func(t *testing.T) {
			f := example()
			saved := f.write(t, f.Actor, f.mark(), 201)
			g := f.Image.Groups[saved.GroupID]
			op := &g.Ops[0]
			row := core.Clone(f.Image.Records[op.After.Key])
			f.Seed("member", f.Actor.MemberID, core.Data{"name": "阿树", "status": "left", "_user_id": f.Actor.UserID})
			caller := f.Actor
			cmd := action("cancelTransfer", row)
			group := changes.Command{Name: "revertChangeSet", Target: g.ID}
			switch test {
			case "marker":
				g.UserID = core.NewID()
			case "member":
				g.MemberID = core.NewID()
			case "original payer":
				op.After.Data["from_member_id"] = f.guest
			case "original status":
				op.After.Data["status"] = "confirmed"
			case "current payer":
				row.Data["from_member_id"] = f.guest
			case "current status":
				row.Data["status"] = "confirmed"
			case "stale":
				row.Version++
				cmd.Version = &op.After.Version
			case "mixed":
				g.Ops = append(g.Ops, *op)
				cmd = group
			case "reversed":
				f.Image.Reversed[op.ID] = core.NewID()
				cmd = group
			case "closed":
				g.Status = "reverted"
				cmd = group
			case "deleted":
				row.DeletedAt = &row.UpdatedAt
				cmd = group
			case "ai":
				caller = f.ai(caller)
				cmd = group
			case "body":
				cmd.Input = core.Data{"status": "confirmed"}
			case "version":
				cmd.Version = nil
			case "valid":
				f.write(t, caller, cmd, 204)
				return
			}
			f.Image.Records[row.Key] = row
			f.reject(t, caller, cmd, core.Error{Code: core.NotFound})
		})
	}
}
