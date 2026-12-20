//go:build integration

package contract_test

import "testing"

func snapshotPrivateExpense(t *testing.T, v *sdkVisit) object {
	t.Helper()
	return v.tool(t, "add_expense", object{
		"book_id": v.book, "date": "2026-12-03", "description": "星原",
		"amount": object{"amount": 123, "currency": "CNY"}, "split": object{"mode": "personal", "parts": []any{}},
	}, "")
}

func TestSnapshotPrivateAIChangesNotVisibleToPeerOrRestorableByID(t *testing.T) {
	v := visit(t)
	start := saveSnapshot(t, v.site, v.peer, v.book)
	final := v.call(t, v.owner, "setFinalSnapshot", v.book+"/"+start, "", 201)
	from := textField(t, final.body, "id")
	baseline := snapshotBaseline(t, v.site, v.peer, v.book)
	visible := v.call(t, v.peer, "listSnapshots", v.book, "", 200).body
	private := snapshotPrivateExpense(t, v)
	group := textField(t, private, "change_set_id")
	owner := rowsOf(t, v.call(t, v.owner, "listSnapshots", v.book, "", 200).body, "items", 4)
	wantFields(t, owner[0], object{"change_set_id": group, "kind": "auto_ai", "diff_to_now": 1})
	pre := textField(t, owner[0], "id")
	wantFields(t, v.call(t, v.peer, "listSnapshots", v.book, "", 200).body, visible)
	wantFields(t, snapshotBaseline(t, v.site, v.peer, v.book), baseline)
	wantFields(t, snapshotBaseline(t, v.site, v.owner, v.book), object{"changes_since": 1, "ai_changes_since": 1})
	wantProblem(t, v.call(t, v.peer, "listSnapshots", v.book+"?cursor="+pre, "", 404), "not_found", nil)
	wantProblem(t, v.call(t, v.peer, "compareVersions", v.book+"?from="+pre, "", 404), "not_found", nil)
	wantProblem(t, v.call(t, v.peer, "compareVersions", v.book+"?from="+from+"&to="+pre, "", 404), "not_found", nil)
	wantProblem(t, v.call(t, v.peer, "setFinalSnapshot", v.book+"/"+pre, manualSnapshotInput, 404), "not_found", nil)
	wantProblem(t, v.call(t, v.peer, "restoreSnapshot", v.book+"/"+pre, "", 404), "not_found", nil)
	to := saveSnapshot(t, v.site, v.peer, v.book)
	wantSnapshotEqual(t, v.site, v.peer, v.book, from, to)
	wantSnapshotEqual(t, v.site, v.peer, v.book, to, from)
	wantSnapshotEqual(t, v.site, v.peer, v.book, from, "")
	own := snapshotReport(t, v.site, v.owner, v.book, from, to, true)
	entry := snapshotEntry(t, rowsOf(t, own, "sections", 1)[0], "ledger")
	wantFields(t, entry, object{"entity": "expense", "entity_id": private["id"], "kind": "add", "change_set_id": group, "balance_effects": []any{}})
	wantFields(t, rowsOf(t, own, "change_sets", 1)[0], object{"id": group, "actor": entry["actor"], "summary": nil, "via_ai": true})
	input := ledgerInput(t, object{"from": from, "entity": "expense", "entity_id": private["id"]})
	for _, version := range []string{`"0"`, `"1"`} {
		wantProblem(t, v.call(t, v.peer, "restoreDifference", v.book, input, 404, "If-Match", version), "not_found", nil)
	}
	wantProblem(t, v.call(t, v.peer, "restoreDifference", v.book, snapshotGroupInput(group), 404), "not_found", nil)
	wantSnapshotRestore(t, v.call(t, v.peer, "restoreSnapshot", v.book+"/"+from, `{"scopes":["ledger"]}`, 200), 0)
	expense := v.call(t, v.owner, "getExpense", v.book+"/"+textField(t, private, "id"), "", 200).body
	wantFields(t, expense, object{"version": 1, "description": "星原"})
}

