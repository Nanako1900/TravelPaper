package journal

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func id(n int) string { return fmt.Sprintf("0195f000-0000-7000-8000-%012d", n) }

func newView() View {
	return View{
		Image: state.NewImage(), BookID: id(1),
		Actor: core.Actor{UserID: id(2), MemberID: id(3), Via: core.Web},
		Now:   time.Date(2026, 12, 19, 9, 0, 0, 123000000, time.FixedZone("", 9*3600)),
	}
}

func operation(v View, n int) state.Operation {
	return state.Operation{
		ID: id(n + 2000), Action: "create",
		After: core.Record{Key: core.Key{Kind: "item", ID: id(n + 1000)}, BookID: v.BookID,
			Version: 1, By: id(5), Data: core.Data{"title": "雾川"}},
	}
}

func addGroup(v View, n int, ops ...state.Operation) *state.Group {
	g := &state.Group{
		ID: id(n + 3000), BookID: v.BookID, UserID: id(4), MemberID: id(5), Via: core.Web,
		CreatedAt: v.Now, UpdatedAt: v.Now, Status: "applied", Ops: ops,
	}
	for i := range ops {
		ops[i].Seq, ops[i].GroupID = i+1, g.ID
	}
	v.Image.Groups[g.ID] = g
	return g
}

func checkJSON(t *testing.T, got, want any) {
	t.Helper()
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	w, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != string(w) {
		t.Fatalf("got %s, want %s", b, w)
	}
}

