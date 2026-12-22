package contract_test

import (
	"archive/zip"
	"bytes"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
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
			if op["x-milestone"] != 8.0 || !reflect.DeepEqual(op["security"], []any{auth, object{"AppSession": []any{}}}) {
				t.Fatalf("%s %s must be a session-only B8 operation", method, path)
			}
			responses := obj(t, op["responses"])
			if obj(t, responses["404"])["$ref"] != "#/components/responses/NotFound" || responses["202"] != nil {
				t.Errorf("%s %s lacks member isolation or exposes held writes", method, path)
			}
		}
	}
	if count != 20 {
		t.Fatalf("got %d album operations, want 20", count)
	}
}

func TestAlbumContractBoundsAndPrivacy(t *testing.T) {
	d := load(t)
	register := operation(t, d, "/album/photos", "post")
	input := d.example(t, register["requestBody"], "default")
	for _, filename := range []string{"Café.png", "雾川📷.HEIC", "星原.raf"} {
		in := maps.Clone(input)
		in["filename"] = filename
		if err := d.validator(t, schemas+"AlbumRegister").Validate(in); err != nil {
			t.Errorf("rejected legal filename %q", filename)
		}
	}
	for _, filename := range []string{"", ".", "..", "a/b", "a\\b", "x\ry", "A\u202ex.png", "星\u200b原.jpg", "星\U000E0001原.tiff", strings.Repeat("树", 256)} {
		in := maps.Clone(input)
		in["filename"] = filename
		if d.validator(t, schemas+"AlbumRegister").Validate(in) == nil {
			t.Errorf("accepted unsafe filename %q", filename)
		}
	}
	in := maps.Clone(input)
	in["width"], in["height"] = 16384, 820
	d.check(t, schemas+"AlbumRegister", in)
	in["width"] = 16385
	d.reject(t, schemas+"AlbumRegister", in, "/width", "maximum")
	in["width"], in["height"] = 820, 16385
	d.reject(t, schemas+"AlbumRegister", in, "/height", "maximum")
	in = maps.Clone(input)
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

func TestAlbumRevisedContract(t *testing.T) {
	d := load(t)
	create := obj(t, operation(t, d, "/album/photos", "post")["responses"])
	uploaded := d.example(t, create["201"], "default")
	if uploaded["needs_client_preview"] != false {
		t.Fatal("JPEG should not need a client preview")
	}
	delete(uploaded, "needs_client_preview")
	d.reject(t, schemas+"AlbumPhoto", uploaded, "", "required")
	large := obj(t, obj(t, d.example(t, create["413"], "default")["error"])["details"])
	if large["size"] == nil || large["used_bytes"] != nil {
		t.Fatal("single file limit must report the attempted size")
	}
	for _, op := range []object{create, obj(t, operation(t, d, "/album/photos/{id}/content", "put")["responses"])} {
		response, _ := d.resolve(t, obj(t, op["422"]), "")
		found := false
		for _, sample := range d.samples(t, mediaType(t, response)) {
			if obj(t, obj(t, sample)["error"])["code"] == "video_not_supported" {
				found = true
			}
		}
		if !found {
			t.Error("missing explicit video response")
		}
	}
	if obj(t, operation(t, d, "/album/photos/{id}", "delete")["responses"])["204"] == nil {
		t.Fatal("missing cancellation response")
	}
	ticket := d.example(t, obj(t, operation(t, d, "/album/downloads", "post")["responses"])["201"], "default")
	d.check(t, schemas+"AlbumTicket", ticket)
	delete(ticket, "expires_at")
	d.reject(t, schemas+"AlbumTicket", ticket, "", "required")
	for _, part := range []string{"thumb", "preview"} {
		rs := obj(t, operation(t, d, "/album/photos/{id}/"+part, "get")["responses"])
		for _, status := range []string{"200", "304"} {
			h := obj(t, obj(t, rs[status])["headers"])
			vary, _ := d.resolve(t, obj(t, h["Vary"]), "")
			if vary["required"] != true || vary["example"] != "Cookie, Authorization" {
				t.Errorf("%s %s must vary by credentials", part, status)
			}
			if obj(t, h["ETag"])["required"] != true || obj(t, obj(t, h["Cache-Control"])["schema"])["const"] != "private, max-age=31536000, immutable" {
				t.Errorf("%s %s must be privately cacheable", part, status)
			}
		}
	}
}

func checkAlbumBinary(t *testing.T, w *httptest.ResponseRecorder, media string) {
	t.Helper()
	switch media {
	case "application/zip":
		r, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
		if err != nil {
			t.Fatal("invalid album archive")
		}
		for _, entry := range r.File {
			if entry.Method != zip.Store {
				t.Fatal("compressed album file")
			}
		}
	case "image/jpeg":
		if http.DetectContentType(w.Body.Bytes()) != media || w.Body.Len() > album.PreviewLimit {
			t.Fatal("invalid preview")
		}
	case "application/octet-stream":
		if w.Body.Len() == 0 || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment; ") {
			t.Fatal("original must download as an attachment")
		}
	default:
		t.Fatal("unexpected binary media")
	}
}
