//go:build integration

package contract_test

import "testing"

func TestHistoryAttentionShowsOnlyPeerFinalAndLatestVisibleRestore(t *testing.T) {
	s, owner, id, actor := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, id)
	other := s.login(t, "团团")
	alerts := func(viewer browser, n int) map[string]object {
		t.Helper()
		values := map[string]object{}
		for _, row := range rowsOf(t, s.call(t, viewer, "listAttention", "", "", 200).body, "items", n) {
			values[textField(t, row, "kind")] = row
		}
		return values
	}
	source := id + "/" + saveSnapshot(t, s, owner, id)
	alerts(peer, 0)
	final := s.call(t, owner, "setFinalSnapshot", source, "", 201)
	next := s.call(t, owner, "setFinalSnapshot", source, `{"name":"雾川"}`, 201)
	checkFinal := func(r reply, subject string) {
		t.Helper()
		wantFields(t, alerts(peer, 1)["final_set"], object{"target": object{"book_id": id, "type": "snapshot", "id": r.body["id"]},
			"subject": subject, "date": nil, "actor_member_id": actor})
	}
	checkFinal(next, "雾川")
	s.call(t, owner, "revertChangeSet", id+"/"+next.header.Get("X-Change-Set"), "", 200)
	checkFinal(final, "示例之旅")
	restore := func() string {
		t.Helper()
		s.call(t, owner, "createItem", id, itineraryItem, 201)
		r := s.call(t, owner, "restoreSnapshot", source, "", 200)
		wantSnapshotRestore(t, r, 1)
		return textField(t, r.body, "change_set_id")
	}
	one := restore()
	two := restore()
	checkRestore := func(group string) {
		t.Helper()
		wantFields(t, alerts(peer, 2)["restored"], object{"target": object{"book_id": id, "type": "change_set", "id": group},
			"subject": nil, "date": nil, "actor_member_id": actor})
	}
	checkRestore(two)
	alerts(owner, 0)
	alerts(other, 0)
	s.call(t, owner, "revertChangeSet", id+"/"+two, "", 200)
	checkRestore(one)
	s.call(t, owner, "archiveBook", id, "", 200, "If-Match", `"1"`)
	alerts(peer, 0)
}

func TestHistoryAttentionOmitsPrivateOnlyRestoresAndTheirPreviews(t *testing.T) {
	s, owner, id, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, id)
	source := id + "/" + saveSnapshot(t, s, owner, id)
	s.call(t, owner, "createExpense", id, personalExpense, 201)
	before := s.call(t, peer, "listSnapshots", id, "", 200).body
	result := s.call(t, owner, "restoreSnapshot", source, `{"scopes":["ledger"]}`, 200)
	wantSnapshotRestore(t, result, 1)
	group := textField(t, result.body, "change_set_id")
	detail := s.call(t, owner, "getChangeSet", id+"/"+group, "", 200)
	pre := textField(t, detail.body, "pre_snapshot_id")
	wantProblem(t, s.call(t, peer, "getChangeSet", id+"/"+group, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, peer, "compareVersions", id+"?from="+pre, "", 404), "not_found", nil)
	wantFields(t, s.call(t, peer, "listSnapshots", id, "", 200).body, before)
	rowsOf(t, s.call(t, peer, "listAttention", "", "", 200).body, "items", 0)
}
