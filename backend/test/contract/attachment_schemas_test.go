package contract_test

import (
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	b4FileRoute = "/attachments/{attachment_id}"
	b4ID        = "0195f000-0000-7000-8000-000000000a05"
	b4Maximum   = 20 << 20
)

func b4Example(t *testing.T, d document, route, method, status, name string) object {
	t.Helper()
	responses := obj(t, operation(t, d, route, method)["responses"])
	return d.example(t, responses[status], name)
}

func TestB4AttachmentOperations(t *testing.T) {
	d := load(t)
	for _, tc := range []struct{ path, method, id, status, model string }{
		{"/attachments", "post", "uploadAttachment", "201", "Attachment"},
		{"/inbox", "get", "listInbox", "200", "InboxList"},
		{b4FileRoute, "get", "getAttachment", "200", "Attachment"},
		{b4FileRoute, "delete", "deleteAttachment", "204", ""},
		{b4FileRoute + "/content", "get", "getAttachmentContent", "200", "AttachmentBinary"},
		{b4FileRoute + "/thumb", "get", "getAttachmentThumbnail", "200", "AttachmentBinary"},
		{b4FileRoute + "/file", "post", "fileAttachment", "200", "Attachment"},
		{"/photos", "post", "addPhoto", "201", "Attachment"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			op := operation(t, d, tc.path, tc.method)
			if op["x-milestone"] != 4.0 || op["operationId"] != tc.id {
				t.Fatalf("wrong operation %v at milestone %v", op["operationId"], op["x-milestone"])
			}
			b4CheckAccess(t, d, op, tc.method)
			resp, _ := d.resolve(t, obj(t, obj(t, op["responses"])[tc.status]), "")
			if tc.model == "" {
				if resp["content"] != nil {
					t.Error("deletion must return no body")
				}
				return
			}
			content := obj(t, resp["content"])
			if tc.model != "AttachmentBinary" && (len(content) != 1 || content["application/json"] == nil) {
				t.Fatalf("want JSON %s", tc.model)
			}
			for typ, raw := range content {
				if got := obj(t, obj(t, raw)["schema"])["$ref"]; got != schemas+tc.model {
					t.Errorf("%s schema = %v, want %s", typ, got, tc.model)
				}
			}
		})
	}
}

func b4CheckAccess(t *testing.T, d document, op object, method string) {
	t.Helper()
	session := object{"Session": []any{}}
	if method != "get" {
		session["Csrf"] = []any{}
	}
	auth, _ := op["security"].([]any)
	if len(auth) != 3 {
		t.Fatalf("expected cookie, App and AI alternatives, got %v", auth)
	}
	for _, policy := range []object{session, {"AppSession": []any{}}, {"Bearer": []any{}}} {
		if !slices.ContainsFunc(auth, func(a any) bool { return reflect.DeepEqual(a, policy) }) {
			t.Errorf("missing security policy %v", policy)
		}
	}
	responses := obj(t, op["responses"])
	for status, response := range map[string]string{"401": "Unauthenticated", "403": "Forbidden", "404": "NotFound"} {
		if obj(t, responses[status])["$ref"] != "#/components/responses/"+response {
			t.Errorf("want %s on %s", response, status)
		}
	}
	if method != "post" && op["requestBody"] != nil {
		t.Error("only POST accepts a body")
	}
	if method != "get" {
		b4CheckWriteHeaders(t, d, op, method)
	}
}

func b4CheckWriteHeaders(t *testing.T, d document, op object, method string) {
	t.Helper()
	responses := obj(t, op["responses"])
	if obj(t, responses["202"])["$ref"] != "#/components/responses/Held" {
		t.Error("missing held write response")
	}
	versionedFile := op["operationId"] == "fileAttachment" || op["operationId"] == "deleteAttachment"
	headers := map[string]bool{}
	params, _ := op["parameters"].([]any)
	for _, p := range params {
		header, _ := d.resolve(t, obj(t, p), "")
		key, _ := header["name"].(string)
		if header["in"] != "header" || header["required"] != (key == "If-Match") {
			t.Fatalf("unexpected header policy for %s", key)
		}
		headers[key] = true
	}
	if !headers["X-TP-CSRF"] || !headers["X-Change-Set"] ||
		headers["Idempotency-Key"] != (method == "post") || headers["If-Match"] != versionedFile {
		t.Errorf("incorrect attachment write headers %v", headers)
	}
	want := "BookArchived"
	if versionedFile {
		want = "AttachmentConflict"
	}
	if obj(t, responses["409"])["$ref"] != "#/components/responses/"+want {
		t.Errorf("expected %s", want)
	}
}

