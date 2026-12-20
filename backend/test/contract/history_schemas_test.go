package contract_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"
)

const (
	historyBook     = "0195f000-0000-7000-8000-000000000001"
	historySnapshot = "0195f000-0000-7000-8000-000000000605"
	historyDay      = "2026-12-31"
)

func TestB3ConnectionUpdatesAndSecrets(t *testing.T) {
	d := load(t)
	const patch = schemas + "AIConnectionPatch"
	d.check(t, patch, object{"book_ids": []any{}})
	d.check(t, patch, object{"access": "write", "hold_changes": true, "can_create_books": false, "book_ids": []any{historyBook}})
	d.reject(t, patch, object{}, "", "minProperties")
	d.reject(t, patch, object{"access": "admin"}, "/access", "enum")
	d.reject(t, patch, object{"book_ids": []any{historyBook, historyBook}}, "/book_ids", "uniqueItems")
	ids := []any{}
	for i := range 101 {
		ids = append(ids, fmt.Sprintf("0195f000-0000-7000-8000-%012x", i))
	}
	d.check(t, patch, object{"book_ids": ids[:100]})
	d.reject(t, patch, object{"book_ids": ids}, "/book_ids", "maxItems")
	for _, key := range []string{"access", "hold_changes", "can_create_books", "book_ids"} {
		d.reject(t, patch, object{key: nil}, "/"+key, "type")
	}
	for _, key := range []string{"id", "client_name", "last_used_at", "version", "created_at", "updated_at", "user_id"} {
		d.reject(t, patch, object{key: historyBook}, "", "additionalProperties")
	}
	const path = "/api/v1/me/ai-connections/{connection_id}"
	responses := obj(t, obj(t, obj(t, obj(t, d.root["paths"])[path])["patch"])["responses"])
	actual := d.example(t, responses["200"], "default")
	d.check(t, schemas+"AIConnection", actual)
	for key := range actual {
		missing := maps.Clone(actual)
		delete(missing, key)
		d.reject(t, schemas+"AIConnection", missing, "", "required")
	}
	for _, key := range []string{"token", "token_hash", "client_secret", "user_id"} {
		bad := maps.Clone(actual)
		bad[key] = nil
		d.reject(t, schemas+"AIConnection", bad, "", "additionalProperties")
	}
}

func TestB3NamedSnapshotKindsAndFinal(t *testing.T) {
	d := load(t)
	create := schemas + "CreateSnapshotInput"
	d.reject(t, create, object{}, "", "required")
	d.reject(t, create, object{"final": true}, "", "required")
	for _, final := range []bool{false, true} {
		d.check(t, create, object{"name": "雾川", "final": final})
	}
	for _, invalid := range []any{nil, "true", 1} {
		d.reject(t, create, object{"name": "雾川", "final": invalid}, "/final", "type")
	}
	d.reject(t, schemas+"SetFinalSnapshotInput", object{"final": true}, "", "additionalProperties")
	d.check(t, schemas+"SetFinalSnapshotInput", object{})
	for _, schema := range []string{create, schemas + "SetFinalSnapshotInput"} {
		d.check(t, schema, object{"name": strings.Repeat("雾", 80)})
		d.reject(t, schema, object{"name": strings.Repeat("雾", 81)}, "/name", "maxLength")
		d.reject(t, schema, object{"name": "   "}, "/name", "pattern")
		d.reject(t, schema, object{"name": nil}, "/name", "type")
	}
	list := d.example(t, obj(t, operation(t, d, "/snapshots", "get")["responses"])["200"], "default")
	items, ok := list["items"].([]any)
	if !ok || len(items) < 3 {
		t.Fatal("want automatic, final and manual snapshots")
	}
	const snapshot = schemas + "Snapshot"
	for _, item := range items {
		row := obj(t, item)
		d.check(t, snapshot, row)
		row["version"] = 1
		d.reject(t, snapshot, row, "", "additionalProperties")
		delete(row, "version")
		if row["kind"] != "final" {
			row["is_current_final"] = true
			d.reject(t, snapshot, row, "/kind", "const")
			row["is_current_final"] = false
		}
		if row["name"] == nil {
			row["name"] = "星原"
		} else {
			row["name"] = nil
		}
		d.reject(t, snapshot, row, "/name", "type")
	}
}

func TestB3RestoreScopeAndTargetSelection(t *testing.T) {
	d := load(t)
	const whole = schemas + "RestoreSnapshotInput"
	d.check(t, whole, object{})
	d.check(t, whole, object{"scopes": []any{"itinerary", "bookings", "ledger", "pages"}})
	d.reject(t, whole, object{"scopes": []any{}}, "/scopes", "minItems")
	d.reject(t, whole, object{"scopes": []any{"ledger", "ledger"}}, "/scopes", "uniqueItems")
	d.reject(t, whole, object{"scopes": []any{"legs"}}, "/scopes/0", "enum")
	const path = schemas + "RestoreDifferenceInput"
	op := operation(t, d, "/compare/restore", "post")
	for _, name := range []string{"default", "group", "day", "field"} {
		input := d.example(t, op["requestBody"], name)
		d.check(t, path, input)
		if name == "group" {
			input["from"] = historySnapshot
		} else {
			input["change_set_id"] = historyBook
		}
		d.reject(t, path, input, "", "additionalProperties")
	}
	day := object{"entity": "day", "from": historySnapshot, "date": historyDay, "field": "city"}
	d.check(t, path, day)
	day["date"] = "2026-02-29"
	d.reject(t, path, day, "/date", "format")
	day["date"] = historyDay
	day["entity_id"] = historyBook
	d.reject(t, path, day, "", "additionalProperties")
	delete(day, "entity_id")
	delete(day, "date")
	d.reject(t, path, day, "", "required")
	item := object{"entity": "item", "from": historySnapshot, "entity_id": historyBook, "field": "date"}
	d.check(t, path, item)
	item["field"] = "_user_id"
	d.reject(t, path, item, "/field", "pattern")
	item["field"] = "place.name"
	d.reject(t, path, item, "/field", "pattern")
	item["field"] = "date"
	item["date"] = historyDay
	d.reject(t, path, item, "", "additionalProperties")
	delete(item, "date")
	item["entity"] = "member"
	d.reject(t, path, item, "/entity", "enum")
}

