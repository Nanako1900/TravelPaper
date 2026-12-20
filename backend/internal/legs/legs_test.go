package legs

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const (
	firstDate = "2026-12-01"
	date      = "2026-12-02"
	lastDate  = "2026-12-03"
	override  = "https://example.invalid/route"
)

type trip struct {
	*testkit.Fixture
	first, last core.Record
}

func example() *trip {
	f := testkit.New()
	Register(f.Engine)
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "start_date": firstDate, "end_date": lastDate})
	a := f.Seed("item", "", core.Data{
		"date": date, "sort": "A", "place": core.Data{"name": "雾川"},
		"time": core.Data{"kind": "range", "start": "21:00", "end": "22:00"},
	})
	b := f.Seed("item", "", core.Data{
		"date": date, "sort": "C", "place": core.Data{"name": "星原"},
		"time": core.Data{"kind": "exact", "start": "22:30"},
	})
	return &trip{f, a, b}
}

func put(from, to any) changes.Command {
	return changes.Command{Name: "upsertLeg", Input: core.Data{
		"date": date, "from_item_id": from, "to_item_id": to, "mode": "bus",
	}}
}

func (f *trip) route() changes.Command { return put(f.first.ID, f.last.ID) }

func (f *trip) write(t *testing.T, cmd changes.Command, status int) changes.Result {
	t.Helper()
	res, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
	if err != nil || res.Status != status || !core.ValidID(res.GroupID) {
		domain, _ := errors.AsType[*core.Error](err)
		t.Fatalf("%s: result %+v, error %v (%+v), want %d and change set", cmd.Name, res, err, domain, status)
	}
	return res
}

func (f *trip) reject(t *testing.T, req changes.Request, cmd changes.Command, want core.Error) {
	t.Helper()
	before := f.Image
	res, err := f.Engine.Execute(t.Context(), req, cmd)
	domain, ok := errors.AsType[*core.Error](err)
	if !ok || !reflect.DeepEqual(*domain, want) || before != f.Image || res != (changes.Result{}) {
		t.Fatalf("%s: result %+v, error %v (%+v), want %+v and no changes", cmd.Name, res, err, domain, want)
	}
}

func invalid(field string) core.Error {
	return core.Error{Code: core.InvalidRequest, Fields: []string{field}}
}

func (f *trip) add(t *testing.T, cmd changes.Command) core.Record {
	t.Helper()
	res := f.write(t, cmd, 201)
	return f.Image.Records[core.Key{Kind: "leg", ID: core.Object(res.Body).String("id")}]
}

func change(r core.Record, input core.Data) changes.Command {
	return changes.Command{Name: "patchLeg", Target: r.ID, Version: &r.Version, Input: input}
}

func erase(r core.Record) changes.Command {
	return changes.Command{Name: "deleteLeg", Target: r.ID, Version: &r.Version}
}

func TestCreateStoresOnlyInputsAndProjectsCompleteLeg(t *testing.T) {
	f := example()
	cmd := f.route()
	res := f.write(t, cmd, 201)
	id := core.Object(res.Body).String("id")
	now := f.Last.Now
	want := core.Clone(core.Data{
		"id": id, "book_id": f.BookID, "created_at": now, "updated_at": now,
		"updated_by_member_id": f.Actor.MemberID, "version": 1, "date": date,
		"from_item_id": f.first.ID, "to_item_id": f.last.ID, "mode": "bus", "line": nil,
		"minutes": nil, "cost": nil, "cost_per_person": false, "note": nil,
		"maps_url": "https://www.google.com/maps/dir/?api=1&origin=%E9%9B%BE%E5%B7%9D&destination=%E6%98%9F%E5%8E%9F&travelmode=transit",
	})
	if !core.ValidID(id) || !reflect.DeepEqual(res.Body, want) {
		t.Fatalf("got %+v, want %+v", res.Body, want)
	}
	g := f.Image.Groups[res.GroupID]
	if g == nil || len(g.Ops) != 1 || g.Summary != nil || g.Ops[0].Action != "create" || g.Ops[0].Before != nil {
		t.Fatalf("create group %+v", g)
	}
	stored := g.Ops[0].After
	expected := maps.Clone(cmd.Input)
	maps.Copy(expected, core.Data{"line": nil, "minutes": nil, "cost": nil, "cost_per_person": false, "note": nil, "maps_url": nil})
	if stored.ID != id || !reflect.DeepEqual(stored.Data, expected) || !reflect.DeepEqual(f.Image.Records[stored.Key], stored) {
		t.Fatalf("stored %+v, want %+v", stored, expected)
	}
}

