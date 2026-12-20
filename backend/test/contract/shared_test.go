package contract_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestCursorListsUseSharedBoundsAndTypedItems(t *testing.T) {
	d := load(t)
	routes := obj(t, d.root["paths"])
	for _, tc := range []struct{ route, list, item string }{
		{"/me/attention", "AttentionList", "Attention"}, {"/books", "BookList", "BookListEntry"},
		{"/books/{book_id}/members", "MemberList", "Member"}, {"/books/{book_id}/days", "DayList", "DaySummary"},
		{"/books/{book_id}/bookings", "BookingList", "Booking"},
		{"/books/{book_id}/expenses", "ExpenseList", "Expense"},
		{"/books/{book_id}/changes", "ChangeSetList", "ChangeSetListEntry"},
		{"/books/{book_id}/trash", "TrashList", "TrashEntry"},
	} {
		t.Run(tc.list, func(t *testing.T) {
			get := obj(t, obj(t, routes["/api/v1"+tc.route])["get"])
			response, _ := d.resolve(t, obj(t, obj(t, get["responses"])["200"]), "")
			list, path := d.resolve(t, obj(t, mediaType(t, response)["schema"]), "")
			if path != schemas+tc.list {
				t.Fatalf("GET %s list type = %q, want %s", tc.route, path, tc.list)
			}
			_, specific := d.specialization(t, list, "CursorList")
			items := obj(t, obj(t, specific["properties"])["items"])
			if got := obj(t, items["items"])["$ref"]; got != schemas+tc.item {
				t.Errorf("item type = %v, want %s", got, tc.item)
			}
			page := object{"items": []any{}, "next_cursor": nil}
			d.check(t, path, page)
			for key := range page {
				missing := maps.Clone(page)
				delete(missing, key)
				d.reject(t, path, missing, "", "required")
			}
			page["unexpected"] = true
			d.reject(t, path, page, "", "additionalProperties")
			delete(page, "unexpected")
			page["next_cursor"] = "page-2"
			d.check(t, path, page)
			page["next_cursor"] = "two words"
			d.reject(t, path, page, "/next_cursor", "pattern")
			page["next_cursor"] = nil
			page["items"] = []any{object{}}
			d.reject(t, path, page, "/items/0", "required")
		})
	}
	page := object{"items": slices.Repeat([]any{object{}}, 100), "next_cursor": nil}
	d.check(t, schemas+"CursorList", page)
	page["items"] = slices.Repeat([]any{object{}}, 101)
	d.reject(t, schemas+"CursorList", page, "/items", "maxItems")
}

func TestConflictResponsesUseClosedSchemasAndRequireCurrentVersion(t *testing.T) {
	d := load(t)
	responses := obj(t, obj(t, d.root["components"])["responses"])
	for _, name := range []string{
		"BookConflict", "MemberConflict", "DayConflict", "ItemConflict", "LegConflict",
		"BookingConflict", "BookApprovalConflict", "MemberApprovalConflict",
		"ExpenseConflict", "StoredTransferConflict", "RateConflict",
	} {
		t.Run(name, func(t *testing.T) {
			media := mediaType(t, responses[name])
			path := schemas + name + "Error"
			if got := obj(t, media["schema"])["$ref"]; got != path {
				t.Fatalf("conflict schema = %v, want %s", got, path)
			}
			codes := map[string]string{}
			d.checkErrors(t, "409", media, codes)
			if _, approval := codes["needs_second_approval"]; approval != strings.Contains(name, "Approval") {
				t.Errorf("unexpected approval policy in %s", name)
			}
			payload := d.example(t, responses[name], "versionConflict")
			problem := obj(t, payload["error"])
			details := obj(t, problem["details"])
			current := obj(t, details["current"])
			d.check(t, path, payload)
			for field, value := range map[string]object{"": payload, "/error": problem, "/error/details": details} {
				value["unexpected"] = true
				d.reject(t, path, payload, field, "additionalProperties")
				delete(value, "unexpected")
			}
			missing := maps.Clone(current)
			delete(missing, "version")
			details["current"] = missing
			d.reject(t, path, payload, "/error/details/current", "required")
			delete(details, "current")
			d.reject(t, path, payload, "/error/details", "required")
			details["current"] = current
			d.check(t, path, payload)
		})
	}
}
