//go:build integration

package contract_test

import (
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
)

// Keep the real book, expense, deleted booking and their original history.
// Fill the remaining space with repeated edits to eleven live bookings.
// Every historical version gets both records and the actual changed field.
func largeHistory(t *testing.T) (*site, browser, string) {
	t.Helper()
	s, a, book, me := newItinerary(t)
	s.call(t, a, "createExpense", book, ledgerExpense, 201, "Idempotency-Key", "expense")
	trash := s.call(t, a, "createBooking", book, itineraryBooking, 201)
	s.call(t, a, "deleteBooking", book+"/"+textField(t, trash.body, "id"), "", 204, "If-Match", `"1"`)
	for range 11 {
		s.call(t, a, "createBooking", book, itineraryBooking, 201)
	}
	ctx := t.Context()
	var remainingGroups, remainingOps int
	err := s.pool.QueryRow(ctx, `SELECT 2000-count(distinct change_set_id),20000-count(*)
		FROM tp_operations`).Scan(&remainingGroups, &remainingOps)
	if err != nil {
		t.Fatal(err)
	}
	added, err := s.pool.Exec(ctx, `WITH groups AS (
		INSERT INTO tp_change_sets(id,book_id,user_id,member_id,via,status,created_at,updated_at)
		SELECT overlay(gen_random_uuid()::text placing '7' from 15)::uuid,book_id,(data->>'_user_id')::uuid,entity_key::uuid,
			'web','applied',now()+i*interval '1 ms',now()+i*interval '1 ms'
		FROM tp_members CROSS JOIN generate_series(1,$3::integer) i WHERE book_id=$1 AND entity_key=$2
		RETURNING id,created_at
	), edits AS (
		SELECT id,created_at,row_number() OVER (ORDER BY created_at) n FROM groups
	), bookings AS (
		SELECT entity_key, created_at, data, book_id, updated_by_member_id, row_number() OVER (ORDER BY entity_key) seq
		FROM tp_bookings WHERE book_id=$1 AND deleted_at IS NULL
	), images AS (
		SELECT e.id,e.n,e.created_at,b.entity_key,b.seq,b.data,
			jsonb_build_object('kind','booking','key',b.entity_key,'book_id',b.book_id,
				'created_at',b.created_at,'updated_by_member_id',b.updated_by_member_id) base,
			CASE WHEN e.n=1 THEN b.data->>'title' ELSE '示例之旅 '||(e.n-1) END prior,
			'示例之旅 '||e.n title
		FROM edits e CROSS JOIN bookings b WHERE b.seq<=10 OR e.n<=$4::integer
	)
	INSERT INTO tp_operations(id,change_set_id,seq,kind,entity_key,action,before_version,after_version,before_data,after_data,fields)
	SELECT overlay(gen_random_uuid()::text placing '7' from 15)::uuid,id,seq,'booking',entity_key,'update',n,n+1,
		base||jsonb_build_object('version',n,'updated_at',created_at-interval '1 ms','data',data||jsonb_build_object('title',prior)),
		base||jsonb_build_object('version',n+1,'updated_at',created_at,'data',data||jsonb_build_object('title',title)),
		jsonb_build_array(jsonb_build_object('name','title','before',prior,'after',title)) FROM images`,
		book, me, remainingGroups, remainingOps-10*remainingGroups)
	if err != nil || added.RowsAffected() != int64(remainingOps) {
		t.Fatalf("seeded %d of %d operations: %v", added.RowsAffected(), remainingOps, err)
	}
	_, err = s.pool.Exec(ctx, `UPDATE tp_bookings b SET data=o.after_data->'data', version=o.after_version,
		updated_at=(o.after_data->>'updated_at')::timestamptz FROM (
			SELECT DISTINCT ON (entity_key) * FROM tp_operations WHERE kind='booking'
			ORDER BY entity_key,after_version DESC
		) o WHERE b.entity_key=o.entity_key AND b.deleted_at IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	return s, a, book
}

// Run without -race and with TP_MEASURE_READS=1 for seven samples after
// warmup. No wall-clock threshold in CI. NewRequest and validation are
// outside the measurement. ServeHTTP includes session, SQL and encoding.
func TestLargeHistoryReadPaths(t *testing.T) {
	s, a, book := largeHistory(t)
	for _, tc := range []struct {
		op, id string
		want   int
	}{{"listAttention", "", 0}, {"listChanges", book, 20}, {"listTrash", book, 1}} {
		t.Run(tc.op, func(t *testing.T) {
			rowsOf(t, s.call(t, a, tc.op, tc.id, "", 200).body, "items", tc.want)
			if os.Getenv("TP_MEASURE_READS") != "1" {
				return
			}
			var elapsed []time.Duration
			var alloc []uint64
			for range 7 {
				r := s.request(t, a, tc.op, tc.id, "")
				w := httptest.NewRecorder()
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				start := time.Now()
				s.handler.ServeHTTP(w, r)
				elapsed = append(elapsed, time.Since(start))
				runtime.ReadMemStats(&after)
				alloc = append(alloc, after.TotalAlloc-before.TotalAlloc)
				if w.Code != 200 {
					t.Fatalf("HTTP %d", w.Code)
				}
			}
			slices.Sort(elapsed)
			slices.Sort(alloc)
			t.Logf("%s seven-sample medians: %s, %d allocated bytes", tc.op, elapsed[3], alloc[3])
		})
	}
}
