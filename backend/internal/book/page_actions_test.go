package book_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func aiRequest(f *testkit.Fixture) changes.Request {
	req := f.Request()
	req.Actor.Via = core.MCP
	req.Actor.AIConnectionID = core.NewID()
	req.Actor.Connection = &core.Connection{ClientName: "mock", Write: true, BookIDs: []string{f.BookID}}
	return req
}

func TestPageAndJournalCommandsRequireMembershipAndWriteAccess(t *testing.T) {
	f, _ := trip()
	outsider := testkit.New().Request()
	outsider.BookID = f.BookID
	readonly := aiRequest(f)
	readonly.Actor.Connection.Write = false
	id := addPage(t, f, "a")
	for _, cmd := range []changes.Command{
		{Name: "addPage", Input: pageInput()},
		{Name: "createPage", Input: pageInput()},
		{Name: "patchPage", Target: id, Version: new(int64(1)), Input: core.Data{"title": "雾川"}},
		move(id, 1, nil),
		{Name: "deletePage", Target: id, Version: new(int64(1))},
		put("星原", nil),
		{Name: "writeJournal", Target: date, Input: core.Data{"body_md": "星原"}},
	} {
		t.Run(cmd.Name, func(t *testing.T) {
			rejects(t, f, outsider, cmd, core.NotFound, "")
			rejects(t, f, readonly, cmd, core.Forbidden, "")
		})
	}
	err := f.Engine.Read(t.Context(), outsider.Actor, f.BookID, func(*changes.View) error {
		t.Fatal("outsider obtained a book view")
		return nil
	})
	if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != core.NotFound {
		t.Fatal("outsider read", err)
	}
}

func TestPageDefaultsAndLiteralTextAcrossTransports(t *testing.T) {
	f, _ := trip()
	ai := aiRequest(f)
	first := addPage(t, f, "星原")
	in := core.Data{"title": strings.Repeat("雾川", 40)}
	tool := changes.Command{Name: "createPage", Input: in}
	rejects(t, f, ai, tool, core.InvalidRequest, "body_md")
	// A bearer request reaches the REST command with an MCP actor.
	created := run(t, f, ai, changes.Command{Name: "addPage", Input: in}, 201)
	page := core.Object(created.Body)
	pinned, exists := page["pinned_date"]
	if !exists || pinned != nil || page["kind"] != "page" || page["body_md"] != "" || page["title"] != in["title"] {
		t.Fatal("page defaults", page)
	}
	raw := " \n<script>1</script>\n\n<b>雾川</b> & **星原**\t "
	tool.Input["body_md"] = raw
	last := core.Object(run(t, f, ai, tool, 201).Body)
	keys := expectPages(t, f, first, page.String("id"), last.String("id"))
	if keys[0] >= keys[1] || keys[1] >= keys[2] || keys[0] != "星原" {
		t.Fatal("default append changed earlier key", keys)
	}
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		got, err := book.GetPage(v, last.String("id"))
		if err != nil || got["body_md"] != raw || last["body_md"] != raw || len(got) != 11 {
			t.Fatalf("unexpected page fields or rendered text %v, %v", got, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAddPageRejectsExplicitNullAndOversizedKeys(t *testing.T) {
	f, _ := trip()
	in := pageInput()
	for _, key := range []string{"body_md", "kind", "sort", "title"} {
		bad := core.Clone(in)
		bad[key] = nil
		rejects(t, f, f.Request(), changes.Command{Name: "addPage", Input: bad}, core.InvalidRequest, key)
	}
	in["sort"] = strings.Repeat("星原", 64) + "星"
	rejects(t, f, f.Request(), changes.Command{Name: "addPage", Input: in}, core.InvalidRequest, "sort")
	in["sort"] = strings.Repeat("星原", 64)
	id := core.Object(run(t, f, f.Request(), changes.Command{Name: "addPage", Input: in}, 201).Body).String("id")
	patch := changes.Command{Name: "patchPage", Target: id, Version: new(int64(1)), Input: core.Data{"body_md": ""}}
	for key, value := range (core.Data{"pinned_date": "2026-02-29", "sort": nil, "body_md": nil, "kind": "item"}) {
		bad := core.Clone(patch)
		bad.Input[key] = value
		rejects(t, f, f.Request(), bad, core.InvalidRequest, key)
	}
	got := core.Object(run(t, f, f.Request(), patch, 200).Body)
	if got["body_md"] != "" || got["sort"] != in["sort"] || got["pinned_date"] != date {
		t.Fatal("patch lost omitted fields", got)
	}
}

func TestAppendAfterMaximumAndUndoRestoresOldKeys(t *testing.T) {
	f, peer := trip()
	a, b := addPage(t, f, "a"), addPage(t, f, strings.Repeat("\U0010ffff", 128))
	before := expectPages(t, f, a, b)
	out := run(t, f, peer, changes.Command{Name: "addPage", Input: pageInput()}, 201)
	keys := expectPages(t, f, a, b, core.Object(out.Body).String("id"))
	if keys[1] >= keys[2] {
		t.Fatal("missing gap after maximum key", keys)
	}
	run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: out.GroupID}, 200)
	if !slices.Equal(expectPages(t, f, a, b), before) {
		t.Fatal("undo lost earlier sort keys")
	}
}

func TestHeldAppendConflictingReorderSkipsTheWholeCommand(t *testing.T) {
	f, peer := trip()
	a, b := addPage(t, f, "a"), addPage(t, f, strings.Repeat("\U0010ffff", 128))
	before := expectPages(t, f, a, b)
	ai := aiRequest(f)
	ai.Actor.Connection.HoldChanges = true
	proposal := run(t, f, ai, changes.Command{Name: "createPage", Input: pageInput()}, 202)
	if !slices.Equal(expectPages(t, f, a, b), before) {
		t.Fatal("held append changed keys")
	}
	run(t, f, peer, changes.Command{Name: "patchPage", Target: b, Version: new(int64(1)), Input: core.Data{"title": "雾川"}}, 200)
	run(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: proposal.GroupID}, 200)
	if !slices.Equal(expectPages(t, f, a, b), before) || f.Image.Groups[proposal.GroupID].Status != "discarded" {
		t.Fatal("partly applied an append after a concurrent edit")
	}
}