func TestSnapshotMixedAIGroupProjectsOnlyPublicCountWithoutSummary(t *testing.T) {
	v := visit(t)
	source := saveSnapshot(t, v.site, v.owner, v.book)
	final := v.call(t, v.owner, "setFinalSnapshot", v.book+"/"+source, "", 201)
	private := snapshotPrivateExpense(t, v)
	group := textField(t, private, "change_set_id")
	added := v.tool(t, "add_item", object{"book_id": v.book, "date": "2026-12-01", "title": "雾川"}, "")
	wantFields(t, added, object{"change_set_id": group})
	v.tool(t, "describe_change", object{"book_id": v.book, "summary": "星原"}, "")
	peer := snapshotBaseline(t, v.site, v.peer, v.book)
	wantFields(t, peer, object{"snapshot_id": final.body["id"], "changes_since": 1, "ai_changes_since": 1})
	wantFields(t, rowsOf(t, peer, "highlights", 1)[0], object{"change_set_id": group, "op_count": 1, "summary": nil})
	owner := snapshotBaseline(t, v.site, v.owner, v.book)
	wantFields(t, owner, object{"changes_since": 2, "ai_changes_since": 2})
	wantFields(t, rowsOf(t, owner, "highlights", 1)[0], object{"change_set_id": group, "op_count": 2})
	list := v.call(t, v.peer, "listSnapshots", v.book+"?limit=1", "", 200).body
	auto := rowsOf(t, list, "items", 1)[0]
	wantFields(t, auto, object{"kind": "auto_ai", "change_set_id": group, "diff_to_now": 1, "id": list["next_cursor"]})
	report := snapshotReport(t, v.site, v.peer, v.book, source, "", true)
	summary := obj(t, report["summary"])
	wantFields(t, summary, object{"total": 1, "via_ai": 1})
	wantFields(t, obj(t, summary["by_category"]), object{"items": 1, "ledger": 0})
	entry := snapshotEntry(t, rowsOf(t, report, "sections", 1)[0], "2026-12-01")
	wantFields(t, entry, object{"entity": "item", "entity_id": added["id"], "change_set_id": group})
	detail := v.call(t, v.peer, "getChangeSet", v.book+"/"+group, "", 200).body
	wantFields(t, rowsOf(t, report, "change_sets", 1)[0], object{
		"id": group, "actor": entry["actor"], "via_ai": true, "summary": nil, "created_at": detail["created_at"],
	})
	own := v.tool(t, "compare_versions", object{"book_id": v.book, "from": source}, "")
	wantFields(t, rowsOf(t, own, "change_sets", 1)[0], object{"id": group, "summary": "星原"})
	t.Log("mixed group summary visible to the owner only, hidden from the other member")
	budget := obj(t, summary["budget"])
	wantFields(t, budget, object{"after": budget["before"]})
	restored := v.call(t, v.peer, "restoreDifference", v.book, snapshotGroupInput(group), 200)
	wantSnapshotRestore(t, restored, 1)
	wantSnapshotEqual(t, v.site, v.peer, v.book, source, "")
	wantFields(t, snapshotBaseline(t, v.site, v.peer, v.book), object{"changes_since": 0, "ai_changes_since": 0, "highlights": []any{}})
	wantFields(t, v.call(t, v.owner, "getExpense", v.book+"/"+textField(t, private, "id"), "", 200).body, object{"version": 1})
}

func TestSnapshotComparisonBudgetAndBalanceEffectsExcludePeerPrivateExpense(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	source := saveSnapshot(t, s, a, id)
	s.call(t, a, "createExpense", id, personalExpense, 201)
	shared := s.call(t, a, "createExpense", id, ledgerExpense, 201)
	report := snapshotReport(t, s, b, id, source, "", false)
	summary := obj(t, report["summary"])
	wantFields(t, summary, object{"total": 1, "via_ai": 0})
	budget := obj(t, summary["budget"])
	wantMoney(t, obj(t, budget["before"]), "actual", "CNY", 0)
	wantMoney(t, obj(t, budget["after"]), "actual", "CNY", 200)
	entry := snapshotEntry(t, rowsOf(t, report, "sections", 1)[0], "ledger")
	wantFields(t, entry, object{"entity": "expense", "entity_id": shared.body["id"], "kind": "add"})
	want := map[string]int{me: 100, peer: -100}
	for _, effect := range rowsOf(t, entry, "balance_effects", 2) {
		member := textField(t, effect, "member_id")
		amount, ok := want[member]
		if !ok {
			t.Fatal("duplicate or unknown member in balance effects")
		}
		wantMoney(t, effect, "delta", "CNY", amount)
		delete(want, member)
	}
	filtered := snapshotReport(t, s, b, id, source, "now", true)
	wantFields(t, obj(t, filtered["summary"]), object{"total": 0, "via_ai": 0, "budget": budget})
	rowsOf(t, filtered, "sections", 0)
}
