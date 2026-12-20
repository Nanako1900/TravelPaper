//go:build integration

package storage

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func operation(group *state.Group, action string, before *core.Record, after core.Record) state.Operation {
	op := state.Operation{ID: core.NewID(), GroupID: group.ID, Seq: len(group.Ops) + 1, Action: action,
		Before: before, After: after, Fields: []core.Data{}}
	group.Ops = append(group.Ops, op)
	return op
}

func trashFor(r core.Record) state.Trash {
	return state.Trash{ID: core.NewID(), BookID: r.BookID, Key: r.Key, Version: r.Version, MemberID: r.By,
		DeletedAt: *r.DeletedAt, ExpiresAt: r.DeletedAt.Add(720 * time.Hour)}
}

func TestRecordSequenceHistoryAndTrashRoundTrip(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	g := f.group()
	r := f.record("item", "", core.Data{"title": "雾川", "date": "2026-12-01", "sort": "a",
		"estimate": core.Data{"min": json.Number("9007199254740993"), "max": json.Number("9223372036854775807")}})
	r.PrivateTo = f.UserID
	operation(g, "create", nil, r)
	moved := core.Clone(r)
	moved.Version, moved.UpdatedAt = 2, r.CreatedAt.Add(time.Microsecond)
	moved.Data["date"], moved.Data["sort"] = "2026-12-02", "b"
	operation(g, "move", &r, moved)
	g.Ops[1].Fields = []core.Data{{"name": "estimate", "before": nil, "after": moved.Data["estimate"]}}
	deleted := core.Clone(moved)
	deleted.Version, deleted.UpdatedAt = 3, moved.UpdatedAt.Add(time.Microsecond)
	deleted.DeletedAt = &deleted.UpdatedAt
	operation(g, "delete", &moved, deleted)
	trash := trashFor(deleted)
	g.UpdatedAt = deleted.UpdatedAt
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r, moved, deleted},
		Groups: []*state.Group{g}, Ops: g.Ops, AddTrash: []state.Trash{trash}}))
	if img := read(t, repo, f.Scope); len(img.Groups)+len(img.Reversed)+len(img.Trash) != 0 {
		t.Fatal("ordinary read loaded historical data")
	}
	f.History = true
	img := read(t, repo, f.Scope)
	if !reflect.DeepEqual(img.Records[r.Key], deleted) {
		t.Fatal("final tombstone lost precision, timestamps, ownership or version")
	}
	if !reflect.DeepEqual(img.Groups[g.ID], g) {
		t.Fatal("operation order, full before/after images or nested field precision changed")
	}
	if len(img.Trash) != 1 || img.Trash[trash.ID] != trash {
		t.Fatal("trash identifier or lifetime changed")
	}
	var valid bool
	err := pool.QueryRow(t.Context(), `SELECT bool_and(before_version = seq-1 AND after_version = seq
		AND (before_data IS NULL) = (seq = 1) AND kind = 'item' AND entity_key = $1)
		FROM tp_operations WHERE change_set_id = $2`, r.ID, g.ID).Scan(&valid)
	testdb.Require(t, err)
	if !valid {
		t.Fatal("operation identity or version columns disagree with the images")
	}
	checkRestore(t, repo, f, g, deleted, trash)
}

func checkRestore(t *testing.T, repo state.Repository, f fixture, g *state.Group, deleted core.Record, trash state.Trash) {
	t.Helper()
	restored := core.Clone(deleted)
	restored.Version, restored.DeletedAt, restored.UpdatedAt = 4, nil, deleted.UpdatedAt.Add(time.Microsecond)
	inverse := f.group()
	op := operation(inverse, "create", &deleted, restored)
	g.Status, g.UpdatedAt = "partially_reverted", restored.UpdatedAt
	reversed := map[string]string{g.Ops[2].ID: op.ID}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{restored}, Groups: []*state.Group{g, inverse}, Ops: inverse.Ops,
		Reversed: reversed, RemoveTrash: []string{trash.ID},
	}))
	img := read(t, repo, f.Scope)
	if len(img.Trash) != 0 || !reflect.DeepEqual(img.Records[restored.Key], restored) {
		t.Fatal("restore did not remove the deletion or retain the new version")
	}
	if !reflect.DeepEqual(img.Reversed, reversed) || !reflect.DeepEqual(img.Groups[g.ID], g) ||
		!reflect.DeepEqual(img.Groups[inverse.ID], inverse) {
		t.Fatal("reversal lost its original or inverse operation")
	}
	g.Ops[0].After.Data["title"] = "星原"
	err := write(t, repo, f.Scope, &state.Delta{Ops: g.Ops[:1]})
	wantStep(t, err, "append operation")
	wantSQLState(t, err, "23505")
	if read(t, repo, f.Scope).Groups[g.ID].Ops[0].After.Data.String("title") != "雾川" {
		t.Fatal("duplicate operation rewrote history")
	}
}

func TestHeldGroupRoundTripsWithoutChangingLiveRows(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	f.History = true
	g := f.group()
	summary := "星原"
	g.Status, g.Via, g.ConnectionID, g.ClientName, g.Summary = "held", core.MCP, core.NewID(), "团团", &summary
	r := f.record("booking", "", core.Data{"title": "雾川", "paid": core.Data{"amount": json.Number("9007199254740993")}})
	operation(g, "create", nil, r)
	g.Pending, g.Ops = g.Ops, nil
	for _, status := range []string{"held", "discarded"} {
		g.Status = status
		testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{g}}))
		img := read(t, repo, f.Scope)
		if _, exists := img.Records[r.Key]; exists || !reflect.DeepEqual(img.Groups[g.ID], g) {
			t.Fatalf("%s operation lost its proposal or became live", status)
		}
	}
	g.Status = "applied"
	err := write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{g}})
	wantStep(t, err, "save change set")
	wantSQLState(t, err, "23514")
}

func TestAppendPreservesPriorOperationAndRejectsVersionGap(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	f.History = true
	g := f.group()
	day := f.record("day", "2026-12-01", core.Data{"city": "雾川"})
	first := operation(g, "create", nil, day)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{day}, Groups: []*state.Group{g}, Ops: g.Ops,
	}))
	loaded := read(t, repo, f.Scope).Groups[g.ID]
	loaded.UpdatedAt = f.Now.Add(time.Microsecond)
	next := core.Clone(day)
	next.UpdatedAt, next.Version, next.Data["city"] = loaded.UpdatedAt, 2, "星原"
	second := operation(loaded, "update", &day, next)
	// Group updates must ignore previously recorded operations in g.Ops.
	loaded.Ops[0].After.Data["city"] = "星原"
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{next}, Groups: []*state.Group{loaded}, Ops: []state.Operation{second},
	}))
	gap := core.Clone(next)
	gap.Version = 4
	err := write(t, repo, f.Scope, &state.Delta{Records: []core.Record{gap}})
	wantStep(t, err, "update entity")
	img := read(t, repo, f.Scope)
	saved := img.Groups[g.ID]
	if saved.UpdatedAt != next.UpdatedAt || saved.CreatedAt != g.CreatedAt ||
		!reflect.DeepEqual(saved.Ops, []state.Operation{first, second}) || !reflect.DeepEqual(img.Records[day.Key], next) {
		t.Fatal("append rewrote history, reset creation time or skipped an entity version")
	}
}
