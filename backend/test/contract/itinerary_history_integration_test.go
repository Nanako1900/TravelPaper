//go:build integration

package contract_test

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestItinerarySelectiveRevertSkipsPeerEditAndCanBeReverted(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	first := id + "/" + textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	second := id + "/" + textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	const rename = `{"title":"星原"}`
	original := s.call(t, a, "patchItem", first, rename, 200, "If-Match", `"1"`)
	group := original.header.Get("X-Change-Set")
	s.call(t, a, "patchItem", second, rename, 200, "If-Match", `"1"`, "X-Change-Set", group)
	day := s.call(t, a, "patchDay", id+"/2026-12-01", `{"city":"星原"}`, 200, "If-Match", `"0"`, "X-Change-Set", group)
	recent := s.call(t, b, "patchItem", first, `{"note":"示例之旅"}`, 200, "If-Match", `"2"`)
	wantFields(t, recent.body, object{"title": "星原", "note": "示例之旅", "updated_by_member_id": peer, "version": 3})
	ops := rowsOf(t, itineraryChange(t, s, b, id, original), "ops", 3)
	wantFields(t, ops[2], object{"entity": "day", "date": "2026-12-01"})
	pick := fmt.Sprintf(`{"op_ids":[%q,%q]}`, ops[0]["id"], ops[1]["id"])
	undo := s.call(t, a, "revertChangeSet", id+"/"+group, pick, 200)
	outcomes := rowsOf(t, undo.body, "results", 2)
	wantFields(t, outcomes[0], object{"op_id": ops[0]["id"], "outcome": "skipped", "reason": "changed_since"})
	wantFields(t, outcomes[1], object{"op_id": ops[1]["id"], "outcome": "reverted", "reason": nil})
	inverse := obj(t, undo.body["change_set"])
	wantFields(t, inverse, object{"id": undo.header.Get("X-Change-Set"), "op_count": 1, "status": "applied"})
	reversed := rowsOf(t, inverse, "ops", 1)[0]
	wantFields(t, reversed, object{"entity_id": ops[1]["entity_id"], "action": "update"})
	wantFields(t, rowsOf(t, reversed, "fields", 1)[0], object{"name": "title", "before": "星原", "after": "雾川"})
	wantFields(t, s.call(t, b, "getItem", first, "", 200).body, recent.body)
	wantFields(t, s.call(t, b, "getItem", second, "", 200).body, object{"version": 3, "updated_by_member_id": me, "title": "雾川"})
	wantFields(t, obj(t, s.call(t, b, "getDay", id+"/2026-12-01", "", 200).body["day"]), day.body)
	filtered := s.call(t, b, "listChanges", id+"?status=partially_reverted", "", 200)
	partial := rowsOf(t, filtered.body, "items", 1)[0]
	wantFields(t, partial, object{"id": group, "op_count": 3, "status": "partially_reverted"})
	for i, op := range rowsOf(t, partial, "ops", 3) {
		wantFields(t, op, object{"id": ops[i]["id"], "reverted": i == 1})
	}
	skipped := s.call(t, b, "revertChangeSet", id+"/"+group, fmt.Sprintf(`{"op_ids":[%q]}`, ops[0]["id"]), 200)
	wantFields(t, skipped.body, object{"change_set": nil, "results": []any{outcomes[0]}})
	if skipped.header.Get("X-Change-Set") != "" {
		t.Fatal("all-skipped revert created a group")
	}
	redo := s.call(t, b, "revertChangeSet", id+"/"+textField(t, inverse, "id"), "", 200)
	wantFields(t, rowsOf(t, redo.body, "results", 1)[0], object{"op_id": reversed["id"], "outcome": "reverted", "reason": nil})
	wantFields(t, s.call(t, a, "getItem", first, "", 200).body, recent.body)
	wantFields(t, s.call(t, a, "getItem", second, "", 200).body, object{"version": 4, "updated_by_member_id": peer, "title": "星原"})
	wantFields(t, itineraryChange(t, s, a, id, undo), object{"status": "reverted"})
}

