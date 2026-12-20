package history_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
)

func entries(t *testing.T, report core.Data, key string) []core.Data {
	t.Helper()
	for _, section := range array(t, report, "sections") {
		if section.String("key") == key {
			if section.String("label") != key {
				t.Fatal("label must be localizable")
			}
			return array(t, section, "entries")
		}
	}
	t.Fatalf("no section %s in %v", key, report)
	return nil
}

func entry(t *testing.T, report core.Data, section, id string) core.Data {
	t.Helper()
	for _, row := range entries(t, report, section) {
		if row.String("entity_id") == id {
			return row
		}
	}
	t.Fatalf("missing %s in %s", id, section)
	return nil
}

func TestCompareCreateDeleteModifyMoveUsesTargetOriginAndCurrentVersion(t *testing.T) {
	f := setup()
	item := f.item(t, first, "星原")
	other := f.item(t, first, "雾川")
	booking := id(f.run(t, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"title": "雾川"}}))
	start := f.save(t)
	day := f.run(t, f.ai, changes.Command{Name: "patchDay", Target: second, Version: number(0), Input: core.Data{"city": "星原"}})
	move := f.run(t, f.ai, changes.Command{Name: "moveItem", Target: item, Version: number(1), Input: core.Data{"date": second}})
	removed := f.run(t, f.ai, changes.Command{Name: "deleteBooking", Target: booking, Version: number(1)})
	renamed := f.run(t, f.peer, changes.Command{Name: "patchItem", Target: other, Version: number(1), Input: core.Data{"title": "示例之旅"}})
	end := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: item, Version: number(2), Input: core.Data{"title": "雾川"}})
	f.run(t, f.Request(), single(start, "booking", booking, 0))
	report := f.diff(t, f.Actor, start, end, false)
	summary := core.Object(report["summary"])
	if report["to"] != end || report["from"] != start || summary["total"] != 4 || summary["via_ai"] != 3 || len(array(t, report, "sections")) != 3 {
		t.Fatalf("incorrect counts %v", report)
	}
	same(t, summary["by_kind"], core.Data{"add": 1, "remove": 1, "modify": 2})
	same(t, summary["by_category"], core.Data{"items": 3, "legs": 0, "bookings": 1, "pages": 0, "ledger": 0, "attachments": 0})
	checkDay(t, f, entry(t, report, second, ""), day.GroupID)
	moved := entry(t, report, second, item)
	if moved["change_set_id"] != move.GroupID || moved["kind"] != "modify" || moved["version"] != int64(3) || moved["title"] != "星原" {
		t.Fatalf("wrong target origin or current version %v", moved)
	}
	same(t, moved["fields"], []core.Data{{"name": "date", "before": first, "after": second}})
	deleted := entry(t, report, "bookings", booking)
	if deleted["change_set_id"] != removed.GroupID || deleted["kind"] != "remove" || deleted["version"] != int64(3) {
		t.Fatalf("wrong tombstone origin %v", deleted)
	}
	same(t, deleted["fields"], []core.Data{{"name": "status", "before": "todo", "after": nil}, {"name": "title", "before": "雾川", "after": nil}})
	edit := entry(t, report, first, other)
	if edit["change_set_id"] != renamed.GroupID || core.Object(edit["actor"])["member_id"] != f.peer.Actor.MemberID {
		t.Fatal("missing web actor")
	}
	same(t, edit["fields"], []core.Data{{"name": "title", "before": "雾川", "after": "示例之旅"}})
	ai := f.diff(t, f.Actor, start, end, true)
	if core.Object(ai["summary"])["total"] != 3 || core.Object(ai["summary"])["via_ai"] != 3 || len(array(t, ai, "sections")) != 2 {
		t.Fatalf("AI filter %v", ai)
	}
	same(t, core.Object(ai["summary"])["by_kind"], core.Data{"add": 1, "remove": 1, "modify": 1})
	same(t, entries(t, ai, second), entries(t, report, second))
	same(t, entries(t, ai, "bookings"), entries(t, report, "bookings"))
}

func checkDay(t *testing.T, f *trip, day core.Data, group string) {
	t.Helper()
	same(t, day, core.Data{"entity": "day", "entity_id": nil, "kind": "add", "date": second, "version": 1, "change_set_id": group, "title": nil,
		"actor": core.Data{"member_id": f.Actor.MemberID, "via": "mcp", "ai_connection_id": f.ai.Actor.AIConnectionID, "client_name": "团团"},
		"count": 1, "fields": []core.Data{{"name": "city", "before": nil, "after": "星原"}}})
}

