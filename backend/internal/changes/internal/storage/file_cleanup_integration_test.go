//go:build integration

package storage

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestFileCleanupRechecksReferencesAfterWaitingForBook(t *testing.T) {
	for _, mode := range []string{"finish writing", "sweep ready"} {
		t.Run(mode, func(t *testing.T) {
			pool := testdb.New(t)
			repo, registry := New(pool), New(pool)
			f := newBook(t, repo)
			key := f.stage(t, registry)
			record := f.attachment(key)
			d := &state.Delta{Records: []core.Record{record}}
			if mode == "sweep ready" {
				// Make the object eligible for the initial query, then race
				// cleanup against a new proposal adopting the same bytes.
				old := f.proposedFile(nil, f.attachment(key))
				testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{old}}))
				old.Status = "discarded"
				testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{old}}))
				d = &state.Delta{Groups: []*state.Group{f.proposedFile(nil, record)}}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			tx, err := pool.Begin(ctx)
			testdb.Require(t, err)
			defer func() { _ = tx.Rollback(ctx) }()
			testdb.Require(t, lockBook(ctx, tx, f.BookID))
			done := make(chan error, 1)
			go func() {
				if mode == "finish writing" {
					done <- registry.Finish(ctx, key, neverRemove)
					return
				}
				_, sweepErr := registry.Sweep(ctx, f.Now, neverRemove)
				done <- sweepErr
			}()
			waitForBlock(t, tx, done)
			testdb.Require(t, save(ctx, tx, f.Scope, d))
			testdb.Require(t, tx.Commit(ctx))
			testdb.Require(t, <-done)
			wantFile(t, pool, f, key, "ready")
			sweepFiles(t, registry, f.Now.Add(time.Hour))
		})
	}
}

func TestFileCleanupCommitsBeforeIOAndRecoversAfterPoolClosure(t *testing.T) {
	pool := testdb.New(t)
	f := newBook(t, New(pool))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cfg := pool.Config()
	cfg.MaxConns = 1
	worker, err := pgxpool.NewWithConfig(ctx, cfg)
	testdb.Require(t, err)
	defer worker.Close()
	registry := New(worker)
	key := f.stage(t, registry)
	err = registry.Finish(ctx, key, func(ctx context.Context, got string) error {
		if got != key || worker.Stat().AcquiredConns() != 0 {
			t.Fatal("external deletion used the wrong key or held a database connection")
		}
		wantFile(t, pool, f, key, "deleting")
		// With just one pool slot, even the same book is free to accept a
		// new command. It can no longer adopt this object.
		rejected := New(worker).Run(ctx, f.Scope, func(*state.Image) (*state.Delta, error) {
			return &state.Delta{Records: []core.Record{f.attachment(key)}}, nil
		})
		wantStep(t, rejected, "adopt file")
		worker.Close() // removal succeeded but its acknowledgement cannot commit
		return nil
	})
	wantStep(t, err, "forget deleted file")
	wantFile(t, pool, f, key, "deleting")
	wantStep(t, registry.Stage(ctx, f.BookID, core.NewID(), fileDigest, f.Now), "reserve file")
	wantStep(t, registry.Finish(ctx, key, neverRemove), "find file reservation")
	_, err = registry.Sweep(ctx, f.Now, neverRemove)
	wantStep(t, err, "list unused files")
	sweepFiles(t, New(pool), f.Now, key)
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects", 0)
}

