package catalog_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
)

func localRef(name string) core.Data { return core.Data{"ref": name} }
func declared(tool, name string, args core.Data) core.Data {
	d := op(tool, args)
	d["ref"] = name
	return d
}

func TestBatchResolvesPageBookingExpensePlacementAndNamedRoutes(t *testing.T) {
	f := newTrip()
	a, b := stop("a"), stop("b")
	core.Object(a["arguments"])["time"] = core.Data{"kind": "exact", "start": "17:00"}
	core.Object(b["arguments"])["time"] = core.Data{"kind": "period", "label": "noon"}
	core.Object(b["arguments"])["after"] = localRef("a")
	args := ops(a, b,
		op("set_leg", core.Data{"date": first, "mode": "metro", "line": "星原", "from_item_id": localRef("a"), "to_item_id": "$b"}),
		declared("upsert_booking", "task", core.Data{"title": "小禾", "item_id": localRef("b")}),
		op("upsert_booking", core.Data{"booking_id": "$task", "version": 1, "note": "$b"}),
		declared("upsert_page", "guide", core.Data{"title": "雾川", "body_md": "星原"}),
		op("upsert_page", core.Data{"page_id": localRef("guide"), "version": 1, "body_md": "$task"}),
		op("add_expense", core.Data{"item_id": "$a", "booking_id": localRef("task"), "amount": cost(200)}))
	results := rows(t, f.ok(t, "apply_changes", args, 200), "results", 8)
	firstID, lastID := results[0].String("id"), results[1].String("id")
	if !core.ValidID(firstID) || !core.ValidID(lastID) || firstID == lastID {
		t.Fatal("missing item ID")
	}
	leg := results[2]
	if leg["mode"] != "metro" || leg["line"] != "星原" || leg["from_item_id"] != firstID || leg["to_item_id"] != lastID {
		t.Fatal("bad connection")
	}
	task, guide, bill := results[4], results[6], results[7]
	if task["id"] != results[3]["id"] || task["item_id"] != lastID || task["note"] != "$b" || guide["id"] != results[5]["id"] || guide["body_md"] != "$task" {
		t.Fatal("upsert did not edit its declared target or substituted text")
	}
	if bill["item_id"] != firstID || bill["booking_id"] != task["id"] {
		t.Fatal("unresolved ledger references")
	}
	items := rows(t, f.ok(t, "get_day", core.Data{"date": first}, 200), "items", 2)
	if items[0]["id"] != firstID || items[1]["id"] != lastID {
		t.Fatal("after reference did not override time")
	}
}

func choices() []core.Data {
	return []core.Data{{"name": "阿树"}, {"name": "小禾", "ref": "roomB"}}
}

