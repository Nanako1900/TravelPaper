//go:build integration

package storage

import (
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func fingerprint() *state.Fingerprint {
	return &state.Fingerprint{Actor: [32]byte{1}, Key: [32]byte{2}, Request: [32]byte{3}}
}

func TestMembershipPrecedesBookAndReplayReads(t *testing.T) {
	repo := New(testdb.New(t))
	f, foreign := newBook(t, repo), newBook(t, repo)
	f.Replay = fingerprint()
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Memo: &state.Memo{Request: f.Replay.Request, Status: 204}}))
	unauthorized := func(s state.Scope) {
		t.Helper()
		for _, writing := range []bool{false, true} {
			s.Write = writing
			err := repo.Run(t.Context(), s, func(*state.Image) (*state.Delta, error) {
				t.Fatal("unauthorized callback received a book or a memo")
				return nil, nil
			})
			wantMissing(t, err)
		}
	}
	other := f.Scope
	other.UserID = foreign.UserID
	unauthorized(other)
	other.BookID = core.NewID()
	unauthorized(other)
	ids, err := repo.BookIDs(t.Context(), f.UserID)
	testdb.Require(t, err)
	if !slices.Equal(ids, []string{f.BookID}) {
		t.Fatal("book listing crossed membership boundaries")
	}
	member := read(t, repo, f.Scope).Records[core.Key{Kind: "member", ID: f.member}]
	member.Version, member.Data["status"] = 2, "removed"
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{member}}))
	unauthorized(f.Scope)
	ids, err = repo.BookIDs(t.Context(), f.UserID)
	testdb.Require(t, err)
	if len(ids) != 0 {
		t.Fatal("removed member retained book access")
	}
}

func TestScopedDeltasCannotWriteAnotherBook(t *testing.T) {
	repo := New(testdb.New(t))
	f, other := newBook(t, repo), newBook(t, repo)
	r := other.record("item", "", core.Data{"title": "雾川"})
	g := other.group()
	testdb.Require(t, write(t, repo, other.Scope, &state.Delta{Groups: []*state.Group{g}}))
	err := write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}})
	wantStep(t, err, "validate entity")
	err = write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{g}})
	wantStep(t, err, "validate change set")
	g.BookID = f.BookID
	err = write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{g}})
	wantStep(t, err, "save change set")
	r.BookID = f.BookID
	op := operation(g, "create", nil, r)
	err = write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}, Ops: []state.Operation{op}})
	wantStep(t, err, "append operation")
	other.History = true
	img := read(t, repo, other.Scope)
	if len(img.Records) != 2 || len(img.Groups[g.ID].Ops) != 0 || len(read(t, repo, f.Scope).Records) != 2 {
		t.Fatal("cross-book mutation reached a book")
	}
}

func TestReplayMaintainsOriginalFingerprintAndExpiresAt24Hours(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	f.Replay = fingerprint()
	g := f.group()
	memo := &state.Memo{Request: f.Replay.Request, Status: 201, Body: []byte(`{"title":"示例之旅"}`), GroupID: g.ID, MemberID: g.MemberID}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{g}, Memo: memo}))
	for _, changed := range []*[32]byte{&f.Replay.Actor, &f.Replay.Key} {
		changed[0]++
		if read(t, repo, f.Scope).Replay != nil {
			t.Fatal("memo escaped the actor or key scope")
		}
		changed[0]--
	}
	f.Replay.Request[0]++
	f.Now = f.Now.Add(24*time.Hour - time.Microsecond)
	if got := read(t, repo, f.Scope).Replay; !reflect.DeepEqual(got, memo) {
		t.Fatal("memo did not yield the original status, body, group and request digest")
	}
	again := &state.Memo{Request: f.Replay.Request, Status: 204}
	err := write(t, repo, f.Scope, &state.Delta{Memo: again})
	wantStep(t, err, "save replay")
	f.Now = f.Now.Add(time.Microsecond)
	if read(t, repo, f.Scope).Replay != nil {
		t.Fatal("memo remained valid at 24 hours")
	}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Memo: again}))
	if !reflect.DeepEqual(read(t, repo, f.Scope).Replay, again) {
		t.Fatal("expired key could not be reused with a null body and no group")
	}
}

