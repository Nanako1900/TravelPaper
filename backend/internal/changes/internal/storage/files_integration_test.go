//go:build integration

package storage

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

var fileDigest = strings.Repeat("a", 64)

func (f fixture) stage(t *testing.T, registry object.Registry) string {
	t.Helper()
	key := core.NewID()
	testdb.Require(t, registry.Stage(t.Context(), f.BookID, key, fileDigest, f.Now))
	return key
}

func (f fixture) attachment(key string) core.Record {
	r := f.record("attachment", "", core.Data{
		"_object": key, "_digest": fileDigest, "mime": "image/jpeg", "size": 64,
		"visibility": "private", "role": "inbox", "target": nil, "uploaded_by_member_id": f.member,
	})
	r.PrivateTo = f.UserID
	return r
}

func (f fixture) proposedFile(before *core.Record, after core.Record) *state.Group {
	g := f.aiGroup("雾川")
	g.Status, g.Closed = "held", true
	operation(g, "create", before, after)
	g.Pending, g.Ops = g.Ops, nil
	return g
}

func wantFile(t *testing.T, pool *pgxpool.Pool, f fixture, key, status string) {
	t.Helper()
	countRows(t, pool, `SELECT count(*) FROM tp_file_objects
		WHERE id=$1 AND book_id=$2 AND digest=$3 AND created_at=$4 AND status=$5`,
		1, key, f.BookID, fileDigest, f.Now, status)
}

func neverRemove(context.Context, string) error { return errors.New("unexpected removal") }

func sweepFiles(t *testing.T, registry object.Registry, now time.Time, want ...string) {
	t.Helper()
	var removed []string
	n, err := registry.Sweep(t.Context(), now, func(_ context.Context, key string) error {
		removed = append(removed, key)
		return nil
	})
	testdb.Require(t, err)
	slices.Sort(removed)
	slices.Sort(want)
	if n != int64(len(want)) || !slices.Equal(removed, want) {
		t.Fatalf("unexpected removal set, claimed %d, deleted %d, want %d", n, len(removed), len(want))
	}
}

func TestFileReservationsExpireAtOneHourOrFinishIndividually(t *testing.T) {
	pool := testdb.New(t)
	registry := New(pool)
	f := newBook(t, New(pool))
	ctx := t.Context()
	a, b := f.stage(t, registry), f.stage(t, registry)
	wantFile(t, pool, f, a, "writing")
	wantSQLState(t, registry.Stage(ctx, f.BookID, a, fileDigest, f.Now.Add(time.Hour)), "23505")
	wantSQLState(t, registry.Stage(ctx, f.BookID, core.NewID(), strings.ToUpper(fileDigest), f.Now), "23514")
	alias := "{" + a + "}"
	wantStep(t, registry.Stage(ctx, f.BookID, alias, fileDigest, f.Now), "validate file reservation")
	wantStep(t, registry.Stage(ctx, "{"+f.BookID+"}", core.NewID(), fileDigest, f.Now), "validate file reservation")
	wantStep(t, registry.Finish(ctx, alias, neverRemove), "validate file reservation")
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects", 2)

	var removed []string
	testdb.Require(t, registry.Finish(ctx, a, func(_ context.Context, key string) error {
		removed = append(removed, key)
		return nil
	}))
	if !slices.Equal(removed, []string{a}) {
		t.Fatal("finish did not delete exactly the canceled upload")
	}
	testdb.Require(t, registry.Finish(ctx, a, neverRemove))
	wantFile(t, pool, f, b, "writing")
	at := f.Now.Add(time.Hour)
	sweepFiles(t, registry, at.Add(-time.Microsecond))
	sweepFiles(t, registry, at, b)
	sweepFiles(t, registry, at)
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects", 0)
}