func TestItineraryChangePreviewPaginationAndStatus(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	start := s.call(t, a, "patchDay", id+"/2026-12-01", `{"city":"雾川"}`, 200, "If-Match", `"0"`)
	group := start.header.Get("X-Change-Set")
	for i := 1; i <= 10; i++ {
		created := s.call(t, a, "createItem", id, `{"date":"2026-12-01","title":"星原","needs_booking":true}`, 201, "X-Change-Set", group)
		if created.header.Get("X-Change-Set") != group {
			t.Fatal("appended save changed the group ID")
		}
	}
	page := s.call(t, a, "listChanges", id+"?limit=1&status=applied", "", 200).body
	preview := rowsOf(t, page, "items", 1)[0]
	wantFields(t, preview, object{"id": group, "op_count": 21, "status": "applied"})
	detail := itineraryChange(t, s, a, id, start)
	wantFields(t, detail, object{"op_count": 21})
	ops := rowsOf(t, detail, "ops", 21)
	for i, op := range rowsOf(t, preview, "ops", 20) {
		wantFields(t, op, ops[i])
	}
	wantFields(t, ops[20], object{"entity": "booking", "action": "create", "reverted": false})
	cursor := textField(t, page, "next_cursor")
	remaining := s.call(t, a, "listChanges", id+"?status=applied&cursor="+cursor, "", 200).body
	wantFields(t, remaining, object{"next_cursor": nil})
	book := rowsOf(t, remaining, "items", 1)[0]
	wantFields(t, rowsOf(t, book, "ops", 2)[0], object{"entity": "book", "action": "create", "entity_id": id})
	rowsOf(t, s.call(t, a, "listChanges", id+"?status=held", "", 200).body, "items", 0)
	for _, q := range []string{"?status=held&cursor=" + cursor, "?status=unknown", "?cursor=" + core.NewID()} {
		wantProblem(t, s.call(t, a, "listChanges", id+q, "", 404), "not_found", nil)
	}
	for _, tc := range []struct{ op, query, field string }{
		{"listChanges", "?status=held&status=applied", "status"},
		{"listChanges", "?limit=0", "limit"},
		{"listTrash", "?cursor=", "cursor"},
		{"listTrash", "?limit=101", "limit"},
	} {
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, s.request(t, a, tc.op, id+tc.query, ""))
		s.queryError(t, w, tc.field)
	}
}

func TestActivityRejectsNonTextStatusBeforeQueryingHistory(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	for _, value := range []string{"%00", "%FF"} {
		t.Run(value, func(t *testing.T) {
			wantProblem(t, s.call(t, a, "listChanges", id+"?status="+value, "", 404), "not_found", nil)
		})
	}
}

