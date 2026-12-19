//go:build integration

package storage

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func (f fixture) page() core.Record {
	return f.record("page", "", core.Data{"kind": "page", "title": "示例之旅", "sort": "a",
		"pinned_date": nil, "body_md": "雾川"})
}

func (f fixture) journal() core.Record {
	return f.record("journal", "", core.Data{"member_id": f.member, "date": "2026-12-02", "body_md": "星原"})
}

func wantConstraint(t *testing.T, err error, code, name string) {
	t.Helper()
	wantSQLState(t, err, code)
	if pg, ok := errors.AsType[*pgconn.PgError](err); !ok || pg.ConstraintName != name {
		t.Fatalf("expected constraint %s", name)
	}
}

func TestJournalLiveUniquenessScopesBookMemberAndDay(t *testing.T) {
	repo := New(testdb.New(t))
	f, other := newBook(t, repo), newBook(t, repo)
	one, duplicate, tomorrow := f.journal(), f.journal(), f.journal()
	tomorrow.Data["date"] = "2026-12-03"
	member := f.record("member", "", core.Data{"name": "小禾", "order": 2, "status": "active"})
	two := f.journal()
	two.By, two.Data["member_id"] = member.ID, member.ID
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{member, one, tomorrow, two}}))
	member.BookID, two.BookID = other.BookID, other.BookID
	testdb.Require(t, write(t, repo, other.Scope, &state.Delta{Records: []core.Record{member, two}}))
	err := write(t, repo, f.Scope, &state.Delta{Records: []core.Record{duplicate}})
	wantStep(t, err, "insert entity")
	wantConstraint(t, err, "23505", "tp_journals_live_day")
	deleted := one
	deleted.Version, deleted.DeletedAt = 2, &f.Now
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{deleted, duplicate}}))
	restored := one
	restored.Version = 3
	err = write(t, repo, f.Scope, &state.Delta{Records: []core.Record{restored}})
	wantStep(t, err, "update entity")
	wantConstraint(t, err, "23505", "tp_journals_live_day")
	img := read(t, repo, f.Scope)
	if !reflect.DeepEqual(img.Records[one.Key], deleted) || !reflect.DeepEqual(img.Records[duplicate.Key], duplicate) {
		t.Fatal("failed restoration changed an existing journal or its tombstone")
	}
}

func TestJournalRequiresValidDayAndMember(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	for _, tc := range []struct {
		field, constraint string
		value             any
	}{
		{"date", "tp_journals_date", nil},
		{"date", "tp_journals_date", "2026-02-29"},
		{"date", "tp_journals_date", "2026-2-1"},
		{"member_id", "tp_journals_member", nil},
		{"member_id", "tp_journals_member", "invalid"},
	} {
		r := f.journal()
		r.Data[tc.field] = tc.value
		err := write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}})
		wantStep(t, err, "insert entity")
		wantConstraint(t, err, "23514", tc.constraint)
	}
}

func TestHistoryPurgeCascadesOnlyWithinExpiredBook(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f, kept := newBook(t, repo), newBook(t, repo)
	for _, book := range []fixture{f, kept} {
		page, journal := book.page(), book.journal()
		group := book.aiGroup("雾川")
		pre := book.snapshot("auto_ai")
		group.PreSnapshotID, pre.GroupID = pre.ID, group.ID
		operation(group, "create", nil, page)
		operation(group, "create", nil, journal)
		testdb.Require(t, write(t, repo, book.Scope, &state.Delta{
			Records: []core.Record{page, journal}, Groups: []*state.Group{group}, Ops: group.Ops,
			AddSnapshots: []*state.Snapshot{pre, book.snapshot("manual", page, journal), book.snapshot("final", page, journal)},
		}))
	}
	kept.Snapshots, kept.History = true, true
	before := read(t, repo, kept.Scope)
	deleted := read(t, repo, f.Scope).Records[core.Key{Kind: "book", ID: f.BookID}]
	deleted.Version, deleted.DeletedAt = 2, &f.Now
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{deleted}}))
	expires := f.Now.Add(7 * 24 * time.Hour)
	purgeCount(t, repo, expires.Add(-time.Microsecond), 0)
	countRows(t, pool, "SELECT count(*) FROM tp_snapshots WHERE book_id = $1", 3, f.BookID)
	purgeCount(t, repo, expires, 1)
	countRows(t, pool, "SELECT count(*) FROM tp_snapshots WHERE book_id = $1", 0, f.BookID)
	countRows(t, pool, "SELECT count(*) FROM tp_entities WHERE book_id = $1", 0, f.BookID)
	if !reflect.DeepEqual(read(t, repo, kept.Scope), before) {
		t.Fatal("book cleanup changed another book's snapshots, pages, journals or history")
	}
}

func TestHistoryMigrationProtectsDocumentsOperationsAndClosedGroups(t *testing.T) {
	for _, source := range []string{"page", "journal", "snapshot", "operation", "held", "discarded", "closed"} {
		t.Run(source, func(t *testing.T) {
			pool := testdb.New(t)
			repo := New(pool)
			f := newBook(t, repo)
			f.History, f.Snapshots = true, true
			d, constraint := historyFixture(f, source)
			testdb.Require(t, write(t, repo, f.Scope, d))
			before := read(t, repo, f.Scope)
			downgradeTo(t, pool, 6)
			err := store.Migrate(t.Context(), pool, "down")
			wantConstraint(t, err, "23514", constraint)
			countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", 6)
			if !reflect.DeepEqual(read(t, repo, f.Scope), before) {
				t.Fatal("failed downgrade changed a book or its history")
			}
		})
	}
}

func historyFixture(f fixture, source string) (*state.Delta, string) {
	g := f.aiGroup("雾川")
	d := &state.Delta{Groups: []*state.Group{g}}
	switch source {
	case "page":
		d.Records = []core.Record{f.page()}
		return d, "tp_history_rollback_entities"
	case "journal":
		d.Records = []core.Record{f.journal()}
		return d, "tp_history_rollback_entities"
	case "snapshot":
		d.AddSnapshots = []*state.Snapshot{f.snapshot("manual", f.page())}
		return d, "tp_history_rollback_snapshots"
	case "operation":
		operation(g, "create", nil, f.page())
		d.Ops = g.Ops
		return d, "tp_history_rollback_operations"
	case "held", "discarded":
		operation(g, "create", nil, f.journal())
		g.Status, g.Pending, g.Ops = source, g.Ops, nil
		return d, "tp_history_rollback_pending"
	default:
		g.Closed = true
		return d, "tp_history_rollback_closed"
	}
}
