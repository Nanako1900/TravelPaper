package payments

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func alreadySent(row core.Record) core.Error {
	return core.Error{Code: "transfer_already_sent", Current: row.Public()}
}

func TestDuplicateMarkMatchesBothMembersDirectionAndAmount(t *testing.T) {
	f := example()
	first := f.send(t)
	guest := core.Actor{Via: core.Web, MemberID: f.guest, UserID: core.NewID()}
	f.Image.Records[core.Key{Kind: "member", ID: f.guest}].Data["_user_id"] = guest.UserID
	for _, test := range []struct {
		payer core.Actor
		to    string
		sum   int64
	}{
		{guest, f.peer.MemberID, 22000},
		{f.Actor, guest.MemberID, 22000},
		{f.peer, f.Actor.MemberID, 22000},
		{f.Actor, f.peer.MemberID, 22001},
	} {
		cmd := f.mark()
		cmd.Input["from_member_id"], cmd.Input["to_member_id"] = test.payer.MemberID, test.to
		cmd.Input["amount"] = money("CNY", test.sum)
		f.write(t, test.payer, cmd, 201)
	}
	f.reject(t, f.Actor, f.mark(), alreadySent(first))
}

func TestDuplicateMarkAllowedAfterConfirmationOrCancellationButRedoCannotDuplicate(t *testing.T) {
	f := example()
	first := f.send(t)
	f.write(t, f.peer, action("confirmTransfer", first), 200)
	second := f.send(t)
	cancel := f.write(t, f.Actor, action("cancelTransfer", second), 204)
	third := f.send(t)
	if first.ID == second.ID || second.ID == third.ID || first.ID == third.ID {
		t.Fatal("marking again reused a previous transfer")
	}
	f.undo(t, f.Actor, cancel.GroupID, false)
	f.reject(t, f.Actor, f.mark(), alreadySent(third))
}

func TestDuplicateMarkChecksAuthorityBeforeReturningTheExistingTransfer(t *testing.T) {
	f := example()
	first := f.send(t)
	for _, actor := range []core.Actor{f.peer, f.ai(f.peer)} {
		f.reject(t, actor, f.mark(), core.Error{Code: core.Forbidden})
	}
	cmd := f.mark()
	delete(cmd.Input, "from_member_id")
	f.reject(t, f.ai(f.Actor), cmd, alreadySent(first))
	f.depart(f.peer.MemberID, "left")
	f.reject(t, f.ai(f.Actor), cmd, core.Error{Code: core.HumanOnly})
	f.reject(t, f.Actor, f.mark(), alreadySent(first))
	f.write(t, f.Actor, action("confirmTransfer", first), 200)
	for range 2 {
		if got := f.write(t, f.Actor, f.mark(), 201); core.Object(got.Body)["status"] != "confirmed" {
			t.Fatalf("one-step payment was held for confirmation: %+v", got)
		}
	}
}

func TestDuplicateMarkCompetingRequestsCommitOnce(t *testing.T) {
	f := example()
	type outcome struct {
		result changes.Result
		err    error
	}
	replies := make(chan outcome, 2)
	for range 2 {
		go func() {
			res, err := f.Engine.Execute(t.Context(), f.Request(), f.mark())
			replies <- outcome{res, err}
		}()
	}
	winner, loser := <-replies, <-replies
	if winner.err != nil {
		winner, loser = loser, winner
	}
	problem, ok := errors.AsType[*core.Error](loser.err)
	if winner.err != nil || winner.result.Status != 201 || !ok || problem.Code != "transfer_already_sent" ||
		!reflect.DeepEqual(problem.Current, winner.result.Body) || loser.result != (changes.Result{}) || len(f.Image.Groups) != 1 {
		t.Fatalf("expected one mark and one duplicate, got %+v and %+v (%+v)", winner, loser, problem)
	}
}

