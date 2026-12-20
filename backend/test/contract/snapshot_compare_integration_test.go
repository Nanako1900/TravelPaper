//go:build integration

package contract_test

import (
	"fmt"
	"testing"
)

func snapshotReport(t *testing.T, s *site, viewer browser, book, from, to string, aiOnly bool) object {
	t.Helper()
	query := book + "?from=" + from
	if to != "" {
		query += "&to=" + to
	} else {
		to = "now"
	}
	if aiOnly {
		query += "&via_ai_only=true"
	}
	report := s.call(t, viewer, "compareVersions", query, "", 200).body
	wantFields(t, report, object{"from": from, "to": to})
	return report
}

func wantSnapshotEqual(t *testing.T, s *site, viewer browser, book, from, to string) {
	t.Helper()
	report := snapshotReport(t, s, viewer, book, from, to, false)
	wantFields(t, obj(t, report["summary"]), object{"total": 0, "via_ai": 0})
	rowsOf(t, report, "sections", 0)
	rowsOf(t, report, "change_sets", 0)
}

func snapshotEntry(t *testing.T, section object, key string) object {
	t.Helper()
	wantFields(t, section, object{"key": key})
	return rowsOf(t, section, "entries", 1)[0]
}

func wantSnapshotDrift(t *testing.T, v *sdkVisit, counts [5]int) {
	t.Helper()
	overview := rowsOf(t, v.call(t, v.peer, "getBook", v.book, "", 200).body, "days", 5)
	days := rowsOf(t, v.call(t, v.peer, "listDays", v.book, "", 200).body, "items", 5)
	for i, drift := range counts {
		date := fmt.Sprintf("2026-12-%02d", i+1)
		wantFields(t, days[i], object{"date": date, "drift": drift})
		wantFields(t, overview[i], days[i])
		detail := v.call(t, v.owner, "getDay", v.book+"/"+date, "", 200).body
		wantFields(t, obj(t, detail["day"]), days[i])
	}
}

func TestSnapshotAIMoveCountsBothDatesAndAttributesLatestRevision(t *testing.T) {
	v := visit(t)
	item := textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
	path := v.book + "/" + item
	source := saveSnapshot(t, v.site, v.owner, v.book)
	final := v.call(t, v.peer, "setFinalSnapshot", v.book+"/"+source, "", 201)
	finalID := textField(t, final.body, "id")
	wantSnapshotEqual(t, v.site, v.owner, v.book, source, finalID)
	moved := v.tool(t, "move_item", object{"book_id": v.book, "item_id": item, "date": "2026-12-02", "version": 1}, "")
	group := textField(t, moved, "change_set_id")
	v.tool(t, "describe_change", object{"book_id": v.book, "summary": "雾川"}, "")
	actor := object{"via": "mcp", "member_id": v.member, "ai_connection_id": v.grant(t)["id"], "client_name": "示例之旅"}
	base := snapshotBaseline(t, v.site, v.peer, v.book)
	wantFields(t, base, object{"snapshot_id": finalID, "changes_since": 1, "ai_changes_since": 1})
	wantFields(t, rowsOf(t, base, "highlights", 1)[0], object{"change_set_id": group, "actor": actor, "summary": "雾川", "op_count": 1})
	wantSnapshotDrift(t, v, [5]int{1, 1})
	versions := rowsOf(t, v.call(t, v.peer, "listSnapshots", v.book, "", 200).body, "items", 4)
	pre := textField(t, versions[0], "id")
	wantFields(t, versions[0], object{"kind": "auto_ai", "name": nil, "change_set_id": group, "created_by_member_id": v.member, "diff_to_now": 1})
	wantFields(t, versions[1], object{"id": finalID, "is_current_final": true, "diff_to_now": 1})
	wantFields(t, v.call(t, v.peer, "getChangeSet", v.book+"/"+group, "", 200).body, object{"pre_snapshot_id": pre, "actor": actor})
	wantSnapshotEqual(t, v.site, v.peer, v.book, pre, source)
	edited := v.call(t, v.peer, "patchItem", path, `{"title":"星原"}`, 200, "If-Match", `"2"`)
	base = snapshotBaseline(t, v.site, v.owner, v.book)
	wantFields(t, base, object{"changes_since": 1, "ai_changes_since": 0})
	latest := rowsOf(t, base, "highlights", 1)[0]
	wantFields(t, latest, object{"change_set_id": edited.header.Get("X-Change-Set"), "summary": nil, "op_count": 1})
	wantFields(t, obj(t, latest["actor"]), object{"via": "web", "member_id": edited.body["updated_by_member_id"]})
	restored := v.call(t, v.peer, "restoreSnapshot", v.book+"/"+pre, "", 200)
	wantSnapshotRestore(t, restored, 1)
	wantFields(t, v.call(t, v.owner, "getItem", path, "", 200).body, object{"title": "雾川", "date": "2026-12-01", "version": 4})
	wantSnapshotEqual(t, v.site, v.peer, v.book, pre, "")
	wantSnapshotDrift(t, v, [5]int{})
	beforeRestore := rowsOf(t, v.call(t, v.peer, "listSnapshots", v.book+"?limit=1", "", 200).body, "items", 1)[0]
	wantFields(t, beforeRestore, object{"kind": "auto_restore", "change_set_id": restored.body["change_set_id"]})
	snapshotUndoWithPre(t, v.site, v.owner, v.book, restored, 1, textField(t, beforeRestore, "id"))
	wantFields(t, v.call(t, v.peer, "getItem", path, "", 200).body, object{"title": "星原", "date": "2026-12-02", "version": 5})
	wantSnapshotDrift(t, v, [5]int{1, 1})
}