func TestCandidateCommandsUseTheItemVersionAndKeepLocalNamesOutOfStorage(t *testing.T) {
	f := newTrip()
	slot := declared("add_item", "slot", core.Data{"date": first, "title": "雾川", "type": "stay", "decide_by": second, "candidates": choices()})
	third := declared("add_candidate", "c", core.Data{"item_id": "$slot", "version": 1, "name": "团团", "stay": core.Data{"check_in_date": first, "check_out_date": second}})
	edit := op("update_candidate", core.Data{"item_id": localRef("slot"), "version": 2, "candidate_id": "$c", "note": "$c"})
	remove := op("remove_candidate", core.Data{"item_id": "$slot", "version": 3, "candidate_id": localRef("c")})
	photo := photoInput()
	photo["target"] = core.Data{"type": "candidate", "id": localRef("roomB")}
	choose := op("choose_candidate", core.Data{"item_id": "$slot", "version": 4, "candidate_id": localRef("roomB")})
	args := ops(slot, third, edit, remove, op("add_photo", photo), choose)
	before := core.Clone(args)
	result := rows(t, f.ok(t, "apply_changes", args, 200), "results", 6)
	if !reflect.DeepEqual(before, core.Clone(args)) {
		t.Fatal("mutated request")
	}
	id := result[0].String("id")
	for i, k := range []int{0, 1, 2, 3, 5} {
		number(t, result[k], "version", int64(i+1))
		if result[k]["id"] != id || result[k]["decide_by"] != second {
			t.Fatal("wrong candidate receipt")
		}
	}
	initial := rows(t, result[0], "candidates", 2)
	room := initial[1].String("id")
	if _, leaked := initial[1]["ref"]; leaked || !core.ValidID(room) || initial[0]["id"] == room || result[0]["undecided"] != true {
		t.Fatal("invalid candidate projection")
	}
	added := rows(t, result[1], "candidates", 3)[2]
	patched := rows(t, result[2], "candidates", 3)[2]
	if added["name"] != "团团" || core.Object(added["stay"])["check_out_date"] != second || patched["id"] != added["id"] || patched["note"] != "$c" {
		t.Fatal("added or edited the wrong candidate")
	}
	rows(t, result[3], "candidates", 2)
	picked := result[5]
	if picked["undecided"] != false || picked["chosen_candidate_id"] != room || picked["title"] != "小禾" || picked["cover_photo_id"] != result[4]["id"] || core.Object(result[4]["target"])["id"] != room {
		t.Fatal("choice or photo not projected")
	}
	stale := core.Data{"version": 4, "item_id": id, "candidate_id": nil}
	problem := f.refused(t, f.peer, "choose_candidate", stale, core.VersionConflict)
	if !reflect.DeepEqual(core.Clone[any](problem.Current), map[string]any(picked)) {
		t.Fatal("stale choice response lost latest item")
	}
	stale["version"] = 5
	cleared := body(f.call(t, f.peer, "choose_candidate", stale, 200))
	if cleared["undecided"] != true || cleared["title"] != "雾川" || cleared["chosen_candidate_id"] != nil || cleared["cover_photo_id"] != nil {
		t.Fatal("null did not cancel the choice")
	}
}

func TestBatchRejectsBadLocalReferencesWithZeroBasedLocation(t *testing.T) {
	f := newTrip()
	cases := []core.Data{
		ops(stop("a"), op("add_expense", core.Data{"amount": cost(100), "booking_id": "$a"})),
		ops(stop("a"), op("set_place", core.Data{"item_id": localRef("ahead"), "version": 1, "name": "团团"}), stop("ahead")),
		ops(stop("a"), declared("add_item", "b", core.Data{"date": first, "title": "雾川", "after": "$b"})),
		ops(stop("a"), declared("upsert_page", "a", core.Data{"title": "小禾", "body_md": "星原"})),
		ops(stop("a"), op("add_item", core.Data{"date": first, "title": "雾川", "type": "food", "candidates": []core.Data{{"ref": "a", "name": "阿树"}, {"name": "团团"}}})),
		ops(stop("a"), op("choose_candidate", core.Data{"item_id": "$a", "candidate_id": localRef("a"), "version": 1})),
		ops(stop("a"), op("add_photo", func() core.Data { p := photoInput(); p["target"] = target("candidate", "$a"); return p }())),
	}
	for i, args := range cases {
		problem := f.refused(t, f.me, "apply_changes", args, core.InvalidRequest)
		if !slices.Equal(problem.Fields, []string{"ops[1]"}) {
			t.Fatalf("case %d wrong path %v", i, problem.Fields)
		}
	}
	if len(f.Image.Groups) != 0 {
		t.Fatal("dangling write after reference error")
	}
}