func TestDuplicateMarkHonorsIdempotentReplayAndRejectsAppendingTheSameMark(t *testing.T) {
	f := example()
	req := f.Request()
	req.IdempotencyKey = core.NewID()
	first, err := f.Engine.Execute(t.Context(), req, f.mark())
	if err != nil || first.Status != 201 {
		t.Fatalf("first mark: %+v, %v", first, err)
	}
	before := f.Image
	again, err := f.Engine.Execute(t.Context(), req, f.mark())
	if err != nil || !reflect.DeepEqual(core.Clone(first), again) || f.Image != before {
		t.Fatalf("replay created another mark: %+v, %v", again, err)
	}
	req.IdempotencyKey, req.GroupID = core.NewID(), first.GroupID
	res, err := f.Engine.Execute(t.Context(), req, f.mark())
	got, ok := errors.AsType[*core.Error](err)
	want := alreadySent(before.Groups[first.GroupID].Ops[0].After)
	if !ok || !reflect.DeepEqual(*got, want) || res != (changes.Result{}) || f.Image != before {
		t.Fatalf("appended duplicate: %+v and %+v, want %+v without a write", res, got, want)
	}
}

func TestDuplicateMarkRollsBackAIBatchAndIdentifiesTheOffendingCommand(t *testing.T) {
	for _, hold := range []bool{false, true} {
		f := example()
		req := changes.Request{Actor: f.ai(f.Actor), BookID: f.BookID}
		req.Actor.Connection.HoldChanges = hold
		before := f.Image
		res, err := f.Engine.ApplyChanges(t.Context(), req, []changes.Command{f.mark(), f.mark()}, "")
		op, indexed := errors.AsType[*changes.OperationError](err)
		got, ok := errors.AsType[*core.Error](err)
		if !ok || got.Code != "transfer_already_sent" || !indexed || op.Index != 1 || res != (changes.Result{}) || f.Image != before {
			t.Fatalf("hold=%t: expected rollback at ops[1], got %+v and %+v (%v)", hold, res, got, err)
		}
		current := core.Object(got.Current)
		if !core.ValidID(current.String("id")) || current["status"] != "sent" ||
			!current.SameFields(core.Clone(f.mark().Input), "amount", "from_member_id", "to_member_id") {
			t.Fatalf("missing preview of first mark: %+v", current)
		}
		first := f.send(t)
		before = f.Image
		res, err = f.Engine.ApplyChanges(t.Context(), req, []changes.Command{quote("JPY", "0.05"), f.mark()}, "")
		op, indexed = errors.AsType[*changes.OperationError](err)
		got, ok = errors.AsType[*core.Error](err)
		if !ok || !reflect.DeepEqual(*got, alreadySent(first)) || !indexed || op.Index != 1 || res != (changes.Result{}) || f.Image != before {
			t.Fatalf("hold=%t: expected rollback and existing transfer at ops[1], got %+v and %+v", hold, res, got)
		}
	}
}

func TestDuplicateMarkRecheckedOnApprovalAfterInterveningMark(t *testing.T) {
	f := example()
	ai := f.ai(f.Actor)
	ai.Connection.HoldChanges = true
	held := f.write(t, ai, f.mark(), 202)
	first := f.send(t)
	f.decide(t, held.GroupID, false)
	f.reject(t, ai, f.mark(), alreadySent(first))
}

func TestDuplicateMarkApprovalSkipsOnlyTheRepeatedProposal(t *testing.T) {
	f := example()
	ai := f.ai(f.Actor)
	ai.Connection.HoldChanges = true
	held := f.write(t, ai, f.mark(), 202)
	again := f.write(t, ai, f.mark(), 202)
	pending := f.Image.Groups[held.GroupID].Pending
	if again.GroupID != held.GroupID || len(pending) != 2 {
		t.Fatal("expected two proposals in one held group")
	}
	res := f.write(t, f.Actor, changes.Command{Name: "confirmChangeSet", Target: held.GroupID}, 200)
	want := []core.Data{{"op_id": pending[1].ID, "outcome": "skipped", "reason": "changed_since"}}
	body := core.Object(res.Body)
	if body["status"] != "applied" || !reflect.DeepEqual(body["skipped"], want) ||
		len(f.Delta.Ops) != 1 || f.Delta.Ops[0].ID != pending[0].ID {
		t.Fatalf("expected just the first mark and one skip, got %+v", body)
	}
}
