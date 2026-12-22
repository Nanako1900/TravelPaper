package contract_test

import (
	"encoding/base64"
	"maps"
	"reflect"
	"strings"
	"testing"
)

func TestBookOperationPoliciesAndResponses(t *testing.T) {
	d := load(t)
	all := obj(t, d.root["paths"])
	const public = "/api/v1/public/books/{token}"
	const base = "/api/v1/books/{book_id}"
	for _, tc := range []struct{ path, method, id, status, model string }{
		{base + "/pages", "get", "listPages", "200", "PageList"},
		{base + "/pages", "post", "createPage", "201", "Page"},
		{base + "/pages/{page_id}", "get", "getPage", "200", "Page"},
		{base + "/pages/{page_id}", "patch", "patchPage", "200", "Page"},
		{base + "/pages/{page_id}", "delete", "deletePage", "204", ""},
		{base + "/pages/{page_id}/move", "post", "movePage", "200", "Page"},
		{base + "/journal/{date}", "get", "listJournals", "200", "DayJournal"},
		{base + "/journal/{date}", "put", "writeJournal", "200", "DayJournal"},
		{base + "/share", "get", "getShare", "200", "ShareSettings"},
		{base + "/share", "put", "setShare", "200", "ShareSettings"},
		{public, "get", "getPublicBook", "200", "PublicBook"},
		{public + "/photos/{photo_id}", "get", "getPublicPhoto", "200", ""},
		{base + "/export", "get", "exportBook", "200", ""},
	} {
		t.Run(tc.id, func(t *testing.T) {
			op := obj(t, obj(t, all[tc.path])[tc.method])
			if op["operationId"] != tc.id || op["x-milestone"] != 5.0 {
				t.Fatal("wrong B5 operation or milestone")
			}
			rs := obj(t, op["responses"])
			resp, _ := d.resolve(t, obj(t, rs[tc.status]), "")
			if tc.model != "" && obj(t, mediaType(t, resp)["schema"])["$ref"] != schemas+tc.model {
				t.Errorf("expected %s", tc.model)
			}
			if rs["404"] == nil {
				t.Error("missing not_found")
			}
			headers := obj(t, resp["headers"])
			anon := strings.HasPrefix(tc.path, public)
			session := object{"Session": []any{}}
			if tc.method != "get" {
				session["Csrf"] = []any{}
			}
			security := []any{session, object{"AppSession": []any{}}, object{"Bearer": []any{}}}
			if anon {
				security = []any{}
				if rs["401"] != nil || rs["403"] != nil {
					t.Error("anonymous endpoint declares account errors")
				}
				for k, v := range map[string]string{"X-Robots-Tag": "noindex", "Cache-Control": "no-store", "Referrer-Policy": "no-referrer"} {
					h, _ := d.resolve(t, obj(t, headers[k]), "")
					if h["required"] != true || obj(t, h["schema"])["const"] != v {
						t.Errorf("missing public header %s", k)
					}
				}
			} else {
				if rs["401"] == nil || rs["403"] == nil {
					t.Fatal("missing account error")
				}
				if strings.HasSuffix(tc.path, "/share") {
					security = security[:2]
					if obj(t, rs["403"])["$ref"] != "#/components/responses/WebOnly" {
						t.Error("missing human_only")
					}
				}
			}
			if !reflect.DeepEqual(op["security"], security) {
				t.Error("wrong authentication policy")
			}
			switch tc.id {
			case "exportBook":
				params, _ := op["parameters"].([]any)
				if len(params) != 1 {
					t.Fatal("missing format")
				}
				p := obj(t, params[0])
				if p["name"] != "format" || p["in"] != "query" || p["required"] != true || !reflect.DeepEqual(obj(t, p["schema"])["enum"], []any{"markdown", "archive"}) {
					t.Error("wrong export formats")
				}
				if headers["Content-Disposition"] == nil || headers["X-Content-Type-Options"] == nil || headers["Cache-Control"] == nil {
					t.Error("missing download headers")
				}
			case "getPublicPhoto":
				if len(obj(t, resp["content"])) != 2 || headers["X-Content-Type-Options"] == nil {
					t.Error("only checked JPEG and PNG responses are allowed")
				}
			case "writeJournal":
				h, _ := d.resolve(t, obj(t, headers["X-Change-Set"]), "")
				if h["required"] != false {
					t.Error("no-op removal has no group")
				}
			}
		})
	}
}