func TestPageDeleteTrashRestoreAndUndo(t *testing.T) {
	f, peer := trip()
	id := addPage(t, f, "a")
	cmd := changes.Command{Name: "deletePage", Target: id, Version: new(int64(1))}
	bad := cmd
	bad.Input = core.Data{"title": "星原"}
	rejects(t, f, peer, bad, core.InvalidRequest, "body")
	out := run(t, f, peer, cmd, 204)
	if out.Body != nil || out.GroupID == "" || len(f.Image.Trash) != 1 {
		t.Fatal("wrong delete result or missing trash", out)
	}
	expectPages(t, f)
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		page, err := book.GetPage(v, id)
		if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != core.NotFound || page != nil {
			t.Fatal("deleted page visible")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var trashID string
	for key, tr := range f.Image.Trash {
		trashID = key
		if tr.Key.ID != id || tr.Key.Kind != "page" || tr.MemberID != peer.Actor.MemberID || tr.ExpiresAt.Sub(tr.DeletedAt) != 30*24*time.Hour {
			t.Fatal("wrong trash record", tr)
		}
	}
	restore := changes.Command{Name: "restoreTrashEntry", Target: trashID}
	got := core.Object(run(t, f, f.Request(), restore, 200).Body)
	if got["id"] != id || got["body_md"] != "# 星原" || got["_restored_from"] != nil || len(f.Image.Trash) != 0 {
		t.Fatal("wrong restored page", got)
	}
	rejects(t, f, peer, cmd, core.VersionConflict, "# 星原")
	cmd.Version = new(int64(3))
	second := run(t, f, peer, cmd, 204)
	rejects(t, f, f.Request(), restore, core.NotFound, "")
	run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: second.GroupID}, 200)
	if expectPages(t, f, id)[0] != "a" || len(f.Image.Trash) != 0 {
		t.Fatal("undo did not restore the page")
	}
}