func TestCompareChangeSetsFollowFirstReferenceAfterFiltering(t *testing.T) {
	f := setup()
	start := f.save(t)
	booking := f.run(t, f.peer, changes.Command{Name: "createBooking", Input: core.Data{"title": "雾川"}})
	web := core.Data{"id": booking.GroupID, "created_at": f.Now, "via_ai": false, "summary": nil,
		"actor": core.Data{"member_id": f.peer.Actor.MemberID, "via": "web", "ai_connection_id": nil, "client_name": nil}}
	day := f.run(t, f.ai, changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "星原"}})
	ai := core.Data{"id": day.GroupID, "created_at": f.Now, "via_ai": true, "summary": "示例之旅",
		"actor": core.Data{"member_id": f.Actor.MemberID, "via": "mcp", "ai_connection_id": f.ai.Actor.AIConnectionID, "client_name": "团团"}}
	page := f.run(t, f.ai, changes.Command{Name: "createPage", Input: core.Data{"title": "星原", "body_md": "雾川"}})
	f.run(t, f.ai, changes.Command{Name: "describeChange", Input: core.Data{"summary": "示例之旅"}})
	end := f.save(t)
	edit := f.run(t, f.Request(), changes.Command{Name: "patchDay", Target: first, Version: number(1), Input: core.Data{"city": "雾川"}})
	latest := core.Data{"id": edit.GroupID, "created_at": f.Now, "via_ai": false, "summary": nil,
		"actor": core.Data{"member_id": f.Actor.MemberID, "via": "web", "ai_connection_id": nil, "client_name": nil}}

	report := f.diff(t, f.Actor, start, end, false)
	same(t, entry(t, report, first, "")["change_set_id"], day.GroupID)
	same(t, entry(t, report, "bookings", id(booking))["change_set_id"], booking.GroupID)
	same(t, entry(t, report, "pages", id(page))["change_set_id"], day.GroupID)
	same(t, report["change_sets"], []core.Data{ai, web})
	same(t, f.diff(t, f.Actor, start, end, true)["change_sets"], []core.Data{ai})
	same(t, f.diff(t, f.ai.Actor, start, "", false)["change_sets"], []core.Data{latest, web, ai})
	same(t, f.diff(t, f.ai.Actor, start, "now", true)["change_sets"], []core.Data{ai})
}

func TestCompareChangeSetsSkipMissingAttributionAndEmptyDifferences(t *testing.T) {
	f := setup()
	start := f.save(t)
	same(t, f.diff(t, f.Actor, start, "now", false)["change_sets"], []core.Data{})
	created := f.run(t, f.Request(), changes.Command{Name: "createItem", Input: core.Data{"date": first, "title": "星原"}})
	same(t, f.diff(t, f.Actor, start, "now", true)["change_sets"], []core.Data{})
	delete(f.Image.Groups, created.GroupID)
	report := f.diff(t, f.Actor, start, "now", false)
	row := entry(t, report, first, id(created))
	same(t, row["actor"], nil)
	same(t, row["change_set_id"], nil)
	same(t, report["change_sets"], []core.Data{})
}

func TestCompareChangeSetsHidePrivateGroupsAndRedactMixedSummaries(t *testing.T) {
	f := setup()
	start := f.save(t)
	private := f.run(t, f.ai, personal(100))
	f.run(t, f.ai, changes.Command{Name: "describeChange", Input: core.Data{"summary": "小禾"}})
	day := f.run(t, f.ai, changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "星原"}})
	stamp := f.Now
	expense := f.run(t, f.ai, personal(200))
	f.run(t, f.ai, changes.Command{Name: "describeChange", Input: core.Data{"summary": "雾川"}})
	if day.GroupID != expense.GroupID || day.GroupID == private.GroupID {
		t.Fatal("expected one private and one mixed group")
	}
	end := f.save(t)
	owner := array(t, f.diff(t, f.Actor, start, end, false), "change_sets")
	if len(owner) != 2 || owner[0]["id"] != day.GroupID || owner[0]["summary"] != "雾川" ||
		owner[1]["id"] != private.GroupID || owner[1]["summary"] != "小禾" {
		t.Fatal("owner lost a visible summary")
	}
	redacted := core.Data{"id": day.GroupID, "created_at": stamp, "via_ai": true, "summary": nil,
		"actor": core.Data{"member_id": f.Actor.MemberID, "via": "mcp", "ai_connection_id": f.ai.Actor.AIConnectionID, "client_name": "团团"}}
	peerAI := f.peer.Actor
	peerAI.Via, peerAI.AIConnectionID, peerAI.Connection = core.MCP, core.NewID(), f.ai.Actor.Connection
	for _, reader := range []core.Actor{f.peer.Actor, peerAI} {
		for _, to := range []string{end, "now"} {
			report := f.diff(t, reader, start, to, true)
			same(t, core.Object(report["summary"])["total"], 1)
			same(t, report["change_sets"], []core.Data{redacted})
		}
	}
}

