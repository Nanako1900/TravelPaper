//go:build integration

package storage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestWriteLocksReplayBeforeBookAndLeavesOtherBooksFree(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f, other := newBook(t, repo), newBook(t, repo)
	f.Replay = fingerprint()
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "150ms"
	parallel, err := pgxpool.NewWithConfig(t.Context(), cfg)
	testdb.Require(t, err)
	defer parallel.Close()
	contender := New(parallel)
	err = repo.Run(t.Context(), f.Scope, func(*state.Image) (*state.Delta, error) {
		for _, tc := range []struct {
			book fixture
			fp   *state.Fingerprint
			step string
		}{
			{f, f.Replay, "lock replay"},
			{other, f.Replay, "lock replay"},
			{f, nil, "lock book"},
		} {
			s := tc.book.Scope
			s.Replay = tc.fp
			blocked := write(t, contender, s, nil)
			wantStep(t, blocked, tc.step)
			wantSQLState(t, blocked, "55P03")
		}
		// Readers need no writer lock. A different actor or key can proceed
		// on a different book even while both locks above are held.
		read(t, contender, f.Scope)
		other.Replay = fingerprint()
		other.Replay.Actor[0]++
		testdb.Require(t, write(t, contender, other.Scope, nil))
		other.Replay = fingerprint()
		other.Replay.Key[0]++
		testdb.Require(t, write(t, contender, other.Scope, nil))
		return nil, nil
	})
	testdb.Require(t, err)
}

// Wait for a real blocked backend, without assuming a scheduler delay proves
// anything. The holder is a transaction in this test's isolated schema.
func waitForBlock(t *testing.T, holder pgx.Tx, done <-chan error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		var waiting bool
		err := holder.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_catalog.pg_locks
			WHERE NOT granted AND pg_backend_pid() = ANY(pg_blocking_pids(pid)))`).Scan(&waiting)
		testdb.Require(t, err)
		if waiting {
			return
		}
		select {
		case err := <-done:
			testdb.Require(t, err)
			t.Fatal("competing transaction completed before the lock was released")
		case <-ctx.Done():
			t.Fatal("competing transaction never waited for the lock")
		case <-tick.C:
		}
	}
}

func TestWaitingWriterReadsPreviousCommit(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	key := core.Key{Kind: "member", ID: f.member}
	member := read(t, repo, f.Scope).Records[key]
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	first, err := pool.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = first.Rollback(ctx) }()
	testdb.Require(t, lockBook(ctx, first, f.BookID))
	done := make(chan error, 1)
	stale := errors.New("writer read stale version after lock wait")
	go func() {
		done <- repo.Run(ctx, f.Scope, func(img *state.Image) (*state.Delta, error) {
			r := img.Records[key]
			if r.Version != 2 || r.Data.String("name") != "小禾" {
				return nil, stale
			}
			r.Version, r.Data["name"] = 3, "团团"
			return &state.Delta{Records: []core.Record{r}}, nil
		})
	}()
	waitForBlock(t, first, done)
	member.Version, member.Data["name"] = 2, "小禾"
	testdb.Require(t, save(ctx, first, f.Scope, &state.Delta{Records: []core.Record{member}}))
	testdb.Require(t, first.Commit(ctx))
	err = <-done
	if errors.Is(err, stale) {
		t.Fatal(stale)
	}
	testdb.Require(t, err)
	if r := read(t, repo, f.Scope).Records[key]; r.Version != 3 || r.Data.String("name") != "团团" {
		t.Fatal("waiting writer lost the previous commit")
	}
}

func TestReadUsesOneSnapshotForEntitiesAndHistory(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	writer, err := pool.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = writer.Rollback(ctx) }()
	testdb.Require(t, lockBook(ctx, writer, f.BookID))
	_, err = writer.Exec(ctx, "LOCK TABLE tp_change_sets IN ACCESS EXCLUSIVE MODE")
	testdb.Require(t, err)
	s := f.Scope
	s.History, s.Write = true, false
	done := make(chan error, 1)
	var img *state.Image
	go func() {
		done <- repo.Run(ctx, s, func(i *state.Image) (*state.Delta, error) {
			img = i
			return nil, nil
		})
	}()
	waitForBlock(t, writer, done)
	g := f.group()
	item := f.record("item", "", core.Data{"title": "雾川"})
	operation(g, "create", nil, item)
	testdb.Require(t, save(ctx, writer, f.Scope, &state.Delta{
		Records: []core.Record{item}, Groups: []*state.Group{g}, Ops: g.Ops,
	}))
	testdb.Require(t, writer.Commit(ctx))
	testdb.Require(t, <-done)
	if len(img.Records) != 2 || len(img.Groups) != 0 {
		t.Fatal("reader mixed pre-commit entities with post-commit history")
	}
	again := read(t, repo, s)
	if len(again.Records) != 3 || len(again.Groups) != 1 {
		t.Fatal("new reader did not see the complete commit")
	}
}

func TestPurgeRechecksExpiryAfterConcurrentRestore(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	f.History = true
	r := f.record("item", "", core.Data{"title": "雾川"})
	r.DeletedAt = &f.Now
	trash := trashFor(r)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}, AddTrash: []state.Trash{trash}}))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	writer, err := pool.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = writer.Rollback(ctx) }()
	testdb.Require(t, lockBook(ctx, writer, f.BookID))
	done := make(chan error, 1)
	go func() {
		_, purgeErr := repo.Purge(ctx, trash.ExpiresAt)
		done <- purgeErr
	}()
	waitForBlock(t, writer, done)
	r.Version, r.DeletedAt = 2, nil
	testdb.Require(t, save(ctx, writer, f.Scope, &state.Delta{Records: []core.Record{r}, RemoveTrash: []string{trash.ID}}))
	testdb.Require(t, writer.Commit(ctx))
	testdb.Require(t, <-done)
	img := read(t, repo, f.Scope)
	if got := img.Records[r.Key]; got.Version != 2 || got.DeletedAt != nil || len(img.Trash) != 0 {
		t.Fatal("cleanup deleted a concurrently restored item")
	}
}