func TestB4AttachmentMultipartEncoding(t *testing.T) {
	d := load(t)
	for _, tc := range []struct{ route, model string }{{"/attachments", "UploadAttachmentInput"}, {"/photos", "AddPhotoInput"}} {
		t.Run(tc.model, func(t *testing.T) {
			body := obj(t, operation(t, d, tc.route, "post")["requestBody"])
			content := obj(t, body["content"])
			if body["required"] != true || body["x-max-body-bytes"] != float64(b4Maximum+(64<<10)) || len(content) != 1 {
				t.Fatal("expected a required multipart body capped at 20 MiB + 64 KiB")
			}
			media := obj(t, content["multipart/form-data"])
			if obj(t, media["schema"])["$ref"] != schemas+tc.model {
				t.Fatalf("want %s multipart schema", tc.model)
			}
			enc := obj(t, media["encoding"])
			want := map[string]string{"taken_at": "text/plain", "target": "application/json"}
			types := []string{"image/jpeg", "image/png", "image/gif", "image/webp", "application/octet-stream"}
			if tc.route == "/attachments" {
				types = append(types, "application/pdf")
			} else {
				want["photo"] = "application/json"
			}
			if len(enc) != len(want)+1 {
				t.Fatalf("unexpected part count %d", len(enc))
			}
			for key, kind := range want {
				if got := obj(t, enc[key])["contentType"]; got != kind {
					t.Errorf("%s content type = %v, want %s", key, got, kind)
				}
			}
			fileTypes, _ := obj(t, enc["file"])["contentType"].(string)
			got := strings.Split(fileTypes, ",")
			for j, raw := range got {
				got[j] = strings.TrimSpace(raw)
			}
			slices.Sort(got)
			slices.Sort(types)
			if !slices.Equal(got, types) {
				t.Errorf("file types = %v, want %v", got, types)
			}
		})
	}
}

func TestB4AttachmentFormFields(t *testing.T) {
	d := load(t)
	for _, tc := range []struct{ route, model string }{{"/attachments", "UploadAttachmentInput"}, {"/photos", "AddPhotoInput"}} {
		input := object{"file": "x"}
		if tc.route == "/photos" {
			input["target"] = object{"type": "day", "id": "2026-12-30"}
			input["photo"] = obj(t, b4Example(t, d, "/photos", "post", "201", "default")["photo"])
		}
		path := schemas + tc.model
		d.check(t, path, input)
		parts := obj(t, obj(t, obj(t, obj(t, d.root["components"])["schemas"])[tc.model])["properties"])
		if obj(t, parts["file"])["$ref"] != schemas+"AttachmentBinary" {
			t.Error("expected a binary file part")
		}
		for key := range input {
			missing := maps.Clone(input)
			delete(missing, key)
			d.reject(t, path, missing, "", "required")
		}
		for _, key := range []string{"role", "filename", "visibility", "mime", "size", "urls", "_object", "uploaded_by_member_id"} {
			invalid := maps.Clone(input)
			invalid[key] = b4ID
			d.reject(t, path, invalid, "", "additionalProperties")
		}
		input["taken_at"] = "2026-12-30T12:34:56.789Z"
		d.check(t, path, input)
		for _, test := range []struct {
			field, keyword string
			value          any
		}{
			{"file", "minLength", ""}, {"file", "type", []any{"a", "b"}}, {"target", "type", nil},
			{"taken_at", "pattern", "2026-12-30T12:34:56+09:00"}, {"taken_at", "type", nil},
		} {
			invalid := maps.Clone(input)
			invalid[test.field] = test.value
			d.reject(t, path, invalid, "/"+test.field, test.keyword)
		}
	}
	d.reject(t, schemas+"UploadAttachmentInput", object{"file": "x", "photo": object{}}, "", "additionalProperties")
	d.reject(t, schemas+"UploadAttachmentInput", object{"file": "x", "target": object{"type": "book", "id": b4ID}}, "/target/type", "enum")
}

func TestB4AttachmentPhotoPartSchemas(t *testing.T) {
	d := load(t)
	const path = schemas + "AddPhotoInput"
	photo := maps.Clone(obj(t, b4Example(t, d, "/photos", "post", "201", "default")["photo"]))
	input := object{"file": "x", "photo": photo, "target": object{"type": "book", "id": b4ID}}
	d.check(t, path, input)
	input["target"] = object{"type": "expense", "id": b4ID}
	d.reject(t, path, input, "/target/type", "enum")
	input["target"] = object{"type": "day", "id": "2026-12-30"}
	d.check(t, path, input)
	input["target"] = object{"type": "candidate", "id": b4ID}
	d.check(t, path, input)
	delete(photo, "source_name")
	d.reject(t, path, input, "/photo", "required")
	input["photo"] = nil
	d.reject(t, path, input, "/photo", "type")
}

