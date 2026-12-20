package bookings

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func fixture() *testkit.Fixture {
	f := testkit.New()
	Register(f.Engine)
	return f
}

func companion(f *testkit.Fixture) changes.Request {
	user := core.NewID()
	member := f.Seed("member", "", core.Data{"name": "小禾", "status": "active", "_user_id": user})
	return changes.Request{BookID: f.BookID, Actor: core.Actor{Via: core.Web, UserID: user, MemberID: member.ID}}
}

func fullInput(f *testkit.Fixture) core.Data {
	m := f.Seed("member", "", core.Data{"name": "团团", "status": "active", "_user_id": nil})
	item := f.Seed("item", "", core.Data{"title": "星原", "date": "2026-12-30"})
	return core.Data{
		"title": "雾川", "item_id": item.ID, "assignee_member_id": m.ID, "status": "booked",
		"due_date": "2026-12-25", "free_cancel_until": "2026-12-27",
		"paid": core.Data{"amount": 1200, "currency": "JPY"}, "confirmation_no": "示例之旅", "note": "星原",
	}
}

func editCommand(name string, r core.Record, input core.Data) changes.Command {
	return changes.Command{Name: name, Target: r.ID, Version: &r.Version, Input: input}
}

func run(t *testing.T, f *testkit.Fixture, req changes.Request, cmd changes.Command, status int) changes.Result {
	t.Helper()
	got, err := f.Engine.Execute(t.Context(), req, cmd)
	if err != nil || got.Status != status {
		domain, _ := errors.AsType[*core.Error](err)
		t.Fatalf("%s returned %d, want %d, err=%v domain=%#v", cmd.Name, got.Status, status, err, domain)
	}
	return got
}

func save(t *testing.T, f *testkit.Fixture, input core.Data) core.Record {
	t.Helper()
	result := run(t, f, f.Request(), changes.Command{Name: "createBooking", Input: input}, 201)
	r := f.Image.Records[core.Key{Kind: "booking", ID: core.Object(result.Body).String("id")}]
	if !core.ValidID(r.ID) || !core.ValidID(result.GroupID) || len(f.Delta.Ops) != 1 || f.Delta.Ops[0].Action != "create" {
		t.Fatalf("expected exactly one recorded creation, got %+v", result)
	}
	return r
}

func reject(t *testing.T, f *testkit.Fixture, req changes.Request, cmd changes.Command, code core.Code, detail string) core.Data {
	t.Helper()
	before := f.Image
	got, err := f.Engine.Execute(t.Context(), req, cmd)
	var wantFields []string
	var rule string
	switch code {
	case core.InvalidRequest:
		wantFields = []string{detail}
	case core.RuleViolation:
		rule = detail
	}
	domain, ok := errors.AsType[*core.Error](err)
	if !ok || domain.Code != code || !slices.Equal(domain.Fields, wantFields) || domain.Rule != rule {
		t.Fatalf("%s: got %#v, want %s %q", cmd.Name, domain, code, detail)
	}
	if got.GroupID != "" || got.Body != nil || f.Image != before || code != core.VersionConflict && domain.Current != nil {
		t.Fatalf("%s committed or exposed data after a rejection", cmd.Name)
	}
	return core.Object(domain.Current)
}

func list(t *testing.T, f *testkit.Fixture) []core.Data {
	t.Helper()
	var out []core.Data
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		var err error
		out, err = List(v)
		return err
	})
	if err != nil || out == nil {
		t.Fatalf("expected a booking array, got %v, %v", out, err)
	}
	return out
}

func TestStandaloneBookingDefaultsAndProjection(t *testing.T) {
	f := fixture()
	if len(list(t, f)) != 0 {
		t.Fatal("expected empty booking list")
	}
	result := run(t, f, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"title": " 雾川 "}}, 201)
	id := core.Object(result.Body).String("id")
	if !core.ValidID(id) {
		t.Fatalf("invalid booking id %q", id)
	}
	want := core.Clone(core.Data{
		"id": id, "book_id": f.BookID, "version": 1, "updated_by_member_id": f.Actor.MemberID,
		"created_at": f.Last.Now, "updated_at": f.Last.Now, "title": " 雾川 ", "status": "todo",
		"item_id": nil, "assignee_member_id": nil, "due_date": nil, "paid": nil,
		"free_cancel_until": nil, "confirmation_no": nil, "note": nil, "expense_id": nil,
	})
	if !reflect.DeepEqual(result.Body, want) {
		t.Fatalf("creation body=%+v want=%+v", result.Body, want)
	}
	r := f.Image.Records[core.Key{Kind: "booking", ID: id}]
	r.Data["_restored_from"], r.Data["other"] = core.NewID(), "团团"
	if got := list(t, f); !reflect.DeepEqual(got, []core.Data{want}) {
		t.Fatalf("projection=%+v want=%+v", got, want)
	}
}

