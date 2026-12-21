package itinerary

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func staySlot() core.Data {
	return core.Data{
		"title": "雾川的住处", "type": "stay", "date": first, "decide_by": first,
		"time": core.Data{"kind": "period", "label": "晚上"}, "note": "雾川",
		"candidates": []any{
			core.Data{"name": "阿树"},
			core.Data{"name": "小禾", "place": core.Data{"name": "小禾", "address": "雾川 2 号"},
				"estimate": core.Data{"min": 1000, "max": 1200, "currency": "CNY"}, "estimate_per_person": true,
				"links": []any{core.Data{"label": "小禾", "url": "https://example.org/2"}}, "note": "星原",
				"stay": core.Data{"check_in_date": first, "check_out_date": third, "room": "星原", "guests": 2}},
			core.Data{"name": "团团"},
		},
	}
}

func options(t *testing.T, d core.Data) []core.Data {
	t.Helper()
	vals, ok := d["candidates"].([]any)
	if !ok {
		t.Fatalf("expected an array of candidates, got %T", d["candidates"])
	}
	out := make([]core.Data, len(vals))
	for i, val := range vals {
		out[i] = core.Object(val)
		if !core.ValidID(out[i].String("id")) || out[i]["photo_ids"] == nil || len(out[i]) != 10 {
			t.Fatalf("incomplete candidate or private fields exposed: %+v", out[i])
		}
	}
	return out
}

func TestChooseCandidateProjectsContentAndUndoRestoresThePlaceholder(t *testing.T) {
	f := fixture()
	in := staySlot()
	added := core.Object(run(t, f, createInput(in)).Body)
	id := added.String("id")
	rows := options(t, added)
	if len(rows) != 3 || added["undecided"] != true || added["chosen_candidate_id"] != nil || added["decide_by"] != first ||
		rows[0]["name"] != "阿树" || rows[1]["name"] != "小禾" || rows[2]["name"] != "团团" || len(core.Object(rows[1]["stay"])) != 7 {
		t.Fatal("wrong initial state", added)
	}
	chosen := run(t, f, command("chooseCandidate", id, 1, core.Data{"candidate_id": rows[1]["id"]}))
	selected := core.Object(chosen.Body)
	if selected["undecided"] != false || selected["chosen_candidate_id"] != rows[1]["id"] || selected["title"] != "小禾" ||
		selected["_slot"] != nil || selected["decide_by"] != first {
		t.Fatal("selection missing or internal slot leaked", selected)
	}
	for _, key := range []string{"place", "links", "estimate", "estimate_per_person", "note", "stay", "transport"} {
		equalJSON(t, selected[key], rows[1][key])
	}
	for _, key := range []string{"candidates", "time", "sort", "date", "type"} {
		equalJSON(t, selected[key], added[key])
	}
	if core.Object(selected["place"]).String("maps_url") == "" {
		t.Fatal("missing map link")
	}
	revert(t, f, chosen.GroupID, "reverted")
	after := get(t, f, id)
	for key, want := range added {
		if key != "version" && key != "updated_at" {
			equalJSON(t, after[key], want)
		}
	}
}

func TestCandidateInputRulesRejectVotesExtraFieldsAndBadDetails(t *testing.T) {
	for _, tc := range []struct {
		key   string
		value any
		want  error
	}{
		{"type", "shop", core.Rule("candidate_type")}, {"type", "other", core.Rule("candidate_type")},
		{"needs_booking", true, core.Rule("item_undecided")}, {"decide_by", "2028-02-31", core.Invalid("decide_by")},
		{"candidates", nil, core.Invalid("candidates")}, {"candidates", []any{core.Data{"name": "阿树"}}, core.Rule("candidate_limit")},
		{"candidates", make([]any, 7), core.Rule("candidate_limit")}, {"chosen_candidate_id", core.NewID(), core.Invalid("body")},
	} {
		f := fixture()
		in := staySlot()
		in[tc.key] = tc.value
		reject(t, f, createInput(in), tc.want)
	}
	for _, tc := range []struct {
		key   string
		value any
		want  error
	}{
		{"id", core.NewID(), core.Invalid("candidates")}, {"preferred", true, core.Invalid("candidates")},
		{"votes", []any{}, core.Invalid("candidates")}, {"photo_ids", []any{}, core.Invalid("candidates")},
		{"name", "  ", core.Invalid("name")}, {"estimate_per_person", "yes", core.Invalid("estimate_per_person")},
		{"links", nil, core.Invalid("links")}, {"links", []any{core.Data{"label": "阿树", "url": "file:///"}}, core.Invalid("links")},
		{"estimate", core.Data{"min": 2, "max": 1, "currency": "CNY"}, core.Invalid("estimate")},
		{"place", core.Data{"name": " "}, core.Invalid("place")}, {"note", "", core.Invalid("note")},
		{"stay", core.Data{"check_in_date": second, "check_out_date": third}, core.Rule("invalid_date_range")},
		{"transport", core.Data{"from": "雾川", "to": "星原", "service": "小禾", "pax": 1}, core.Rule("item_type_details_mismatch")},
	} {
		f := fixture()
		in := staySlot()
		core.Object(candidateList(in)[0])[tc.key] = tc.value
		reject(t, f, createInput(in), tc.want)
	}
}