func TestB4AttachmentSourceRequirements(t *testing.T) {
	d := load(t)
	const path = schemas + "PhotoSource"
	photo := maps.Clone(obj(t, b4Example(t, d, "/photos", "post", "201", "default")["photo"]))
	d.check(t, path, photo)
	for _, key := range []string{"source_name", "source_url", "origin"} {
		missing := maps.Clone(photo)
		delete(missing, key)
		d.reject(t, path, missing, "", "required")
		missing[key] = nil
		d.reject(t, path, missing, "/"+key, "type")
	}
	{
		const key = "source_name"
		test := maps.Clone(photo)
		test[key] = strings.Repeat("雾", 200)
		d.check(t, path, test)
		test[key] = strings.Repeat("雾", 201)
		d.reject(t, path, test, "/"+key, "maxLength")
		test[key] = "   "
		d.reject(t, path, test, "/"+key, "pattern")
		test[key] = ""
		d.reject(t, path, test, "/"+key, "minLength")
	}
	for _, origin := range []string{"external", "own", "ai_generated"} {
		photo["origin"] = origin
		d.check(t, path, photo)
	}
	photo["origin"] = "other"
	d.reject(t, path, photo, "/origin", "enum")
	photo["origin"] = "own"
	const base = "https://example.org/"
	photo["source_url"] = base + strings.Repeat("a", 2048-len(base))
	d.check(t, path, photo)
	photo["source_url"] = base + strings.Repeat("a", 2049-len(base))
	d.reject(t, path, photo, "/source_url", "maxLength")
	for _, address := range []string{"http://example.org/", "https:///file", "https://@example.org/", "https://example.org/a b"} {
		photo["source_url"] = address
		d.reject(t, path, photo, "/source_url", "pattern")
	}
	photo["source_url"] = "//example.org/"
	d.reject(t, path, photo, "/source_url", "format")
	photo["source_url"] = base
	photo["extra"] = true
	d.reject(t, path, photo, "", "additionalProperties")
}

func TestB4AttachmentTargetTypes(t *testing.T) {
	d := load(t)
	for _, tc := range []struct {
		model          string
		valid, invalid []string
	}{
		{"AttachmentTarget", []string{"expense", "booking", "item"}, []string{"book", "day", "photo"}},
		{"PhotoTarget", []string{"item", "book"}, []string{"expense", "booking", "photo"}},
	} {
		path := schemas + tc.model
		target := object{"type": "item", "id": b4ID}
		for _, kind := range tc.valid {
			target["type"] = kind
			d.check(t, path, target)
			if tc.model == "AttachmentTarget" {
				d.check(t, schemas+"FileAttachmentInput", object{"target": target})
				d.check(t, schemas+"UploadAttachmentInput", object{"file": "x", "target": target})
			}
		}
		for _, kind := range tc.invalid {
			target["type"] = kind
			d.reject(t, path, target, "/type", "enum")
		}
		target["type"] = "item"
		target["id"] = "2026-12-30"
		d.reject(t, path, target, "/id", "format")
		target["id"] = b4ID
		for key := range target {
			missing := maps.Clone(target)
			delete(missing, key)
			d.reject(t, path, missing, "", "required")
		}
		target["book_id"] = b4ID
		d.reject(t, path, target, "", "additionalProperties")
	}
	day := object{"type": "day", "id": "2028-02-29"}
	d.check(t, schemas+"PhotoTarget", day)
	day["id"] = "2027-02-29"
	d.reject(t, schemas+"PhotoTarget", day, "/id", "format")
	day["id"] = b4ID
	d.reject(t, schemas+"PhotoTarget", day, "/id", "format")
}

func TestB4AttachmentFiling(t *testing.T) {
	d := load(t)
	body := obj(t, operation(t, d, b4FileRoute+"/file", "post")["requestBody"])
	if body["required"] != true || len(obj(t, body["content"])) != 1 ||
		obj(t, mediaType(t, body)["schema"])["$ref"] != schemas+"FileAttachmentInput" {
		t.Fatal("filing must accept a single JSON request schema")
	}
	const file = schemas + "FileAttachmentInput"
	d.check(t, file, object{"target": object{"type": "item", "id": b4ID}})
	d.reject(t, file, object{}, "", "required")
	d.reject(t, file, object{"target": nil}, "/target", "type")
	d.reject(t, file, object{"target": object{"type": "book", "id": b4ID}}, "/target/type", "enum")
	d.reject(t, file, object{"target": object{"type": "item", "id": b4ID}, "version": 1}, "", "additionalProperties")
}