func TestBaselineCountsMovementOnceHighlightsThreeVisibleGroups(t *testing.T) {
	f := setup()
	moved := f.item(t, first, "星原")
	other := f.item(t, first, "雾川")
	start := f.save(t)
	final := f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: start})
	stamp := f.Now
	a := f.run(t, f.ai, changes.Command{Name: "moveItem", Target: moved, Version: number(1), Input: core.Data{"date": second}})
	f.run(t, f.ai, changes.Command{Name: "patchDay", Target: second, Version: number(0), Input: core.Data{"title": "雾川"}})
	f.run(t, f.ai, changes.Command{Name: "describeChange", Input: core.Data{"summary": "示例之旅"}})
	b := f.run(t, f.peer, changes.Command{Name: "patchItem", Target: other, Version: number(1), Input: core.Data{"title": "示例之旅"}})
	c := f.run(t, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"title": "雾川"}})
	f.read(t, f.Actor, func(v *changes.View) {
		base := history.Baseline(v)
		if base["snapshot_id"] != id(final) || base["set_by_member_id"] != f.Actor.MemberID || base["set_at"] != stamp ||
			base["changes_since"] != 4 || base["ai_changes_since"] != 2 {
			t.Fatalf("unexpected final %v", base)
		}
		highlights := array(t, base, "highlights")
		if len(highlights) != 3 || highlights[0]["change_set_id"] != c.GroupID || highlights[1]["change_set_id"] != b.GroupID ||
			highlights[2]["change_set_id"] != a.GroupID || highlights[2]["summary"] != "示例之旅" || highlights[2]["op_count"] != 2 {
			t.Fatalf("missing groups or summary %v", highlights)
		}
		same(t, history.Drifts(v), map[string]int{first: 2, second: 2})
		if history.Drift(v, last) != 0 || history.Drift(v, second) != 2 {
			t.Fatal("wrong drift on calendar")
		}
	})
	next := f.item(t, last, "雾川")
	f.read(t, f.Actor, func(v *changes.View) {
		highlights := array(t, history.Baseline(v), "highlights")
		if len(highlights) != 3 || highlights[2]["change_set_id"] != b.GroupID || highlights[0]["change_set_id"] == a.GroupID {
			t.Fatalf("expected latest three only %v", highlights)
		}
	})
	f.run(t, f.Request(), changes.Command{Name: "deleteItem", Target: next, Version: number(1)})
	report := f.diff(t, f.Actor, start, "", false)
	if report["to"] != "now" || core.Object(report["summary"])["total"] != 4 {
		t.Fatal("temporary addition should disappear from net difference")
	}
}

func TestMovingWithinOneDayReportsSortField(t *testing.T) {
	f := setup()
	a, b := f.item(t, first, "雾川"), f.item(t, first, "星原")
	old := f.row("item", a).Data.String("sort")
	src := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "moveItem", Target: a, Version: number(1), Input: core.Data{"date": first, "after_item_id": b}})
	newSort := f.row("item", a).Data.String("sort")
	if old == newSort {
		t.Fatal("test did not move the item")
	}
	got := entry(t, f.diff(t, f.Actor, src, "now", false), first, a)
	same(t, got["fields"], []core.Data{{"name": "sort", "before": old, "after": newSort}})
}

func TestParagraphEditsKeepOriginalIndicesAndText(t *testing.T) {
	f := setup()
	left := "雾川\n\n星原\n\n星原\n\n示例之旅"
	page := id(f.run(t, f.Request(), changes.Command{Name: "createPage", Input: core.Data{"title": "雾川", "body_md": left}}))
	src := f.save(t)
	right := "团团\n\n雾川\n\n星原\n\n示例之旅\n\n**雾川**"
	f.run(t, f.Request(), changes.Command{Name: "patchPage", Target: page, Version: number(1), Input: core.Data{"body_md": right}})
	p := entry(t, f.diff(t, f.Actor, src, "", false), "pages", page)
	same(t, p["paragraphs"], []core.Data{{"kind": "add", "index": 0, "text": "团团"}, {"kind": "remove", "index": 2, "text": "星原"},
		{"kind": "add", "index": 4, "text": "**雾川**"}})
	same(t, p["fields"], []core.Data{{"name": "body_md", "before": left, "after": right}})
	f.run(t, f.Request(), changes.Command{Name: "patchPage", Target: page, Version: number(2), Input: core.Data{"body_md": ""}})
	p = entry(t, f.diff(t, f.Actor, src, "", false), "pages", page)
	if len(array(t, p, "paragraphs")) != 4 {
		t.Fatal("clearing text must remove every paragraph")
	}
	same(t, p["fields"], []core.Data{{"name": "body_md", "before": left, "after": ""}})
}

