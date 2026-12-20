//go:build integration

package storage

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestWaitingWriterSamplesClockAfterLockForMemoAndView(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	f.Replay = fingerprint()
	memo := &state.Memo{Request: f.Replay.Request, Status: 204}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Memo: memo}))
	expiry := f.Now.Add(24 * time.Hour)
	var released atomic.Bool
	f.Clock = func() time.Time {
		if !released.Load() {
			return expiry.Add(-time.Microsecond)
		}
		return expiry
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	first, err := pool.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = first.Rollback(ctx) }()
	testdb.Require(t, lockBook(ctx, first, f.BookID))
	stale := errors.New("writer used pre-lock time at the 24h boundary")
	done := make(chan error, 1)
	go func() {
		done <- repo.Run(ctx, f.Scope, func(img *state.Image) (*state.Delta, error) {
			if !img.AsOf.Equal(expiry) || img.Replay != nil {
				return nil, stale
			}
			return &state.Delta{Memo: memo}, nil
		})
	}()
	waitForBlock(t, first, done)
	released.Store(true)
	testdb.Require(t, first.Commit(ctx))
	err = <-done
	if errors.Is(err, stale) {
		t.Fatal(stale)
	}
	testdb.Require(t, err)
	var created time.Time
	testdb.Require(t, pool.QueryRow(ctx, "SELECT created_at FROM tp_idempotency_keys").Scan(&created))
	if !created.Equal(expiry) {
		t.Fatal("memo did not use the same post-lock time")
	}
}
