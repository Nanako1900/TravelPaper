package journal

import (
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func checkPage(t *testing.T, result core.Data, next any, ids ...string) {
	t.Helper()
	items := dataSlice(t, result, "items")
	got := make([]string, len(items))
	for i, item := range items {
		got[i] = item.String("id")
	}
	value, ok := result["next_cursor"]
	if !ok || value != next || !slices.Equal(got, ids) {
		t.Fatalf("page %v, next %v; want %v, next %v", got, value, ids, next)
	}
}

func TestActivityOrderAndFiltersPrecedeCursor(t *testing.T) {
	v := newView()
	old := addGroup(v, 9, operation(v, 9))
	old.CreatedAt = v.Now.Add(-time.Hour)
	a := addGroup(v, 1, operation(v, 1))
	b := addGroup(v, 2, operation(v, 2))
	held := addGroup(v, 3, operation(v, 3))
	held.Status, held.Pending, held.Ops = "held", held.Ops, nil
	hidden := addGroup(v, 4, operation(v, 4))
	hidden.Ops[0].After.PrivateTo = id(4)
	checkPage(t, list(t, v.List, "", 2), b.ID, held.ID, b.ID)
	// A concurrent insert before the cursor must not repeat the last row.
	fresh := addGroup(v, 5, operation(v, 5))
	checkPage(t, list(t, v.List, b.ID, 2), nil, a.ID, old.ID)
	checkPage(t, list(t, v.List, old.ID, 2), nil)
	v.Status = "applied"
	checkPage(t, list(t, v.List, "", 3), a.ID, fresh.ID, b.ID, a.ID)
	checkPage(t, list(t, v.List, a.ID, 3), nil, old.ID)
	got, err := v.List(held.ID, 3)
	notFound(t, got, err)
	v.Status = "held"
	checkPage(t, list(t, v.List, "", 1), nil, held.ID)
	if detail(t, v, old.ID)["status"] != "applied" {
		t.Fatal("list status filter affected detail")
	}
	v.Status = "unknown"
	got, err = v.List("", 3)
	notFound(t, got, err)
}

func TestPageBoundsAndInvalidCursors(t *testing.T) {
	v := newView()
	for i := range 101 {
		addGroup(v, i, operation(v, i))
		addTrash(v, i, "item", v.Now)
	}
	for _, tc := range []struct {
		name   string
		read   fetch
		offset int
	}{{"changes", v.List, 3000}, {"trash", v.Trash, 4000}} {
		t.Run(tc.name, func(t *testing.T) {
			for limit, size := range map[int]int{0: 20, 1: 1, 100: 100} {
				ids := make([]string, size)
				for i := range ids {
					ids[i] = id(tc.offset + 100 - i)
				}
				checkPage(t, list(t, tc.read, "", limit), ids[size-1], ids...)
			}
			for _, invalid := range []struct {
				cursor string
				limit  int
			}{{"", -1}, {"", 101}, {"not a cursor", 1}, {id(99), 1}} {
				got, err := tc.read(invalid.cursor, invalid.limit)
				notFound(t, got, err)
			}
		})
	}
}

func addTrash(v View, n int, kind string, deleted time.Time) state.Trash {
	r := core.Record{Key: core.Key{Kind: kind, ID: id(n + 1000)}, BookID: v.BookID, By: id(5),
		DeletedAt: &deleted, Version: 2, Data: core.Data{}}
	switch kind {
	case "item", "booking", "page":
		r.Data["title"] = "雾川"
	case "expense":
		r.Data["description"] = "星原"
	}
	entry := state.Trash{ID: id(n + 4000), BookID: v.BookID, Key: r.Key, Version: r.Version,
		MemberID: r.By, DeletedAt: deleted, ExpiresAt: deleted.Add(30 * 24 * time.Hour)}
	v.Image.Records[r.Key], v.Image.Trash[entry.ID] = r, entry
	return entry
}

func TestTrashProjectionAndDeletionOrder(t *testing.T) {
	v := newView()
	old := addTrash(v, 9, "expense", v.Now.Add(-time.Hour))
	item := addTrash(v, 1, "item", v.Now)
	leg := addTrash(v, 2, "leg", v.Now)
	leg.MemberID = ""
	v.Image.Trash[leg.ID] = leg
	first := list(t, v.Trash, "", 2)
	checkJSON(t, first, core.Data{"items": []core.Data{
		{"id": leg.ID, "entity": "leg", "entity_id": leg.Key.ID, "title": nil,
			"deleted_at": "2026-12-19T00:00:00.123Z", "expires_at": "2027-01-18T00:00:00.123Z", "deleted_by_member_id": nil},
		{"id": item.ID, "entity": "item", "entity_id": item.Key.ID, "title": "雾川",
			"deleted_at": "2026-12-19T00:00:00.123Z", "expires_at": "2027-01-18T00:00:00.123Z", "deleted_by_member_id": id(5)},
	}, "next_cursor": item.ID})
	last := list(t, v.Trash, item.ID, 2)
	checkPage(t, last, nil, old.ID)
	if dataSlice(t, last, "items")[0]["title"] != "星原" {
		t.Fatal("expense description lost")
	}
}

func TestTrashMustMatchCurrentTombstone(t *testing.T) {
	for name, edit := range map[string]func(*state.Trash, *core.Record){
		"foreign deletion":   func(e *state.Trash, _ *core.Record) { e.BookID = id(42) },
		"foreign record":     func(_ *state.Trash, r *core.Record) { r.BookID = id(42) },
		"old deletion":       func(e *state.Trash, _ *core.Record) { e.Version-- },
		"old timestamp":      func(e *state.Trash, _ *core.Record) { e.DeletedAt = e.DeletedAt.Add(-time.Hour) },
		"restored":           func(_ *state.Trash, r *core.Record) { r.DeletedAt = nil },
		"different record":   func(_ *state.Trash, r *core.Record) { r.ID = id(42) },
		"private attachment": func(_ *state.Trash, r *core.Record) { r.PrivateTo = id(4) },
	} {
		t.Run(name, func(t *testing.T) {
			v := newView()
			entry := addTrash(v, 1, "attachment", v.Now)
			record := v.Image.Records[entry.Key]
			edit(&entry, &record)
			v.Image.Trash[entry.ID], v.Image.Records[entry.Key] = entry, record
			checkPage(t, list(t, v.Trash, "", 1), nil)
			got, err := v.Trash(entry.ID, 1)
			notFound(t, got, err)
		})
	}
}

func TestTrashKindsAndExpiryBoundary(t *testing.T) {
	v := newView()
	for i, kind := range []string{"item", "leg", "booking", "expense", "page", "attachment"} {
		addTrash(v, i, kind, v.Now)
	}
	for i, kind := range []string{"book", "member", "day", "invite", "rate", "transfer"} {
		addTrash(v, i+10, kind, v.Now)
	}
	missing := addTrash(v, 20, "booking", v.Now)
	delete(v.Image.Records, missing.Key)
	addTrash(v, 21, "page", v.Now.Add(time.Hour))
	owner := addTrash(v, 22, "attachment", v.Now)
	r := v.Image.Records[owner.Key]
	r.PrivateTo = v.Actor.UserID
	v.Image.Records[owner.Key] = r
	checkPage(t, list(t, v.Trash, "", 0), nil, owner.ID, id(4005), id(4004), id(4003), id(4002), id(4001), id(4000))
	delete(v.Image.Trash, id(4021))
	v.Now = owner.ExpiresAt.Add(-time.Nanosecond)
	checkPage(t, list(t, v.Trash, "", 1), owner.ID, owner.ID)
	v.Now = owner.ExpiresAt
	checkPage(t, list(t, v.Trash, "", 1), nil)
	got, err := v.Trash(owner.ID, 1)
	notFound(t, got, err)
}
