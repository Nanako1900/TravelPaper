//go:build integration

package storage

import (
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/journal"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestAttentionSelectsOnlyMyProposalsRecentRestoresAndCurrentExpenseEdits(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	old, recent := f.group(), f.group()
	old.CreatedAt = f.Now.Add(-7 * 24 * time.Hour)
	recent.CreatedAt = old.CreatedAt.Add(time.Microsecond)
	restore, boundary := f.snapshot("auto_restore"), f.snapshot("auto_restore")
	restore.GroupID, restore.CreatedAt = recent.ID, recent.CreatedAt
	boundary.GroupID, boundary.CreatedAt = old.ID, old.CreatedAt
	a, b := f.expense(), f.record("item", "", core.Data{"title": "示例之旅"})
	previous, current := core.Clone(a), core.Clone(a)
	previous.Version, previous.Data["description"] = 2, "星原"
	current.Version, current.Data["description"] = 3, "雾川"
	newer, appended := f.group(), f.group()
	appended.CreatedAt = newer.CreatedAt.Add(-time.Hour)
	first := operation(appended, "create", nil, a)
	middle := operation(newer, "update", &a, previous)
	last := operation(appended, "update", &previous, current)
	operations := []state.Operation{first, middle, last, operation(old, "create", nil, b), operation(recent, "create", nil, b)}
	for i := range operations {
		operations[i].Fields = []core.Data{{"name": "title", "before": nil, "after": "示例之旅"}}
	}
	mine, other, discarded := f.aiGroup("星原"), f.aiGroup("星原"), f.aiGroup("星原")
	for _, g := range []*state.Group{mine, other, discarded} {
		operation(g, "create", nil, b)
		g.Pending, g.Ops, g.Status = g.Ops, nil, "held"
	}
	other.UserID, discarded.Status = core.NewID(), "discarded"
	final := f.snapshot("final", b)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{a, previous, current}, Ops: operations,
		Groups:       []*state.Group{newer, appended, old, recent, mine, other, discarded},
		AddSnapshots: []*state.Snapshot{boundary, restore, final},
	}))
	f.ReadPlan.Attention = true
	img := read(t, repo, f.Scope)
	if len(img.Groups) != 2 || img.Groups[mine.ID] == nil || img.Groups[recent.ID] == nil {
		t.Fatalf("expected own held and one recent restore, got %d groups", len(img.Groups))
	}
	if len(img.Groups[mine.ID].Pending) != 1 || len(img.Groups[recent.ID].Ops) != 1 ||
		img.Groups[mine.ID].Pending[0].After.Data != nil || img.Groups[recent.ID].Ops[0].Fields != nil {
		t.Fatal("expected visibility headers without operation bodies")
	}
	if len(img.Snapshots) != 1 || img.Snapshots[final.ID] == nil || img.Snapshots[final.ID].Records != nil || len(img.Sources) != 0 {
		t.Fatal("loaded final body, baseline provenance or unrelated snapshot")
	}
	if len(img.ExpenseEdits) != 1 || img.ExpenseEdits[0].After.Version != 3 ||
		img.ExpenseEdits[0].Before.Data.String("description") != "星原" || img.ExpenseEdits[0].Fields != nil {
		t.Fatal("expected only version 3, appended to an older group")
	}
	_, err := pool.Exec(t.Context(), `UPDATE tp_books SET data=data||'{"archived":true}' WHERE book_id=$1`, f.BookID)
	testdb.Require(t, err)
	img = read(t, repo, f.Scope)
	if len(img.Groups)+len(img.Snapshots)+len(img.ExpenseEdits) != 0 {
		t.Fatal("archived book still loaded attention history")
	}
}

