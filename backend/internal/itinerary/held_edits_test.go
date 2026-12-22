package itinerary

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/bookings"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/days"
)

// Each call in a conversation reads the committed book, including its version.
func holdCalls(t *testing.T, f *testkit.Fixture, req changes.Request, commands ...changes.Command) string {
	t.Helper()
	var group string
	for i, cmd := range commands {
		result, err := f.Engine.Execute(t.Context(), req, cmd)
		if err != nil || result.Status != 202 || i > 0 && result.GroupID != group {
			t.Fatalf("%s did not join the held group: status %d, err %v", cmd.Name, result.Status, err)
		}
		group = result.GroupID
		equalJSON(t, result.Body, core.Data{"status": "held", "change_set_id": group})
	}
	return group
}

func approveAll(t *testing.T, f *testkit.Fixture, id string) {
	t.Helper()
	pending := f.Image.Groups[id].Pending
	body := core.Object(run(t, f, changes.Command{Name: "confirmChangeSet", Target: id}).Body)
	applied := f.Image.Groups[id].Ops
	if body["status"] != "applied" || body["skipped"] != nil || len(applied) != len(pending) {
		t.Fatalf("applied %d of %d, skipped %#v", len(applied), len(pending), body["skipped"])
	}
	for i, op := range applied {
		if op.ID != pending[i].ID || op.Seq != i+1 || op.InsertAfter != nil {
			t.Fatal("approval changed operation identity, order or retained temporary placement metadata")
		}
	}
}

func TestHeldEditsMergeOnlyChangesAndRevertTheRealIntermediateVersions(t *testing.T) {
	f := fixture()
	item := idOf(run(t, f, createInput(core.Data{"place": core.Data{"name": "雾川", "address": "示例街"}})))
	initial := itemRow(f, item)
	group := holdCalls(t, f, orderRequest(f, true),
		command("patchItem", item, 1, core.Data{"title": "星原", "place": core.Data{"name": "星原"}}),
		command("patchItem", item, 1, core.Data{"note": "示例备注", "place": core.Data{"address": nil}}),
		command("patchItem", item, 1, core.Data{"title": "星原站"}))
	if !reflect.DeepEqual(itemRow(f, item), initial) {
		t.Fatal("proposals changed the live item")
	}
	approveAll(t, f, group)
	row := itemRow(f, item)
	place := core.Object(row.Data["place"])
	if row.Version != 4 || row.Data["title"] != "星原站" || row.Data["note"] != "示例备注" || place["name"] != "星原" || place["address"] != nil {
		t.Fatalf("lost an approved edit: %#v", row.Data)
	}
	ops := f.Image.Groups[group].Ops
	for i, op := range ops {
		if op.Before == nil || op.Before.Version != int64(i+1) || op.After.Version != int64(i+2) ||
			i > 0 && !reflect.DeepEqual(*op.Before, ops[i-1].After) {
			t.Fatal("journal lost an intermediate version", i)
		}
	}
	equalJSON(t, ops[2].Fields, []core.Data{{"name": "title", "before": "星原", "after": "星原站"}})
	revert(t, f, group, "reverted", "reverted", "reverted")
	equalJSON(t, itemRow(f, item).Data, initial.Data)
}