func TestBookingListOrdersByDeadlineThenIDWithUndatedLast(t *testing.T) {
	f := fixture()
	const early, late = "2026-12-25", "2026-12-27"
	add := func(date any, status string) string {
		return save(t, f, core.Data{"title": "星原", "due_date": date, "status": status}).ID
	}
	undated, later := add(nil, "todo"), add(late, "dropped")
	first, second, last := add(early, "todo"), add(early, "booked"), add(nil, "todo")
	want := []string{min(first, second), max(first, second), later, min(undated, last), max(undated, last)}
	var ids []string
	for _, row := range list(t, f) {
		ids = append(ids, row.String("id"))
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("ids=%v want=%v", ids, want)
	}
}

func TestBookingPreservesUnclaimedMemberAndUnicodeLimits(t *testing.T) {
	f := fixture()
	in := fullInput(f)
	in["title"], in["confirmation_no"], in["note"] = strings.Repeat("雾川", 50), strings.Repeat("星原", 30), strings.Repeat(" ", 500)
	in["paid"] = core.Data{"amount": json.Number("9007199254740991"), "currency": "CNY"}
	r := save(t, f, in)
	in["expense_id"] = nil
	if !reflect.DeepEqual(r.Data, core.Clone(in)) || !reflect.DeepEqual(list(t, f), []core.Data{r.Public()}) {
		t.Fatal("an explicit booking property was lost")
	}
}

func TestPatchMergesMoneyThenClearsAllNullableFields(t *testing.T) {
	f := fixture()
	r := save(t, f, fullInput(f))
	patch := func(in core.Data) core.Data {
		t.Helper()
		got := run(t, f, f.Request(), editCommand("patchBooking", r, in), 200)
		r = f.Image.Records[r.Key]
		if !reflect.DeepEqual(got.Body, r.Public()) || len(f.Delta.Ops) != 1 || f.Delta.Ops[0].Action != "update" {
			t.Fatalf("patch response or recording differs from storage: %+v", got)
		}
		return core.Object(got.Body)
	}
	before := r.Data
	d := patch(core.Data{"paid": core.Data{"amount": 0}, "status": "dropped"})
	money := core.Object(d["paid"])
	if money["amount"] != json.Number("0") || money["currency"] != "JPY" || d["status"] != "dropped" ||
		d["assignee_member_id"] != before["assignee_member_id"] || d["item_id"] != before["item_id"] || r.Version != 2 {
		t.Fatal(d)
	}
	if !reflect.DeepEqual(f.Delta.Ops[0].Before.Data, before) {
		t.Fatal("nested merge rewrote the original payment")
	}
	d = patch(core.Data{"paid": core.Data{"currency": "CNY"}, "item_id": before["item_id"], "status": "todo"})
	if paid := core.Object(d["paid"]); paid["currency"] != "CNY" || paid["amount"] != json.Number("0") || d["status"] != "todo" {
		t.Fatal(d)
	}
	nulls := core.Data{"item_id": nil, "assignee_member_id": nil, "due_date": nil, "paid": nil, "free_cancel_until": nil, "confirmation_no": nil, "note": nil}
	d = patch(nulls)
	for field := range nulls {
		if value, ok := d[field]; !ok || value != nil {
			t.Fatalf("%s = %v, present=%v", field, value, ok)
		}
	}
	reject(t, f, f.Request(), editCommand("patchBooking", r, core.Data{"paid": core.Data{"amount": fields.MaxAmount}}), core.InvalidRequest, "paid")
}

func TestClaimRequiresFreeBookingAndUnclaimRequiresOwner(t *testing.T) {
	f := fixture()
	other := companion(f)
	r := save(t, f, core.Data{"title": "雾川"})
	reject(t, f, f.Request(), editCommand("unclaimBooking", r, nil), core.Forbidden, "")
	claimed := run(t, f, other, editCommand("claimBooking", r, nil), 200)
	r = f.Image.Records[r.Key]
	if r.Data["assignee_member_id"] != other.Actor.MemberID || r.By != other.Actor.MemberID ||
		r.Version != 2 || !reflect.DeepEqual(claimed.Body, r.Public()) {
		t.Fatal(claimed)
	}
	reject(t, f, f.Request(), editCommand("claimBooking", r, nil), core.RuleViolation, "booking_already_claimed")
	reject(t, f, f.Request(), editCommand("unclaimBooking", r, nil), core.Forbidden, "")
	repeat := run(t, f, other, editCommand("claimBooking", r, core.Data{}), 200)
	r = f.Image.Records[r.Key]
	if r.Version != 3 || core.Object(repeat.Body)["assignee_member_id"] != other.Actor.MemberID {
		t.Fatal(repeat)
	}
	dropped := run(t, f, other, editCommand("unclaimBooking", r, core.Data{}), 200)
	r = f.Image.Records[r.Key]
	if r.Version != 4 || r.Data["assignee_member_id"] != nil || r.By != other.Actor.MemberID || !reflect.DeepEqual(dropped.Body, r.Public()) {
		t.Fatal(dropped)
	}
}