func TestB4AttachmentMetadataAndSize(t *testing.T) {
	d := load(t)
	const path = schemas + "Attachment"
	inbox := b4Example(t, d, b4FileRoute, "get", "200", "inbox")
	model := obj(t, obj(t, obj(t, d.root["components"])["schemas"])["Attachment"])
	fields := "id book_id version created_at updated_at updated_by_member_id role mime size filename taken_at uploaded_by_member_id visibility target photo urls"
	checkFields(t, d, model, strings.Fields(fields))
	d.check(t, path, inbox)
	for _, key := range strings.Fields(fields) {
		if obj(t, obj(t, model["properties"])[key])["readOnly"] != true {
			t.Errorf("expected read-only %s", key)
		}
		missing := maps.Clone(inbox)
		delete(missing, key)
		d.reject(t, path, missing, "", "required")
	}
	for _, key := range []string{"_object", "_digest", "private_to", "storage_key", "object_url"} {
		bad := maps.Clone(inbox)
		bad[key] = b4ID
		d.reject(t, path, bad, "", "additionalProperties")
	}
	for _, tc := range []struct {
		field, keyword string
		good, bad      any
	}{
		{"size", "minimum", 1, 0}, {"size", "maximum", b4Maximum, b4Maximum + 1}, {"size", "type", 2, 1.5},
		{"filename", "maxLength", strings.Repeat("树", 200), strings.Repeat("树", 201)},
		{"filename", "pattern", "树", " "}, {"filename", "minLength", "树", ""},
		{"mime", "enum", "image/jpeg", "image/gif"}, {"mime", "enum", "image/png", "image/webp"},
		{"mime", "enum", "application/pdf", "application/octet-stream"},
		{"visibility", "enum", "private", "public"}, {"role", "enum", "inbox", "other"},
		{"uploaded_by_member_id", "pattern", b4ID, "0195f000-0000-4000-8000-000000000a05"},
		{"taken_at", "pattern", nil, "2026-12-30T12:34:56+09:00"},
	} {
		test := maps.Clone(inbox)
		test[tc.field] = tc.good
		d.check(t, path, test)
		test[tc.field] = tc.bad
		d.reject(t, path, test, "/"+tc.field, tc.keyword)
	}
}

func TestB4AttachmentRoleVisibilityAndTarget(t *testing.T) {
	d := load(t)
	const path = schemas + "Attachment"
	samples := map[string]object{}
	for key, want := range map[string]string{"default": "receipt", "inbox": "inbox", "voucher": "voucher", "photo": "photo"} {
		sample := b4Example(t, d, b4FileRoute, "get", "200", key)
		d.check(t, path, sample)
		if sample["role"] != want {
			t.Fatalf("expected %s, got %v", want, sample["role"])
		}
		samples[want] = maps.Clone(sample)
	}
	for _, tc := range []struct {
		role, key, field, keyword string
		invalid                   any
	}{
		{"inbox", "visibility", "/visibility", "const", "book"},
		{"inbox", "target", "/target", "type", samples["receipt"]["target"]},
		{"voucher", "target", "/target/type", "enum", samples["receipt"]["target"]},
		{"voucher", "visibility", "/visibility", "const", "private"},
		{"receipt", "target", "/target/type", "const", samples["voucher"]["target"]},
		{"photo", "target", "/target/type", "enum", samples["voucher"]["target"]},
		{"photo", "visibility", "/visibility", "const", "private"},
		{"photo", "mime", "/mime", "enum", "application/pdf"},
		{"photo", "photo", "/photo", "type", nil},
	} {
		invalid := maps.Clone(samples[tc.role])
		invalid[tc.key] = tc.invalid
		d.reject(t, path, invalid, tc.field, tc.keyword)
	}
	for _, role := range []string{"receipt", "voucher", "inbox"} {
		invalid := maps.Clone(samples[role])
		invalid["photo"] = samples["photo"]["photo"]
		d.reject(t, path, invalid, "/photo", "type")
	}
	for _, role := range []string{"receipt", "voucher", "photo"} {
		invalid := maps.Clone(samples[role])
		invalid["target"] = nil
		d.reject(t, path, invalid, "/target", "type")
	}
	samples["receipt"]["visibility"] = "private"
	d.check(t, path, samples["receipt"])
}

