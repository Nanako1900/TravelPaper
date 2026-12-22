//go:build integration

package contract_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestPrivateDailySurvivesReloadButCannotBeUsedByAnotherMember(t *testing.T) {
	s, owner, book, me := newItinerary(t)
	s.call(t, owner, "createExpense", book, personalExpense, 201)
	daily := rowsOf(t, s.call(t, owner, "listSnapshots", book, "", 200).body, "items", 1)[0]
	wantFields(t, daily, object{"kind": "auto_daily", "created_by_member_id": nil, "diff_to_now": 1, "change_set_id": nil})
	id := textField(t, daily, "id")
	peer, _ := itineraryPeer(t, s, owner, book)
	check := func(hidden string) {
		t.Helper()
		wantProblem(t, s.call(t, peer, "listSnapshots", book+"?cursor="+hidden, "", 404), "not_found", nil)
		wantProblem(t, s.call(t, peer, "compareVersions", book+"?from="+hidden, "", 404), "not_found", nil)
		wantProblem(t, s.call(t, peer, "setFinalSnapshot", book+"/"+hidden, manualSnapshotInput, 404), "not_found", nil)
		wantProblem(t, s.call(t, peer, "restoreSnapshot", book+"/"+hidden, "", 404), "not_found", nil)
	}
	check(id)
	shared := rowsOf(t, s.call(t, peer, "listSnapshots", book, "", 200).body, "items", 1)[0]
	wantFields(t, shared, object{"kind": "auto_daily", "created_by_member_id": nil})
	if shared["id"] == id {
		t.Fatal("peer saw a personal daily save")
	}
	// Insert a pre-upgrade row with its recorded initiator. Never change
	// an existing immutable snapshot to manufacture the fixture.
	var legacy string
	err := s.pool.QueryRow(t.Context(), `INSERT INTO tp_snapshots
		(id, book_id, kind, created_by_member_id, local_day, created_at, records)
		SELECT $3,book_id,kind,$2,local_day,created_at,records
		FROM tp_snapshots WHERE id=$1 AND created_by_member_id IS NULL RETURNING id::text`, id, me, core.NewID()).Scan(&legacy)
	if err != nil {
		t.Fatal(err)
	}
	check(legacy)
	items := rowsOf(t, s.call(t, owner, "listSnapshots", book, "", 200).body, "items", 3)
	wantFields(t, items[0], object{"id": legacy, "created_by_member_id": nil})
}
