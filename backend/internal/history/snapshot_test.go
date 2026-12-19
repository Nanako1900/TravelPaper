package history_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
)

func TestSnapshotCreationInheritanceAndPagination(t *testing.T) {
	f := setup()
	f.read(t, f.Actor, func(v *changes.View) {
		page, err := history.List(v, "", 0)
		if err != nil || history.Baseline(v) != nil || history.Drift(v, first) != 0 {
			t.Fatal("new book did not start empty")
		}
		same(t, page, core.Data{"items": []core.Data{}, "next_cursor": nil})
	})
	save := f.run(t, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "示例之旅"}})
	if save.Status != 201 || !core.ValidID(id(save)) || !core.ValidID(save.GroupID) {
		t.Fatal("missing immutable marker")
	}
	same(t, save.Body, core.Data{"id": id(save), "book_id": f.BookID, "kind": "manual", "created_at": f.Now, "name": "示例之旅",
		"created_by_member_id": f.Actor.MemberID, "is_current_final": false, "change_set_id": nil, "diff_to_now": 0})
	f.item(t, first, "星原")
	final := f.run(t, f.peer, changes.Command{Name: "setFinalSnapshot", Target: id(save)})
	if final.Status != 201 || final.GroupID == save.GroupID || id(final) == id(save) {
		t.Fatal("final did not create its own image and group")
	}
	same(t, final.Body, core.Data{"id": id(final), "book_id": f.BookID, "kind": "final", "created_at": f.Now, "name": "示例之旅",
		"created_by_member_id": f.peer.Actor.MemberID, "is_current_final": true, "change_set_id": nil, "diff_to_now": 1})
	latest := f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: id(final), Input: core.Data{"name": "雾川"}})
	f.read(t, f.Actor, func(v *changes.View) {
		page, err := history.List(v, "", 2)
		items := array(t, page, "items")
		if err != nil || len(items) != 2 || items[0]["id"] != id(latest) || items[0]["name"] != "雾川" || !items[0].Bool("is_current_final") ||
			items[1]["id"] != id(final) || items[1].Bool("is_current_final") || page["next_cursor"] != id(final) {
			t.Fatalf("unexpected first page %v %v", page, err)
		}
		page, err = history.List(v, page.String("next_cursor"), 2)
		items = array(t, page, "items")
		if err != nil || len(items) != 2 || items[0]["kind"] != "auto_daily" || items[0]["name"] != nil || items[1]["id"] != id(save) ||
			items[1]["diff_to_now"] != 1 || page["next_cursor"] != nil {
			t.Fatalf("unexpected last page %v %v", page, err)
		}
	})
}

func TestOnlyValidNamesCanCreateManualAndFinalSnapshots(t *testing.T) {
	f := setup()
	src := f.save(t)
	for _, cmd := range []changes.Command{{Name: "createSnapshot"}, {Name: "setFinalSnapshot", Target: src}} {
		for _, name := range []any{nil, 1, "", "   ", strings.Repeat("团", 81)} {
			cmd.Input = core.Data{"name": name}
			f.reject(t, f.Request(), cmd, core.InvalidRequest, "name")
		}
		cmd.Input = core.Data{"name": strings.Repeat("团", 80)}
		f.run(t, f.Request(), cmd)
		cmd.Input["kind"] = "final"
		f.reject(t, f.Request(), cmd, core.InvalidRequest, "body")
	}
	f.reject(t, f.Request(), changes.Command{Name: "createSnapshot"}, core.InvalidRequest, "name")
	f.reject(t, f.Request(), changes.Command{Name: "setFinalSnapshot"}, core.NotFound, "")
	f.item(t, first, "星原")
	auto := f.Delta.AddSnapshots[0].ID
	f.reject(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: auto}, core.InvalidRequest, "name")
	f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: auto, Input: core.Data{"name": "雾川"}})
}

func TestHistoryAuthorizationAndUnknownSnapshots(t *testing.T) {
	f := setup()
	manual := f.save(t)
	command := changes.Command{Name: "createSnapshot", Input: core.Data{"name": "星原"}}
	outsider := f.peer
	outsider.Actor.UserID = core.NewID()
	for _, cmd := range []changes.Command{
		command, {Name: "setFinalSnapshot", Target: manual}, {Name: "restoreSnapshot", Target: manual}, single(manual, "day", first, 0),
	} {
		f.reject(t, outsider, cmd, core.NotFound, "")
		closed := f.Request()
		closed.GroupID = core.NewID()
		f.reject(t, closed, cmd, core.InvalidRequest, "X-Change-Set")
		if cmd.Name == "setFinalSnapshot" || cmd.Name == "restoreSnapshot" {
			f.reject(t, f.ai, cmd, core.HumanOnly, "")
			cmd.Target = core.NewID()
			f.reject(t, f.Request(), cmd, core.NotFound, "")
		}
	}
	f.ai.Actor.Connection.Write = false
	f.reject(t, f.ai, command, core.Forbidden, "")
	err := f.Engine.ReadSnapshots(t.Context(), outsider.Actor, f.BookID, func(*changes.View) error {
		t.Fatal("outsider reached snapshot view")
		return nil
	})
	expectMissing(t, nil, err)
	f.read(t, f.Actor, func(v *changes.View) {
		for _, pair := range [][2]string{{manual, core.NewID()}, {core.NewID(), manual}, {"now", manual}, {"", ""}} {
			body, cause := history.Compare(v, pair[0], pair[1], false)
			expectMissing(t, body, cause)
		}
		for _, cursor := range []string{"invalid", core.NewID()} {
			body, cause := history.List(v, cursor, 1)
			expectMissing(t, body, cause)
		}
		for _, limit := range []int{-1, 101} {
			body, cause := history.List(v, "", limit)
			expectMissing(t, body, cause)
		}
	})
}

func expectMissing(t *testing.T, body core.Data, err error) {
	t.Helper()
	p, ok := errors.AsType[*core.Error](err)
	if !ok || p.Code != core.NotFound || body != nil || p.Current != nil {
		t.Fatalf("expected not found, got %#v %v", p, body)
	}
}

func TestAIManualSnapshotRemainsHeldUntilConfirmation(t *testing.T) {
	f := setup()
	f.ai.Actor.Connection.HoldChanges = true
	r := f.run(t, f.ai, changes.Command{Name: "createSnapshot", Input: core.Data{"name": "雾川"}})
	if r.Status != 202 || core.Object(r.Body).String("change_set_id") != r.GroupID || len(f.Image.Snapshots) != 1 {
		t.Fatalf("premature manual snapshot %v", r)
	}
	f.run(t, f.Request(), changes.Command{Name: "confirmChangeSet", Target: r.GroupID})
	f.read(t, f.Actor, func(v *changes.View) {
		list, err := history.List(v, "", 0)
		items := array(t, list, "items")
		if err != nil || len(items) != 2 || items[0]["kind"] != "manual" || items[0]["name"] != "雾川" ||
			items[1]["kind"] != "auto_ai" || items[1]["change_set_id"] != r.GroupID {
			t.Fatalf("missing confirmed snapshot %v %v", list, err)
		}
	})
}
