package book_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const date = "2026-12-02"

func trip() (*testkit.Fixture, changes.Request) {
	f := testkit.New()
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "start_date": "2026-12-01", "end_date": "2026-12-03"})
	book.Register(f.Engine)
	peer := changes.Request{BookID: f.BookID, Actor: core.Actor{Via: core.Web, UserID: core.NewID()}}
	m := f.Seed("member", "", core.Data{"name": "小禾", "_user_id": peer.Actor.UserID, "status": "active", "order": 2, "color": 1})
	peer.Actor.MemberID = m.ID
	return f, peer
}
func run(t *testing.T, f *testkit.Fixture, a changes.Request, c changes.Command, status int) changes.Result {
	t.Helper()
	out, err := f.Engine.Execute(t.Context(), a, c)
	if err != nil || out.Status != status {
		t.Fatalf("%s expected %d, got %d %v", c.Name, status, out.Status, err)
	}
	return out
}
func rejects(t *testing.T, f *testkit.Fixture, a changes.Request, c changes.Command, want core.Code, detail string) core.Data {
	t.Helper()
	unchanged := f.Image
	_, err := f.Engine.Execute(t.Context(), a, c)
	d, ok := errors.AsType[*core.Error](err)
	if !ok || d.Code != want || f.Image != unchanged {
		t.Fatalf("%s expected %s, got %#v", c.Name, want, d)
	}
	switch want {
	case core.InvalidRequest:
		if len(d.Fields) != 1 || d.Fields[0] != detail {
			t.Fatalf("fields %v", d.Fields)
		}
	case core.RuleViolation:
		if d.Rule != detail {
			t.Fatalf("rule %v", d.Rule)
		}
	case core.VersionConflict:
		if core.Object(d.Current)["body_md"] != detail {
			t.Fatalf("wrong conflict projection %#v", d.Current)
		}
	}
	return core.Object(d.Current)
}
func pageInput() core.Data {
	return core.Data{"title": "示例之旅", "body_md": "# 星原", "pinned_date": date}
}
func TestPagesKeepLiteralMarkdownSortAndReplayCurrentVersion(t *testing.T) {
	f, peer := trip()
	a := pageInput()
	a["sort"] = "b"
	placed := run(t, f, f.Request(), changes.Command{Name: "createPage", Input: a}, 201)
	id := core.Object(placed.Body).String("id")
	if core.Object(placed.Body).String("kind") != "page" || !core.ValidID(id) {
		t.Fatal("missing default kind or id")
	}
	raw := "<script>1</script>\n\n**雾川**"
	b := core.Data{"title": "星原", "body_md": raw, "kind": "original", "sort": "a"}
	run(t, f, peer, changes.Command{Name: "createPage", Input: b}, 201)
	edit := changes.Command{Name: "patchPage", Target: id, Version: new(int64(1)), Input: core.Data{"body_md": "雾川", "pinned_date": nil}}
	saved := run(t, f, peer, edit, 200)
	rejects(t, f, peer, edit, core.VersionConflict, "雾川")
	if core.Object(saved.Body)["pinned_date"] != nil || core.Object(saved.Body)["updated_by_member_id"] != peer.Actor.MemberID {
		t.Fatal("wrong patch result")
	}
	run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: saved.GroupID}, 200)
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		all := book.ListPages(v)
		if len(all) != 2 || all[0]["body_md"] != raw || all[0]["kind"] != "original" || all[1]["id"] != id {
			t.Fatal("page ordering or body")
		}
		row, e := book.GetPage(v, id)
		n, _ := core.Int64(row["version"])
		if e != nil || n != 3 || row["body_md"] != a["body_md"] || row["pinned_date"] != date {
			t.Fatal("page was not restored")
		}
		_, e = book.GetPage(v, core.NewID())
		if p, ok := errors.AsType[*core.Error](e); !ok || p.Code != core.NotFound {
			t.Fatal("unknown page")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPageValidationIncludesPinnedDateAndLiteralLength(t *testing.T) {
	f, _ := trip()
	cmd := changes.Command{Name: "createPage", Input: pageInput()}
	cmd.Input["body_md"] = strings.Repeat("团", 65536)
	run(t, f, f.Request(), cmd, 201)
	for key, bad := range map[string]any{"title": strings.Repeat("团", 81), "body_md": strings.Repeat("团", 65537), "kind": "item", "sort": " ", "pinned_date": "2026-02-29"} {
		cmd.Input = pageInput()
		cmd.Input[key] = bad
		rejects(t, f, f.Request(), cmd, core.InvalidRequest, key)
	}
	cmd.Input = pageInput()
	cmd.Input["pinned_date"] = "2026-12-04"
	rejects(t, f, f.Request(), cmd, core.RuleViolation, "date_outside_book")
	cmd.Input = pageInput()
	cmd.Input["updated_by_member_id"] = f.Actor.MemberID
	rejects(t, f, f.Request(), cmd, core.InvalidRequest, "body")
}

func TestJournalReadByAllOnlyAuthorCanWriteOrUndoAndKeyKeepsVersion(t *testing.T) {
	f, peer := trip()
	cmd := changes.Command{Name: "writeJournal", Target: date, Input: core.Data{"body_md": "雾川"}}
	first := run(t, f, f.Request(), cmd, 201)
	id := core.Object(first.Body).String("id")
	cmd.Input["member_id"] = f.Actor.MemberID
	rejects(t, f, peer, cmd, core.InvalidRequest, "body_md")
	cmd.Input = core.Data{"body_md": "星原"}
	cmd.Version = new(int64(1))
	rejects(t, f, peer, cmd, core.NotFound, "")
	blocked := run(t, f, peer, changes.Command{Name: "revertChangeSet", Target: first.GroupID}, 200)
	if blocked.GroupID != "" {
		t.Fatal("peer undid a journal")
	}
	cmd.Version = new(int64(0))
	run(t, f, peer, cmd, 201)
	if err := f.Engine.Read(t.Context(), peer.Actor, f.BookID, func(v *changes.View) error {
		both := book.Journals(v, date)
		if len(both) != 2 || both[0]["body_md"] != "雾川" || both[1]["member_id"] != peer.Actor.MemberID || len(book.Journals(v, "2026-12-03")) != 0 {
			t.Fatalf("wrong day journals %v", both)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: first.GroupID}, 200)
	renewed := core.Object(run(t, f, f.Request(), cmd, 201).Body)
	if renewed.String("id") != id || fmt.Sprint(renewed["version"]) != "3" {
		t.Fatal("stale journal lineage")
	}
	cmd.Version = new(int64(1))
	rejects(t, f, f.Request(), cmd, core.VersionConflict, "星原")
	cmd.Version = nil
	rejects(t, f, f.Request(), cmd, core.InvalidRequest, "If-Match")
	cmd.Input["body_md"] = ""
	cmd.Version = new(int64(3))
	last := core.Object(run(t, f, f.Request(), cmd, 200).Body)
	if last["body_md"] != "" || fmt.Sprint(last["version"]) != "4" {
		t.Fatal("did not clear journal")
	}
	cmd.Target = "2026-12-04"
	cmd.Version = nil
	rejects(t, f, f.Request(), cmd, core.NotFound, "")
}
func TestPageCreationUsesOnlyServerReservations(t *testing.T) {
	f, _ := trip()
	cmd := changes.Command{Name: "createPage", Input: pageInput(), ReservedID: core.NewID()}
	result := run(t, f, f.Request(), cmd, 201)
	if core.Object(result.Body)["id"] != cmd.ReservedID {
		t.Fatal("lost batch reference")
	}
	cmd.ReservedID = ""
	cmd.Input["id"] = core.NewID()
	_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
	if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != core.InvalidRequest {
		t.Fatal("accepted client-selected ID")
	}
}