func TestLegacyReplayResolvesMemberFromOriginalGroup(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	f.Replay = fingerprint()
	g := f.group()
	// A pre-0004 response has no member column value.
	m := &state.Memo{Request: f.Replay.Request, Status: 201, GroupID: g.ID}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{g}, Memo: m}))
	got := read(t, repo, f.Scope).Replay
	if got == nil || got.MemberID != g.MemberID || got.MemberID == "" {
		t.Fatal("missing original group author")
	}
}

func TestFailedBatchRollsBackEntitiesHistoryTrashAndMemo(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	f.History, f.Replay = true, fingerprint()
	g := f.group()
	item := f.record("item", "", core.Data{"title": "雾川"})
	operation(g, "create", nil, item)
	deleted := item
	deleted.Version, deleted.DeletedAt = 2, &f.Now
	operation(g, "delete", &item, deleted)
	d := &state.Delta{Records: []core.Record{item, deleted}, Groups: []*state.Group{g}, Ops: g.Ops,
		AddTrash: []state.Trash{trashFor(deleted)}, Memo: &state.Memo{Request: f.Replay.Request, Status: 199, GroupID: g.ID}}
	err := write(t, repo, f.Scope, d)
	wantStep(t, err, "save replay")
	wantSQLState(t, err, "23514")
	img := read(t, repo, f.Scope)
	if len(img.Records) != 2 || len(img.Groups) != 0 || len(img.Trash) != 0 || img.Replay != nil {
		t.Fatal("failed final statement committed partial state")
	}
	countRows(t, pool, "SELECT count(*) FROM tp_operations", 0)
	d.Memo.Status = 204
	testdb.Require(t, write(t, repo, f.Scope, d))
	countRows(t, pool, "SELECT count(*) FROM tp_operations", 2)
}

func TestCallbackFailureNilDeltaAndReadOnlyScopeCannotWrite(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	r := f.record("day", "2026-12-01", core.Data{"city": "雾川"})
	d := &state.Delta{Records: []core.Record{r}}
	err := repo.Run(t.Context(), f.Scope, func(*state.Image) (*state.Delta, error) { return d, fs.ErrInvalid })
	wantStep(t, err, "evaluate changes")
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("callback cause lost")
	}
	testdb.Require(t, repo.Run(t.Context(), f.Scope, func(img *state.Image) (*state.Delta, error) {
		img.Records[r.Key] = r
		return nil, nil
	}))
	f.Write = false
	wantStep(t, write(t, repo, f.Scope, d), "validate transaction")
	if _, exists := read(t, repo, f.Scope).Records[r.Key]; exists {
		t.Fatal("read-only or failed callback wrote data")
	}
}

func TestWritePreparationErrorNamesFailingOperation(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	g := f.group()
	item := f.record("item", "", core.Data{"title": "雾川"})
	operation(g, "create", nil, item)
	// The latest-final lookup now reads tp_operations before any write.
	// Break an INSERT-only column to exercise the batch preparation path.
	_, err := pool.Exec(t.Context(), "ALTER TABLE tp_operations RENAME COLUMN before_version TO test_missing")
	testdb.Require(t, err)
	delta := &state.Delta{Records: []core.Record{item}, Groups: []*state.Group{g}, Ops: g.Ops}
	err = write(t, repo, f.Scope, delta)
	wantSQLState(t, err, "42703")
	wantStep(t, err, "append operation")
	countRows(t, pool, "SELECT count(*) FROM tp_items", 0)
	countRows(t, pool, "SELECT count(*) FROM tp_change_sets", 0)
	_, err = pool.Exec(t.Context(), "ALTER TABLE tp_operations RENAME TO tp_missing")
	testdb.Require(t, err)
	err = write(t, repo, f.Scope, delta)
	wantSQLState(t, err, "42P01")
	wantStep(t, err, "load snapshots")
	countRows(t, pool, "SELECT count(*) FROM tp_items", 0)
	countRows(t, pool, "SELECT count(*) FROM tp_change_sets", 0)
}