// Compare compact reads to the full projection, including page breaks
// through many private groups, pending operations and the preview cap.
func TestActivityPagesMatchFullProjectionWithoutLoadingHiddenBodies(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	var d state.Delta
	private := core.NewID()
	add := func(status string, visible bool, count int) string {
		t.Helper()
		g := f.aiGroup("示例之旅")
		g.CreatedAt = f.Now.Add(time.Duration(len(d.Groups)) * time.Second)
		g.Status = status
		d.Groups = append(d.Groups, g)
		for i := range count {
			r := f.record("item", "", core.Data{"title": "雾川", "note": "示例之旅"})
			if !visible || count > 1 && i < 3 {
				r.PrivateTo = private
			}
			operation(g, "create", nil, r)
			g.Ops[i].Fields = []core.Data{{"name": "title", "before": nil, "after": "雾川"}}
		}
		if status == "held" || status == "discarded" {
			g.Pending, g.Ops = g.Ops, nil
		} else {
			d.Ops = append(d.Ops, g.Ops...)
		}
		return g.ID
	}
	tail := add("applied", true, 1)
	// The title of a deleted expense comes from the prior description.
	deleted := f.group()
	deleted.CreatedAt = f.Now.Add(time.Second)
	before := f.expense()
	before.Data["description"] = "星原"
	after := core.Clone(before)
	after.DeletedAt, after.Version = &deleted.CreatedAt, 2
	d.Ops = append(d.Ops, operation(deleted, "delete", &before, after))
	d.Groups = append(d.Groups, deleted)
	add("discarded", true, 1)
	add("held", true, 26)
	for range 10 {
		add("applied", false, 1)
	}
	hidden := add("applied", false, 1)
	first := add("applied", true, 26)
	testdb.Require(t, write(t, repo, f.Scope, &d))
	f.History = true
	all := read(t, repo, f.Scope)
	f.History = false
	view := journal.View{BookID: f.BookID, Actor: core.Actor{UserID: f.UserID}}
	for _, filter := range []string{"", "applied", "held", "discarded", "reverted"} {
		view.Status = filter
		var cursor string
		for {
			view.Image = all
			want, err := view.List(cursor, 1)
			testdb.Require(t, err)
			f.ReadPlan.Activity = &state.Activity{Cursor: cursor, Status: filter, Limit: 1}
			view.Image = read(t, repo, f.Scope)
			got, err := view.List(cursor, 1)
			testdb.Require(t, err)
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("compact activity differs for filter %q, cursor %q", filter, cursor)
			}
			assertPreviewBound(t, view.Image)
			cursor = got.String("next_cursor")
			if cursor == "" {
				break
			}
		}
	}
	for _, c := range []state.Activity{{Cursor: hidden}, {Cursor: first, Status: "held"}, {Cursor: core.NewID()}} {
		f.ReadPlan.Activity = &c
		scope := f.Scope
		scope.Write = false
		err := repo.Run(t.Context(), scope, func(img *state.Image) (*state.Delta, error) {
			view.Image, view.Status = img, c.Status
			_, err := view.List(c.Cursor, 1)
			return nil, err
		})
		wantMissing(t, err)
	}
	f.ReadPlan.Activity = &state.Activity{Cursor: tail, Limit: 1}
	view.Image, view.Status = read(t, repo, f.Scope), ""
	got, err := view.List(tail, 1)
	testdb.Require(t, err)
	items, ok := got["items"].([]core.Data)
	if !ok || len(items) != 0 || got["next_cursor"] != nil {
		t.Fatal("valid last cursor must produce an empty page")
	}
}

func assertPreviewBound(t *testing.T, img *state.Image) {
	t.Helper()
	var loaded int
	for _, g := range img.Groups {
		for _, ops := range [][]state.Operation{g.Pending, g.Ops} {
			for _, op := range ops {
				if op.After.Data["note"] != nil {
					t.Fatal("projection included an unrequested body field")
				}
				if op.Fields != nil {
					loaded++
					if op.After.PrivateTo != "" {
						t.Fatal("read a hidden operation's fields")
					}
				}
			}
		}
	}
	if loaded > journal.PreviewLimit {
		t.Fatalf("loaded %d previews for one group", loaded)
	}
}