func TestCandidateEditsChoiceAndMovesRetainEachStayLength(t *testing.T) {
	f := fixture()
	d := core.Object(run(t, f, createInput(staySlot())).Body)
	id := d.String("id")
	rows := options(t, d)
	choose := func(n int, ver int64) core.Data {
		return core.Object(run(t, f, command("chooseCandidate", id, ver, core.Data{"candidate_id": rows[n]["id"]})).Body)
	}
	choose(1, 1)
	edited := core.Object(run(t, f, command("patchItem", id, 2, core.Data{"title": "团团", "place": core.Data{"address": "星原"}})).Body)
	changed := options(t, edited)[1]
	if changed["name"] != "团团" || core.Object(changed["place"])["address"] != "星原" {
		t.Fatal("candidate and item diverged")
	}
	moved := core.Object(run(t, f, command("moveItem", id, 3, core.Data{"date": second})).Body)
	if stay := core.Object(options(t, moved)[1]["stay"]); stay["check_out_date"] != fourth || !reflect.DeepEqual(stay, core.Object(moved["stay"])) {
		t.Fatal("stay dates not updated together", moved)
	}
	other := choose(0, 4)
	if other["title"] != "阿树" || other["place"] != nil || other["stay"] != nil || other["note"] != nil || other["estimate"] != nil ||
		other["estimate_per_person"] != false || !reflect.DeepEqual(other["links"], []any{}) {
		t.Fatal("old values remained after reselection", other)
	}
	reject(t, f, command("moveItem", id, 5, core.Data{"date": fourth}), core.Rule("date_outside_book"))
	back := core.Object(run(t, f, command("cancelChoice", id, 5, nil)).Body)
	if back["title"] != "雾川的住处" || back["date"] != second || back["note"] != "雾川" || back["undecided"] != true || options(t, back)[1]["name"] != "团团" {
		t.Fatal("cancel should restore original slot but keep edits", back)
	}
	reject(t, f, changes.Command{Name: "cancelChoice", Target: id}, core.Invalid("If-Match"))
}

func TestCandidateBoundsFirstListAndDuplicateOrder(t *testing.T) {
	f := fixture()
	ordinary := idOf(run(t, f, createInput(core.Data{"type": "food"})))
	reject(t, f, command("patchItem", ordinary, 1, core.Data{"decide_by": first}), core.Invalid("decide_by"))
	reject(t, f, command("addCandidate", ordinary, 1, core.Data{"name": "团团"}), &core.Error{Code: core.NotFound})
	firstList := core.Data{"candidates": []any{core.Data{"name": "小禾"}, core.Data{"name": "团团"}}, "decide_by": first}
	added := core.Object(run(t, f, command("patchItem", ordinary, 1, firstList)).Body)
	rows := options(t, added)
	reject(t, f, command("patchItem", ordinary, 2, firstList), core.Invalid("candidates"))
	remove := command("removeCandidate", ordinary, 2, nil)
	remove.CandidateID = rows[1].String("id")
	reject(t, f, remove, core.Rule("candidate_limit"))
	for _, ids := range []any{nil, []any{rows[0]["id"]}, []any{rows[0]["id"], rows[0]["id"]}, []any{rows[0]["id"], "invalid"}} {
		reject(t, f, command("orderCandidates", ordinary, 2, core.Data{"candidate_ids": ids}), core.Invalid("candidate_ids"))
	}
	for i := int64(2); i < 6; i++ {
		r := run(t, f, command("addCandidate", ordinary, i, core.Data{"name": "星原"}))
		if len(options(t, core.Object(r.Body))) != int(i+1) {
			t.Fatal("append did not preserve existing options")
		}
	}
	reject(t, f, command("addCandidate", ordinary, 6, core.Data{"name": "星原"}), core.Rule("candidate_limit"))
	reject(t, f, command("chooseCandidate", ordinary, 6, core.Data{"candidate_id": core.NewID()}), &core.Error{Code: core.NotFound})
	reject(t, f, command("chooseCandidate", ordinary, 6, core.Data{"candidate_id": nil}), core.Invalid("candidate_id"))
	reject(t, f, command("cancelChoice", ordinary, 6, nil), core.Rule("item_undecided"))
}

