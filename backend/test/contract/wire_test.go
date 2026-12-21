package contract_test

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// Verify the response against the operation and status actually used,
// including required request and change-set headers and bodyless successes.
func (d document) actual(t *testing.T, method, path string, w *httptest.ResponseRecorder, want int) object {
	t.Helper()
	if w.Code != want {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, w.Code, want, w.Body)
	}
	route := obj(t, obj(t, d.root["paths"])[path])
	verb := strings.ToLower(method)
	op := obj(t, route[verb])
	status := strconv.Itoa(w.Code)
	raw := obj(t, obj(t, op["responses"])[status])
	resp, ref := d.resolve(t, raw, "#/paths/"+pointer(path)+"/"+verb+"/responses/"+status)
	headers := obj(t, resp["headers"])
	for name, definition := range headers {
		h, hRef := d.resolve(t, obj(t, definition), ref+"/headers/"+pointer(name))
		values := w.Header().Values(name)
		if h["required"] == true && len(values) == 0 {
			t.Fatalf("%s %s missing %s", method, path, name)
		}
		for _, v := range values {
			d.check(t, hRef+"/schema", v)
		}
	}
	if headers["X-Change-Set"] == nil && w.Header().Get("X-Change-Set") != "" {
		t.Fatalf("%s %s undocumented change header", method, path)
	}
	if want == http.StatusNoContent || resp["content"] == nil {
		if w.Body.Len() != 0 {
			t.Fatalf("%s %s unexpected body", method, path)
		}
		return nil
	}
	media, params, err := mime.ParseMediaType(w.Header().Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	if obj(t, resp["content"])[media] == nil {
		t.Fatalf("%s %s undocumented media type %q", method, path, media)
	}
	if strings.HasPrefix(path, routeBook+"/album/") && media != "application/json" {
		checkAlbumBinary(t, w, media)
		d.check(t, ref+"/content/"+pointer(media)+"/schema", w.Body.String())
		return nil
	}
	if media == "application/zip" {
		d.checkArchive(t, w.Body.Bytes())
		d.check(t, ref+"/content/"+pointer(media)+"/schema", w.Body.String())
		return nil
	}
	if media == "text/markdown" && (!utf8.Valid(w.Body.Bytes()) || params["charset"] != "utf-8") {
		t.Fatal("expected UTF-8 Markdown")
	}
	if media == "text/csv" || media == "text/markdown" {
		d.check(t, ref+"/content/"+pointer(media)+"/schema", w.Body.String())
		return nil
	}
	if media == "image/jpeg" || media == "image/png" || media == "application/pdf" {
		schema, _ := d.resolve(t, obj(t, obj(t, obj(t, resp["content"])[media])["schema"]), "")
		maximum, _ := schema["maxLength"].(float64)
		if schema["format"] != "binary" || http.DetectContentType(w.Body.Bytes()) != media || w.Body.Len() > int(maximum) {
			t.Fatalf("%s %s invalid %s file (%d bytes)", method, path, media, w.Body.Len())
		}
		d.check(t, ref+"/content/"+pointer(media)+"/schema", w.Body.String())
		return nil
	}
	var data object
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	d.check(t, ref+"/content/"+pointer(media)+"/schema", data)
	return data
}
