package payments

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func (f *trip) receipt(amount int64) changes.Command {
	cmd := f.mark()
	cmd.Name = "recordTransferReceived"
	cmd.Input["amount"] = money("CNY", amount)
	return cmd
}

func (f *trip) receiver() changes.Request {
	return changes.Request{Actor: f.peer, BookID: f.BookID, IdempotencyKey: core.NewID()}
}

func (f *trip) debt(from, to string, amount int64) {
	expense := f.purchase("CNY", amount, false)
	expense["payers"] = []core.Data{{"member_id": to, "amount": amount}}
	expense["split"] = core.Data{"mode": "subset", "parts": []core.Data{{"member_id": from}}}
	f.Seed("expense", "", expense)
}

func TestReceiptCreatesOrConfirmsOnceAndReplaysTheSameResult(t *testing.T) {
	for _, existing := range []bool{false, true} {
		f := example()
		req, cmd := f.receiver(), f.receipt(22000)
		var sent *core.Record
		actionName, status := "create", 201
		if existing {
			// Confirmation of an actual mark does not require an outstanding balance.
			row := f.send(t)
			sent, actionName, status = &row, "update", 200
		} else {
			f.debt(f.Actor.MemberID, f.peer.MemberID, 22000)
		}
		res := f.writeRequest(t, req, cmd, status)
		ops := f.Image.Groups[res.GroupID].Ops
		if len(ops) != 1 || ops[0].Action != actionName || !reflect.DeepEqual(ops[0].Before, sent) {
			t.Fatalf("expected one %s operation, got %+v", actionName, ops)
		}
		row := ops[0].After
		want := core.Clone(cmd.Input)
		want["status"] = "confirmed"
		if !core.ValidID(row.ID) || row.BookID != f.BookID || row.By != f.peer.MemberID || row.UpdatedAt != f.Last.Now ||
			!reflect.DeepEqual(row.Data, want) || !reflect.DeepEqual(res.Body, row.Public()) ||
			existing && (row.ID != sent.ID || row.Version != 2 || row.CreatedAt != sent.CreatedAt) ||
			!existing && (row.Version != 1 || row.CreatedAt != f.Last.Now) {
			t.Fatalf("unexpected %s result or journal: %+v, %+v", actionName, res, row)
		}
		before := f.Image
		retry := f.writeRequest(t, req, cmd, status)
		if !reflect.DeepEqual(retry, core.Clone(res)) || f.Image != before {
			t.Fatalf("retry changed data or response: %+v", retry)
		}
		f.rejectRequest(t, req, f.receipt(1), core.Error{Code: core.RuleViolation, Rule: "idempotency_key_reused"})
		if existing {
			f.reject(t, f.Actor, action("cancelTransfer", row), core.Error{Code: core.RuleViolation, Rule: "already_confirmed"})
			f.reject(t, f.peer, action("cancelTransfer", row), core.Error{Code: core.Forbidden})
			f.undo(t, f.peer, res.GroupID, false)
		}
	}
}

func TestReceiptSelectsSmallestMatchingIDOrSmallestConflict(t *testing.T) {
	f := example()
	f.debt(f.Actor.MemberID, f.peer.MemberID, 100)
	pending := func(id string, amount int64) core.Record {
		d := f.receipt(amount).Input
		d["status"] = "sent"
		return f.Seed("transfer", id, d)
	}
	last := pending("0195f000-0000-7000-8000-000000000003", 30)
	first := pending("0195f000-0000-7000-8000-000000000001", 10)
	matching := pending("0195f000-0000-7000-8000-000000000002", 30)
	f.rejectRequest(t, f.receiver(), f.receipt(20), alreadySent(first))
	res := f.writeRequest(t, f.receiver(), f.receipt(30), 200)
	if core.Object(res.Body)["id"] != matching.ID || !reflect.DeepEqual(f.Image.Records[first.Key], first) ||
		!reflect.DeepEqual(f.Image.Records[last.Key], last) {
		t.Fatalf("expected only %s to be confirmed, got %+v", matching.ID, res)
	}
}