func TestCandidatePendingChoiceChecksVersionAndLiveAttachments(t *testing.T) {
	f := fixture()
	item := core.Object(run(t, f, createInput(staySlot())).Body)
	ids := options(t, item)
	id := item.String("id")
	// Approving a pending removal may not orphan a photo added later.
	remove := command("removeCandidate", id, 1, nil)
	remove.CandidateID = ids[0].String("id")
	held := proposeAfter(t, f, remove)
	photo := f.Seed("attachment", "", core.Data{"role": "photo", "visibility": "book", "target": core.Data{"type": "candidate", "id": remove.CandidateID}})
	run(t, f, changes.Command{Name: "confirmChangeSet", Target: held})
	if len(options(t, get(t, f, id))) != 3 || f.Image.Records[photo.Key].DeletedAt != nil {
		t.Fatal("approval orphaned a later image")
	}
	choose := command("chooseCandidate", id, 1, core.Data{"candidate_id": ids[1]["id"]})
	pending := proposeAfter(t, f, choose)
	run(t, f, command("chooseCandidate", id, 1, core.Data{"candidate_id": ids[2]["id"]}))
	run(t, f, changes.Command{Name: "confirmChangeSet", Target: pending})
	if d := get(t, f, id); d["chosen_candidate_id"] != ids[2]["id"] || d["title"] != "团团" {
		t.Fatal("stale choice replaced live selection")
	}
}

func TestCandidateTransportSharesRouteValidationAndRechecksGeneratedPhotos(t *testing.T) {
	f := fixture()
	transport := core.Data{"from": "雾川", "to": "星原", "service": "团团", "pax": 2, "number": "1"}
	in := core.Data{"type": "transport", "candidates": []any{core.Data{"name": "团团", "transport": transport}, core.Data{"name": "小禾"}}}
	d := core.Object(run(t, f, createInput(in)).Body)
	id := d.String("id")
	rows := options(t, d)
	patch := command("patchCandidate", id, 1, core.Data{"transport": core.Data{"pax": 0}})
	patch.CandidateID = rows[0].String("id")
	reject(t, f, patch, core.Invalid("transport"))
	chosen := core.Object(run(t, f, command("chooseCandidate", id, 1, core.Data{"candidate_id": rows[0]["id"]})).Body)
	equalJSON(t, chosen["transport"], rows[0]["transport"])
	run(t, f, command("cancelChoice", id, 2, nil))
	patch.Version, patch.Input = new(int64(3)), core.Data{"transport": nil}
	run(t, f, patch)
	f.Seed("attachment", "", core.Data{"role": "photo", "target": core.Data{"type": "candidate", "id": rows[1]["id"]}, "photo": core.Data{"origin": "ai_generated"}})
	reject(t, f, command("patchItem", id, 4, core.Data{"type": "sight"}), core.Rule("photo_origin_restricted"))
}

func TestCandidateInputAndReplayBothValidateTheDecision(t *testing.T) {
	f := fixture()
	for _, key := range []string{"votes", "preferred", "id", "photo_ids", "_slot"} {
		_, err := mergeOption(nil, core.Data{"name": "雾川", key: "星原"})
		assertProblem(t, err, core.Invalid("candidates"))
	}
	assertProblem(t, newCandidates(core.Data{}, core.Data{"candidates": []any{core.Data{"name": "雾川"}}}, nil), core.Rule("candidate_limit"))
	initial := run(t, f, createInput(staySlot()))
	row := itemRow(f, idOf(initial))
	firstOption := options(t, core.Object(initial.Body))[0].String("id")
	read(t, f, func(v *changes.View) {
		d := core.Clone(row)
		d.Data["booking_requested"] = true
		assertProblem(t, guard(v, &row, d), core.Rule("item_undecided"))
		for _, patch := range []core.Data{
			{"chosen_candidate_id": firstOption},
			{"candidates": candidateList(row.Data)[:1]},
			{"decide_by": "2028-02-30"},
		} {
			d = core.Clone(row)
			for k, val := range patch {
				d.Data[k] = val
			}
			if len(candidateList(d.Data)) == 1 {
				assertProblem(t, guard(v, &row, d), core.Rule("candidate_limit"))
			} else {
				assertProblem(t, guard(v, &row, d), &core.Error{Code: core.Forbidden})
			}
		}
	})
	run(t, f, command("chooseCandidate", row.ID, 1, core.Data{"candidate_id": firstOption}))
	row = itemRow(f, row.ID)
	read(t, f, func(v *changes.View) {
		d := core.Clone(row)
		d.Data["title"] = "星原"
		assertProblem(t, guard(v, &row, d), &core.Error{Code: core.Forbidden})
	})
}