func TestItineraryTrashPagesAndPerDeletionRecovery(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	entry := s.call(t, a, "createItem", id, itineraryItem, 201)
	item := id + "/" + textField(t, entry.body, "id")
	booking := s.call(t, a, "createBooking", id, itineraryBooking, 201)
	s.call(t, a, "deleteItem", item, "", 204, "If-Match", `"1"`)
	wantProblem(t, s.call(t, b, "getItem", item, "", 404), "not_found", nil)
	s.call(t, b, "deleteBooking", id+"/"+textField(t, booking.body, "id"), "", 204, "If-Match", `"1"`)
	page := s.call(t, a, "listTrash", id+"?limit=1", "", 200).body
	newest := rowsOf(t, page, "items", 1)[0]
	wantFields(t, newest, object{"entity": "booking", "entity_id": booking.body["id"], "title": "星原", "deleted_by_member_id": peer})
	cursor := textField(t, page, "next_cursor")
	rest := s.call(t, b, "listTrash", id+"?cursor="+cursor, "", 200).body
	wantFields(t, rest, object{"next_cursor": nil})
	old := rowsOf(t, rest, "items", 1)[0]
	wantFields(t, old, object{"entity": "item", "entity_id": entry.body["id"], "title": "雾川", "deleted_by_member_id": me})
	deleted, err := time.Parse(time.RFC3339, textField(t, old, "deleted_at"))
	expires, expiryErr := time.Parse(time.RFC3339, textField(t, old, "expires_at"))
	if err != nil || expiryErr != nil || expires.Sub(deleted) != 720*time.Hour {
		t.Fatal("expected a 30-day recovery period")
	}
	wantProblem(t, s.call(t, b, "restoreTrashEntry", item, "", 404), "not_found", nil)
	oldPath := id + "/" + textField(t, old, "id")
	recovered := s.call(t, b, "restoreTrashEntry", oldPath, "", 200, "Idempotency-Key", "restore")
	wantFields(t, recovered.body, object{"id": entry.body["id"], "version": 3, "title": "雾川", "sort": entry.body["sort"], "updated_by_member_id": peer})
	wantFields(t, s.call(t, a, "getItem", item, "", 200).body, recovered.body)
	wantReplay(t, recovered, s.call(t, b, "restoreTrashEntry", oldPath, "", 200, "Idempotency-Key", "restore"))
	wantRule(t, s.call(t, a, "restoreTrashEntry", oldPath, "", 422), "already_exists")
	back := s.call(t, a, "restoreTrashEntry", id+"/"+textField(t, newest, "id"), "", 200)
	wantFields(t, back.body, object{"id": booking.body["id"], "version": 3, "title": "星原", "updated_by_member_id": me})
	wantFields(t, rowsOf(t, s.call(t, b, "listBookings", id, "", 200).body, "items", 1)[0], back.body)
	wantProblem(t, s.call(t, a, "listTrash", id+"?cursor="+cursor, "", 404), "not_found", nil)
	rowsOf(t, s.call(t, b, "listTrash", id, "", 200).body, "items", 0)
	wantProblem(t, s.call(t, a, "deleteItem", item, "", 409, "If-Match", `"1"`), "version_conflict", object{"current": recovered.body})
	s.call(t, b, "deleteItem", item, "", 204, "If-Match", `"3"`)
	wantProblem(t, s.call(t, b, "restoreTrashEntry", oldPath, "", 404), "not_found", nil)
	latest := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	if latest["id"] == old["id"] {
		t.Fatal("second deletion reused the earlier trash ID")
	}
	wantFields(t, latest, object{"entity_id": entry.body["id"], "deleted_by_member_id": peer})
	again := s.call(t, a, "restoreTrashEntry", id+"/"+textField(t, latest, "id"), "", 200)
	wantFields(t, again.body, object{"version": 5, "id": entry.body["id"]})
}

func TestItineraryTrashIsBoundToBookAndExpiresBeforeCleanup(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	other := textField(t, s.call(t, a, "createBook", "", exampleBook, 201).body, "id")
	item := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	removed := s.call(t, a, "deleteItem", id+"/"+item, "", 204, "If-Match", `"1"`)
	entry := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	trash := textField(t, entry, "id")
	wantProblem(t, s.call(t, a, "restoreTrashEntry", other+"/"+trash, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, a, "listTrash", other+"?cursor="+trash, "", 404), "not_found", nil)
	// Age only the test's existing tombstone and its matching deletion
	// together. A timestamp mismatch would independently hide a live entry.
	age := func(hours int) {
		t.Helper()
		tag, err := s.pool.Exec(t.Context(), `WITH aged AS (
			UPDATE tp_items SET deleted_at = now() - $3::int * interval '1 hour'
			WHERE book_id = $1 AND entity_key = $2 AND deleted_at IS NOT NULL
			RETURNING book_id, entity_key, version, deleted_at
		) UPDATE tp_trash AS t SET deleted_at = a.deleted_at, expires_at = a.deleted_at + interval '720 hours'
		  FROM aged AS a WHERE t.book_id = a.book_id AND t.entity_key = a.entity_key
		  AND t.kind = 'item' AND t.deleted_version = a.version`, id, item, hours)
		testdb.Require(t, err)
		if tag.RowsAffected() != 1 {
			t.Fatal("expected one matching deletion")
		}
	}
	age(719)
	wantFields(t, rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0], object{"id": trash})
	age(720)
	rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 0)
	wantProblem(t, s.call(t, a, "listTrash", id+"?cursor="+trash, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, a, "restoreTrashEntry", id+"/"+trash, "", 404), "not_found", nil)
	skipped := s.call(t, a, "revertChangeSet", id+"/"+removed.header.Get("X-Change-Set"), "", 200)
	wantFields(t, skipped.body, object{"change_set": nil})
	wantFields(t, rowsOf(t, skipped.body, "results", 1)[0], object{"outcome": "skipped", "reason": "changed_since"})
	wantProblem(t, s.call(t, a, "getItem", id+"/"+item, "", 404), "not_found", nil)
}