func TestHiddenStorageFieldsCannotCreateOrLeakDifferences(t *testing.T) {
	f := setup()
	src := f.save(t)
	row := f.Seed("item", "", core.Data{"date": first, "title": "星原", "_restored_from": "private", "place": core.Data{"name": "星原", "_hidden": "private"}})
	attachment := f.Seed("attachment", "", core.Data{"role": "receipt", "visibility": "book", "filename": "private", "target": core.Data{"id": "private"}, "object_key": "private"})
	after := f.save(t)
	out := f.diff(t, f.Actor, src, after, false)
	encoded, err := json.Marshal(out)
	if err != nil || strings.Contains(string(encoded), "private") || core.Object(out["summary"])["total"] != 2 {
		t.Fatalf("leaked metadata %s %v", encoded, err)
	}
	same(t, entry(t, out, "ledger", attachment.ID)["fields"], []core.Data{{"name": "role", "before": nil, "after": "receipt"}})
	row.Data["_restored_from"] = core.NewID()
	core.Object(row.Data["place"])["_hidden"] = "changed"
	row.Version++
	f.Image.Records[row.Key] = row
	attachment.PrivateTo = f.Actor.UserID
	f.Image.Records[attachment.Key] = attachment
	for _, a := range []core.Actor{f.Actor, f.peer.Actor} {
		report := f.diff(t, a, after, "now", false)
		same(t, report["sections"], []core.Data{})
	}
	if got := f.reject(t, f.peer, single(after, "attachment", attachment.ID, 1), core.NotFound, ""); got != nil {
		t.Fatal("a stale restore exposed current private metadata")
	}
	historical := f.diff(t, f.peer.Actor, src, after, false)
	if core.Object(historical["summary"])["total"] != 1 {
		t.Fatal("current attachment visibility not applied to old snapshots")
	}
}

func TestMixedAIGroupHidesPrivateSummaryAndOnlyPublicOperationsReverse(t *testing.T) {
	f := setup()
	final := id(f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: f.save(t)}))
	day := f.run(t, f.ai, changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"title": "星原"}})
	expense := f.run(t, f.ai, personal(77))
	f.run(t, f.ai, changes.Command{Name: "describeChange", Input: core.Data{"summary": "雾川"}})
	if expense.GroupID != day.GroupID {
		t.Fatal("setup needs mixed group")
	}
	f.read(t, f.peer.Actor, func(v *changes.View) {
		base := history.Baseline(v)
		h := array(t, base, "highlights")
		if base["changes_since"] != 1 || base["ai_changes_since"] != 1 || len(h) != 1 ||
			h[0]["summary"] != nil || h[0]["op_count"] != 1 || h[0]["change_set_id"] != day.GroupID {
			t.Fatalf("private activity in highlights %v", base)
		}
	})
	r := f.run(t, f.peer, changes.Command{Name: "restoreDifference", Input: core.Data{"change_set_id": expense.GroupID}})
	checkRestore(t, r, 1)
	same(t, f.diff(t, f.peer.Actor, final, "", false)["sections"], []core.Data{})
	if f.row("expense", id(expense)).DeletedAt != nil || f.row("day", first).Data["title"] != nil {
		t.Fatal("mixed reversal crossed visibility")
	}
}

func TestLongPageBoundsAlignmentAndRetainsUntouchedEdges(t *testing.T) {
	f := setup()
	lead, tail := "雾川\r\n\r\n", "\n\n示例之旅"
	left := lead + strings.Repeat("团团\n\n", 1100) + "星原" + tail
	page := id(f.run(t, f.Request(), changes.Command{Name: "createPage", Input: core.Data{"title": "雾川", "body_md": left}}))
	src := f.save(t)
	right := lead + "星原\n\n" + strings.Repeat("团团\n\n", 1100) + "小禾" + tail
	f.run(t, f.Request(), changes.Command{Name: "patchPage", Target: page, Version: number(1), Input: core.Data{"body_md": right}})
	p := entry(t, f.diff(t, f.Actor, src, "", false), "pages", page)
	same(t, p["paragraphs"], []core.Data{{"kind": "add", "index": 1, "text": "星原"}, {"kind": "remove", "index": 1101, "text": "星原"}, {"kind": "add", "index": 1102, "text": "小禾"}})
}

