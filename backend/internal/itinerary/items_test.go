package itinerary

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

const (
	first  = "2028-02-27"
	second = "2028-02-28"
	third  = "2028-02-29"
	fourth = "2028-03-01"
	last   = "2028-03-02"
)

func fixture() *testkit.Fixture {
	f := testkit.New()
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "start_date": first, "end_date": last})
	Register(f.Engine)
	return f
}

func createInput(input core.Data) changes.Command {
	return changes.Command{Name: "createItem", Input: fields.Merge(core.Data{"title": "雾川", "date": first}, input)}
}

func command(name, id string, version int64, input core.Data) changes.Command {
	return changes.Command{Name: name, Target: id, Version: &version, Input: input}
}

func run(t *testing.T, f *testkit.Fixture, c changes.Command) changes.Result {
	t.Helper()
	r, err := f.Engine.Execute(t.Context(), f.Request(), c)
	if err != nil {
		var problem *core.Error
		if errors.As(err, &problem) {
			t.Fatalf("%s: %s %v %s", c.Name, problem.Code, problem.Fields, problem.Rule)
		}
		t.Fatal(err)
	}
	want := 200
	switch c.Name {
	case "createItem":
		want = 201
	case "deleteItem":
		want = 204
		if r.Body != nil {
			t.Fatal("delete returned a body")
		}
	}
	if r.Status != want || (c.Name != "revertChangeSet" && r.GroupID == "") {
		t.Fatalf("%s: status %d (want %d), group %s", c.Name, r.Status, want, r.GroupID)
	}
	return r
}

func idOf(result changes.Result) string { return core.Object(result.Body).String("id") }

func assertProblem(t *testing.T, err error, want error) core.Error {
	t.Helper()
	got, ok := errors.AsType[*core.Error](err)
	expected, domain := errors.AsType[*core.Error](want)
	if !ok || !domain || got.Code != expected.Code || !slices.Equal(got.Fields, expected.Fields) || got.Rule != expected.Rule {
		t.Fatalf("got %#v (wrapped in %v), want %#v", got, err, expected)
	}
	return *got
}

func reject(t *testing.T, f *testkit.Fixture, c changes.Command, want error) core.Error {
	t.Helper()
	before := f.Image
	_, err := f.Engine.Execute(t.Context(), f.Request(), c)
	problem := assertProblem(t, err, want)
	if f.Image != before {
		t.Fatal("rejected write committed")
	}
	return problem
}

func read(t *testing.T, f *testkit.Fixture, fn func(*changes.View)) {
	t.Helper()
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		fn(v)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, f *testkit.Fixture, id string) core.Data {
	t.Helper()
	var d core.Data
	read(t, f, func(v *changes.View) {
		var err error
		if d, err = Get(v, id); err != nil {
			t.Fatal(err)
		}
	})
	return d
}

func itemRow(f *testkit.Fixture, id string) core.Record {
	return f.Image.Records[core.Key{Kind: "item", ID: id}]
}