func TestB4AttachmentRelativeURLs(t *testing.T) {
	d := load(t)
	row := b4Example(t, d, b4FileRoute, "get", "200", "default")
	urls := maps.Clone(obj(t, row["urls"]))
	const path = schemas + "AttachmentUrls"
	d.check(t, path, urls)
	for _, key := range []string{"content", "thumb"} {
		prefix := fmt.Sprintf("/api/v1/books/%s/attachments/%s/", row["book_id"], row["id"])
		if urls[key] != prefix+key {
			t.Errorf("wrong %s URL %v", key, urls[key])
		}
		wrong := maps.Clone(urls)
		delete(wrong, key)
		d.reject(t, path, wrong, "", "required")
		for _, v := range []string{
			"https://example.org" + prefix + key, "//example.org" + prefix + key,
			prefix + "../" + key, prefix + key + "?extra=1", prefix + "other",
			fmt.Sprintf("/api/v1/books/%s/attachments/file/%s", row["book_id"], key),
		} {
			wrong[key] = v
			d.reject(t, path, wrong, "/"+key, "pattern")
		}
	}
	urls["storage"] = true
	d.reject(t, path, urls, "", "additionalProperties")
}

func TestB4AttachmentBinaryMedia(t *testing.T) {
	d := load(t)
	model := obj(t, obj(t, obj(t, d.root["components"])["schemas"])["AttachmentBinary"])
	if model["format"] != "binary" || model["type"] != "string" || model["maxLength"] != float64(b4Maximum) {
		t.Fatalf("expected raw binary up to 20 MiB, got %v", model)
	}
	d.reject(t, schemas+"AttachmentBinary", "", "", "minLength")
	for _, tc := range []struct {
		route string
		types []string
	}{
		{"/content", []string{"image/jpeg", "image/png", "application/pdf"}},
		{"/thumb", []string{"image/jpeg"}},
	} {
		t.Run(tc.route, func(t *testing.T) {
			route := b4FileRoute + tc.route
			resp := obj(t, obj(t, operation(t, d, route, "get")["responses"])["200"])
			media := obj(t, resp["content"])
			if len(media) != len(tc.types) {
				t.Fatalf("unexpected content types %v", slices.Sorted(maps.Keys(media)))
			}
			for _, typ := range tc.types {
				examples := obj(t, obj(t, media[typ])["examples"])
				encoded, ok := d.exampleValue(t, examples["default"]).(string)
				data, err := base64.StdEncoding.DecodeString(encoded)
				if !ok || err != nil || http.DetectContentType(data) != typ {
					t.Errorf("binary sample is not a valid %s example", typ)
				}
			}
			b4CheckBinaryHeaders(t, d, obj(t, resp["headers"]), tc.route == "/thumb")
		})
	}
}

func b4CheckBinaryHeaders(t *testing.T, d document, headers object, thumb bool) {
	t.Helper()
	for key, value := range map[string]string{"X-Content-Type-Options": "nosniff", "Cache-Control": "private, no-store", "Content-Disposition": ""} {
		header, ref := d.resolve(t, obj(t, headers[key]), "")
		if header["required"] != true {
			t.Fatalf("binary response must require %s", key)
		}
		if key == "Content-Disposition" {
			continue
		}
		d.check(t, ref+"/schema", value)
		d.reject(t, ref+"/schema", "public", "", "const")
	}
	header, ref := d.resolve(t, obj(t, headers["Content-Disposition"]), "")
	const thumbnail = `inline; filename="thumb.jpg"`
	if thumb {
		d.check(t, ref+"/schema", thumbnail)
		d.reject(t, ref+"/schema", `inline; filename="image.jpg"`, "", "const")
		return
	}
	allowed := []string{`inline; filename="image.jpg"`, `inline; filename="image.png"`, `attachment; filename="document.pdf"`}
	for _, value := range allowed {
		d.check(t, ref+"/schema", value)
	}
	values, _ := obj(t, header["schema"])["enum"].([]any)
	if len(values) != len(allowed) {
		t.Fatalf("only fixed safe download names are allowed, got %v", values)
	}
	for _, unsafe := range []string{thumbnail, `inline; filename="document.pdf"`, `attachment; filename="example.pdf"`, "inline"} {
		d.reject(t, ref+"/schema", unsafe, "", "enum")
	}
}