func TestHeldEditsCombineSeparateCallsWithBatchVersionsAndLinkedBooking(t *testing.T) {
	f := fixture()
	bookings.Register(f.Engine)
	item := at(t, f, first, "")
	req := orderRequest(f, true)
	group := holdCalls(t, f, req, command("patchItem", item, 1, core.Data{"title": "星原"}))
	batch := []changes.Command{
		command("patchItem", item, 1, core.Data{"note": "示例备注"}),
		command("patchItem", item, 2, core.Data{"highlight": true}),
		{Name: "createBooking", Input: core.Data{"item_id": item, "title": "星原"}},
	}
	result, err := f.Engine.ApplyChanges(t.Context(), req, batch, "")
	if err != nil || result.Status != 202 || result.GroupID != group {
		t.Fatal("batch did not join the previous group", err)
	}
	approveAll(t, f, group)
	got := get(t, f, item)
	if got["title"] != "星原" || got["note"] != "示例备注" || !got.Bool("highlight") || !got.Bool("needs_booking") || itemRow(f, item).Version != 5 {
		t.Fatal("edits or booking projection lost", got)
	}
	ops := f.Image.Groups[group].Ops
	if len(ops) != 5 || len(ops[4].Fields) != 1 || ops[4].Fields[0]["_source"] != ops[3].ID {
		t.Fatal("booking projection lost its dependency")
	}
	revert(t, f, group, "reverted", "reverted", "reverted", "reverted", "reverted")
	if get(t, f, item).Bool("needs_booking") {
		t.Fatal("undo left a booking behind")
	}
}

func TestHeldEditsRespectExternalVersionAndKeepIndependentEdits(t *testing.T) {
	f := fixture()
	item, other := at(t, f, first, ""), at(t, f, second, "")
	group := holdCalls(t, f, orderRequest(f, true),
		command("patchItem", item, 1, core.Data{"title": "星原"}),
		command("patchItem", item, 1, core.Data{"note": "示例备注"}),
		command("patchItem", other, 1, core.Data{"highlight": true}))
	peer := changes.Request{Actor: core.Actor{Via: core.Web, UserID: core.NewID()}, BookID: f.BookID}
	f.Seed("member", "", core.Data{"status": "active", "_user_id": peer.Actor.UserID, "name": "团团"})
	if _, err := f.Engine.Execute(t.Context(), peer, command("patchItem", item, 1, core.Data{"title": "示例之旅"})); err != nil {
		t.Fatal(err)
	}
	before := itemRow(f, item)
	pending := f.Image.Groups[group].Pending
	body := core.Object(run(t, f, changes.Command{Name: "confirmChangeSet", Target: group}).Body)
	equalJSON(t, body["skipped"], []core.Data{
		{"op_id": pending[0].ID, "outcome": "skipped", "reason": "changed_since"},
		{"op_id": pending[1].ID, "outcome": "skipped", "reason": "changed_since"},
	})
	if !reflect.DeepEqual(before, itemRow(f, item)) || !itemRow(f, other).Data.Bool("highlight") {
		t.Fatal("approval overwrote another writer or blocked an unrelated item")
	}
}

func TestHeldEditsRevalidateTheMergedDocument(t *testing.T) {
	f := fixture()
	item := idOf(run(t, f, createInput(core.Data{"time": core.Data{"kind": "range", "start": "09:00", "end": "12:00"}})))
	group := holdCalls(t, f, orderRequest(f, true),
		command("patchItem", item, 1, core.Data{"time": core.Data{"start": "11:00"}}),
		command("patchItem", item, 1, core.Data{"time": core.Data{"end": "10:00"}}))
	secondID := f.Image.Groups[group].Pending[1].ID
	body := core.Object(run(t, f, changes.Command{Name: "confirmChangeSet", Target: group}).Body)
	equalJSON(t, body["skipped"], []core.Data{{"op_id": secondID, "outcome": "skipped", "reason": "changed_since"}})
	equalJSON(t, itemRow(f, item).Data["time"], core.Data{"kind": "range", "start": "11:00", "end": "12:00"})
}

func TestHeldEditsMergeTwoVersionZeroDayPatches(t *testing.T) {
	f := fixture()
	days.Register(f.Engine)
	group := holdCalls(t, f, orderRequest(f, true),
		command("patchDay", first, 0, core.Data{"city": "雾川"}),
		command("patchDay", first, 0, core.Data{"title": "示例之旅"}))
	approveAll(t, f, group)
	day := f.Image.Records[core.Key{Kind: "day", ID: first}]
	if day.Version != 2 || day.Data["city"] != "雾川" || day.Data["title"] != "示例之旅" || f.Image.Groups[group].Ops[1].Action != "update" {
		t.Fatal("day defaults erased an earlier edit", day)
	}
}