func TestComparingBackwardsDoesNotAttributeToAFutureEdit(t *testing.T) {
	f := setup()
	before := f.save(t)
	created := f.run(t, f.ai, changes.Command{Name: "createItem", Input: core.Data{"date": first, "title": "雾川"}})
	after := f.save(t)
	f.run(t, f.peer, changes.Command{Name: "patchItem", Target: id(created), Version: number(1), Input: core.Data{"title": "星原"}})
	reversed := entry(t, f.diff(t, f.Actor, after, before, true), first, id(created))
	if reversed["change_set_id"] != created.GroupID || reversed["title"] != "雾川" || reversed["kind"] != "remove" || reversed["version"] != int64(2) {
		t.Fatalf("unrelated future edit affected reverse comparison %v", reversed)
	}
}

func TestComparePurgedDeletionUsesTheTargetRevision(t *testing.T) {
	f := setup()
	empty := f.save(t)
	created := f.run(t, f.ai, changes.Command{Name: "createItem", Input: core.Data{"date": first, "title": "雾川"}})
	key := core.Key{Kind: "item", ID: id(created)}
	start := f.save(t)
	beforeCreate := f.Image.Groups[created.GroupID].PreSnapshotID
	backToEmpty := f.diff(t, f.Actor, start, beforeCreate, true)
	same(t, entry(t, backToEmpty, first, key.ID)["change_set_id"], created.GroupID)
	removed := f.run(t, f.peer, changes.Command{Name: "deleteItem", Target: key.ID, Version: number(1)})
	withTombstone := f.save(t)
	delete(f.Image.Records, key)
	clear(f.Image.Trash)
	afterPurge := f.save(t)
	check := func(to string, version int64) {
		t.Helper()
		report := f.diff(t, f.Actor, start, to, false)
		row := entry(t, report, first, key.ID)
		same(t, row["kind"], "remove")
		same(t, row["version"], version)
		same(t, row["change_set_id"], removed.GroupID)
		headers := array(t, report, "change_sets")
		if len(headers) != 1 || headers[0]["id"] != removed.GroupID || headers[0]["via_ai"] != false {
			t.Fatalf("expected only the web deletion group, got %v", headers)
		}
		filtered := f.diff(t, f.Actor, start, to, true)
		same(t, filtered["sections"], []core.Data{})
		same(t, filtered["change_sets"], []core.Data{})
	}
	check(withTombstone, 0)
	check("now", 0)
	check(afterPurge, 0)
	// A copy agreed after deletion may predate the first edit. Its marker
	// time is insufficient evidence to point to the deletion.
	copied := f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: empty})
	ambiguous := f.diff(t, f.Actor, start, id(copied), false)
	unknown := entry(t, ambiguous, first, key.ID)
	same(t, unknown["actor"], nil)
	same(t, unknown["change_set_id"], nil)
	same(t, ambiguous["change_sets"], []core.Data{})
	restored := f.run(t, f.Request(), changes.Command{Name: "restoreSnapshot", Target: start})
	checkRestore(t, restored, 1)
	check(f.Image.Groups[restored.GroupID].PreSnapshotID, 3)
	f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: key.ID, Version: number(3), Input: core.Data{"title": "星原"}})
	check(afterPurge, 4)
	back := f.diff(t, f.Actor, afterPurge, start, true)
	same(t, entry(t, back, first, key.ID)["change_set_id"], created.GroupID)
	// A later deletion is also outside the compared interval.
	f.run(t, f.Request(), changes.Command{Name: "deleteItem", Target: key.ID, Version: number(4)})
	check(afterPurge, 0)
}

func TestComparePurgedInaccessibleDeletionNeverUsesEarlierPublicEdit(t *testing.T) {
	f := setup()
	key := f.item(t, first, "雾川")
	start := f.save(t)
	remove := f.run(t, f.peer, changes.Command{Name: "deleteItem", Target: key, Version: number(1)})
	op := &f.Image.Groups[remove.GroupID].Ops[0]
	op.Before.PrivateTo = f.peer.Actor.UserID
	delete(f.Image.Records, op.After.Key)
	clear(f.Image.Trash)
	end := f.save(t)
	report := f.diff(t, f.Actor, start, end, false)
	row := entry(t, report, first, key)
	same(t, row["actor"], nil)
	same(t, row["change_set_id"], nil)
	same(t, report["change_sets"], []core.Data{})
	peer := f.diff(t, f.peer.Actor, start, end, false)
	same(t, entry(t, peer, first, key)["change_set_id"], remove.GroupID)
}
