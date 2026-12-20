package payments

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type trip struct {
	*testkit.Fixture
	peer  core.Actor
	guest string
}

func example() *trip {
	f := testkit.New()
	Register(f.Engine)
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "local_currency": "JPY", "settle_currency": "CNY", "archived": false})
	peer := core.Actor{UserID: core.NewID(), MemberID: core.NewID(), Via: core.Web}
	f.Seed("member", peer.MemberID, core.Data{"name": "小禾", "status": "active", "order": 2, "_user_id": peer.UserID})
	guest := f.Seed("member", "", core.Data{"name": "团团", "status": "active", "order": 3, "_user_id": nil})
	return &trip{Fixture: f, peer: peer, guest: guest.ID}
}

func (f *trip) ai(actor core.Actor) core.Actor {
	actor.Via, actor.AIConnectionID = core.MCP, core.NewID()
	actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, Write: true}
	return actor
}

func (f *trip) write(t *testing.T, actor core.Actor, cmd changes.Command, status int) changes.Result {
	t.Helper()
	res, err := f.Engine.Execute(t.Context(), changes.Request{Actor: actor, BookID: f.BookID}, cmd)
	if err != nil || res.Status != status || !core.ValidID(res.GroupID) || f.Image.Groups[res.GroupID] == nil {
		problem, _ := errors.AsType[*core.Error](err)
		t.Fatalf("%s got %+v, error %v (%#v), want %d and a recorded change", cmd.Name, res, err, problem, status)
	}
	return res
}

func (f *trip) reject(t *testing.T, actor core.Actor, cmd changes.Command, want core.Error) {
	t.Helper()
	before := f.Image
	res, err := f.Engine.Execute(t.Context(), changes.Request{Actor: actor, BookID: f.BookID}, cmd)
	got, ok := errors.AsType[*core.Error](err)
	if !ok || !reflect.DeepEqual(*got, want) || before != f.Image || res != (changes.Result{}) {
		t.Fatalf("%s got %+v and %v (%#v), want %#v and no write", cmd.Name, res, err, got, want)
	}
}

func invalid(field string) core.Error {
	return core.Error{Code: core.InvalidRequest, Fields: []string{field}}
}

func (f *trip) undo(t *testing.T, actor core.Actor, group string, applied bool) string {
	t.Helper()
	op := f.Image.Groups[group].Ops[0]
	cmd := changes.Command{Name: "revertChangeSet", Target: group}
	records := f.Image.Records
	res, err := f.Engine.Execute(t.Context(), changes.Request{Actor: actor, BookID: f.BookID}, cmd)
	body := core.Object(res.Body)
	if err != nil || res.Status != 200 {
		t.Fatalf("revert got %+v and %v", res, err)
	}
	want := []core.Data{{"op_id": op.ID, "outcome": "reverted", "reason": nil}}
	if applied {
		if !core.ValidID(res.GroupID) || core.Object(body["change_set"]).String("id") != res.GroupID {
			t.Fatalf("missing inverse change %+v", res)
		}
	} else {
		want = []core.Data{{"op_id": op.ID, "outcome": "skipped", "reason": "changed_since"}}
		if res.GroupID != "" || body["change_set"] != nil || !reflect.DeepEqual(records, f.Image.Records) {
			t.Fatalf("skipped revert changed records or journal %+v", res)
		}
	}
	if !reflect.DeepEqual(body["results"], want) {
		t.Fatalf("revert results %+v, want %+v", body["results"], want)
	}
	return res.GroupID
}

// Model a proposal created by the MCP writer before anything was committed.
func (f *trip) proposeCreate(kind string, data core.Data) string {
	row := core.Record{Key: core.Key{Kind: kind, ID: core.NewID()}, BookID: f.BookID, Data: data}
	field := "rate"
	if kind == "transfer" {
		field = "status"
	}
	id := f.Propose(row, field, data[field])
	op := &f.Image.Groups[id].Pending[0]
	op.Before, op.Action = nil, "create"
	return id
}

func (f *trip) decide(t *testing.T, group string, applied bool) {
	t.Helper()
	op := f.Image.Groups[group].Pending[0]
	records := f.Image.Records
	res := f.write(t, f.Actor, changes.Command{Name: "confirmChangeSet", Target: group}, 200)
	got := core.Object(res.Body)
	if res.GroupID != group {
		t.Fatalf("decided another group %+v", res)
	}
	if applied {
		row := f.Image.Records[op.After.Key]
		if got["status"] != "applied" || got["skipped"] != nil || len(f.Delta.Ops) != 1 ||
			f.Delta.Ops[0].ID != op.ID || row.DeletedAt != nil || !reflect.DeepEqual(row.Data, op.After.Data) {
			t.Fatalf("valid proposal not applied once %+v, row %+v", got, row)
		}
		return
	}
	want := []core.Data{{"op_id": op.ID, "outcome": "skipped", "reason": "changed_since"}}
	if got["status"] != "discarded" || !reflect.DeepEqual(got["skipped"], want) || !reflect.DeepEqual(records, f.Image.Records) {
		t.Fatalf("wanted unchanged records and skipped %+v, got %+v", want, got)
	}
}

func TestBookMembershipRequiredForEveryPaymentOperation(t *testing.T) {
	f := example()
	outsider := testkit.New().Actor
	sent := f.send(t)
	for _, cmd := range []changes.Command{
		f.mark(), action("confirmTransfer", sent), action("cancelTransfer", sent), quote("JPY", "0.05"),
	} {
		f.reject(t, outsider, cmd, core.Error{Code: core.NotFound})
	}
	err := f.Engine.Read(t.Context(), outsider, f.BookID, func(v *changes.View) error {
		t.Error("outsider admitted to rate table")
		_, readErr := Rates(v)
		return readErr
	})
	if got, ok := errors.AsType[*core.Error](err); !ok || !reflect.DeepEqual(*got, core.Error{Code: core.NotFound}) {
		t.Fatalf("got %v, want not_found", err)
	}
}

func money(currency string, amount int64) core.Data {
	return core.Data{"currency": currency, "amount": amount}
}

func TestCompetingRateUpdatesCommitOneWriter(t *testing.T) {
	f := example()
	res := f.write(t, f.Actor, quote("JPY", "0.05"), 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	type outcome struct {
		result changes.Result
		err    error
	}
	results := make(chan outcome, 2)
	for actor, rate := range map[core.Actor]string{f.Actor: "0.041", f.peer: "0.042"} {
		go func() {
			cmd := quote("JPY", rate)
			cmd.Version = &row.Version
			result, err := f.Engine.Execute(t.Context(), changes.Request{Actor: actor, BookID: f.BookID}, cmd)
			results <- outcome{result, err}
		}()
	}
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	problem, ok := errors.AsType[*core.Error](loser.err)
	want := core.Error{Code: core.VersionConflict, Current: winner.result.Body}
	if winner.err != nil || winner.result.Status != 200 || !ok || !reflect.DeepEqual(*problem, want) ||
		len(f.Image.Groups) != 2 || f.Image.Records[row.Key].Version != 2 {
		t.Fatalf("want one update and one conflict, got %+v and %+v", winner, loser)
	}
	f.expectRates(t, f.Actor, "CNY", []core.Data{core.Object(winner.result.Body)}, []string{})
}