func TestReceiptIgnoresOppositeOtherAndCanceledInFlightTransfers(t *testing.T) {
	f := example()
	f.debt(f.Actor.MemberID, f.peer.MemberID, 22000)
	canceled := f.send(t)
	f.write(t, f.Actor, action("cancelTransfer", canceled), 204)
	cmd := f.mark()
	cmd.Input["from_member_id"], cmd.Input["to_member_id"] = f.peer.MemberID, f.Actor.MemberID
	f.write(t, f.peer, cmd, 201)
	cmd.Input["from_member_id"], cmd.Input["to_member_id"] = f.guest, f.peer.MemberID
	f.write(t, f.peer, cmd, 201)
	f.writeRequest(t, f.receiver(), f.receipt(22000), 201)
}

func TestReceiptCapsAtSmallerCurrentNetBalance(t *testing.T) {
	excess := core.Error{Code: core.RuleViolation, Rule: "receipt_exceeds_balance"}
	for _, smaller := range []string{"payer", "recipient"} {
		t.Run(smaller, func(t *testing.T) {
			f := example()
			f.debt(f.Actor.MemberID, f.peer.MemberID, 100)
			if smaller == "payer" {
				f.debt(f.guest, f.peer.MemberID, 50)
			} else {
				f.debt(f.Actor.MemberID, f.guest, 50)
			}
			f.writeRequest(t, f.receiver(), f.receipt(60), 201)
			f.rejectRequest(t, f.receiver(), f.receipt(41), excess)
			f.writeRequest(t, f.receiver(), f.receipt(40), 201)
			f.rejectRequest(t, f.receiver(), f.receipt(1), excess)
		})
	}
	f := example()
	f.debt(f.peer.MemberID, f.Actor.MemberID, 1)
	f.rejectRequest(t, f.receiver(), f.receipt(1), excess)
}

func TestReceiptAcceptsMaximumMinorUnitsAndRejectsOverflow(t *testing.T) {
	f := example()
	f.debt(f.Actor.MemberID, f.peer.MemberID, fields.MaxAmount)
	res := f.writeRequest(t, f.receiver(), f.receipt(fields.MaxAmount), 201)
	if !reflect.DeepEqual(core.Object(core.Object(res.Body)["amount"]), core.Clone(money("CNY", fields.MaxAmount))) {
		t.Fatalf("lost precision: %+v", res)
	}
	f.debt(f.Actor.MemberID, f.peer.MemberID, 1)
	f.rejectRequest(t, f.receiver(), f.receipt(1), core.Error{Code: core.RuleViolation, Rule: "amount_out_of_range"})
}

func TestReceiptUsesActualChargesAndReceivedRefundsEvenIfEstimatesOverflow(t *testing.T) {
	f := example()
	f.write(t, f.Actor, quote("JPY", "0.01"), 201)
	for _, status := range []string{"pending_customs", "customs_confirmed", "refunded"} {
		d := f.charge("JPY", status)
		d["payers"] = []core.Data{{"member_id": f.peer.MemberID, "amount": 11000}}
		d["split"] = core.Data{"mode": "subset", "parts": []core.Data{{"member_id": f.Actor.MemberID}}}
		core.Object(d["tax_refund"])["estimated_refund"] = money("JPY", fields.MaxAmount)
		f.Seed("expense", "", d)
	}
	// Three actual charges of 50000, less only the 990 already returned.
	f.rejectRequest(t, f.receiver(), f.receipt(149011), core.Error{Code: core.RuleViolation, Rule: "receipt_exceeds_balance"})
	f.writeRequest(t, f.receiver(), f.receipt(149010), 201)
}

func TestReceiptAcceptsFormerOrUnclaimedPayerButNeverAProxyRecipient(t *testing.T) {
	for _, state := range []string{"unclaimed", "left", "removed"} {
		f := example()
		f.debt(f.Actor.MemberID, f.peer.MemberID, 100)
		f.depart(f.Actor.MemberID, state)
		f.writeRequest(t, f.receiver(), f.receipt(100), 201)
		f = example()
		f.send(t)
		f.depart(f.peer.MemberID, state)
		req := f.receiver()
		f.rejectRequest(t, req, f.receipt(22000), core.Error{Code: core.NotFound})
		req.Actor = f.Actor
		f.rejectRequest(t, req, f.receipt(22000), core.Error{Code: core.Forbidden})
	}
}