func TestHeldEditsRespectExplicitResetsToCommittedValues(t *testing.T) {
	f := fixture()
	item := idOf(run(t, f, createInput(core.Data{"place": core.Data{"name": "雾川"}})))
	req := orderRequest(f, true)
	id := holdCalls(t, f, req, command("patchItem", item, 1, core.Data{
		"highlight": true, "note": "示例备注", "place": core.Data{"name": "星原", "address": "示例街"},
	}))
	r, err := f.Engine.ApplyChanges(t.Context(), req, []changes.Command{
		command("patchItem", item, 1, core.Data{"highlight": false, "note": nil, "place": core.Data{"address": nil}}),
	}, "")
	if err != nil || r.GroupID != id {
		t.Fatal("failed to append explicit reset", err)
	}
	approveAll(t, f, id)
	row := itemRow(f, item)
	place := core.Object(row.Data["place"])
	if row.Data["highlight"] != false || row.Data["note"] != nil || place["name"] != "星原" || place["address"] != nil {
		t.Fatal("lost an explicit reset or reverted the unmentioned place name", row.Data)
	}
}

func TestHeldEditsPreserveSelectedCandidateAndShiftCurrentStay(t *testing.T) {
	f := fixture()
	created := core.Object(run(t, f, createInput(staySlot())).Body)
	item := created.String("id")
	selected := options(t, created)[1].String("id")
	run(t, f, command("chooseCandidate", item, 1, core.Data{"candidate_id": selected}))
	group := holdCalls(t, f, orderRequest(f, true),
		command("patchItem", item, 2, core.Data{"title": "示例住处"}),
		command("patchItem", item, 2, core.Data{"note": "示例备注", "stay": core.Data{"check_out_date": second}}),
		command("moveItem", item, 2, core.Data{"date": second}),
		command("moveItem", item, 2, core.Data{"date": first}))
	approveAll(t, f, group)
	ops := f.Image.Groups[group].Ops
	for i, dates := range [][2]string{{second, third}, {first, second}} {
		d := ops[i+2].After.Data
		stay := core.Object(d["stay"])
		if d["title"] != "示例住处" || d["note"] != "示例备注" || d["date"] != dates[0] ||
			stay["check_in_date"] != dates[0] || stay["check_out_date"] != dates[1] {
			t.Fatal("move lost an earlier edit or changed the length of the stay", d)
		}
		equalJSON(t, core.Object(candidateList(d)[1])["stay"], stay)
	}
}

func TestHeldEditsReorderRetainsPriorTextAndChecksAllRetainedLegs(t *testing.T) {
	s := newPairSwap(t)
	req := orderRequest(s.Fixture, true)
	item := s.before[0]
	group := holdCalls(t, s.Fixture, req,
		command("patchItem", item, itemRow(s.Fixture, item).Version, core.Data{"note": "示例备注"}),
		s.reorderRequest())
	approveAll(t, s.Fixture, group)
	s.check(t, true, 2)
	if itemRow(s.Fixture, item).Data["note"] != "示例备注" {
		t.Fatal("reordering erased the text edit")
	}
}

func TestHeldEditsMergeBeforeAndAfterInLegacyProposals(t *testing.T) {
	f := fixture()
	id := at(t, f, first, "")
	item := itemRow(f, id)
	group := f.Propose(item, "title", "星原")
	ops := f.Image.Groups[group].Pending
	next := core.Clone(ops[0])
	next.ID, next.Seq = core.NewID(), 2
	next.After = core.Clone(item)
	next.After.Data["note"] = "示例备注"
	next.Fields = []core.Data{{"name": "note", "before": nil, "after": "示例备注"}}
	f.Image.Groups[group].Pending = append(ops, next)
	approveAll(t, f, group)
	row := itemRow(f, id)
	if row.Version != 3 || row.Data["title"] != "星原" || row.Data["note"] != "示例备注" {
		t.Fatal("legacy held documents were replayed as replacements", row)
	}
}
