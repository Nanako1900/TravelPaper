package itinerary

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
)

func afterInput(after any) changes.Command {
	cmd := createInput(core.Data{"after": after, "time": core.Data{"kind": "exact", "start": "23:59"}})
	cmd.ReservedID = core.NewID()
	return cmd
}

func TestCreateAfterDistinguishesFirstNamedAndAutomaticWithoutPersistingIntent(t *testing.T) {
	f := fixture()
	a, b := at(t, f, first, "08:00"), at(t, f, first, "18:00")
	auto := at(t, f, first, "12:00")
	expectOrder(t, f, first, a, auto, b)
	before := []core.Record{itemRow(f, a), itemRow(f, b), itemRow(f, auto)}
	start := afterInput(nil)
	middle := afterInput(a)
	end := afterInput(b)
	end.Input["time"] = core.Data{"kind": "exact", "start": "01:00"}
	for _, c := range []changes.Command{start, middle, end} {
		input := core.Clone(c.Input)
		result := run(t, f, c)
		if idOf(result) != c.ReservedID || !reflect.DeepEqual(core.Clone(c.Input), input) {
			t.Fatal("reserved ID or command input changed")
		}
		ops := f.Image.Groups[result.GroupID].Ops
		if len(ops) != 1 || ops[0].Action != "create" || ops[0].After.Version != 1 {
			t.Fatal("extra movement recorded")
		}
		for _, d := range []core.Data{core.Object(result.Body), itemRow(f, c.ReservedID).Data, ops[0].After.Data} {
			if _, exists := d["after"]; exists {
				t.Fatal("insertion hint leaked into stored or rendered item")
			}
		}
		for _, field := range ops[0].Fields {
			if field.String("name") == "after" {
				t.Fatal("insertion hint became an editable field")
			}
		}
	}
	expectOrder(t, f, first, start.ReservedID, a, middle.ReservedID, auto, b, end.ReservedID)
	for _, row := range before {
		if !reflect.DeepEqual(row, itemRow(f, row.ID)) {
			t.Fatal("explicit insertion edited an existing item")
		}
	}
	reject(t, f, command("patchItem", a, 1, core.Data{"after": nil}), core.Invalid("body"))
}

func TestCreateAfterRejectsUnavailableAnchorsAndMalformedIDsAtomically(t *testing.T) {
	f := fixture()
	crossDay := at(t, f, second, "")
	gone := at(t, f, first, "")
	run(t, f, command("deleteItem", gone, 1, nil))
	foreign := f.Seed("item", "", core.Data{"date": first, "sort": "a"})
	foreign.BookID = core.NewID()
	f.Image.Records[foreign.Key] = foreign
	for _, value := range []any{"", 1, false, "星原", core.Data{"ref": "slot"}} {
		reject(t, f, afterInput(value), core.Invalid("after"))
	}
	for _, id := range []string{crossDay, gone, foreign.ID, core.NewID()} {
		reject(t, f, afterInput(id), core.Rule("invalid_move_target"))
	}
	self := afterInput(nil)
	self.Input["after"] = self.ReservedID
	reject(t, f, self, core.Rule("invalid_move_target"))
	expectOrder(t, f, first)
	expectOrder(t, f, second, crossDay)
}

func afterRoute(t *testing.T, f *testkit.Fixture, from, to any) core.Record {
	t.Helper()
	result, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "upsertLeg", Input: core.Data{"date": first, "from_item_id": from, "to_item_id": to, "mode": "walk"}})
	if err != nil || result.Status != 201 {
		t.Fatal("create route", err)
	}
	return f.Image.Records[core.Key{Kind: "leg", ID: idOf(result)}]
}

func TestCreateAfterRemovesOnlyTheDisplacedLegAndRevertsInOneGroup(t *testing.T) {
	f := fixture()
	legs.Register(f.Engine)
	a, b := at(t, f, first, "08:00"), at(t, f, first, "18:00")
	firstLeg, mid, lastLeg := afterRoute(t, f, nil, a), afterRoute(t, f, a, b), afterRoute(t, f, b, nil)
	result := run(t, f, afterInput(a))
	expectOrder(t, f, first, a, idOf(result), b)
	if f.Image.Records[mid.Key].DeletedAt == nil || len(f.Image.Trash) != 1 {
		t.Fatal("wrong route removal")
	}
	revert(t, f, result.GroupID, "reverted", "reverted")
	expectOrder(t, f, first, a, b)
	if f.Image.Records[mid.Key].DeletedAt != nil || f.Image.Records[mid.Key].Version != 3 {
		t.Fatal("missing original route")
	}
	for _, r := range []core.Record{firstLeg, lastLeg} {
		if !reflect.DeepEqual(f.Image.Records[r.Key], r) {
			t.Fatal("changed an unrelated route")
		}
	}
}