func TestReceiptRequiresKeyAndAuthorizedHumanRecipientBeforeDisclosingPendingMark(t *testing.T) {
	f := example()
	f.send(t)
	cmd := f.receipt(1)
	f.reject(t, f.peer, cmd, invalid("Idempotency-Key"))
	req := f.receiver()
	req.Actor = testkit.New().Actor
	f.rejectRequest(t, req, cmd, core.Error{Code: core.NotFound})
	req.Actor = f.Actor
	req.Actor.MemberID = f.peer.MemberID
	f.rejectRequest(t, req, cmd, core.Error{Code: core.Forbidden})
	req.Actor = f.ai(f.peer)
	for _, hold := range []bool{false, true} {
		req.Actor.Connection.HoldChanges = hold
		f.rejectRequest(t, req, cmd, core.Error{Code: core.HumanOnly})
		before := f.Image
		res, err := f.Engine.ApplyChanges(t.Context(), req, []changes.Command{quote("JPY", "0.05"), cmd}, "")
		op, indexed := errors.AsType[*changes.OperationError](err)
		problem, ok := errors.AsType[*core.Error](err)
		if !indexed || op.Index != 1 || !ok || problem.Code != core.HumanOnly || res != (changes.Result{}) || f.Image != before {
			t.Fatalf("hold=%t: expected human_only at ops[1] and no change, got %+v and %v", hold, res, err)
		}
	}
}

func TestReceiptValidatesIdentifiersFieldsAndPositiveSettlementMoney(t *testing.T) {
	f := example()
	f.debt(f.Actor.MemberID, f.peer.MemberID, 100)
	for _, tc := range []struct {
		field string
		value any
		want  core.Error
	}{
		{"status", "confirmed", invalid("body")},
		{"from_member_id", nil, invalid("from_member_id")},
		{"from_member_id", core.NewID(), core.Error{Code: core.NotFound}},
		{"to_member_id", f.Actor.MemberID, invalid("to_member_id")},
		{"to_member_id", "bad", invalid("to_member_id")},
		{"to_member_id", core.NewID(), core.Error{Code: core.NotFound}},
		{"amount", nil, invalid("amount")},
		{"amount", money("JPY", 1), invalid("amount")},
		{"amount", money("CNY", 0), invalid("amount")},
		{"amount", money("CNY", -1), invalid("amount")},
		{"amount", money("CNY", fields.MaxAmount+1), invalid("amount")},
		{"amount", core.Data{"currency": "CNY", "amount": json.Number("1.2")}, invalid("amount")},
		{"amount", core.Data{"currency": "CNY", "amount": 1, "extra": nil}, invalid("amount")},
	} {
		cmd := f.receipt(1)
		cmd.Input[tc.field] = tc.value
		f.rejectRequest(t, f.receiver(), cmd, tc.want)
	}
	cmd := f.receipt(1)
	cmd.Version = new(int64(1))
	f.rejectRequest(t, f.receiver(), cmd, invalid("If-Match"))
	cmd = f.receipt(1)
	cmd.Target = core.NewID()
	f.rejectRequest(t, f.receiver(), cmd, invalid("transfer_id"))
}

