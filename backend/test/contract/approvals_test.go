package contract_test

import (
	"maps"
	"testing"
)

func listedBook(t *testing.T, d document) object {
	t.Helper()
	books := obj(t, obj(t, d.root["paths"])["/api/v1/books"])
	responses := obj(t, obj(t, books["get"])["responses"])
	items, ok := d.example(t, responses["200"], "default")["items"].([]any)
	if !ok || len(items) == 0 {
		t.Fatal("expected a book in the list example")
	}
	return obj(t, items[0])
}

func TestPendingApprovalsAreRequiredNullableAndReadOnly(t *testing.T) {
	d := load(t)
	book := obj(t, operation(t, d, "/deletion", "post")["responses"])
	member := obj(t, operation(t, d, "/members/{member_id}/removal", "post")["responses"])
	for _, tc := range []struct {
		model, field string
		value        object
	}{
		{"Book", "pending_deletion", d.example(t, book["200"], "default")},
		{"BookListEntry", "pending_deletion", listedBook(t, d)},
		{"Member", "pending_removal", d.example(t, member["200"], "default")},
	} {
		t.Run(tc.model, func(t *testing.T) {
			path := schemas + tc.model
			value := maps.Clone(tc.value)
			if tc.model == "BookListEntry" {
				value[tc.field] = d.example(t, book["200"], "default")[tc.field]
			}
			pending := obj(t, value[tc.field])
			d.check(t, path, value)
			for _, key := range []string{"requested_by_member_id", "requested_at"} {
				incomplete := maps.Clone(pending)
				delete(incomplete, key)
				value[tc.field] = incomplete
				d.reject(t, path, value, "/"+tc.field, "required")
				incomplete[key] = "invalid"
				d.reject(t, path, value, "/"+tc.field+"/"+key, "format")
			}
			value[tc.field] = nil
			d.check(t, path, value)
			delete(value, tc.field)
			d.reject(t, path, value, "", "required")
		})
	}
	for _, tc := range []struct {
		model, field string
		patch        object
	}{
		{"BookPatch", "pending_deletion", object{"title": "示例之旅"}},
		{"MemberPatch", "pending_removal", object{"name": "团团"}},
	} {
		d.check(t, schemas+tc.model, tc.patch)
		tc.patch[tc.field] = nil
		d.reject(t, schemas+tc.model, tc.patch, "", "additionalProperties")
	}
}

func TestDeletedAtIsRequiredOnlyInBookListings(t *testing.T) {
	d := load(t)
	const timestamp = "2026-12-19T03:00:00Z"
	entry := maps.Clone(listedBook(t, d))
	entry["deleted_at"] = nil
	d.check(t, schemas+"BookListEntry", entry)
	entry["deleted_at"] = timestamp
	d.check(t, schemas+"BookListEntry", entry)
	entry["deleted_at"] = "2026-12-19"
	d.reject(t, schemas+"BookListEntry", entry, "/deleted_at", "format")
	delete(entry, "deleted_at")
	d.reject(t, schemas+"BookListEntry", entry, "", "required")
	delete(entry, "members")
	d.check(t, schemas+"Book", entry)
	entry["deleted_at"] = timestamp
	d.reject(t, schemas+"Book", entry, "/deleted_at", "unevaluatedProperties")
}

func TestApprovalNeededAcceptsBookAndMemberTargets(t *testing.T) {
	d := load(t)
	const (
		bookID   = "0195f000-0000-7000-8000-000000000001"
		memberID = "0195f000-0000-7000-8000-000000000101"
	)
	target := object{"type": "book", "book_id": bookID, "id": bookID}
	alert := object{"kind": "approval_needed", "target": target, "subject": nil, "date": nil, "actor_member_id": memberID}
	d.check(t, schemas+"Attention", alert)
	target["type"], target["id"] = "member", memberID
	d.check(t, schemas+"Attention", alert)
	target["type"] = "unknown"
	d.reject(t, schemas+"Attention", alert, "/target/type", "enum")
}

func TestInviteRotationIsOptionalAndRequiresEnabling(t *testing.T) {
	d := load(t)
	invite := operation(t, d, "/invite", "put")
	const path = schemas + "SetInviteInput"
	input, ref := d.resolve(t, obj(t, mediaType(t, invite["requestBody"])["schema"]), "")
	if ref != path {
		t.Fatalf("invite input = %v, want %s", ref, path)
	}
	if obj(t, obj(t, input["properties"])["rotate"])["default"] != false {
		t.Error("omitting rotate must keep an existing link")
	}
	for _, enabled := range []bool{true, false} {
		d.check(t, path, object{"enabled": enabled})
		d.check(t, path, object{"enabled": enabled, "rotate": false})
	}
	d.check(t, path, object{"enabled": true, "rotate": true})
	d.reject(t, path, object{"enabled": false, "rotate": true}, "/enabled", "const")
	d.reject(t, path, object{"enabled": true, "rotate": "true"}, "/rotate", "type")
	d.reject(t, path, object{"rotate": true}, "", "required")
	d.reject(t, path, object{"enabled": true, "version": 1}, "", "additionalProperties")
}
