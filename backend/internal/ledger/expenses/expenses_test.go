package expenses

import (
	"errors"
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

type trip struct {
	*testkit.Fixture
	peer  core.Actor
	guest string
}

func example() *trip {
	f := testkit.New()
	Register(f.Engine)
	f.Seed("book", f.BookID, core.Data{
		"title": "示例之旅", "timezone": "Asia/Tokyo", "local_currency": "JPY", "settle_currency": "CNY",
		"start_date": "2026-12-30", "end_date": "2027-01-02", "archived": false,
	})
	peer := core.Actor{MemberID: core.NewID(), UserID: core.NewID(), Via: core.Web}
	f.Seed("member", peer.MemberID, core.Data{"status": "active", "order": 2, "_user_id": peer.UserID, "name": "小禾"})
	guest := f.Seed("member", "", core.Data{"status": "active", "order": 3, "_user_id": nil, "name": "团团"})
	return &trip{f, peer, guest.ID}
}

func (f *trip) ai(actor core.Actor) core.Actor {
	actor.Via, actor.AIConnectionID = core.MCP, core.NewID()
	actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, Write: true}
	return actor
}

func amount(n int64, currency string) core.Data { return core.Data{"amount": n, "currency": currency} }
func yen(n int64) core.Data                     { return amount(n, "JPY") }
func paid(id string, n int64) core.Data         { return core.Data{"member_id": id, "amount": n} }
func person(id string) core.Data                { return core.Data{"member_id": id} }
func split(mode string, parts ...core.Data) core.Data {
	if parts == nil {
		parts = []core.Data{}
	}
	return core.Data{"mode": mode, "parts": parts}
}

func add(input core.Data) changes.Command {
	d := core.Data{"amount": yen(4620), "date": "2026-12-30"}
	maps.Copy(d, input)
	return changes.Command{Name: "createExpense", Input: d}
}

func patch(id string, version int64, input core.Data) changes.Command {
	return changes.Command{Name: "patchExpense", Target: id, Version: &version, Input: input}
}

func remove(id string, version int64) changes.Command {
	return changes.Command{Name: "deleteExpense", Target: id, Version: &version}
}

