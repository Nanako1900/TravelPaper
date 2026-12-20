package bookexport_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestArchiveIncludesEveryPageAndFullChangeDetails(t *testing.T) {
	f := example()
	firstID := f.snapshot(t)
	for range 100 {
		f.snapshot(t)
	}
	// Generate a single large change set. List previews stop at 20 operations
	// and each history endpoint has a maximum page size of 100 entries.
	f.Engine.Register("discardPages", changes.Policy{}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		for range 101 {
			page, err := ed.Create("page", "", core.Data{"title": "星原", "body_md": "雾川", "sort": "a", "kind": "page", "pinned_date": nil}, "")
			if err != nil {
				return changes.Result{}, err
			}
			if err = ed.Delete(page, &page.Version); err != nil {
				return changes.Result{}, err
			}
		}
		return changes.Result{Status: 204}, nil
	})
	bulk := f.run(t, f.Request(), changes.Command{Name: "discardPages"})
	entries := f.export(t, f.Request())
	h := decode(t, entries["history.json"])
	book := decode(t, entries["book.json"])
	for _, tc := range []struct {
		file core.Data
		key  string
		want int
	}{{h, "changes", 102}, {h, "trash", 101}, {book, "snapshots", 102}} {
		seen := map[string]bool{}
		for _, row := range rows(t, tc.file, tc.key) {
			if seen[row.String("id")] {
				t.Fatalf("duplicate %s record", tc.key)
			}
			seen[row.String("id")] = true
		}
		if len(seen) != tc.want {
			t.Errorf("%s count %d, want %d", tc.key, len(seen), tc.want)
		}
	}
	find(t, book, "snapshots", firstID)
	group := find(t, h, "changes", bulk.GroupID)
	same(t, group["op_count"], 202)
	same(t, len(rows(t, group, "ops")), 202)
}

func TestArchiveUsesVisibleSnapshotList(t *testing.T) {
	f := example()
	hidden := f.run(t, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "星原"}})
	f.run(t, f.Request(), changes.Command{Name: "revertChangeSet", Target: hidden.GroupID})
	group := idOfPrivateGroup(t, f)
	var automatic string
	for key, s := range f.Image.Snapshots {
		if s.GroupID == group {
			automatic = key
		}
	}
	if automatic == "" {
		t.Fatal("missing automatic snapshot fixture")
	}
	private := f.export(t, f.peer)
	find(t, decode(t, private["book.json"]), "snapshots", automatic)
	public := f.export(t, f.Request())
	absent(t, public, automatic, group)
	for _, entries := range []map[string][]byte{private, public} {
		for _, s := range rows(t, decode(t, entries["book.json"]), "snapshots") {
			if s.String("id") == id(hidden) {
				t.Fatal("reverted snapshot exported")
			}
		}
	}
}

func idOfPrivateGroup(t *testing.T, f *trip) string {
	t.Helper()
	file := f.upload(t, ai(f.peer), nil, false, "团团")
	for key, g := range f.Image.Groups {
		for _, op := range g.Ops {
			if op.After.ID == file {
				return key
			}
		}
	}
	t.Fatal("missing private group fixture")
	return ""
}

func TestArchiveIncludesEmptySnapshotBeforeAICreation(t *testing.T) {
	f := example()
	req := ai(f.Request())
	req.BookID = ""
	req.Actor.Account = &core.User{ID: req.Actor.UserID, DisplayName: "阿树"}
	req.Actor.Connection.CanCreateBooks = true
	result := f.run(t, req, changes.Command{Name: "createBook", Input: core.Data{
		"title": "示例之旅", "start_date": first, "end_date": last, "timezone": "UTC", "local_currency": "JPY", "settle_currency": "CNY",
	}})
	f.BookID = id(result)
	doc := decode(t, f.export(t, f.Request())["book.json"])
	same(t, core.Object(doc["book"])["id"], f.BookID)
	snapshots := rows(t, doc, "snapshots")
	if len(snapshots) != 1 || snapshots[0]["kind"] != "auto_ai" {
		t.Fatal("missing pre-creation snapshot")
	}
	old := core.Object(snapshots[0]["data"])
	if book, ok := old["book"]; !ok || book != nil {
		t.Fatal("pre-creation snapshot must have a null book")
	}
	for _, name := range []string{"members", "days", "items", "legs", "bookings", "expenses", "rates", "transfers", "pages", "journals", "attachments"} {
		same(t, rows(t, old, name), []any{})
	}
}
