package book_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func addPage(t *testing.T, f *testkit.Fixture, key string) string {
	t.Helper()
	in := pageInput()
	in["sort"] = key
	out := run(t, f, f.Request(), changes.Command{Name: "addPage", Input: in}, 201)
	page := core.Object(out.Body)
	if page["sort"] != key || !core.ValidID(page.String("id")) || out.GroupID == "" {
		t.Fatal("explicit key, id or attribution lost")
	}
	return page.String("id")
}

func move(id string, version int64, after any) changes.Command {
	return changes.Command{Name: "movePage", Target: id, Version: &version, Input: core.Data{"after_page_id": after}}
}

func expectPages(t *testing.T, f *testkit.Fixture, ids ...string) []string {
	t.Helper()
	var keys []string
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		pages := book.ListPages(v)
		if pages == nil || len(pages) != len(ids) {
			t.Fatalf("page list length %d, want %d", len(pages), len(ids))
		}
		for i, p := range pages {
			if p["id"] != ids[i] || !fields.Text(p["sort"], 128) {
				t.Fatalf("page %d: got %v at %q, want %s", i, p["id"], p["sort"], ids[i])
			}
			keys = append(keys, p.String("sort"))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestMovePageLogsOneMoveWhenKeysHaveSpace(t *testing.T) {
	f, peer := trip()
	a, b, c := addPage(t, f, "雾川"), addPage(t, f, "雾川B"), addPage(t, f, "A")
	expectPages(t, f, c, a, b)
	cmd := move(c, 1, a)
	moved := run(t, f, peer, cmd, 200)
	keys := expectPages(t, f, a, c, b)
	body := core.Object(moved.Body)
	if body["id"] != c || body["sort"] != keys[1] || body["updated_by_member_id"] != peer.Actor.MemberID ||
		keys[0] != "雾川" || keys[2] != "雾川B" || keys[0] >= keys[1] || keys[1] >= keys[2] {
		t.Fatal("wrong move result", body, keys)
	}
	ops := f.Image.Groups[moved.GroupID].Ops
	if len(ops) != 1 || ops[0].Action != "move" || ops[0].Before.Data["sort"] != "A" ||
		ops[0].After.Data["sort"] != keys[1] || ops[0].After.Version != 2 {
		t.Fatal("move history", ops)
	}
	rejects(t, f, peer, cmd, core.VersionConflict, "# 星原")
	run(t, f, f.Request(), move(c, 2, nil), 200)
	expectPages(t, f, c, a, b)
	run(t, f, f.Request(), move(c, 3, b), 200)
	expectPages(t, f, a, b, c)
}

func TestMovePageExhaustedGapUndoAndRedo(t *testing.T) {
	for _, tc := range []struct {
		name, left, right string
		first             bool
	}{
		{"tie", "a", "a", false},
		{"minimum", "\x01", "a", true},
		{"prefix", "a", "a\x01", false},
		{"full", strings.Repeat("雾", 127) + "a", strings.Repeat("雾", 127) + "b", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, peer := trip()
			a, b := addPage(t, f, tc.left), addPage(t, f, tc.right)
			if tc.left == tc.right && a > b {
				a, b = b, a
			}
			c := addPage(t, f, "A")
			beforeIDs, afterIDs := []string{c, a, b}, []string{a, c, b}
			cmd := move(c, 1, a)
			if tc.first {
				beforeIDs, afterIDs = []string{a, c, b}, []string{c, a, b}
				cmd = move(c, 1, nil)
			}
			oldKeys := expectPages(t, f, beforeIDs...)
			moved := run(t, f, peer, cmd, 200)
			newKeys := expectPages(t, f, afterIDs...)
			version, _ := core.Int64(core.Object(moved.Body)["version"])
			if version != 2 || newKeys[0] >= newKeys[1] || newKeys[1] >= newKeys[2] {
				t.Fatalf("version %d, keys %v", version, newKeys)
			}
			undo := run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: moved.GroupID}, 200)
			if !slices.Equal(expectPages(t, f, beforeIDs...), oldKeys) {
				t.Fatal("undo lost original sort keys")
			}
			run(t, f, peer, changes.Command{Name: "revertChangeSet", Target: undo.GroupID}, 200)
			if !slices.Equal(expectPages(t, f, afterIDs...), newKeys) {
				t.Fatal("redo lost moved sort keys")
			}
		})
	}
}

func TestMovePageRejectsInvalidPredecessors(t *testing.T) {
	f, _ := trip()
	a, b := addPage(t, f, "a"), addPage(t, f, "b")
	gone := addPage(t, f, "c")
	run(t, f, f.Request(), changes.Command{Name: "deletePage", Target: gone, Version: new(int64(1))}, 204)
	foreign := f.Seed("page", "", f.Image.Records[core.Key{Kind: "page", ID: b}].Data)
	foreign.BookID = core.NewID()
	f.Image.Records[foreign.Key] = foreign
	for _, id := range []string{a, core.NewID(), gone, foreign.ID} {
		rejects(t, f, f.Request(), move(a, 1, id), core.RuleViolation, "invalid_move_target")
	}
	for _, invalid := range []any{"", 1, "星原"} {
		rejects(t, f, f.Request(), move(a, 1, invalid), core.InvalidRequest, "after_page_id")
	}
	missing := move(a, 1, b)
	delete(missing.Input, "after_page_id")
	rejects(t, f, f.Request(), missing, core.InvalidRequest, "after_page_id")
	extra := move(a, 1, b)
	extra.Input["sort"] = "a"
	rejects(t, f, f.Request(), extra, core.InvalidRequest, "body")
	rejects(t, f, f.Request(), move(foreign.ID, 1, b), core.NotFound, "")
	expectPages(t, f, a, b)
	run(t, f, f.Request(), move(a, 1, b), 200)
	expectPages(t, f, b, a)
}
