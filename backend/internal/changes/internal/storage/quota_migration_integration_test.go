//go:build integration

package storage

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestDailyAudienceRefusesUnsafeDowngrade(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	book := newBook(t, repo)
	snap := book.snapshot("auto_daily")
	snap.MemberID = ""
	snap.PrivateTo = book.UserID
	testdb.Require(t, write(t, repo, book.Scope, &state.Delta{AddSnapshots: []*state.Snapshot{snap}}))
	downgradeTo(t, pool, 17)
	wantSQLState(t, store.Migrate(t.Context(), pool, "down"), "23514")
	countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", 17)
	countRows(t, pool, "SELECT count(*) FROM tp_daily_owners", 1)
	_, err := pool.Exec(t.Context(), "DELETE FROM tp_snapshots WHERE id=$1", snap.ID)
	testdb.Require(t, err)
	countRows(t, pool, "SELECT count(*) FROM tp_daily_owners", 0)
	downgradeTo(t, pool, 16)
	testdb.Require(t, store.Migrate(t.Context(), pool, "up"))
}

func TestQuotaIndexesDoNotRewriteExistingJournal(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)
	f := newBook(t, New(pool))
	downgradeTo(t, pool, 17)
	// Exercise the worst selectivity for the operation index. Time the
	// whole migration, including commit, without concurrent writers.
	_, err := pool.Exec(ctx, `WITH groups AS (
		INSERT INTO tp_change_sets(id,book_id,user_id,member_id,via,status,created_at,updated_at)
		SELECT gen_random_uuid(),$1,$2,$3,'web','applied',now(),now() FROM generate_series(1,2000)
		RETURNING id
	)
	INSERT INTO tp_operations(id,change_set_id,seq,kind,entity_key,action,after_data,before_version,after_version,fields)
	SELECT gen_random_uuid(),id,n,'attachment',gen_random_uuid()::text,'create',
		'{"kind":"attachment","data":{"filename":"示例之旅.jpg","size":123}}'::jsonb,0,1,'[]'::jsonb
	FROM groups CROSS JOIN generate_series(1,10) n`, f.BookID, f.UserID, f.member)
	testdb.Require(t, err)
	type files struct{ groups, operations int64 }
	current := func() (v files) {
		t.Helper()
		testdb.Require(t, pool.QueryRow(ctx, `SELECT pg_relation_filenode('tp_change_sets')::bigint,pg_relation_filenode('tp_operations')::bigint`).Scan(&v.groups, &v.operations))
		return v
	}
	initial := current()
	const indexes = `SELECT count(*) FROM pg_indexes WHERE schemaname=current_schema()
		AND indexname IN ('tp_held_uploads','tp_attachment_creators')`
	for range 2 {
		downgradeTo(t, pool, 17)
		countRows(t, pool, indexes, 0)
		start := time.Now()
		testdb.Require(t, store.Migrate(ctx, pool, "up"))
		t.Logf("quota migration and commit with 2000 groups and 20000 indexed operations: %v", time.Since(start))
		countRows(t, pool, indexes, 2)
		countRows(t, pool, "SELECT count(*) FROM tp_operations", 20000)
		countRows(t, pool, "SELECT count(*) FROM tp_change_sets", 2000)
		if current() != initial {
			t.Fatal("migration rewrote journal storage")
		}
	}
}

func TestUploadQuotaLockSurvivesAdmissionUntilCommit(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)
	first, err := pool.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = first.Rollback(ctx) }()
	testdb.Require(t, admitUpload(ctx, first, capacity.Quotas{}, core.NewID(), 1))
	// This session can be inserting an album photo in a completely
	// different book. It must wait for the first writer's final commit.
	second, err := pool.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = second.Rollback(ctx) }()
	var acquired bool
	testdb.Require(t, second.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended('tp-upload-quota',0))").Scan(&acquired))
	if acquired {
		t.Fatal("site admission did not retain the transaction lock")
	}
	testdb.Require(t, first.Commit(ctx))
	testdb.Require(t, admitUpload(ctx, second, capacity.Quotas{}, core.NewID(), 1))
	testdb.Require(t, second.Commit(ctx))
}