func TestBatchSchemasRejectRebindingAndStandaloneLabels(t *testing.T) {
	f := newTrip()
	for _, pair := range [][2]string{{"upsert_page", "page_id"}, {"upsert_booking", "booking_id"}} {
		args := core.Data{pair[1]: core.NewID(), "version": 1, "title": "小禾"}
		f.refused(t, f.me, "apply_changes", ops(declared(pair[0], "again", args)), core.InvalidRequest)
	}
	for tool, args := range map[string]core.Data{
		"add_item":         {"date": first, "title": "雾川", "type": "food", "candidates": choices()},
		"update_item":      {"item_id": localRef("a"), "version": 1, "title": "团团"},
		"move_item":        {"item_id": core.NewID(), "version": 1, "date": second, "after_item_id": "$a"},
		"add_expense":      {"item_id": "$a", "amount": cost(100)},
		"upsert_booking":   {"booking_id": localRef("task"), "version": 1, "note": "团团"},
		"upsert_page":      {"page_id": "$guide", "version": 1, "title": "团团"},
		"choose_candidate": {"item_id": core.NewID(), "version": 1, "candidate_id": "$b"},
	} {
		f.refused(t, f.me, tool, args, core.InvalidRequest)
	}
	for _, bad := range []any{core.Data{"ref": "bad.dot"}, core.Data{"ref": "a", "id": core.NewID()}, core.Data{}, "$1"} {
		f.refused(t, f.me, "apply_changes", ops(stop("a"), op("upsert_booking", core.Data{"title": "雾川", "item_id": bad})), core.InvalidRequest)
	}
}

func TestMCPGenericLegModesLineAndLegacyWriteBoundary(t *testing.T) {
	f := newTrip()
	check := published(t)
	leg := core.Data{"date": first, "mode": "walk", "to_item_id": core.NewID(), "line": "星原"}
	for _, mode := range strings.Fields("walk metro train high_speed_rail bus tram taxi car ferry flight bike other") {
		leg["mode"] = mode
		for name, args := range map[string]core.Data{"set_leg": leg, "apply_changes": ops(op("set_leg", leg))} {
			if err := check[name].Validate(core.Clone[any](f.args(name, args))); err != nil {
				t.Fatal(mode, err)
			}
		}
	}
	for _, mode := range []string{"subway", "jr", "shinkansen", "unknown"} {
		leg["mode"] = mode
		f.refused(t, f.me, "set_leg", leg, core.InvalidRequest)
		f.refused(t, f.me, "apply_changes", ops(op("set_leg", leg)), core.InvalidRequest)
	}
	leg["mode"] = "metro"
	for _, line := range []string{" ", strings.Repeat("星", 101)} {
		leg["line"] = line
		f.refused(t, f.me, "set_leg", leg, core.InvalidRequest)
	}
}

type batchFileProbe struct {
	attachments.Transfer
	photos map[int]attachments.Upload
}

func (p *batchFileProbe) ApplyWithPhotos(_ context.Context, _ changes.Request, _ []changes.Command, _ string, photos map[int]attachments.Upload) (changes.Result, error) {
	p.photos = photos
	return changes.Result{Status: 200, Body: core.Data{"results": []any{nil, nil}}}, nil
}

func TestBatchedPhotoPrefersTheURLAndUsesProvidedBytesWithoutFetching(t *testing.T) {
	f := newTrip()
	probe := &batchFileProbe{}
	remote := photoInput()
	delete(remote, "data_base64")
	args := ops(op("add_photo", remote), op("add_photo", photoInput()))
	if _, err := catalog.Call(t.Context(), f.Engine, probe, f.me, "apply_changes", f.args("apply_changes", args)); err != nil {
		t.Fatal(err)
	}
	first, other := probe.photos[0], probe.photos[1]
	if len(probe.photos) != 2 || first.Remote != remote["source_url"] || first.Data != nil || other.Remote != "" || len(other.Data) == 0 || !reflect.DeepEqual(first.Photo, other.Photo) || len(first.Photo) != 3 {
		t.Fatal("wrong URL or bytes boundary")
	}
	for _, field := range []string{"author", "license"} {
		for _, value := range []any{nil, "星原"} {
			p := photoInput()
			p[field] = value
			f.refused(t, f.me, "add_photo", p, core.InvalidRequest)
			f.refused(t, f.me, "apply_changes", ops(op("add_photo", p)), core.InvalidRequest)
		}
	}
}
