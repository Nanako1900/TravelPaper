package journal

import (
	"encoding/json"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestEachVersionMustBelongToThisBookAndReader(t *testing.T) {
	for _, stage := range []string{"before", "after", "current"} {
		for _, reason := range []string{"book", "owner"} {
			t.Run(stage+"/"+reason, func(t *testing.T) {
				v := newView()
				op := operation(v, 1)
				op.After.Kind, op.After.Version = "expense", 2
				op.After.Data = core.Data{"description": "星原"}
				op.Action, op.Before = "update", new(core.Clone(op.After))
				op.Before.Version = 1
				current := core.Clone(op.After)
				current.Version, current.DeletedAt = 3, &v.Now
				record := map[string]*core.Record{"before": op.Before, "after": &op.After, "current": &current}[stage]
				if reason == "book" {
					record.BookID = id(42)
				} else {
					// PrivateTo refers to an account, never to a reassignable member.
					record.PrivateTo = v.Actor.MemberID
				}
				v.Image.Records[current.Key] = current
				g := addGroup(v, 1, op)
				if v.Visible(op) {
					t.Fatal("an inaccessible version was accepted")
				}
				assertHidden(t, v, g.ID)
				v.Actor.Via, v.Actor.AIConnectionID = core.MCP, id(10)
				v.Actor.Connection = &core.Connection{BookIDs: []string{v.BookID}}
				assertHidden(t, v, g.ID)
				if reason == "owner" {
					v.Actor.UserID = record.PrivateTo
					if !v.Visible(op) || detail(t, v, g.ID)["op_count"] != 1 {
						t.Fatal("the owner's authorized connection could not read its change")
					}
				}
			})
		}
	}
}

func assertHidden(t *testing.T, v View, groupID string) {
	t.Helper()
	got, err := v.Detail(groupID)
	notFound(t, got, err)
	checkJSON(t, list(t, v.List, "", 1), core.Data{"items": []core.Data{}, "next_cursor": nil})
	got, err = v.List(groupID, 1)
	notFound(t, got, err)
}

func TestDetailListAndCursorHideUnavailableGroups(t *testing.T) {
	v := newView()
	foreign := addGroup(v, 1, operation(v, 1))
	foreign.BookID = id(88)
	empty := addGroup(v, 2)
	private := operation(v, 3)
	private.After.Kind = "attachment"
	private.After.PrivateTo = id(4)
	held := addGroup(v, 3)
	held.Pending, held.Status = []state.Operation{private}, "held"
	for _, groupID := range []string{id(99), foreign.ID, empty.ID, held.ID} {
		assertHidden(t, v, groupID)
	}
}

func TestInviteExposesOnlyBookSwitch(t *testing.T) {
	v := newView()
	op := operation(v, 1)
	op.After.Kind = "invite"
	op.After.Data = core.Data{"enabled": true, "_digest": "ignored", "title": "星原"}
	op.Fields = []core.Data{
		{"name": "_digest", "after": "ignored"},
		{"name": "token", "after": "ignored"},
		{"name": "enabled", "after": true},
	}
	g := addGroup(v, 1, op)
	want := core.Data{
		"id": op.ID, "entity": "book", "entity_id": v.BookID, "title": nil,
		"action": "update", "fields": []core.Data{{"name": "invite_enabled", "before": nil, "after": true}},
		"reverted": false,
	}
	checkJSON(t, detail(t, v, g.ID)["ops"], []core.Data{want})
	g.Ops[0].Before = new(core.Clone(op.After))
	g.Ops[0].After.Data["enabled"] = false
	g.Ops[0].Action = "update"
	want["fields"] = []core.Data{{"name": "invite_enabled", "before": true, "after": false}}
	checkJSON(t, detail(t, v, g.ID)["ops"], []core.Data{want})
}

func TestFieldProjectionPreservesJSONAndDetachesNestedValues(t *testing.T) {
	v := newView()
	op := operation(v, 1)
	op.Action = "move"
	op.Fields = []core.Data{
		{"name": "_user_id", "before": nil, "after": id(9)},
		{"name": "note", "before": "雾川", "after": nil, "_internal": true},
		{"name": "time", "before": core.Data{"_origin": id(7)}, "after": core.Data{"_origin": id(8)}},
		{"name": "estimate", "before": nil, "after": core.Data{
			"min": json.Number("9007199254740991"), "_internal": "ignored", "parts": []core.Data{{"_user_id": id(4), "amount": 3}},
		}},
		{"name": "date", "before": "2026-12-18", "after": "2026-12-19"},
	}
	g := addGroup(v, 1, op)
	want := []core.Data{
		{"name": "note", "before": "雾川", "after": nil},
		{"name": "estimate", "before": nil, "after": core.Data{"min": int64(9007199254740991), "parts": []core.Data{{"amount": 3}}}},
		{"name": "date", "before": "2026-12-18", "after": "2026-12-19"},
	}
	projected := dataSlice(t, detail(t, v, g.ID), "ops")[0]
	if _, ok := projected["date"]; ok || projected["action"] != "move" {
		t.Fatalf("a moved item must use entity_id and action move: %v", projected)
	}
	fields := dataSlice(t, projected, "fields")
	checkJSON(t, fields, want)
	core.Object(fields[1]["after"])["min"] = 0
	fields[0]["before"] = nil
	checkJSON(t, dataSlice(t, detail(t, v, g.ID), "ops")[0]["fields"], want)
	original := core.Object(g.Ops[0].Fields[3]["after"])
	if original["_internal"] != "ignored" {
		t.Fatal("redaction changed the stored operation")
	}
}

func TestDeleteUsesHistoricalTitle(t *testing.T) {
	v := newView()
	op := operation(v, 1)
	op.Action, op.Before = "delete", new(core.Clone(op.After))
	op.After.DeletedAt, op.After.Data = &v.Now, nil
	current := op.After
	current.Data = core.Data{"title": "星原"}
	v.Image.Records[current.Key] = current
	g := addGroup(v, 1, op)
	checkJSON(t, detail(t, v, g.ID)["ops"], []core.Data{{
		"id": op.ID, "entity": "item", "entity_id": op.After.ID, "title": "雾川",
		"action": "delete", "fields": []core.Data{}, "reverted": false,
	}})
}