func TestB4AttachmentInboxPaginationAndAttention(t *testing.T) {
	d := load(t)
	op := operation(t, d, "/inbox", "get")
	params, _ := op["parameters"].([]any)
	if len(params) != 2 {
		t.Fatal("inbox needs cursor and limit")
	}
	names := map[string]bool{}
	for _, raw := range params {
		p, ref := d.resolve(t, obj(t, raw), "")
		if p["in"] != "query" || p["required"] != false {
			t.Fatalf("expected optional query field, got %v", p)
		}
		key, _ := p["name"].(string)
		names[key] = true
		switch key {
		case "limit":
			if obj(t, p["schema"])["default"] != 20.0 {
				t.Error("inbox limit must default to 20")
			}
			d.check(t, ref+"/schema", 1)
			d.check(t, ref+"/schema", 100)
			d.reject(t, ref+"/schema", 0, "", "minimum")
			d.reject(t, ref+"/schema", 101, "", "maximum")
		case "cursor":
			d.check(t, ref+"/schema", "next-1")
			d.reject(t, ref+"/schema", "two words", "", "pattern")
		}
	}
	if !names["cursor"] || !names["limit"] {
		t.Fatalf("unexpected parameters %v", names)
	}
	page := object{"items": []any{b4Example(t, d, b4FileRoute, "get", "200", "inbox")}, "next_cursor": nil}
	d.check(t, schemas+"InboxList", page)
	page["items"] = []any{b4Example(t, d, b4FileRoute, "get", "200", "default")}
	d.reject(t, schemas+"InboxList", page, "/items/0/role", "const")
	target := object{"book_id": historyBook, "id": b4ID, "type": "attachment"}
	alert := object{"kind": "inbox_pending", "target": target, "subject": nil, "date": nil, "actor_member_id": nil}
	d.reject(t, schemas+"Attention", alert, "", "required")
	alert["count"] = 0
	d.reject(t, schemas+"Attention", alert, "/count", "minimum")
	alert["count"] = 2
	d.check(t, schemas+"Attention", alert)
	target["type"] = "expense"
	d.reject(t, schemas+"Attention", alert, "/target/type", "const")
	alert["kind"] = "expense_changed"
	d.reject(t, schemas+"Attention", alert, "/count", "not")
	delete(alert, "count")
	d.check(t, schemas+"Attention", alert)
	target["type"] = "attachment"
	d.reject(t, schemas+"Attention", alert, "/target/type", "not")
}

func TestB4AttachmentChangeHistoryAndRestore(t *testing.T) {
	d := load(t)
	row := b4Example(t, d, b4FileRoute, "get", "200", "default")
	field := object{"name": "target", "before": nil, "after": row["target"]}
	entry := object{"entity": "attachment", "entity_id": b4ID, "title": nil, "kind": "modify", "count": 1,
		"fields": []any{field}, "version": 2, "actor": nil, "change_set_id": nil}
	const compare = schemas + "CompareEntry"
	d.check(t, compare, entry)
	field["name"] = "filename"
	d.reject(t, compare, entry, "/fields/0/name", "enum")
	field["name"] = "role"
	field["before"], field["after"] = "inbox", "receipt"
	d.check(t, compare, entry)
	const restore = schemas + "RestoreDifferenceInput"
	input := object{"entity": "attachment", "entity_id": b4ID, "from": historySnapshot}
	d.check(t, restore, input)
	input["field"] = "role"
	d.check(t, restore, input)
	for _, fieldName := range []string{"target", "visibility", "filename", "photo", "urls"} {
		input["field"] = fieldName
		d.reject(t, restore, input, "/field", "const")
	}
	for _, internal := range []string{"_object", "_digest"} {
		input["field"] = internal
		d.reject(t, restore, input, "/field", "pattern")
		field["name"] = internal
		d.reject(t, schemas+"FieldChange", field, "/name", "pattern")
		value := object{"target": row["target"]}
		d.check(t, schemas+"ChangeValue", value)
		value[internal] = b4ID
		d.reject(t, schemas+"ChangeValue", value, "", "propertyNames")
	}
	recovered := b4Example(t, d, "/trash/{trash_id}/restore", "post", "200", "attachment")
	d.check(t, schemas+"Attachment", recovered)
	version, _ := row["version"].(float64)
	restoredVersion, _ := recovered["version"].(float64)
	if recovered["id"] != row["id"] || version < 1 || restoredVersion <= version {
		t.Error("restoration must preserve the attachment ID and advance its version")
	}
}