func TestSnapshotCompareTwoVersionsAndNowWithAIFilter(t *testing.T) {
	v := visit(t)
	item := textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
	booking := textField(t, v.call(t, v.owner, "createBooking", v.book, itineraryBooking, 201).body, "id")
	from := saveSnapshot(t, v.site, v.owner, v.book)
	move := v.tool(t, "move_item", object{"book_id": v.book, "item_id": item, "date": "2026-12-02", "version": 1}, "")
	create := v.tool(t, "add_item", object{"book_id": v.book, "date": "2026-12-03", "title": "星原"}, "")
	group := textField(t, move, "change_set_id")
	wantFields(t, create, object{"change_set_id": group})
	v.tool(t, "describe_change", object{"book_id": v.book, "summary": "示例之旅"}, "")
	removed := v.call(t, v.peer, "deleteBooking", v.book+"/"+booking, "", 204, "If-Match", `"1"`)
	to := saveSnapshot(t, v.site, v.peer, v.book)
	// Change the live revision and author after the end snapshot. Only
	// the concurrency token in a historical comparison should advance.
	v.call(t, v.peer, "patchItem", v.book+"/"+item, `{"title":"示例之旅"}`, 200, "If-Match", `"2"`)
	report := snapshotReport(t, v.site, v.peer, v.book, from, to, false)
	summary := obj(t, report["summary"])
	wantFields(t, summary, object{"total": 3, "via_ai": 2})
	wantFields(t, obj(t, summary["by_kind"]), object{"add": 1, "modify": 1, "remove": 1})
	wantFields(t, obj(t, summary["by_category"]), object{"items": 2, "bookings": 1, "legs": 0, "ledger": 0, "pages": 0, "attachments": 0})
	sections := rowsOf(t, report, "sections", 3)
	moved := snapshotEntry(t, sections[0], "2026-12-02")
	wantFields(t, moved, object{"kind": "modify", "entity": "item", "entity_id": item, "title": "雾川", "change_set_id": group, "version": 3})
	wantFields(t, obj(t, moved["actor"]), object{"via": "mcp", "member_id": v.member, "ai_connection_id": v.grant(t)["id"]})
	wantFields(t, rowsOf(t, moved, "fields", 1)[0], object{"name": "date", "before": "2026-12-01", "after": "2026-12-02"})
	added := snapshotEntry(t, sections[1], "2026-12-03")
	wantFields(t, added, object{"kind": "add", "entity_id": create["id"], "title": "星原", "change_set_id": group, "actor": moved["actor"]})
	deleted := snapshotEntry(t, sections[2], "bookings")
	wantFields(t, deleted, object{"entity": "booking", "entity_id": booking, "kind": "remove", "version": 0, "change_set_id": removed.header.Get("X-Change-Set")})
	wantFields(t, obj(t, deleted["actor"]), object{"via": "web", "ai_connection_id": nil, "client_name": nil})
	wantFields(t, rowsOf(t, deleted, "fields", 2)[1], object{"name": "title", "before": "星原", "after": nil})
	// Two entries reference one AI group. Neither the manual snapshots
	// nor the more recent live edit may contribute a header.
	detail := v.call(t, v.peer, "getChangeSet", v.book+"/"+group, "", 200).body
	web := itineraryChange(t, v.site, v.peer, v.book, removed)
	aiHeader := object{"id": group, "actor": moved["actor"], "via_ai": true, "summary": "示例之旅", "created_at": detail["created_at"]}
	webHeader := object{"id": web["id"], "actor": deleted["actor"], "via_ai": false, "summary": nil, "created_at": web["created_at"]}
	wantFields(t, report, object{"change_sets": []any{aiHeader, webHeader}})
	filtered := snapshotReport(t, v.site, v.owner, v.book, from, to, true)
	wantFields(t, filtered, object{"change_sets": []any{aiHeader}})
	viaSDK := v.tool(t, "compare_versions", object{"book_id": v.book, "from": from, "to": to, "via_ai_only": true}, "")
	wantFields(t, viaSDK, filtered)
	wantFields(t, filtered, object{"sections": []any{sections[0], sections[1]}})
	wantFields(t, obj(t, filtered["summary"]), object{"total": 2, "via_ai": 2, "budget": summary["budget"]})
	now := snapshotReport(t, v.site, v.peer, v.book, from, "now", true)
	wantFields(t, now, object{"sections": []any{sections[1]}, "change_sets": []any{aiHeader}})
	t.Log("3 differences, 2 referenced groups, via_ai_only retained 1 AI group across 2 entries for HTTP and MCP")
	wantFields(t, obj(t, now["summary"]), object{"total": 1, "via_ai": 1})
	reverse := snapshotReport(t, v.site, v.owner, v.book, to, from, false)
	back := rowsOf(t, reverse, "sections", 3)
	earlier := snapshotEntry(t, back[0], "2026-12-01")
	wantFields(t, rowsOf(t, earlier, "fields", 1)[0], object{"name": "date", "before": "2026-12-02", "after": "2026-12-01"})
	wantFields(t, snapshotEntry(t, back[1], "2026-12-03"), object{"entity_id": create["id"], "kind": "remove"})
	wantFields(t, snapshotEntry(t, back[2], "bookings"), object{"entity_id": booking, "kind": "add"})
}

