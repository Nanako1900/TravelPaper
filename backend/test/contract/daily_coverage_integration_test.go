//go:build integration

package contract_test

import "testing"

func TestPrivateAIImageCannotConsumeTheFirstSharedDailySave(t *testing.T) {
	for _, tc := range []struct {
		name    string
		private bool
	}{{"private", true}, {"shared", false}} {
		t.Run(tc.name, func(t *testing.T) {
			v := visit(t)
			// The initial invitation caused a daily save. Model the start
			// of a fresh local day without sleeping until midnight.
			if _, err := v.pool.Exec(t.Context(), "DELETE FROM tp_snapshots WHERE book_id=$1 AND kind='auto_daily'", v.book); err != nil {
				t.Fatal(err)
			}
			var change object
			if tc.private {
				change = snapshotPrivateExpense(t, v)
			} else {
				change = v.tool(t, "add_item", object{"book_id": v.book, "date": "2026-12-01", "title": "雾川"}, "")
			}
			// This ordinary write loads only snapshot metadata.
			v.call(t, v.peer, "createItem", v.book, itineraryItem, 201)
			one := rowsOf(t, v.call(t, v.peer, "listSnapshots", v.book, "", 200).body, "items", 1)[0]
			if tc.private {
				wantFields(t, one, object{"kind": "auto_daily", "created_by_member_id": nil, "diff_to_now": 1})
				both := rowsOf(t, v.call(t, v.owner, "listSnapshots", v.book, "", 200).body, "items", 2)
				wantFields(t, both[1], object{"kind": "auto_ai", "change_set_id": change["change_set_id"]})
			} else {
				wantFields(t, one, object{"kind": "auto_ai", "change_set_id": change["change_set_id"], "diff_to_now": 2})
			}
		})
	}
}