func TestBookWriteSchemasRejectIdentityAndOutOfBoundsFields(t *testing.T) {
	d := load(t)
	const page = "NewPageInput"
	const move = "MovePageInput"
	const journal = "WriteJournalInput"
	const share = "SharePatch"
	for _, tc := range []struct {
		model      string
		base       object
		key        string
		bad        any
		path, rule string
	}{
		{page, object{"title": "雾川"}, "title", " ", "/title", "pattern"},
		{page, object{"title": "雾川"}, "body_md", strings.Repeat("雾", 65537), "/body_md", "maxLength"},
		{page, object{"title": "雾川"}, "sort", strings.Repeat("a", 129), "/sort", "maxLength"},
		{page, object{"title": "雾川"}, "kind", "journal", "/kind", "enum"},
		{page, object{"title": "雾川"}, "pinned_date", "2026-02-29", "/pinned_date", "format"},
		{"PagePatch", object{"pinned_date": nil}, "version", 1, "", "additionalProperties"},
		{move, object{"after_page_id": nil}, "after_page_id", strings.Replace(publicSchemaItemID, "-7000-", "-4000-", 1), "/after_page_id", "pattern"},
		{journal, object{"body_md": nil}, "member_id", publicSchemaMemberID, "", "additionalProperties"},
		{journal, object{"body_md": ""}, "body_md", strings.Repeat("禾", 65537), "/body_md", "maxLength"},
		{share, object{"enabled": true}, "token", "x", "", "additionalProperties"},
		{share, object{"mode": "live"}, "mode", "snapshot", "/mode", "enum"},
		{share, object{"include": object{"ledger": true}}, "include", object{"journals": true}, "/include/journals", "const"},
		{share, object{"include": object{}}, "include", object{"receipts": true}, "/include", "additionalProperties"},
		{share, object{"enabled": false}, "rotate", true, "", "not"},
		{share, object{"expires_on": nil}, "expires_at", nil, "", "not"},
		{share, object{"expires_on": "2026-12-30"}, "expires_on", "2026-02-29", "/expires_on", "format"},
		{share, object{"expires_at": "2026-12-30T08:00:00Z"}, "expires_at", "2026-12-30", "/expires_at", "format"},
	} {
		t.Run(tc.model+"/"+tc.key, func(t *testing.T) {
			d.check(t, schemas+tc.model, tc.base)
			bad := maps.Clone(tc.base)
			bad[tc.key] = tc.bad
			d.reject(t, schemas+tc.model, bad, tc.path, tc.rule)
		})
	}
	for _, model := range []string{page, move, journal} {
		d.reject(t, schemas+model, object{}, "", "required")
	}
	d.reject(t, schemas+"PagePatch", object{}, "", "minProperties")
	d.check(t, schemas+share, object{})
	d.check(t, schemas+page, object{"title": "雾川", "body_md": strings.Repeat("雾", 65536)})
}

func TestShareTokenExamplesAndSchemasRequireCanonicalBase64URL(t *testing.T) {
	d := load(t)
	components := obj(t, d.root["components"])
	parameter := obj(t, obj(t, components["parameters"])["ShareToken"])
	examples := obj(t, components["examples"])
	success := obj(t, obj(t, examples["SetShare200"])["value"])
	conflict := obj(t, obj(t, examples["ShareSettingsConflictVersionConflict"])["value"])
	current := obj(t, obj(t, obj(t, conflict["error"])["details"])["current"])
	paramToken, _ := parameter["example"].(string)
	check := func(source, token string) {
		t.Helper()
		value, err := base64.RawURLEncoding.Strict().DecodeString(token)
		if err != nil || len(value) != 32 || base64.RawURLEncoding.EncodeToString(value) != token {
			t.Errorf("%s token must be the canonical encoding of 32 bytes", source)
		}
	}
	check("parameter", paramToken)
	for name, state := range map[string]object{"success": success, "conflict": current} {
		token, _ := state["token"].(string)
		check(name, token)
		if state["url"] != "https://example.org/s/"+token {
			t.Errorf("%s share URL and token disagree", name)
		}
	}
	// Vary only the final character. Its two unused bits must be zero.
	const param = "#/components/parameters/ShareToken/schema"
	const settings = schemas + "ShareSettings"
	const photo = schemas + "PublicPhoto"
	for _, last := range "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_" {
		token := strings.Repeat("A", 42) + string(last)
		input := maps.Clone(success)
		input["token"], input["url"] = token, "https://example.org/s/"+token
		picture := publicSchemaPhoto()
		picture["url"] = publicSchemaPhotos + token + "/photos/" + publicSchemaPhotoID
		if _, err := base64.RawURLEncoding.Strict().DecodeString(token); err != nil {
			d.reject(t, param, token, "", "pattern")
			d.reject(t, settings, input, "/token", "pattern")
			d.reject(t, photo, picture, "/url", "pattern")
		} else {
			d.check(t, param, token)
			d.check(t, settings, input)
			d.check(t, photo, picture)
		}
	}
}

func TestShareSettingsTokenAndAuthorFollowState(t *testing.T) {
	d := load(t)
	const path = schemas + "ShareSettings"
	for _, method := range []string{"get", "put"} {
		resp := obj(t, operation(t, d, "/share", method)["responses"])
		state := d.example(t, resp["200"], "default")
		d.check(t, path, state)
		for _, key := range []string{"token", "url", "updated_at", "updated_by_member_id"} {
			wrong := maps.Clone(state)
			if method == "put" {
				wrong[key] = nil
			} else {
				wrong[key] = map[string]string{"token": strings.Repeat("A", 43), "url": "https://example.org/s/" + strings.Repeat("A", 43), "updated_at": "2026-12-30T00:00:00Z", "updated_by_member_id": publicSchemaMemberID}[key]
			}
			d.reject(t, path, wrong, "/"+key, "type")
		}
	}
}