func TestFileAdoptionChecksLiveAndHeldReferences(t *testing.T) {
	pool := testdb.New(t)
	repo, registry := New(pool), New(pool)
	f, other := newBook(t, repo), newBook(t, repo)
	own, foreign, deleting := f.stage(t, registry), other.stage(t, registry), f.stage(t, registry)
	ready, otherReady := f.stage(t, registry), other.stage(t, registry)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{f.attachment(ready)}}))
	testdb.Require(t, write(t, repo, other.Scope, &state.Delta{Records: []core.Record{other.attachment(otherReady)}}))
	wantStep(t, registry.Finish(t.Context(), deleting, func(context.Context, string) error {
		return fs.ErrPermission
	}), "delete file")
	wantFile(t, pool, f, deleting, "deleting")

	for _, tc := range []struct{ name, key, digest, step string }{
		{"missing", core.NewID(), fileDigest, "adopt file"},
		{"foreign", foreign, fileDigest, "adopt file"},
		{"digest", own, strings.Repeat("b", 64), "adopt file"},
		{"foreign ready", otherReady, fileDigest, "adopt file"},
		{"digest ready", ready, strings.Repeat("b", 64), "adopt file"},
		{"deleting", deleting, fileDigest, "adopt file"},
		{"alias", "{" + own + "}", fileDigest, "validate attachment"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := f.attachment(tc.key)
			r.Data["_digest"] = tc.digest
			for _, d := range []*state.Delta{
				{Records: []core.Record{r}},
				{Groups: []*state.Group{f.proposedFile(nil, r)}},
			} {
				d.Records = append(d.Records, f.record("item", "", core.Data{"title": "星原"}))
				wantStep(t, write(t, repo, f.Scope, d), tc.step)
			}
		})
	}
	r := f.attachment(own)
	r.BookID = other.BookID
	wantStep(t, write(t, repo, f.Scope, &state.Delta{
		Groups: []*state.Group{f.proposedFile(nil, r)},
	}), "validate attachment")
	countRows(t, pool, "SELECT count(*) FROM tp_items", 0)
	countRows(t, pool, "SELECT count(*) FROM tp_attachments", 2)
	countRows(t, pool, "SELECT count(*) FROM tp_change_sets", 0)
	wantFile(t, pool, f, own, "writing")
	wantFile(t, pool, other, foreign, "writing")
	wantFile(t, pool, f, deleting, "deleting")
}

func TestFileAdoptionRollsBackWithBookCommit(t *testing.T) {
	pool := testdb.New(t)
	repo, registry := New(pool), New(pool)
	f := newBook(t, repo)
	a, b := f.stage(t, registry), f.stage(t, registry)
	s := f.snapshot("manual")
	s.MemberID = core.NewID() // deferred FK fails only after both adoptions
	d := &state.Delta{Records: []core.Record{f.attachment(a)}, AddSnapshots: []*state.Snapshot{s},
		Groups: []*state.Group{f.proposedFile(nil, f.attachment(b))}}
	err := write(t, repo, f.Scope, d)
	wantStep(t, err, "commit book transaction")
	wantSQLState(t, err, "23503")
	wantFile(t, pool, f, a, "writing")
	wantFile(t, pool, f, b, "writing")
	countRows(t, pool, "SELECT count(*) FROM tp_attachments", 0)
	countRows(t, pool, "SELECT count(*) FROM tp_change_sets", 0)

	s.MemberID = f.member
	testdb.Require(t, write(t, repo, f.Scope, d))
	for _, key := range []string{a, b} {
		wantFile(t, pool, f, key, "ready")
		testdb.Require(t, registry.Finish(t.Context(), key, neverRemove))
	}
	sweepFiles(t, registry, f.Now.Add(720*time.Hour))
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects", 2)
}

func TestFileSweepFollowsConfirmationAndDiscardOfClosedHeldGroups(t *testing.T) {
	pool := testdb.New(t)
	repo, registry := New(pool), New(pool)
	f := newBook(t, repo)
	a, b := f.stage(t, registry), f.stage(t, registry)
	r := f.attachment(a)
	accepted, rejected := f.proposedFile(nil, r), f.proposedFile(nil, f.attachment(b))
	d := &state.Delta{Groups: []*state.Group{accepted, rejected}}
	testdb.Require(t, write(t, repo, f.Scope, d))
	sweepFiles(t, registry, f.Now.Add(720*time.Hour))
	countRows(t, pool, "SELECT count(*) FROM tp_attachments", 0)

	accepted.Status, rejected.Status = "applied", "discarded"
	d.Records, d.Ops, accepted.Pending = []core.Record{r}, accepted.Pending, nil
	testdb.Require(t, write(t, repo, f.Scope, d))
	testdb.Require(t, registry.Finish(t.Context(), b, neverRemove))
	sweepFiles(t, registry, f.Now, b)
	wantFile(t, pool, f, a, "ready")
	countRows(t, pool, "SELECT count(*) FROM tp_attachments", 1)
	countRows(t, pool, "SELECT count(*) FROM tp_change_sets WHERE status='discarded' AND pending IS NOT NULL", 1)
}