func TestB3CompareAddressAndDataKinds(t *testing.T) {
	d := load(t)
	d.check(t, schemas+"CompareTarget", "now")
	d.check(t, schemas+"CompareTarget", historySnapshot)
	d.reject(t, schemas+"CompareTarget", "latest", "", "const")
	const path = schemas + "CompareEntry"
	entry := object{"entity": "day", "entity_id": nil, "date": historyDay, "title": nil, "kind": "add", "count": 1,
		"fields": []any{}, "version": 0, "actor": nil, "change_set_id": nil}
	d.check(t, path, entry)
	entry["version"] = -1
	d.reject(t, path, entry, "/version", "minimum")
	entry["version"] = 2
	entry["entity_id"] = historyBook
	d.reject(t, path, entry, "/entity_id", "type")
	entry["entity"] = "item"
	d.reject(t, path, entry, "", "not")
	delete(entry, "date")
	d.check(t, path, entry)
	entry["balance_effects"] = []any{}
	d.reject(t, path, entry, "/entity", "enum")
	entry["entity"] = "expense"
	d.check(t, path, entry)
	entry["balance_effects"] = []any{object{"member_id": historyBook, "delta": object{"amount": -42, "currency": "CNY"}}}
	d.check(t, path, entry)
	entry["balance_effects"] = []any{object{"member_id": historyBook, "delta": object{"amount": -42.5, "currency": "CNY"}}}
	d.reject(t, path, entry, "/balance_effects/0/delta/amount", "type")
	delete(entry, "balance_effects")
	entry["paragraphs"] = []any{object{"kind": "remove", "index": 0, "text": "雾川"}}
	d.reject(t, path, entry, "/entity", "enum")
	entry["entity"] = "journal"
	d.check(t, path, entry)
	entry["kind"] = "move"
	d.reject(t, path, entry, "/kind", "enum")
}

func TestB3RestoreConflictsAndNoOps(t *testing.T) {
	d := load(t)
	const current = schemas + "RestoreCurrent"
	row := object{"entity": "item", "entity_id": historyBook, "date": nil, "version": 0, "fields": []any{}, "updated_by_member_id": nil}
	d.check(t, current, row)
	field := object{"name": "title", "before": nil, "after": "雾川"}
	row["fields"] = []any{field}
	d.reject(t, current, row, "/fields", "maxItems")
	row["version"] = 1
	d.check(t, current, row)
	field["before"] = "星原"
	d.reject(t, current, row, "/fields/0/before", "type")
	const result = schemas + "RestoreResult"
	skipped := object{"entity": "day", "entity_id": nil, "date": historyDay, "reason": "conflict"}
	res := object{"change_set_id": nil, "restored": 0, "skipped": []any{skipped}}
	d.check(t, result, res)
	skipped["entity_id"] = historyBook
	d.reject(t, result, res, "/skipped/0/entity_id", "type")
	skipped["entity_id"] = nil
	skipped["reason"] = "unknown"
	d.reject(t, result, res, "/skipped/0/reason", "enum")
	skipped["reason"] = "conflict"
	res["restored"] = 1
	d.reject(t, result, res, "/change_set_id", "type")
	res["change_set_id"] = historyBook
	d.check(t, result, res)
	res["restored"] = 0
	d.reject(t, result, res, "/change_set_id", "type")
}

func TestCompareIncludesOnlyCompactChangeSets(t *testing.T) {
	d := load(t)
	const route = "/api/v1/books/{book_id}/compare"
	responses := obj(t, obj(t, obj(t, obj(t, d.root["paths"])[route])["get"])["responses"])
	for example, size := range map[string]int{"default": 3, "aiOnly": 1} {
		actual := d.example(t, responses["200"], example)
		d.check(t, schemas+"Compare", actual)
		groups, ok := actual["change_sets"].([]any)
		if !ok || len(groups) != size {
			t.Fatalf("%s change_sets = %v, want %d referenced groups", example, groups, size)
		}
		for _, raw := range groups {
			g := obj(t, raw)
			if viaAI := obj(t, g["actor"])["via"] == "mcp"; g["via_ai"] != viaAI || example == "aiOnly" && !viaAI {
				t.Fatalf("%s wrong AI attribution %v", example, g)
			}
			for _, field := range []string{"id", "actor", "via_ai", "summary", "created_at"} {
				missing := maps.Clone(g)
				delete(missing, field)
				d.reject(t, schemas+"CompareChangeSet", missing, "", "required")
			}
			extra := maps.Clone(g)
			extra["ops"] = []any{}
			d.reject(t, schemas+"CompareChangeSet", extra, "", "additionalProperties")
		}
		missing := maps.Clone(actual)
		delete(missing, "change_sets")
		d.reject(t, schemas+"Compare", missing, "", "required")
	}
}