func TestB4AttachmentResponseRoles(t *testing.T) {
	d := load(t)
	for _, tc := range []struct{ route, status, valid, invalid, keyword string }{
		{"/photos", "201", "photo", "inbox", "const"},
		{"/attachments", "201", "inbox", "photo", "enum"},
		{b4FileRoute + "/file", "200", "default", "inbox", "enum"},
	} {
		ref := "#/paths/" + pointer(routeBook+tc.route) + "/post/responses/" + tc.status + "/content/application~1json/schema"
		d.check(t, ref, b4Example(t, d, b4FileRoute, "get", "200", tc.valid))
		d.reject(t, ref, b4Example(t, d, b4FileRoute, "get", "200", tc.invalid), "/role", tc.keyword)
	}
	before := b4Example(t, d, "/attachments", "post", "201", "default")
	after := b4Example(t, d, b4FileRoute+"/file", "post", "200", "default")
	if before["id"] != after["id"] || before["version"] != 1.0 || after["version"] != 2.0 ||
		before["target"] != nil || after["target"] == nil {
		t.Fatal("filing should update the existing inbox item")
	}
	body := operation(t, d, b4FileRoute+"/file", "post")["requestBody"]
	if !reflect.DeepEqual(d.example(t, body, "default")["target"], after["target"]) {
		t.Error("filed attachment target differs from request")
	}
}

func TestB4AttachmentConflictsAndRules(t *testing.T) {
	d := load(t)
	for _, method := range []string{"post", "delete"} {
		path := b4FileRoute
		if method == "post" {
			path += "/file"
		}
		conflict := b4Example(t, d, path, method, "409", "versionConflict")
		const model = schemas + "AttachmentConflictError"
		d.check(t, model, conflict)
		details := obj(t, obj(t, conflict["error"])["details"])
		row := obj(t, details["current"])
		d.check(t, schemas+"Attachment", row)
		details["current"] = b4Example(t, d, "/expenses/{expense_id}", "get", "200", "default")
		d.reject(t, model, conflict, "/error/details/current", "required")
		details["current"] = maps.Clone(row)
		delete(obj(t, details["current"]), "version")
		d.reject(t, model, conflict, "/error/details/current", "required")
		details["current"] = maps.Clone(row)
		obj(t, details["current"])["_digest"] = b4ID
		d.reject(t, model, conflict, "/error/details/current", "additionalProperties")
		details["current"] = row
	}
	for route, want := range map[string][]string{
		"/attachments": {"attachment_limit"}, b4FileRoute + "/file": {"attachment_limit", "attachment_already_filed"},
		"/photos": {"photo_limit", "photo_origin_restricted"},
	} {
		responses := obj(t, operation(t, d, route, "post")["responses"])
		violation, _ := d.resolve(t, obj(t, responses["422"]), "")
		found := map[string]bool{}
		for _, sample := range d.samples(t, mediaType(t, violation)) {
			d.check(t, schemas+"RuleViolationError", sample)
			problem := obj(t, obj(t, sample)["error"])
			name, _ := obj(t, problem["details"])["rule"].(string)
			found[name] = true
		}
		for _, rule := range want {
			if !found[rule] {
				t.Errorf("%s lacks a 422 example for %s", route, rule)
			}
		}
	}
}

func TestB4AttachmentComputedLists(t *testing.T) {
	d := load(t)
	summary := obj(t, dayDetail(t, d)["day"])
	day := maps.Clone(summary)
	delete(day, "stay_title")
	delete(day, "item_count")
	item := b4Example(t, d, "/items/{item_id}", "get", "200", "default")
	for _, tc := range []struct {
		model, key string
		sample     object
		limit      int
	}{
		{"Book", "photo_ids", obj(t, b4Example(t, d, "", "get", "200", "default")["book"]), 6},
		{"BookListEntry", "photo_ids", listedBook(t, d), 6},
		{"Day", "photo_ids", day, 6}, {"DaySummary", "photo_ids", summary, 6},
		{"Item", "photo_ids", item, 6}, {"Item", "attachment_ids", item, 100},
		{"Booking", "attachment_ids", b4Example(t, d, "/bookings", "post", "201", "default"), 100},
		{"Expense", "attachment_ids", b4Example(t, d, "/expenses/{expense_id}", "get", "200", "default"), 100},
	} {
		t.Run(tc.model+"/"+tc.key, func(t *testing.T) {
			path := schemas + tc.model
			row := maps.Clone(tc.sample)
			d.check(t, path, row)
			ids := make([]any, tc.limit+1)
			for n := range ids {
				ids[n] = fmt.Sprintf("0195f000-0000-7000-8000-%012x", n)
			}
			row[tc.key] = ids[:tc.limit]
			d.check(t, path, row)
			row[tc.key] = ids
			d.reject(t, path, row, "/"+tc.key, "maxItems")
			row[tc.key] = []any{b4ID, b4ID}
			d.reject(t, path, row, "/"+tc.key, "uniqueItems")
			row[tc.key] = []any{"invalid"}
			d.reject(t, path, row, "/"+tc.key+"/0", "format")
			row[tc.key] = []any{}
			if tc.key == "photo_ids" || tc.model == "Booking" {
				d.reject(t, path, row, "/"+tc.key, "minItems")
				delete(row, tc.key)
				d.check(t, path, row)
			} else {
				d.check(t, path, row)
			}
		})
	}
}

