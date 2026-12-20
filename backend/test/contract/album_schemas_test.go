package contract_test

import (
	"maps"
	"reflect"
	"strings"
	"testing"
)

func TestAlbumSessionBoundary(t *testing.T) {
	d := load(t)
	count := 0
	for path, item := range obj(t, d.root["paths"]) {
		if !strings.HasPrefix(path, routeBook+"/album") {
			continue
		}
		for method, raw := range obj(t, item) {
			if method == "parameters" {
				continue
			}
			count++
			op := obj(t, raw)
			auth := object{"Session": []any{}}
			if method != "get" {
				auth["Csrf"] = []any{}
			}
			if op["x-milestone"] != 8.0 || !reflect.DeepEqual(op["security"], []any{auth}) {
				t.Fatalf("%s %s must be a session-only B8 operation", method, path)
			}
			responses := obj(t, op["responses"])
			if obj(t, responses["404"])["$ref"] != "#/components/responses/NotFound" || responses["202"] != nil {
				t.Errorf("%s %s lacks member isolation or exposes held writes", method, path)
			}
		}
	}
	if count != 18 {
		t.Fatalf("got %d album operations, want 18", count)
	}
}

func TestAlbumContractBoundsAndPrivacy(t *testing.T) {
	d := load(t)
	register := operation(t, d, "/album/photos", "post")
	input := d.example(t, register["requestBody"], "default")
	for _, filename := range []string{"", ".", "..", "a/b", "a\\b", "x\ry", strings.Repeat("树", 256)} {
		in := maps.Clone(input)
		in["filename"] = filename
		if d.validator(t, schemas+"AlbumRegister").Validate(in) == nil {
			t.Errorf("accepted unsafe filename %q", filename)
		}
	}
	in := maps.Clone(input)
	in["size"] = 0
	d.reject(t, schemas+"AlbumRegister", in, "/size", "minimum")
	in = maps.Clone(input)
	in["sha256"] = strings.Repeat("A", 64)
	d.reject(t, schemas+"AlbumRegister", in, "/sha256", "pattern")
	photo := d.example(t, obj(t, register["responses"])["200"], "default")
	for _, field := range []string{"gps", "latitude", "longitude", "exif", "uploaded_by_user_id", "url", "object_key"} {
		bad := maps.Clone(photo)
		bad[field] = "unexpected"
		d.reject(t, schemas+"AlbumPhoto", bad, "/"+field, "unevaluatedProperties")
	}
	d.reject(t, schemas+"AlbumDestination", object{}, "", "minProperties")
	d.reject(t, schemas+"AlbumSelection", object{"ids": []any{photo["id"], photo["id"]}}, "/ids", "uniqueItems")
	entry := object{"id": photo["id"], "version": 1}
	move := object{"photos": []any{entry}, "destination": object{"date": nil}}
	d.check(t, schemas+"AlbumMove", move)
	d.reject(t, schemas+"AlbumMove", object{"photos": []any{object{"id": photo["id"]}}, "destination": move["destination"]}, "/photos/0", "required")
	for _, target := range []string{"Day", "Item"} {
		responses := obj(t, obj(t, d.root["components"])["responses"])
		d.check(t, schemas+"AlbumCoverTargetConflictError", d.example(t, responses[target+"Conflict"], "versionConflict"))
	}
}

func TestAlbumDownloadContract(t *testing.T) {
	d := load(t)
	original := operation(t, d, "/album/photos/{id}/original", "get")
	rs := obj(t, original["responses"])
	for _, status := range []string{"200", "206"} {
		resp := obj(t, rs[status])
		headers := obj(t, resp["headers"])
		for _, name := range []string{"Accept-Ranges", "Content-Disposition", "Content-Security-Policy", "X-Content-Type-Options", "Cache-Control", "Cross-Origin-Resource-Policy"} {
			h, _ := d.resolve(t, obj(t, headers[name]), "")
			if h["required"] != true {
				t.Errorf("missing mandatory %s header on %s", name, status)
			}
		}
		if (headers["Content-Range"] != nil) != (status == "206") {
			t.Error("Content-Range must accompany partial responses only")
		}
		if content := obj(t, resp["content"]); len(content) != 1 || content["application/octet-stream"] == nil {
			t.Error("original must always be opaque binary")
		}
	}
}