func detail(t *testing.T, v View, groupID string) core.Data {
	t.Helper()
	got, err := v.Detail(groupID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

type fetch func(string, int) (core.Data, error)

func list(t *testing.T, read fetch, cursor string, limit int) core.Data {
	t.Helper()
	got, err := read(cursor, limit)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func dataSlice(t *testing.T, obj core.Data, key string) []core.Data {
	t.Helper()
	arr, ok := obj[key].([]core.Data)
	if !ok || arr == nil {
		t.Fatalf("wanted a non-null array for %s, got %T", key, obj[key])
	}
	return arr
}

func notFound(t *testing.T, got core.Data, err error) {
	t.Helper()
	e, ok := errors.AsType[*core.Error](err)
	if got != nil || !ok || e.Code != core.NotFound || e.Current != nil || len(e.Fields) > 0 || e.Rule != "" {
		t.Fatalf("wanted an empty not_found, got %v, %#v", got, err)
	}
}

func TestWebDayAndMemberProjection(t *testing.T) {
	v := newView()
	day := operation(v, 1)
	day.After.Key = core.Key{Kind: "day", ID: "2026-12-19"}
	day.Fields = []core.Data{{"name": "title", "before": nil, "after": "雾川"}}
	member := operation(v, 2)
	member.After.Kind, member.After.Data = "member", core.Data{"name": "小禾", "_user_id": id(9)}
	member.Action = "update"
	member.Fields = []core.Data{{"name": "name", "before": "阿树", "after": "小禾"}}
	g := addGroup(v, 1, day, member)
	g.Status = "partially_reverted"
	v.Image.Reversed[day.ID] = id(100)
	// Stale client data must never turn a web save into an AI change.
	g.ConnectionID, g.ClientName, g.Summary = id(6), "团团", new("星原")
	want := core.Data{
		"id": g.ID, "book_id": v.BookID, "created_at": "2026-12-19T00:00:00.123Z",
		"actor":   core.Data{"member_id": id(5), "via": "web", "ai_connection_id": nil, "client_name": nil},
		"summary": nil, "op_count": 2, "pre_snapshot_id": nil, "status": "partially_reverted",
		"ops": []core.Data{
			{"id": day.ID, "entity": "day", "entity_id": nil, "date": "2026-12-19",
				"action": "create", "title": "雾川", "fields": day.Fields, "reverted": true},
			{"id": member.ID, "entity": "member", "entity_id": member.After.ID,
				"action": "update", "title": "小禾", "fields": member.Fields, "reverted": false},
		},
	}
	checkJSON(t, detail(t, v, g.ID), want)
	checkJSON(t, list(t, v.List, "", 0), core.Data{"items": []core.Data{want}, "next_cursor": nil})
}

func TestStatusesUseExactlyOneSourceOfOperations(t *testing.T) {
	for _, status := range []string{"held", "discarded", "applied", "reverted", "partially_reverted"} {
		t.Run(status, func(t *testing.T) {
			v := newView()
			g := addGroup(v, 1, operation(v, 1))
			g.Via, g.ConnectionID, g.ClientName, g.Summary = core.MCP, id(6), "团团", new("示例之旅")
			g.Pending, g.Status = []state.Operation{operation(v, 2)}, status
			v.Status = status
			want := g.Ops[0]
			if status == "held" || status == "discarded" {
				want = g.Pending[0]
			}
			result := detail(t, v, g.ID)
			checkJSON(t, result["actor"], core.Data{"member_id": id(5), "via": "mcp", "ai_connection_id": id(6), "client_name": "团团"})
			if result["summary"] != "示例之旅" || result["op_count"] != 1 || result["status"] != status {
				t.Fatalf("wrong group metadata: %v", result)
			}
			checkJSON(t, result["ops"], []core.Data{{
				"id": want.ID, "entity": "item", "entity_id": want.After.ID, "title": "雾川",
				"action": "create", "fields": []core.Data{}, "reverted": false,
			}})
			checkJSON(t, list(t, v.List, "", 1), core.Data{"items": []core.Data{result}, "next_cursor": nil})
		})
	}
}

func TestOnlyVisibleOperationsCountBeforePreview(t *testing.T) {
	v := newView()
	ops := make([]state.Operation, 23)
	for i := range ops {
		ops[i] = operation(v, i)
	}
	ops[0].After.PrivateTo, ops[21].After.PrivateTo = id(4), id(4)
	g := addGroup(v, 1, ops...)
	g.Via, g.ConnectionID, g.ClientName, g.Summary = core.MCP, id(6), "团团", new("星原")
	slices.Reverse(g.Ops)
	preview := dataSlice(t, list(t, v.List, "", 1), "items")[0]
	full := detail(t, v, g.ID)
	for _, tc := range []struct {
		data core.Data
		size int
	}{{preview, 20}, {full, 21}} {
		arr := dataSlice(t, tc.data, "ops")
		if tc.data["op_count"] != 21 || tc.data["summary"] != nil || len(arr) != tc.size {
			t.Fatalf("count %v, summary %v, len %d", tc.data["op_count"], tc.data["summary"], len(arr))
		}
		for i, op := range arr {
			want := i + 1
			if i == 20 {
				want = 22
			}
			if op["id"] != id(want+2000) {
				t.Fatalf("op %d has id %v, want %s", i, op["id"], id(want+2000))
			}
		}
	}
	if g.Ops[0].Seq != 23 {
		t.Fatal("projection changed the transaction's operation order")
	}
	v.Actor.UserID = id(4)
	owner := dataSlice(t, list(t, v.List, "", 1), "items")[0]
	if owner["summary"] != "星原" || owner["op_count"] != 23 || len(dataSlice(t, owner, "ops")) != 20 {
		t.Fatalf("owner summary %v, count %v", owner["summary"], owner["op_count"])
	}
}

func TestComparisonProjectsOnlyAuthorizedGroupMetadata(t *testing.T) {
	v := newView()
	private := operation(v, 2)
	private.After.PrivateTo = id(4)
	public := operation(v, 1)
	g := addGroup(v, 1, public, private)
	g.UpdatedAt = g.CreatedAt.Add(time.Hour)
	label := "星原"
	g.Summary = &label
	want := core.Data{"id": g.ID, "actor": detail(t, v, g.ID)["actor"], "via_ai": false, "summary": nil, "created_at": v.Now.UTC()}
	checkJSON(t, v.Comparison(g.ID), want)
	g.Via, g.ConnectionID, g.ClientName = core.MCP, id(21), "示例之旅"
	want["actor"], want["via_ai"] = detail(t, v, g.ID)["actor"], true
	checkJSON(t, v.Comparison(g.ID), want)
	owner := v
	owner.Actor.UserID = private.After.PrivateTo
	want["summary"] = label
	checkJSON(t, owner.Comparison(g.ID), want)

	// A later privacy change can make the entire group invisible.
	current := public.After
	current.PrivateTo = owner.Actor.UserID
	v.Image.Records[current.Key] = current
	checkJSON(t, v.Comparison(g.ID), nil)
	checkJSON(t, owner.Comparison(g.ID), want)
	checkJSON(t, owner.Comparison(id(999)), nil)
	for _, status := range []string{"held", "discarded"} {
		g.Status = status
		checkJSON(t, owner.Comparison(g.ID), nil)
	}
	g.Status = "applied"
	g.BookID = id(6)
	checkJSON(t, owner.Comparison(g.ID), nil)
}
