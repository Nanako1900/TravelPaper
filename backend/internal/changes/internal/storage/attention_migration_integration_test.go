//go:build integration

package storage

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestExpenseEditsIndexBuildsWithoutRewritingOperations(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)
	f := newBook(t, New(pool))
	downgradeTo(t, pool, 18)
	// Worst index selectivity: every edit is an expense update.
	_, err := pool.Exec(ctx, `WITH groups AS (
		INSERT INTO tp_change_sets(id,book_id,user_id,member_id,via,status,created_at,updated_at)
		SELECT gen_random_uuid(),$1,$2,$3,'web','applied',now(),now() FROM generate_series(1,2000)
		RETURNING id
	)
	INSERT INTO tp_operations(id,change_set_id,seq,kind,entity_key,action,before_version,after_version,before_data,after_data,fields)
	SELECT gen_random_uuid(),id,n,'expense',gen_random_uuid()::text,'update',1,2,
		'{"kind":"expense","data":{"description":"示例之旅"}}','{"kind":"expense","data":{"description":"雾川"}}',
		'[{"name":"description","before":"示例之旅","after":"雾川"}]'
	FROM groups CROSS JOIN generate_series(1,10) n`, f.BookID, f.UserID, f.member)
	testdb.Require(t, err)
	var initial int64
	const heap = `SELECT pg_relation_filenode('tp_operations')::bigint`
	const indexes = `SELECT count(*) FROM pg_indexes WHERE schemaname=current_schema() AND indexname='tp_expense_edits'`
	testdb.Require(t, pool.QueryRow(ctx, heap).Scan(&initial))
	for range 2 {
		downgradeTo(t, pool, 18)
		countRows(t, pool, indexes, 0)
		start := time.Now()
		testdb.Require(t, store.Migrate(ctx, pool, "up"))
		t.Logf("index and commit with 2000 groups and 20000 expense edits: %v", time.Since(start))
		countRows(t, pool, indexes, 1)
		countRows(t, pool, "SELECT count(*) FROM tp_operations", 20000)
		var current int64
		testdb.Require(t, pool.QueryRow(ctx, heap).Scan(&current))
		if initial != current {
			t.Fatal("rebuilding expense index rewrote the operations table")
		}
	}
}
