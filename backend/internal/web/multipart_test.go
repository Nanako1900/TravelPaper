package web

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type partSpec struct {
	field, name, media, data string
	extra                    map[string]string
}

func formRequest(t *testing.T, parts ...partSpec) *http.Request {
	t.Helper()
	var out bytes.Buffer
	form := multipart.NewWriter(&out)
	for _, p := range parts {
		header := textproto.MIMEHeader{}
		disp := `form-data; name="` + p.field + `"`
		if p.name != "" {
			disp += "; filename=" + strconv.Quote(p.name)
		}
		header.Set("Content-Disposition", disp)
		if p.media != "" {
			header.Set("Content-Type", p.media)
		}
		for k, v := range p.extra {
			header.Add(k, v)
		}
		part, err := form.CreatePart(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(part, p.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/", &out)
	r.Header.Set("Content-Type", form.FormDataContentType())
	return r
}

func photoFile() partSpec {
	return partSpec{field: "file", name: "雾川.jpg", media: "image/jpeg", data: "\x00\xff\r\n"}
}

func TestMultipartPreservesPartValuesAndRequiresTypedMetadata(t *testing.T) {
	file := photoFile()
	target := partSpec{field: "target", name: "blob", media: "application/json; charset=utf-8", data: `{"type":"day","id":"2026-12-01"}`}
	photo := partSpec{field: "photo", media: "application/json", data: `{"source_name":"团团"}`}
	taken := partSpec{field: "taken_at", media: "text/plain", data: "2026-12-01T09:00:00Z"}
	in, err := multipartUpload(formRequest(t, photo, taken, file, target), true)
	if err != nil || in.Filename != file.name || in.Declared != file.media || string(in.Data) != file.data || in.Photo["source_name"] != "团团" || in.Target["type"] != "day" || in.Target["id"] != "2026-12-01" || in.TakenAt != taken.data || in.Remote != "" {
		t.Fatalf("wrong parts: %+v, %v", in, err)
	}
	for _, name := range []string{"../雾川.jpg", "/雾川.png", `a\b.jpg`} {
		raw := file
		raw.name = name
		raw.media = ""
		got, e := multipartUpload(formRequest(t, raw), false)
		if e != nil || got.Filename != name || got.Declared != "" {
			t.Fatal("unsafe name hidden by path normalization")
		}
	}
	for _, part := range []partSpec{target, photo, taken} {
		bad := part
		bad.media = "application/xml"
		_, err = multipartUpload(formRequest(t, file, bad), true)
		invalidField(t, err, bad.field)
		if part.field != "taken_at" {
			for _, data := range []string{`null`, `[]`, `{"id":1,"id":2}`, `{"_object":"."}`} {
				bad = part
				bad.data = data
				_, err = multipartUpload(formRequest(t, file, bad), true)
				invalidField(t, err, bad.field)
			}
		}
		_, err = multipartUpload(formRequest(t, file, part, part), true)
		invalidField(t, err, "body")
	}
	_, err = multipartUpload(formRequest(t, file, photo), false)
	invalidField(t, err, "body")
}

func TestMultipartRejectsMissingDuplicateEncodedOrTruncatedParts(t *testing.T) {
	file := photoFile()
	for _, tc := range []struct {
		parts []partSpec
		field string
	}{
		{nil, "file"}, {[]partSpec{file, file}, "body"}, {[]partSpec{file, {field: "extra"}}, "body"},
		{[]partSpec{{field: "file", data: "x"}}, "filename"}, {[]partSpec{{field: "file", name: "x"}}, "file"},
		{[]partSpec{file, {field: "taken_at"}}, "taken_at"},
	} {
		_, err := multipartUpload(formRequest(t, tc.parts...), true)
		invalidField(t, err, tc.field)
	}
	for k, v := range map[string]string{"Content-Transfer-Encoding": "quoted-printable", "Content-Disposition": `form-data; name="file"`, "Content-Type": "application/pdf"} {
		bad := file
		bad.data = "abc=20def"
		bad.extra = map[string]string{k: v}
		_, err := multipartUpload(formRequest(t, bad), false)
		invalidField(t, err, "body")
	}
	empty := file
	empty.media = ""
	empty.extra = map[string]string{"Content-Type": ""}
	_, err := multipartUpload(formRequest(t, empty), false)
	invalidField(t, err, "mime")
	for _, h := range []string{"application/json", "multipart/form-data", "multipart/form-data; boundary=" + strings.Repeat("a", 71), "duplicate"} {
		r := formRequest(t, file)
		if h == "duplicate" {
			r.Header.Add("Content-Type", r.Header.Get("Content-Type"))
		} else {
			r.Header.Set("Content-Type", h)
		}
		_, err = multipartUpload(r, false)
		invalidField(t, err, "Content-Type")
	}
	r := formRequest(t, file)
	r.Body = io.NopCloser(io.LimitReader(r.Body, r.ContentLength-6))
	_, err = multipartUpload(r, false)
	invalidField(t, err, "body")
}

func TestMultipartSizeLimitsApplyToFileFieldsAndChunkedEpilogue(t *testing.T) {
	file := photoFile()
	for _, n := range []int{object.MaxFileBytes, object.MaxFileBytes + 1} {
		file.data = strings.Repeat("x", n)
		got, err := multipartUpload(formRequest(t, file), false)
		if n == object.MaxFileBytes {
			if err != nil || len(got.Data) != n {
				t.Fatal("exact limit rejected", err)
			}
		} else if !errors.Is(err, core.ErrTooLarge) {
			t.Fatal("file over limit accepted", err)
		}
	}
	file = photoFile()
	p := partSpec{field: "target", media: "application/json", data: strings.Repeat(" ", 64<<10) + "{}"}
	if _, err := multipartUpload(formRequest(t, file, p), false); !errors.Is(err, core.ErrTooLarge) {
		t.Fatal("metadata limit", err)
	}
	for _, offset := range []int64{-2, 0, 64000} {
		r := formRequest(t, file)
		r.Body = http.MaxBytesReader(httptest.NewRecorder(), io.NopCloser(io.MultiReader(r.Body, strings.NewReader(strings.Repeat("x", 65536)))), r.ContentLength+offset)
		r.ContentLength = -1
		if _, err := multipartUpload(r, false); !errors.Is(err, core.ErrTooLarge) {
			t.Fatalf("chunked tail at offset %d: %v", offset, err)
		}
	}
}

func TestDownloadUsesSafeFixedNamesAndNoBodyOnHEAD(t *testing.T) {
	for _, tc := range []struct {
		mime, name string
		thumb      bool
	}{
		{"image/jpeg", `inline; filename="image.jpg"`, false}, {"image/png", `inline; filename="image.png"`, false}, {"application/pdf", `attachment; filename="document.pdf"`, false}, {"application/pdf", `inline; filename="thumb.jpg"`, true},
	} {
		for _, method := range []string{"GET", "HEAD"} {
			req := httptest.NewRequestWithContext(t.Context(), method, "/", nil)
			w := httptest.NewRecorder()
			serveFile(w, req, object.File{MIME: tc.mime, Content: []byte("data"), Thumb: []byte("preview")}, tc.thumb)
			typ, data := tc.mime, "data"
			if tc.thumb {
				typ, data = "image/jpeg", "preview"
			}
			h := w.Header()
			if w.Code != 200 || h.Get("Content-Disposition") != tc.name || h.Get("Content-Type") != typ || h.Get("Content-Length") != strconv.Itoa(len(data)) || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "private, no-store" || h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" || h.Get("Cross-Origin-Resource-Policy") != "same-origin" {
				t.Fatal(h)
			}
			if method == "HEAD" {
				data = ""
			}
			if w.Body.String() != data {
				t.Fatalf("wrong %s response", method)
			}
		}
	}
	w := httptest.NewRecorder()
	serveFile(w, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil), object.File{MIME: "text/html", Content: []byte("private")}, false)
	if w.Code != 500 || strings.Contains(w.Body.String(), "private") {
		t.Fatal("unexpected file type returned")
	}
}
