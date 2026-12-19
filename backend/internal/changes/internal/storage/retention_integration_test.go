//go:build integration

package storage

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestAutomaticRetentionUsesDestinationDayAndKeepsManualAndFinal(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	f.Now = time.Date(2026, 12, 1, 23, 59, 0, 0, time.UTC)
	f.Snapshots = true
	old, manual, final := f.snapshot("auto_daily"), f.snapshot("manual"), f.snapshot("final")
	f.Now = f.Now.Add(2 * time.Minute)
	latest := f.snapshot("auto_restore")
	f.Now = f.Now.Add(18 * time.Hour)
	next := f.snapshot("auto_daily")
	if old.Day != latest.Day || latest.Day == next.Day {
		t.Fatal("invalid destination dates in test fixture")
	}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{AddSnapshots: []*state.Snapshot{old, latest, next, manual, final}}))
	first := old.CreatedAt.Add(30 * 24 * time.Hour)
	purgeCount(t, repo, first.Add(-time.Microsecond), 0)
	purgeCount(t, repo, first, 1)
	mid := read(t, repo, f.Scope)
	if len(mid.Snapshots) != 4 || mid.Snapshots[old.ID] != nil || mid.Snapshots[next.ID] == nil || mid.Snapshots[latest.ID] == nil {
		t.Fatal("wrong daily retention")
	}
	year := latest.CreatedAt.Add(365 * 24 * time.Hour)
	purgeCount(t, repo, year.Add(-time.Microsecond), 0)
	purgeCount(t, repo, year, 1)
	left := read(t, repo, f.Scope).Snapshots
	if len(left) != 3 || left[latest.ID] != nil || left[next.ID] == nil {
		t.Fatal("wrong annual retention")
	}
	purgeCount(t, repo, year.Add(700*24*time.Hour), 1)
	kept := read(t, repo, f.Scope).Snapshots
	if len(kept) != 2 || kept[manual.ID] == nil || kept[final.ID] == nil {
		t.Fatal("manual/final must survive annual pruning")
	}
}
