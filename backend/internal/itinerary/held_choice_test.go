package itinerary

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func heldOptionEdit(item, candidate string, version int64, input core.Data) changes.Command {
	c := command("patchCandidate", item, version, input)
	c.CandidateID = candidate
	return c
}

func TestHeldChoiceProjectsLatestCandidateAndRetainsPlaceholder(t *testing.T) {
	for _, order := range []string{"edit then choose", "choose then edit", "rename slot first", "rename slot last"} {
		t.Run(order, func(t *testing.T) {
			f := fixture()
			created := core.Object(run(t, f, createInput(staySlot())).Body)
			item, id := created.String("id"), options(t, created)[1].String("id")
			choose := command("chooseCandidate", item, 1, core.Data{"candidate_id": id})
			edit := heldOptionEdit(item, id, 1, core.Data{"name": "示例住处", "place": core.Data{"address": "示例街"}})
			rename := command("patchItem", item, 1, core.Data{"title": "示例占位", "note": "示例备注"})
			commands := []changes.Command{edit, choose}
			slot, note := created.String("title"), created["note"]
			switch order {
			case "choose then edit":
				commands = []changes.Command{choose, edit}
			case "rename slot first":
				commands = []changes.Command{rename, edit, choose}
				slot, note = "示例占位", "示例备注"
			case "rename slot last":
				commands = []changes.Command{choose, edit, rename}
				slot, note = "示例占位", "示例备注"
			}
			group := holdCalls(t, f, orderRequest(f, true), commands...)
			approveAll(t, f, group)
			d := get(t, f, item)
			if d["title"] != "示例住处" || d["chosen_candidate_id"] != id || core.Object(d["place"])["address"] != "示例街" {
				t.Fatal("choice did not use the latest candidate")
			}
			cancel := command("cancelChoice", item, itemRow(f, item).Version, nil)
			back := core.Object(run(t, f, cancel).Body)
			if back["title"] != slot || back["note"] != note || options(t, back)[1]["name"] != "示例住处" {
				t.Fatal("cancel restored a stale slot or candidate")
			}
		})
	}
}

func TestHeldChoiceEditsOfOldSelectionDoNotOverwriteNewSelection(t *testing.T) {
	f := fixture()
	created := core.Object(run(t, f, createInput(staySlot())).Body)
	item, opts := created.String("id"), options(t, created)
	run(t, f, command("chooseCandidate", item, 1, core.Data{"candidate_id": opts[0]["id"]}))
	group := holdCalls(t, f, orderRequest(f, true),
		command("chooseCandidate", item, 2, core.Data{"candidate_id": opts[1]["id"]}),
		heldOptionEdit(item, opts[0].String("id"), 2, core.Data{"name": "示例住处"}),
		command("patchItem", item, 2, core.Data{"note": "原候选备注"}))
	approveAll(t, f, group)
	got := get(t, f, item)
	if got["title"] != opts[1]["name"] || got["note"] != opts[1]["note"] || got["chosen_candidate_id"] != opts[1]["id"] {
		t.Fatal("old selection leaked into the new selection")
	}
	old := options(t, got)[0]
	if old["name"] != "示例住处" || old["note"] != "原候选备注" {
		t.Fatal("lost edits of the original candidate")
	}
	revert(t, f, group, "reverted", "reverted", "reverted")
	if get(t, f, item)["title"] != opts[0]["name"] {
		t.Fatal("undo did not restore the original choice")
	}
}

func TestHeldChoiceCannotReviveRemovedCandidate(t *testing.T) {
	f := fixture()
	created := core.Object(run(t, f, createInput(staySlot())).Body)
	item, id := created.String("id"), options(t, created)[1].String("id")
	remove := command("removeCandidate", item, 1, nil)
	remove.CandidateID = id
	group := holdCalls(t, f, orderRequest(f, true), remove, command("chooseCandidate", item, 1, core.Data{"candidate_id": id}))
	skip := f.Image.Groups[group].Pending[1].ID
	body := core.Object(run(t, f, changes.Command{Name: "confirmChangeSet", Target: group}).Body)
	equalJSON(t, body["skipped"], []core.Data{{"op_id": skip, "outcome": "skipped", "reason": "changed_since"}})
	d := get(t, f, item)
	if d["chosen_candidate_id"] != nil || len(options(t, d)) != 2 || d.CandidateIndex(id) >= 0 {
		t.Fatal("revived a removed candidate")
	}
}

func TestHeldEditsInitializingPlaceDoNotOverwriteThePreviousAddressWithDefaults(t *testing.T) {
	f := fixture()
	item := at(t, f, first, "")
	id := holdCalls(t, f, orderRequest(f, true),
		command("patchItem", item, 1, core.Data{"place": core.Data{"name": "雾川", "address": "示例街"}}),
		command("patchItem", item, 1, core.Data{"place": core.Data{"name": "星原"}}))
	approveAll(t, f, id)
	place := core.Object(itemRow(f, item).Data["place"])
	if place["name"] != "星原" || place["address"] != "示例街" {
		t.Fatal("implicit address default replaced the earlier edit", place)
	}
}

func TestHeldChoiceCanExplicitlyReturnToTheOriginalCandidate(t *testing.T) {
	f := fixture()
	created := core.Object(run(t, f, createInput(staySlot())).Body)
	item, opts := created.String("id"), options(t, created)
	selectOption := func(i int, version int64) changes.Command {
		return command("chooseCandidate", item, version, core.Data{"candidate_id": opts[i]["id"]})
	}
	run(t, f, selectOption(0, 1))
	id := holdCalls(t, f, orderRequest(f, true), selectOption(1, 2), selectOption(0, 2))
	approveAll(t, f, id)
	d := get(t, f, item)
	if d["chosen_candidate_id"] != opts[0]["id"] || d["title"] != opts[0]["name"] || d["stay"] != nil {
		t.Fatal("retained the intermediate selection")
	}
}
