//go:build integration

package contract_test

import "testing"

func TestB4SDKRestoresDeletedPrivateAttachmentFromComparisonAndUndoesIt(t *testing.T) {
	v := visit(t)
	file := b4PNG(t)
	other := file.send(t, v.site, v.peer, "uploadAttachment", v.book, 201)
	upload := file.send(t, v.site, v.owner, "uploadAttachment", v.book, 201)
	id := textField(t, upload.body, "id")
	from := saveSnapshot(t, v.site, v.owner, v.book)
	v.call(t, v.owner, "deleteAttachment", v.book+"/"+id, "", 204, "If-Match", `"1"`)
	compare := object{"book_id": v.book, "from": from}
	report := v.tool(t, "compare_versions", compare, "")
	entry := rowsOf(t, rowsOf(t, report, "sections", 1)[0], "entries", 1)[0]
	wantFields(t, entry, object{"entity": "attachment", "entity_id": id, "kind": "remove", "version": 0})
	args := object{"book_id": v.book, "from": from, "entity": entry["entity"], "entity_id": entry["entity_id"], "version": entry["version"]}
	restored := v.tool(t, "restore_change", args, "")
	wantFields(t, restored, object{"restored": 1, "skipped": []any{}})
	want := object{"id": id, "role": "inbox", "visibility": "private", "target": nil, "version": 3}
	v.readImages(t, id, want, 1)
	wantFields(t, rowsOf(t, v.tool(t, "list_inbox", object{"book_id": v.book}, ""), "items", 1)[0], want)
	wantProblem(t, v.call(t, v.peer, "getAttachment", v.book+"/"+id, "", 404), "not_found", nil)
	rowsOf(t, v.tool(t, "compare_versions", compare, ""), "sections", 0)
	undo := v.tool(t, "undo_change", object{"book_id": v.book, "change_set_id": textField(t, restored, "change_set_id")}, "")
	wantFields(t, rowsOf(t, undo, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
	args["field"] = "target"
	v.tool(t, "restore_change", args, "invalid_request")
	delete(args, "field")
	args["version"] = 1
	v.tool(t, "restore_change", args, "version_conflict")
	args["version"] = entry["version"]
	args["entity_id"] = other.body["id"]
	v.tool(t, "restore_change", args, "not_found")
	v.tool(t, "get_attachment", object{"book_id": v.book, "attachment_id": id}, "not_found")
	rowsOf(t, v.tool(t, "list_inbox", object{"book_id": v.book}, ""), "items", 0)
	t.Log("restore_change restored the deleted inbox image at version 3 for its owner, undo_change made it unavailable again")
	v.cleanLogs(t)
}

func TestB4SDKSelectsItemAndDayPhotosClearsBothAndUndoesClear(t *testing.T) {
	v := visit(t)
	const date = "2026-12-01"
	item := v.tool(t, "add_item", object{"book_id": v.book, "date": date, "title": "雾川"}, "")
	id := textField(t, item, "id")
	pair := func(kind, key string) []any {
		t.Helper()
		args := b4SDKUpload(v.book, b4Photo(t, kind, key))
		first := v.tool(t, "add_photo", args, "")
		second := v.tool(t, "add_photo", args, "")
		return []any{textField(t, first, "id"), textField(t, second, "id")}
	}
	itemPhotos, dayPhotos := pair("item", id), pair("day", date)
	check := func(index, itemVersion, dayVersion int) {
		t.Helper()
		mcp := v.tool(t, "get_day", object{"book_id": v.book, "date": date}, "")
		peer := v.call(t, v.peer, "getDay", v.book+"/"+date, "", 200).body
		for _, data := range []object{mcp, peer} {
			wantFields(t, rowsOf(t, data, "items", 1)[0], object{"id": id, "cover_photo_id": itemPhotos[index], "photo_ids": itemPhotos, "version": itemVersion})
			wantFields(t, obj(t, data["day"]), object{"date": date, "photo_id": dayPhotos[index], "photo_ids": dayPhotos, "version": dayVersion})
		}
	}
	check(0, 1, 0)
	itemEdit := object{"book_id": v.book, "item_id": id, "version": 1, "cover_photo_id": itemPhotos[1]}
	dayEdit := object{"book_id": v.book, "date": date, "version": 0, "photo_id": dayPhotos[1]}
	selected := v.tool(t, "update_item", itemEdit, "")
	wantFields(t, selected, object{"version": 2, "cover_photo_id": itemPhotos[1]})
	group := textField(t, selected, "change_set_id")
	wantFields(t, v.tool(t, "set_day", dayEdit, ""), object{"version": 1, "photo_id": dayPhotos[1], "change_set_id": group})
	v.tool(t, "update_item", itemEdit, "version_conflict")
	v.tool(t, "set_day", dayEdit, "version_conflict")
	check(1, 2, 1)
	v.tool(t, "describe_change", object{"book_id": v.book, "summary": "示例之旅"}, "")
	ops := []object{
		{"tool": "update_item", "arguments": object{"item_id": id, "version": 2, "cover_photo_id": nil}},
		{"tool": "set_day", "arguments": object{"date": date, "version": 1, "photo_id": nil}},
	}
	cleared := v.tool(t, "apply_changes", object{"book_id": v.book, "ops": ops}, "")
	results := rowsOf(t, cleared, "results", 2)
	wantFields(t, results[0], object{"cover_photo_id": itemPhotos[0], "version": 3})
	wantFields(t, results[1], object{"photo_id": dayPhotos[0], "version": 2})
	check(0, 3, 2)
	undo := v.tool(t, "undo_change", object{"book_id": v.book, "change_set_id": textField(t, cleared, "change_set_id")}, "")
	for _, op := range rowsOf(t, undo, "results", 2) {
		wantFields(t, op, object{"outcome": "reverted", "reason": nil})
	}
	check(1, 4, 3)
	t.Log("get_day and peer REST reads agreed after selecting the second photos, clearing to the first and undoing both clears")
	v.cleanLogs(t)
}