func TestFileSweepAdvancesPastFailedDeletionsAndRetriesNextRun(t *testing.T) {
	pool := testdb.New(t)
	registry := New(pool)
	f := newBook(t, New(pool))
	keys := make([]string, 129) // force a second page
	for i := range keys {
		keys[i] = f.stage(t, registry)
	}
	slices.Sort(keys)
	blocked := keys[0]
	cause := errors.New(blocked)
	var attempted []string
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	n, err := registry.Sweep(ctx, f.Now.Add(time.Hour), func(_ context.Context, key string) error {
		attempted = append(attempted, key)
		if key == blocked {
			return cause
		}
		return nil
	})
	wantStep(t, err, "delete file")
	if !errors.Is(err, cause) || n != int64(len(keys)-1) || !slices.Equal(attempted, keys) {
		t.Fatal("sweep lost a failure, repeated an attempt or stopped before the last eligible object")
	}
	wantFile(t, pool, f, blocked, "deleting")
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects", 1)
	testdb.Require(t, registry.Finish(ctx, blocked, neverRemove))
	sweepFiles(t, registry, f.Now.Add(time.Hour), blocked)
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects", 0)
}

func TestFileSweepSkipsFailedClaimAndProcessesIndependentFiles(t *testing.T) {
	pool := testdb.New(t)
	registry := New(pool)
	f := newBook(t, New(pool))
	ctx := t.Context()
	keys := []string{core.NewID(), core.NewID()}
	slices.Sort(keys)
	testdb.Require(t, registry.Stage(ctx, f.BookID, keys[0], fileDigest, f.Now))
	testdb.Require(t, registry.Stage(ctx, f.BookID, keys[1], strings.Repeat("b", 64), f.Now))
	_, err := pool.Exec(ctx, `ALTER TABLE tp_file_objects ADD CONSTRAINT test_claim
		CHECK (status <> 'deleting' OR digest <> repeat('a',64))`)
	testdb.Require(t, err)
	var removed []string
	at := f.Now.Add(time.Hour)
	n, err := registry.Sweep(ctx, at, func(_ context.Context, key string) error {
		removed = append(removed, key)
		return nil
	})
	wantStep(t, err, "mark file for deletion")
	wantConstraint(t, err, "23514", "test_claim")
	if n != 1 || !slices.Equal(removed, keys[1:]) {
		t.Fatal("sweep deleted an unclaimed file or ignored an independent one")
	}
	wantFile(t, pool, f, keys[0], "writing")
	_, err = pool.Exec(ctx, "ALTER TABLE tp_file_objects DROP CONSTRAINT test_claim")
	testdb.Require(t, err)
	sweepFiles(t, registry, at, keys[0])
}

func TestFileCleanupFailedCommitNeverCallsExternalStore(t *testing.T) {
	pool := testdb.New(t)
	registry := New(pool)
	f := newBook(t, New(pool))
	key := f.stage(t, registry)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `CREATE TABLE test_status (name text PRIMARY KEY);
		INSERT INTO test_status VALUES ('writing');
		ALTER TABLE tp_file_objects ADD CONSTRAINT test_deferred FOREIGN KEY (status)
		REFERENCES test_status(name) DEFERRABLE INITIALLY DEFERRED`)
	testdb.Require(t, err)
	called := false
	err = registry.Finish(ctx, key, func(context.Context, string) error {
		called = true
		return nil
	})
	wantStep(t, err, "commit file cleanup")
	wantConstraint(t, err, "23503", "test_deferred")
	if called {
		t.Fatal("storage deletion preceded the failed commit")
	}
	wantFile(t, pool, f, key, "writing")
}

func TestFileConcurrentSweepsCountEachRemovalOnce(t *testing.T) {
	pool := testdb.New(t)
	f := newBook(t, New(pool))
	first, second := New(pool), New(pool)
	key := f.stage(t, first)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	at := f.Now.Add(time.Hour)
	var concurrent int64
	n, err := first.Sweep(ctx, at, func(ctx context.Context, got string) error {
		if got != key {
			t.Fatal("unexpected object")
		}
		// Pause between the first worker's durable claim and acknowledgement.
		var otherErr error
		concurrent, otherErr = second.Sweep(ctx, at, func(_ context.Context, retry string) error {
			if retry != key {
				t.Fatal("retry changed object")
			}
			return nil
		})
		return otherErr
	})
	testdb.Require(t, err)
	if n+concurrent != 1 {
		t.Fatalf("overlapping sweeps counted %d removals for one object", n+concurrent)
	}
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects", 0)
}