func TestB4AttachmentListsCannotBePatched(t *testing.T) {
	d := load(t)
	for _, tc := range []struct{ model, key, editable string }{
		{"BookPatch", "photo_ids", "title"}, {"DayPatch", "photo_ids", "title"},
		{"ItemPatch", "photo_ids", "title"}, {"ItemPatch", "attachment_ids", "title"},
		{"BookingPatch", "attachment_ids", "title"}, {"ExpensePatch", "attachment_ids", "description"},
	} {
		input := object{tc.editable: "示例之旅"}
		d.check(t, schemas+tc.model, input)
		input[tc.key] = []any{b4ID}
		d.reject(t, schemas+tc.model, input, "", "additionalProperties")
	}
}

func TestPhotoSourceContractDefaultsOnlyOwnAndPublishesOnlyOwn(t *testing.T) {
	d := load(t)
	own := object{"origin": "own"}
	input := object{"file": "x", "target": object{"type": "book", "id": b4ID}, "photo": own}
	d.check(t, schemas+"AddPhotoInput", input)
	own["source_name"], own["source_url"] = nil, nil
	d.check(t, schemas+"AddPhotoInput", input)
	own["source_name"] = " "
	d.reject(t, schemas+"AddPhotoInput", input, "/photo/source_name", "pattern")
	own["source_name"] = "阿树"
	d.check(t, schemas+"PhotoSource", own)
	public := maps.Clone(own)
	public["url"] = "/api/v1/public/books/" + strings.Repeat("A", 43) + "/photos/" + b4ID
	d.check(t, schemas+"PublicPhoto", public)
	for _, row := range []struct {
		schema string
		value  object
	}{{"PhotoSourceInput", own}, {"PhotoSource", own}, {"PublicPhoto", public}} {
		for _, key := range []string{"author", "license"} {
			old := maps.Clone(row.value)
			old[key] = "团团"
			d.reject(t, schemas+row.schema, old, "", "additionalProperties")
		}
		if row.schema == "PhotoSourceInput" {
			continue
		}
		for _, key := range []string{"source_name", "source_url", "origin"} {
			incomplete := maps.Clone(row.value)
			delete(incomplete, key)
			d.reject(t, schemas+row.schema, incomplete, "", "required")
		}
	}
	for _, kind := range []string{"ai_generated", "external"} {
		external := object{"origin": kind, "source_name": "星原", "source_url": "https://example.org/photo.png"}
		d.check(t, schemas+"PhotoSourceInput", external)
		d.check(t, schemas+"PhotoSource", external)
		for _, key := range []string{"source_name", "source_url"} {
			incomplete := maps.Clone(external)
			delete(incomplete, key)
			d.reject(t, schemas+"PhotoSourceInput", incomplete, "", "required")
			incomplete[key] = nil
			d.reject(t, schemas+"PhotoSourceInput", incomplete, "/"+key, "type")
			d.reject(t, schemas+"PhotoSource", incomplete, "/"+key, "type")
		}
		external["url"] = public["url"]
		d.reject(t, schemas+"PublicPhoto", external, "/origin", "const")
	}
}

func TestB6AttentionBookFilterUsesTheBookIDSchema(t *testing.T) {
	d := load(t)
	route := obj(t, obj(t, d.root["paths"])["/api/v1/me/attention"])
	op := obj(t, route["get"])
	query, _ := op["parameters"].([]any)
	for _, raw := range query {
		param, ref := d.resolve(t, obj(t, raw), "")
		if param["name"] != "book_id" {
			continue
		}
		if param["in"] != "query" || param["required"] != false || obj(t, param["schema"])["$ref"] != schemas+"Id" {
			t.Fatal("book_id must be an optional query parameter using Id")
		}
		d.check(t, ref+"/schema", historyBook)
		d.reject(t, ref+"/schema", "invalid", "", "format")
		return
	}
	t.Fatal("missing book_id filter")
}