func TestUpsertPreservesOmittedOptionsAndClearsExplicitNulls(t *testing.T) {
	f := example()
	cmd := f.route()
	maps.Copy(cmd.Input, core.Data{
		"minutes": 1440, "cost": core.Data{"currency": "JPY", "amount": 100}, "cost_per_person": true,
		"note": strings.Repeat("雾", 500), "maps_url": override, "line": strings.Repeat("雾", 100),
	})
	old := f.add(t, cmd)
	next := f.route()
	next.Version, next.Input["mode"] = &old.Version, "walk"
	res := f.write(t, next, 200)
	want := old.Public()
	want["mode"], want["version"], want["updated_at"] = "walk", json.Number("2"), f.Last.Now
	if !reflect.DeepEqual(res.Body, core.Clone(want)) {
		t.Fatalf("preservation: %+v, want %+v", res.Body, want)
	}
	ops := f.Image.Groups[res.GroupID].Ops
	if len(ops) != 1 || ops[0].Action != "update" || !reflect.DeepEqual(ops[0].Before, &old) ||
		!reflect.DeepEqual(ops[0].Fields, []core.Data{{"name": "mode", "before": "bus", "after": "walk"}}) {
		t.Fatalf("expected only mode change, got %+v", ops)
	}
	next.Version = &ops[0].After.Version
	for _, k := range []string{"line", "minutes", "cost", "note", "maps_url"} {
		next.Input[k] = nil
	}
	next.Input["cost_per_person"] = false
	body := core.Object(f.write(t, next, 200).Body)
	if body["line"] != nil || body["minutes"] != nil || body["cost"] != nil || body["note"] != nil || body["cost_per_person"] != false ||
		!strings.HasSuffix(body.String("maps_url"), "&travelmode=walking") || f.Image.Records[old.Key].Data["maps_url"] != nil {
		t.Fatal(body)
	}
}

func TestPatchMergesMoneyAndClearsAnOverride(t *testing.T) {
	f := example()
	cmd := f.route()
	cmd.Input["cost"], cmd.Input["maps_url"] = core.Data{"currency": "JPY", "amount": 123}, override
	leg := f.add(t, cmd)
	update := change(leg, core.Data{"cost": core.Data{"amount": json.Number("9007199254740991")}, "minutes": 0})
	body := core.Object(f.write(t, update, 200).Body)
	if !reflect.DeepEqual(core.Object(body["cost"]), core.Data{"currency": "JPY", "amount": json.Number("9007199254740991")}) ||
		body["maps_url"] != override || body["minutes"] != json.Number("0") {
		t.Fatal(body)
	}
	leg = f.Image.Records[leg.Key]
	update = change(leg, core.Data{"cost": core.Data{"currency": "CNY"}, "maps_url": nil, "mode": "taxi", "note": " "})
	body = core.Object(f.write(t, update, 200).Body)
	if !reflect.DeepEqual(core.Object(body["cost"]), core.Data{"currency": "CNY", "amount": json.Number("9007199254740991")}) ||
		!strings.HasSuffix(body.String("maps_url"), "&travelmode=driving") || body["note"] != " " {
		t.Fatal(body)
	}
	update = change(f.Image.Records[leg.Key], core.Data{"cost": nil, "note": nil, "minutes": nil})
	if body = core.Object(f.write(t, update, 200).Body); body["cost"] != nil || body["note"] != nil || body["minutes"] != nil {
		t.Fatal(body)
	}
}

func TestExistingLegRequiresCurrentVersionForAllEdits(t *testing.T) {
	f := example()
	leg := f.add(t, f.route())
	second := f.Seed("member", "", core.Data{"name": "小禾", "status": "active", "_user_id": core.NewID()})
	req := f.Request()
	req.Actor.UserID = second.Data.String("_user_id")
	res, err := f.Engine.Execute(t.Context(), req, change(leg, core.Data{"minutes": 15}))
	got := core.Object(res.Body)
	if err != nil || got["version"] != json.Number("2") || got["updated_by_member_id"] != second.ID || got["minutes"] != json.Number("15") || got["maps_url"] == nil {
		t.Fatalf("current %+v, err %v", res, err)
	}
	for _, cmd := range []changes.Command{f.route(), change(leg, core.Data{"minutes": 5}), erase(leg)} {
		cmd.Version = nil
		f.reject(t, f.Request(), cmd, invalid("If-Match"))
		cmd.Version = &leg.Version
		f.reject(t, f.Request(), cmd, core.Error{Code: core.VersionConflict, Current: res.Body})
	}
	leg = f.Image.Records[leg.Key]
	f.write(t, erase(leg), 204)
	cmd := f.route()
	cmd.Version = &leg.Version
	for _, missing := range []changes.Command{cmd, change(leg, core.Data{"minutes": 3}), erase(leg)} {
		f.reject(t, f.Request(), missing, core.Error{Code: core.NotFound})
	}
}

func TestLegCommandsEnforceMembershipAuthenticationAndArchive(t *testing.T) {
	f := example()
	row := f.add(t, f.route())
	other := testkit.New()
	for _, cmd := range []changes.Command{put(nil, f.first.ID), change(row, core.Data{"minutes": 1}), erase(row)} {
		req := f.Request()
		req.Actor = other.Actor
		req.Actor.MemberID = f.Actor.MemberID
		f.reject(t, req, cmd, core.Error{Code: core.NotFound})
		req.Actor = core.Actor{}
		f.reject(t, req, cmd, core.Error{Code: core.Unauthenticated})
		book := f.Image.Records[core.Key{Kind: "book", ID: f.BookID}]
		book.Data["archived"] = true
		f.reject(t, f.Request(), cmd, core.Error{Code: core.BookArchived})
		book.Data["archived"] = false
	}
	foreign := example()
	leg := foreign.add(t, foreign.route())
	f.Image.Records[leg.Key] = leg
	for _, cmd := range []changes.Command{change(leg, core.Data{"minutes": 1}), erase(leg)} {
		f.reject(t, f.Request(), cmd, core.Error{Code: core.NotFound})
	}
}