func TestFileSweepKeepsTombstoneButNotHistorySnapshotsOrHeldRestore(t *testing.T) {
	pool := testdb.New(t)
	repo, registry := New(pool), New(pool)
	f := newBook(t, repo)
	key := f.stage(t, registry)
	record := f.attachment(key)
	removed, restored := record, record
	removed.Version, removed.DeletedAt, restored.Version = 2, &f.Now, 3
	history := f.group()
	operation(history, "create", nil, record)
	operation(history, "delete", &record, removed)
	proposal := f.proposedFile(&removed, restored)
	trash := trashFor(removed)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{record, removed}, AddTrash: []state.Trash{trash},
		Groups: []*state.Group{history, proposal}, Ops: history.Ops,
		AddSnapshots: []*state.Snapshot{f.snapshot("manual", record)},
	}))
	before := trash.ExpiresAt.Add(-time.Microsecond)
	purgeCount(t, repo, before, 0)
	sweepFiles(t, registry, before)
	sweepFiles(t, registry, trash.ExpiresAt)
	purgeCount(t, repo, trash.ExpiresAt, 1)
	sweepFiles(t, registry, trash.ExpiresAt, key)
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects", 0)
	countRows(t, pool, "SELECT count(*) FROM tp_snapshots", 1)
	countRows(t, pool, "SELECT count(*) FROM tp_operations", 2)

	// Description changes to the old proposal must still work after expiry.
	proposal.UpdatedAt = trash.ExpiresAt
	summary := "星原"
	proposal.Summary = &summary
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{proposal}}))
	countRows(t, pool, "SELECT count(*) FROM tp_change_sets WHERE status='held' AND summary=$1", 1, summary)
}

func TestFileSweepSharedReferencesRestoreAndBookExpiry(t *testing.T) {
	pool := testdb.New(t)
	repo, registry := New(pool), New(pool)
	f, other := newBook(t, repo), newBook(t, repo)
	key, retained := f.stage(t, registry), other.stage(t, registry)
	testdb.Require(t, write(t, repo, other.Scope, &state.Delta{Records: []core.Record{other.attachment(retained)}}))
	a, b := f.attachment(key), f.attachment(key)
	a.DeletedAt, b.DeletedAt = &f.Now, &f.Now
	trashA, trashB := trashFor(a), trashFor(b)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{a, b}, AddTrash: []state.Trash{trashA, trashB},
	}))
	b.Version, b.DeletedAt = 2, nil
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{b}, RemoveTrash: []string{trashB.ID}}))
	purgeCount(t, repo, trashA.ExpiresAt, 1)
	sweepFiles(t, registry, trashA.ExpiresAt)
	wantFile(t, pool, f, key, "ready")
	// The shared bytes survived, but the first reference's recovery period ended.
	a.Version, a.DeletedAt = 2, nil
	wantStep(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{a}, Recreate: map[core.Key]int64{a.Key: a.Version},
	}), "validate attachment")

	book := read(t, repo, f.Scope).Records[core.Key{Kind: "book", ID: f.BookID}]
	book.Version, book.DeletedAt = 2, &trashA.ExpiresAt
	held := f.stage(t, registry)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{book}, Groups: []*state.Group{f.proposedFile(nil, f.attachment(held))},
	}))
	expires := book.DeletedAt.Add(168 * time.Hour)
	purgeCount(t, repo, expires.Add(-time.Microsecond), 0)
	sweepFiles(t, registry, expires.Add(-time.Microsecond))
	purgeCount(t, repo, expires, 1)
	sweepFiles(t, registry, expires, key, held)
	wantFile(t, pool, other, retained, "ready")
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects", 1)
}