func equalJSON(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(core.Clone(got), core.Clone(want)) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestCreateDefaultsReadAndProjectedConflict(t *testing.T) {
	f := fixture()
	created := run(t, f, createInput(nil))
	body := core.Object(created.Body)
	id := idOf(created)
	if !core.ValidID(id) || !fields.String(body["sort"], maxKeyLength) ||
		body["created_at"] == nil || body["created_at"] != body["updated_at"] {
		t.Fatal("invalid generated metadata")
	}
	want := core.Data{
		"id": id, "book_id": f.BookID, "version": 1, "updated_by_member_id": f.Actor.MemberID,
		"created_at": body["created_at"], "updated_at": body["updated_at"], "sort": body["sort"],
		"title": "雾川", "type": "other", "date": first, "time": core.Data{"kind": "none"},
		"note": nil, "links": []any{}, "place": nil, "estimate": nil, "estimate_per_person": false,
		"participant_ids": []any{}, "needs_booking": false, "highlight": false, "stay": nil,
		"transport": nil, "cover_photo_id": nil, "booking_id": nil, "attachment_ids": []any{},
	}
	equalJSON(t, body, want)
	equalJSON(t, get(t, f, id), want)
	updated := run(t, f, command("patchItem", id, 1, core.Data{"title": "星原", "needs_booking": true}))
	current := core.Object(updated.Body)
	if current["title"] != "星原" || current["version"] != json.Number("2") || current["updated_by_member_id"] != f.Actor.MemberID ||
		!current.Bool("needs_booking") || !core.ValidID(current.String("booking_id")) {
		t.Fatal("missing updated fields or version")
	}
	for _, name := range []string{"patchItem", "deleteItem", "moveItem"} {
		stale := command(name, id, 1, core.Data{"_user_id": nil})
		err := reject(t, f, stale, &core.Error{Code: core.VersionConflict})
		equalJSON(t, err.Current, current)
		stale.Version = nil
		reject(t, f, stale, core.Invalid("If-Match"))
		stale.Target = core.NewID()
		reject(t, f, stale, &core.Error{Code: core.NotFound})
	}
}

func TestForeignActorAndInvisibleItemsReturnNotFound(t *testing.T) {
	f := fixture()
	id := idOf(run(t, f, createInput(nil)))
	guest := core.Actor{UserID: core.NewID(), MemberID: f.Actor.MemberID, Via: core.Web}
	other := f.Seed("member", "", core.Data{"_user_id": guest.UserID, "status": "active"})
	other.BookID = core.NewID()
	f.Image.Records[other.Key] = other
	req := f.Request()
	req.Actor = guest
	notFound := &core.Error{Code: core.NotFound}
	for _, c := range []changes.Command{
		createInput(nil), command("patchItem", id, 1, core.Data{"title": "星原"}),
		command("deleteItem", id, 1, nil), command("moveItem", id, 1, core.Data{"date": second}),
	} {
		_, err := f.Engine.Execute(t.Context(), req, c)
		assertProblem(t, err, notFound)
	}
	err := f.Engine.Read(t.Context(), guest, f.BookID, func(_ *changes.View) error {
		t.Fatal("foreign actor reached the book")
		return nil
	})
	assertProblem(t, err, notFound)
	row := itemRow(f, id)
	row.BookID = other.BookID
	f.Image.Records[row.Key] = row
	read(t, f, func(v *changes.View) {
		d, getErr := Get(v, id)
		assertProblem(t, getErr, notFound)
		if d != nil {
			t.Error("foreign item exposed")
		}
	})
	reject(t, f, command("patchItem", id, 1, core.Data{"title": "星原"}), notFound)
}

func TestItemPositionDiagnosticOmitsPrivateContent(t *testing.T) {
	f := fixture()
	id := idOf(run(t, f, createInput(core.Data{"title": "星原", "note": "团团"})))
	r := itemRow(f, id)
	r.Data["sort"] = strings.Repeat("雾川", 200)
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		_, getErr := Get(v, r.ID)
		return getErr
	})
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("missing typed cause %v", err)
	}
	var out bytes.Buffer
	diagnostic.Failure(diagnostic.New(&out, slog.LevelInfo, "", ""), "getItem", err)
	var line core.Data
	if decodeErr := core.Decode(out.Bytes(), &line); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	equalJSON(t, line["modules"], []string{"changes", "itinerary"})
	equalJSON(t, line["steps"], []string{"read book", "read item position"})
	if line["reason"] != "invalid argument" || strings.ContainsAny(out.String(), "星原团雾川") || strings.Contains(out.String(), r.ID) {
		t.Fatal("unexpected reason or private log data")
	}
	t.Log(out.String())
}

func TestProjectionAllowsOnlyItemFieldsAndRejectsCorruptStoredLink(t *testing.T) {
	f := fixture()
	id := at(t, f, first, "")
	before := get(t, f, id)
	d := itemRow(f, id).Data
	d["unknown"], d["_user_id"] = "团团", core.NewID()
	d["needs_booking"], d["booking_id"], d["attachment_ids"] = true, core.NewID(), []string{core.NewID()}
	equalJSON(t, get(t, f, id), before)
	d["links"] = []any{core.Data{"label": "星原", "url": "javascript:0"}}
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		_, getErr := Get(v, id)
		return getErr
	})
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("corrupt link reached item: %v", err)
	}
	_, err = f.Engine.Execute(t.Context(), f.Request(), command("patchItem", id, 0, core.Data{"title": "星原"}))
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("malformed version conflict: %v", err)
	}
}