func TestReceiptUndoAndRedoRecheckBothBalancesAndEveryInFlightAmount(t *testing.T) {
	f := example()
	f.debt(f.Actor.MemberID, f.peer.MemberID, 100)
	res := f.writeRequest(t, f.receiver(), f.receipt(100), 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	f.reject(t, f.Actor, action("cancelTransfer", row), core.Error{Code: core.Forbidden})
	f.undo(t, f.Actor, res.GroupID, false)
	f.undo(t, f.ai(f.peer), res.GroupID, false)
	del := f.undo(t, f.peer, res.GroupID, true)
	f.undo(t, f.Actor, del, false)
	f.undo(t, f.ai(f.peer), del, false)
	for _, party := range []string{f.Actor.MemberID, f.peer.MemberID} {
		from, to := party, f.guest
		if party == f.Actor.MemberID {
			from, to = f.guest, party
		}
		f.debt(from, to, 1)
		f.undo(t, f.peer, del, false)
		f.debt(to, from, 1)
	}
	for _, amount := range []int64{100, 101} {
		cmd := f.mark()
		cmd.Input["amount"] = money("CNY", amount)
		mark := f.write(t, f.Actor, cmd, 201)
		pending := f.Image.Groups[mark.GroupID].Ops[0].After
		f.undo(t, f.peer, del, false)
		f.write(t, f.Actor, action("cancelTransfer", pending), 204)
	}
	f.undo(t, f.peer, del, true)
	restored := f.Image.Records[row.Key]
	if restored.Version != 3 || restored.DeletedAt != nil || !reflect.DeepEqual(restored.Data, row.Data) ||
		restored.By != f.peer.MemberID || restored.UpdatedAt != f.Last.Now {
		t.Fatalf("wrong restored receipt: %+v", restored)
	}
	f.reject(t, f.peer, action("cancelTransfer", row), core.Error{Code: core.VersionConflict, Current: restored.Public()})
	cancel := f.write(t, f.peer, action("cancelTransfer", restored), 204)
	f.undo(t, f.peer, cancel.GroupID, true)
}

func TestReceiptReassignedNameCannotInheritCancellationOrAllowProxyRedo(t *testing.T) {
	f := example()
	f.debt(f.Actor.MemberID, f.peer.MemberID, 100)
	res := f.writeRequest(t, f.receiver(), f.receipt(100), 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	other := core.Actor{Via: core.Web, MemberID: f.peer.MemberID, UserID: core.NewID()}
	f.Image.Records[core.Key{Kind: "member", ID: other.MemberID}].Data["_user_id"] = other.UserID
	f.Image.Records[core.Key{Kind: "member", ID: f.guest}].Data["_user_id"] = f.peer.UserID
	f.reject(t, other, action("cancelTransfer", row), core.Error{Code: core.Forbidden})
	f.undo(t, other, res.GroupID, false)
	cancel := f.write(t, f.peer, action("cancelTransfer", row), 204)
	f.undo(t, other, cancel.GroupID, false)
	// The original account is active under a different name. Even when
	// both parties now permit a proxy mark, this receipt cannot be redone.
	f.depart(f.Actor.MemberID, "unclaimed")
	f.depart(f.peer.MemberID, "unclaimed")
	f.undo(t, f.peer, cancel.GroupID, false)
}

func TestReceiptRejectsLegacyAIProposalAndNonWebOriginEvenWhenProxyMarkAllowed(t *testing.T) {
	f := example()
	f.debt(f.peer.MemberID, f.Actor.MemberID, 100)
	d := f.receipt(100).Input
	d["from_member_id"], d["to_member_id"], d["status"] = f.peer.MemberID, f.Actor.MemberID, "confirmed"
	f.decide(t, f.proposeCreate("transfer", d), false)
	f.debt(f.Actor.MemberID, f.peer.MemberID, 200)
	res := f.writeRequest(t, f.receiver(), f.receipt(100), 201)
	del := f.undo(t, f.peer, res.GroupID, true)
	f.Image.Groups[res.GroupID].Via = core.MCP
	f.undo(t, f.peer, del, false)
	f.depart(f.Actor.MemberID, "unclaimed")
	f.depart(f.peer.MemberID, "unclaimed")
	f.Image.Records[core.Key{Kind: "member", ID: f.guest}].Data["_user_id"] = f.peer.UserID
	f.undo(t, f.peer, del, false)
}

func TestReceiptConcurrentRequestsCannotExceedTheOutstandingBalance(t *testing.T) {
	type outcome struct {
		result changes.Result
		err    error
	}
	for _, tc := range []struct {
		sameKey bool
		status  int
	}{{true, 201}, {false, 201}, {true, 200}, {false, 200}} {
		f := example()
		f.debt(f.Actor.MemberID, f.peer.MemberID, 22000)
		if tc.status == 200 {
			f.send(t)
		}
		prior := len(f.Image.Groups)
		first, second := f.receiver(), f.receiver()
		if tc.sameKey {
			second = first
		}
		replies := make(chan outcome, 2)
		for _, req := range []changes.Request{first, second} {
			go func() {
				res, err := f.Engine.Execute(t.Context(), req, f.receipt(22000))
				replies <- outcome{res, err}
			}()
		}
		winner, other := <-replies, <-replies
		if winner.err != nil {
			winner, other = other, winner
		}
		if winner.err != nil || winner.result.Status != tc.status || len(f.Image.Groups) != prior+1 {
			t.Fatalf("%+v: expected one receipt, got %+v and %+v", tc, winner, other)
		}
		if tc.sameKey {
			if other.err != nil || !reflect.DeepEqual(core.Clone(winner.result), core.Clone(other.result)) {
				t.Fatalf("expected identical receipt, got %+v and %+v", winner, other)
			}
			continue
		}
		problem, ok := errors.AsType[*core.Error](other.err)
		if !ok || problem.Code != core.RuleViolation || problem.Rule != "receipt_exceeds_balance" || other.result != (changes.Result{}) {
			t.Fatalf("expected excess receipt to fail without a write, got %+v and %+v", other, problem)
		}
	}
}