func TestMarkBookedClaimsOnlyUnassignedAndDistinguishesNullFromOmitted(t *testing.T) {
	f := fixture()
	other := companion(f)
	r := save(t, f, core.Data{"title": "雾川", "free_cancel_until": "2026-12-27"})
	mark := func(req changes.Request, in core.Data) core.Data {
		t.Helper()
		got := run(t, f, req, editCommand("markBookingBooked", r, in), 200)
		r = f.Image.Records[r.Key]
		body := core.Object(got.Body)
		if body["status"] != "booked" || body["assignee_member_id"] != other.Actor.MemberID ||
			body["updated_by_member_id"] != req.Actor.MemberID || body["free_cancel_until"] != "2026-12-27" ||
			body["expense_id"] != nil || len(f.Delta.Ops) != 1 || f.Delta.Ops[0].After.Key != r.Key {
			t.Fatalf("unexpected booking or extra write: %+v", got)
		}
		return body
	}
	paid := core.Data{"amount": 1200, "currency": "JPY"}
	mark(other, core.Data{"paid": paid, "confirmation_no": "示例之旅"})
	d := mark(f.Request(), nil)
	if !reflect.DeepEqual(core.Object(d["paid"]), core.Clone(paid)) || d["confirmation_no"] != "示例之旅" {
		t.Fatal(d)
	}
	d = mark(f.Request(), core.Data{"paid": nil, "confirmation_no": nil})
	if d["paid"] != nil || d["confirmation_no"] != nil {
		t.Fatal(d)
	}
}

func TestCorruptBookingFailsClosedWithSafeDiagnostic(t *testing.T) {
	f := fixture()
	r := save(t, f, fullInput(f))
	r.Data["paid"] = core.Data{"currency": "JPY", "amount": -1}
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		rows, readErr := List(v)
		if rows != nil {
			t.Fatal("corrupt payment returned to reader")
		}
		return readErr
	})
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("want invalid stored data, got %v", err)
	}
	var logs bytes.Buffer
	diagnostic.Failure(diagnostic.New(&logs, slog.LevelInfo, "", ""), "handle request", err)
	var line struct {
		Modules, Steps []string
		Reason         string
	}
	if decodeErr := json.Unmarshal(logs.Bytes(), &line); decodeErr != nil || !slices.Equal(line.Modules, []string{"changes", "bookings"}) ||
		!slices.Equal(line.Steps, []string{"read book", "read booking"}) || line.Reason != "invalid argument" {
		t.Fatal("incomplete failure context")
	}
	for _, private := range []string{"示例之旅", "雾川", "星原", f.Actor.UserID, f.Actor.MemberID, f.BookID, r.ID} {
		if strings.Contains(logs.String(), private) {
			t.Fatal("diagnostic leaked private content")
		}
	}
	t.Log(logs.String())
	for _, version := range []int64{r.Version, r.Version + 1} {
		before := f.Image
		cmd := changes.Command{Name: "patchBooking", Target: r.ID, Version: &version, Input: core.Data{"note": "雾川"}}
		if _, execErr := f.Engine.Execute(t.Context(), f.Request(), cmd); !errors.Is(execErr, fs.ErrInvalid) || f.Image != before {
			t.Fatalf("invalid record was accepted or returned in a conflict: %v", execErr)
		}
	}
}
func TestBookingCreationUsesOnlyServerReservations(t *testing.T) {
	f := fixture()
	cmd := changes.Command{Name: "createBooking", Input: core.Data{"title": "星原"}, ReservedID: core.NewID()}
	result := run(t, f, f.Request(), cmd, 201)
	if core.Object(result.Body)["id"] != cmd.ReservedID {
		t.Fatal("lost batch reference")
	}
	cmd.ReservedID = ""
	cmd.Input["id"] = core.NewID()
	_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
	if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != core.InvalidRequest {
		t.Fatal("accepted client-selected ID")
	}
}