func same(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(core.Clone(got), core.Clone(want)) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func problem(t *testing.T, err, want error) {
	t.Helper()
	got, ok := errors.AsType[*core.Error](err)
	expected, domain := errors.AsType[*core.Error](want)
	if !ok || !domain || !reflect.DeepEqual(got, expected) {
		t.Fatalf("got %#v (wrapped in %v), want %#v", got, err, expected)
	}
}

func (f *trip) run(t *testing.T, actor core.Actor, cmd changes.Command) changes.Result {
	t.Helper()
	res, err := f.Engine.Execute(t.Context(), changes.Request{Actor: actor, BookID: f.BookID}, cmd)
	if err != nil {
		cause, _ := errors.AsType[*core.Error](err)
		t.Fatalf("%s failed: %v (%#v)", cmd.Name, err, cause)
	}
	status := 200
	switch cmd.Name {
	case "createExpense":
		status = 201
	case "deleteExpense":
		status = 204
		if res.Body != nil {
			t.Fatal("deletion had a response body")
		}
	}
	if res.Status != status || cmd.Name != "revertChangeSet" && (!core.ValidID(res.GroupID) || f.Image.Groups[res.GroupID] == nil) {
		t.Fatalf("%s returned %+v, want status %d and recorded changes", cmd.Name, res, status)
	}
	return res
}

func (f *trip) reject(t *testing.T, actor core.Actor, cmd changes.Command, want error) {
	t.Helper()
	before := f.Image
	res, err := f.Engine.Execute(t.Context(), changes.Request{Actor: actor, BookID: f.BookID}, cmd)
	problem(t, err, want)
	if f.Image != before || res != (changes.Result{}) {
		t.Fatalf("rejected %s wrote data or returned a response", cmd.Name)
	}
}

func (f *trip) read(t *testing.T, actor core.Actor, fn func(*changes.View)) {
	t.Helper()
	if err := f.Engine.ReadHistory(t.Context(), actor, f.BookID, func(v *changes.View) error {
		fn(v)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *trip) get(t *testing.T, actor core.Actor, id string) core.Data {
	t.Helper()
	var d core.Data
	f.read(t, actor, func(v *changes.View) {
		var err error
		d, err = Get(v, id)
		if err != nil {
			t.Fatal(err)
		}
	})
	return d
}

func (f *trip) row(id string) core.Record {
	return f.Image.Records[core.Key{Kind: "expense", ID: id}]
}

func idOf(result changes.Result) string { return core.Object(result.Body).String("id") }

func TestCreateDefaultsUseDestinationAndFreezeActiveMembers(t *testing.T) {
	for _, zone := range []string{"Etc/GMT+12", "Pacific/Kiritimati"} {
		f := example()
		f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["timezone"] = zone
		f.Image.Records[core.Key{Kind: "member", ID: f.peer.MemberID}].Data["status"] = "left"
		cmd := changes.Command{Name: "createExpense", Input: core.Data{"amount": yen(4620)}}
		result := f.run(t, f.Actor, cmd)
		id := idOf(result)
		row := f.row(id)
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		if !core.ValidID(id) || row.PrivateTo != "" || row.CreatedAt.IsZero() || len(f.Delta.Ops) != 1 || f.Delta.Ops[0].Action != "create" {
			t.Fatalf("invalid generated identity or journal: %+v", row)
		}
		expected := core.Data{
			"id": id, "book_id": f.BookID, "version": 1, "updated_by_member_id": f.Actor.MemberID,
			"created_at": row.CreatedAt, "updated_at": row.CreatedAt, "date": row.CreatedAt.In(loc).Format(time.DateOnly),
			"description": nil, "category": "other", "amount": yen(4620), "charged": nil, "item_id": nil,
			"booking_id": nil, "tax_refund": nil, "attachment_ids": []any{}, "effective": nil,
			"payers": []core.Data{paid(f.Actor.MemberID, 4620)},
			"split":  split("equal", person(f.Actor.MemberID), person(f.guest)),
		}
		same(t, result.Body, expected)
		if len(row.Data) != 10 {
			t.Fatalf("stored computed or missing fields: %+v", row.Data)
		}
		f.Image.Records[core.Key{Kind: "member", ID: f.peer.MemberID}].Data["status"] = "active"
		same(t, f.get(t, f.peer, id), expected)
		updated := f.run(t, f.peer, patch(id, 1, core.Data{"split": core.Data{"parts": []any{}}}))
		same(t, core.Object(updated.Body)["split"], split("equal", person(f.Actor.MemberID), person(f.peer.MemberID), person(f.guest)))
	}
}

func TestSplitModesPayersAndPartialMoneyEdits(t *testing.T) {
	f := example()
	me, peer := f.Actor.MemberID, f.peer.MemberID
	payers := []core.Data{paid(me, 3000), paid(peer, 1620)}
	input := core.Data{
		"description": "雾川", "category": "stay", "date": "2026-01-01",
		"payers": payers, "charged": amount(24000, "CNY"),
		"split": split("shares", core.Data{"member_id": me, "shares": 1000000}, core.Data{"member_id": f.guest, "shares": 1}),
	}
	result := f.run(t, f.Actor, add(input))
	id := idOf(result)
	for key, value := range input {
		same(t, core.Object(result.Body)[key], value)
	}
	same(t, core.Object(result.Body)["effective"], amount(24000, "CNY"))
	f.reject(t, f.peer, patch(id, 1, core.Data{"amount": core.Data{"amount": 5000}}), core.Rule("payers_total"))
	exact := split("exact", paid(me, 1000), paid(peer, 3620))
	updated := f.run(t, f.peer, patch(id, 1, core.Data{
		"payers": []any{paid(f.guest, 4620)}, "split": exact, "charged": core.Data{"amount": 25000},
	}))
	same(t, core.Object(updated.Body)["split"], exact)
	same(t, core.Object(updated.Body)["effective"], amount(25000, "CNY"))
	same(t, core.Object(updated.Body)["updated_by_member_id"], peer)
	f.reject(t, f.peer, patch(id, 2, core.Data{"amount": core.Data{"amount": 5000}}), core.Rule("split_total"))
	updated = f.run(t, f.peer, patch(id, 2, core.Data{
		"amount": core.Data{"amount": 5000}, "description": nil, "charged": nil, "split": split("subset", person(peer)),
	}))
	body := core.Object(updated.Body)
	same(t, body["amount"], yen(5000))
	same(t, body["payers"], []core.Data{paid(f.guest, 5000)})
	same(t, body["split"], split("subset", person(peer)))
	same(t, body["version"], 3)
	if body["charged"] != nil || body["description"] != nil || body["effective"] != nil || body["category"] != "stay" {
		t.Fatalf("unexpected merge result: %v", body)
	}
}

func TestConflictUsesFreshProjectionAndChecksVersionFirst(t *testing.T) {
	f := example()
	id := idOf(f.run(t, f.Actor, add(core.Data{"tax_refund": refund(f.Actor.MemberID)})))
	f.run(t, f.peer, patch(id, 1, core.Data{"description": "星原"}))
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.05"})
	current := f.get(t, f.Actor, id)
	same(t, current["effective"], amount(23100, "CNY"))
	same(t, current["updated_by_member_id"], f.peer.MemberID)
	same(t, current["version"], 2)
	for _, c := range []changes.Command{patch(id, 1, core.Data{"description": "雾川"}), remove(id, 1)} {
		f.reject(t, f.Actor, c, &core.Error{Code: core.VersionConflict, Current: current})
		c.Version = nil
		f.reject(t, f.Actor, c, core.Invalid("If-Match"))
	}
	c := remove(id, 2)
	c.Input = core.Data{"description": "雾川"}
	f.reject(t, f.Actor, c, core.Invalid("body"))
	f.reject(t, f.Actor, patch(id, 2, core.Data{}), core.Invalid("body"))
}

func TestForeignBookActorsAndRecordsAreUnavailable(t *testing.T) {
	f := example()
	id := idOf(f.run(t, f.Actor, add(nil)))
	foreign := testkit.New().Actor
	foreign.MemberID = f.Actor.MemberID
	missing := &core.Error{Code: core.NotFound}
	for _, cmd := range []changes.Command{add(nil), patch(id, 1, core.Data{"description": "星原"}), remove(id, 1)} {
		f.reject(t, foreign, cmd, missing)
	}
	err := f.Engine.Read(t.Context(), foreign, f.BookID, func(*changes.View) error {
		t.Fatal("foreign actor reached expense list and detail queries")
		return nil
	})
	problem(t, err, missing)
	row := f.row(id)
	row.BookID = core.NewID()
	f.Image.Records[row.Key] = row
	f.read(t, f.Actor, func(v *changes.View) {
		body, getErr := Get(v, id)
		problem(t, getErr, missing)
		rows, listErr := List(v, nil)
		if body != nil || listErr != nil || len(rows) != 0 {
			t.Fatal("foreign expense leaked")
		}
	})
	f.reject(t, f.Actor, patch(id, 1, core.Data{"description": "星原"}), missing)
	f.reject(t, f.Actor, remove(id, 1), missing)
}

func TestUnknownDestinationTimezoneFailsWithoutWriting(t *testing.T) {
	f := example()
	f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["timezone"] = "Unknown/Location"
	before := f.Image
	cmd := changes.Command{Name: "createExpense", Input: core.Data{"amount": yen(1)}}
	result, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
	var steps []string
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if step, ok := errors.AsType[*diagnostic.StepError](cause); ok {
			steps = append(steps, step.Step)
		}
	}
	if result != (changes.Result{}) || f.Image != before {
		t.Fatal("invalid timezone silently recorded an expense")
	}
	same(t, steps, []string{"write book", "apply command", "load timezone"})
}