func TestSnapshotComparisonKeepsDeletionAfterTrashExpires(t *testing.T) {
	v := visit(t)
	created := v.tool(t, "add_item", object{"book_id": v.book, "date": "2026-12-01", "title": "雾川"}, "")
	item := textField(t, created, "id")
	start := saveSnapshot(t, v.site, v.owner, v.book)
	path := v.book + "/" + item
	removed := v.call(t, v.peer, "deleteItem", path, "", 204, "If-Match", `"1"`)
	wanted := itineraryChange(t, v.site, v.peer, v.book, removed)
	// Expire this deletion and its matching trash record in the isolated
	// database, keeping the original operation and snapshot intact.
	tag, err := v.pool.Exec(t.Context(), `WITH aged AS (
	    UPDATE tp_items SET deleted_at=now()-interval '31 days'
	    WHERE book_id=$1 AND entity_key=$2 AND deleted_at IS NOT NULL
	    RETURNING book_id,entity_key,version,deleted_at
	) UPDATE tp_trash t SET deleted_at=a.deleted_at, expires_at=a.deleted_at+interval '720 hours'
	FROM aged a WHERE t.kind='item' AND t.book_id=a.book_id AND t.entity_key=a.entity_key AND t.deleted_version=a.version`, v.book, item)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("expected a matching expired trash entry, got %d: %v", tag.RowsAffected(), err)
	}
	if count, err := v.engine.Purge(t.Context()); err != nil || count != 1 {
		t.Fatalf("expected one expired entity (trash cascades), got %d: %v", count, err)
	}
	rowsOf(t, v.call(t, v.owner, "listTrash", v.book, "", 200).body, "items", 0)
	end := saveSnapshot(t, v.site, v.peer, v.book)
	check := func(to string, version int) {
		t.Helper()
		report := snapshotReport(t, v.site, v.owner, v.book, start, to, false)
		wantFields(t, snapshotEntry(t, rowsOf(t, report, "sections", 1)[0], "2026-12-01"), object{
			"kind": "remove", "entity_id": item, "version": version, "change_set_id": wanted["id"], "actor": wanted["actor"],
		})
		wantFields(t, rowsOf(t, report, "change_sets", 1)[0], object{
			"id": wanted["id"], "actor": wanted["actor"], "via_ai": false, "summary": nil, "created_at": wanted["created_at"],
		})
		ai := snapshotReport(t, v.site, v.owner, v.book, start, to, true)
		rowsOf(t, ai, "change_sets", 0)
		rowsOf(t, ai, "sections", 0)
	}
	check("now", 0)
	check(end, 0)
	wantFields(t, v.tool(t, "restore_change", object{"book_id": v.book, "from": start, "entity": "item", "entity_id": item, "version": 0}, ""), object{"restored": 1})
	v.call(t, v.peer, "patchItem", path, `{"title":"星原"}`, 200, "If-Match", `"3"`)
	check(end, 4)
	rev := v.tool(t, "compare_versions", object{"book_id": v.book, "from": end, "to": start, "via_ai_only": true}, "")
	wantFields(t, rowsOf(t, rev, "change_sets", 1)[0], object{"id": created["change_set_id"], "via_ai": true})
	t.Log("web deletion still attributed after cleanup and later restore, reverse comparison used the original AI group")
}
