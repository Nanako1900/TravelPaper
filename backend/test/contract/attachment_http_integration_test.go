//go:build integration

package contract_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"strconv"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type b4Form struct {
	filename, media, taken string
	file                   []byte
	target, photo          object
}

func b4Target(kind, id string) object { return object{"type": kind, "id": id} }

func b4PNG(t *testing.T) b4Form {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	return b4Form{filename: "雾川.png", media: "image/png", file: buf.Bytes()}
}

func b4Photo(t *testing.T, kind, id string) b4Form {
	t.Helper()
	f := b4PNG(t)
	f.target = b4Target(kind, id)
	f.photo = object{
		"source_name": "示例之旅", "source_url": "https://example.org/example.png",
		"origin": "external",
	}
	return f
}

func (f b4Form) request(t *testing.T, s *site, who browser, op, book string, headers ...string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part := func(key, typ string, data []byte) {
		t.Helper()
		params := map[string]string{"name": key}
		if key == "file" {
			params["filename"] = f.filename
		}
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", mime.FormatMediaType("form-data", params))
		if typ != "" {
			h.Set("Content-Type", typ)
		}
		p, err := w.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = p.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	part("file", f.media, f.file)
	if f.target != nil {
		part("target", "application/json", []byte(ledgerInput(t, f.target)))
	}
	if f.photo != nil {
		part("photo", "application/json", []byte(ledgerInput(t, f.photo)))
	}
	if f.taken != "" {
		part("taken_at", "text/plain", []byte(f.taken))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r := s.request(t, who, op, book, "", headers...)
	r.Header.Set("Content-Type", w.FormDataContentType())
	r.Body, r.ContentLength = io.NopCloser(&body), int64(body.Len())
	return r
}

func (f b4Form) send(t *testing.T, s *site, who browser, op, book string, status int, headers ...string) reply {
	t.Helper()
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, f.request(t, s, who, op, book, headers...))
	return s.check(t, op, w, status)
}

func b4Download(t *testing.T, s *site, who browser, path, op, media, disposition string) []byte {
	t.Helper()
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, s.request(t, who, op, path, ""))
	r := s.check(t, op, w, 200)
	for header, want := range map[string]string{
		"Content-Type": media, "Content-Disposition": disposition, "Content-Length": strconv.Itoa(w.Body.Len()),
		"X-Content-Type-Options": "nosniff", "Cache-Control": "private, no-store",
		"Cross-Origin-Resource-Policy": "same-origin", "Content-Security-Policy": "default-src 'none'; sandbox",
	} {
		if len(r.header.Values(header)) != 1 || r.header.Get(header) != want {
			t.Fatalf("%s returned incorrect %s", op, header)
		}
	}
	return w.Body.Bytes()
}

func b4Thumb(t *testing.T, s *site, who browser, path string) []byte {
	t.Helper()
	return b4Download(t, s, who, path, "getAttachmentThumbnail", "image/jpeg", `inline; filename="thumb.jpg"`)
}

func b4Objects(t *testing.T, s *site, want int) []os.DirEntry {
	t.Helper()
	files, err := os.ReadDir(s.dir)
	if err != nil || len(files) != want {
		t.Fatalf("expected %d stored objects, got %d, error %v", want, len(files), err)
	}
	for _, file := range files {
		if !file.Type().IsRegular() || !core.ValidID(file.Name()) {
			t.Fatal("expected only regular files with UUID keys in the object directory")
		}
	}
	return files
}

// A camera JPEG with EXIF orientation 6 and a GPS IFD at TIFF offset 38.
// Latitude and longitude are both synthetic zeroes (six 0/1 rationals).
func b4CameraJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 640, 320))
	draw.Draw(img, image.Rect(320, 0, 640, 320), image.White, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	const rational = "\x00\x00\x00\x00\x01\x00\x00\x00"
	const gps = "\x04\x00" +
		"\x01\x00\x02\x00\x02\x00\x00\x00N\x00\x00\x00" +
		"\x02\x00\x05\x00\x03\x00\x00\x00\x5c\x00\x00\x00" +
		"\x03\x00\x02\x00\x02\x00\x00\x00E\x00\x00\x00" +
		"\x04\x00\x05\x00\x03\x00\x00\x00\x74\x00\x00\x00" +
		"\x00\x00\x00\x00" + rational + rational + rational + rational + rational + rational
	const exif = "Exif\x00\x00II*\x00\x08\x00\x00\x00\x02\x00" +
		"\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00" +
		"\x25\x88\x04\x00\x01\x00\x00\x00\x26\x00\x00\x00" +
		"\x00\x00\x00\x00" + gps
	data := binary.BigEndian.AppendUint16([]byte{0xff, 0xd8, 0xff, 0xe1}, uint16(len(exif)+2))
	data = append(data, exif...)
	return append(data, buf.Bytes()[2:]...)
}

func TestB4HTTPCameraJPEGOrientationAndGPSRemoval(t *testing.T) {
	s, a, book, me := newItinerary(t)
	f := b4Form{filename: "雾川.jpg", media: "image/jpeg", taken: "2026-12-03T05:45:00Z", file: b4CameraJPEG(t)}
	result := f.send(t, s, a, "uploadAttachment", book, 201, "Idempotency-Key", "camera")
	wantReplay(t, result, f.send(t, s, a, "uploadAttachment", book, 201, "Idempotency-Key", "camera"))
	id := textField(t, result.body, "id")
	path := book + "/" + id
	base := "/api/v1/books/" + book + "/attachments/" + id
	content := b4Download(t, s, a, path, "getAttachmentContent", "image/jpeg", `inline; filename="image.jpg"`)
	wantFields(t, result.body, object{
		"book_id": book, "version": 1, "role": "inbox", "visibility": "private", "target": nil, "photo": nil,
		"mime": f.media, "size": len(content), "filename": f.filename, "taken_at": f.taken,
		"uploaded_by_member_id": me, "updated_by_member_id": me,
		"urls": object{"content": base + "/content", "thumb": base + "/thumb"},
	})
	wantFields(t, s.call(t, a, "getAttachment", path, "", 200).body, result.body)
	for _, tc := range []struct {
		body []byte
		w, h int
	}{
		{content, 320, 640}, {b4Thumb(t, s, a, path), 192, 384},
	} {
		if bytes.Contains(tc.body, []byte("Exif\x00\x00")) || bytes.Contains(tc.body, []byte("\xff\xe1")) {
			t.Fatal("EXIF or APP1 retained by downloadable image")
		}
		img, err := jpeg.Decode(bytes.NewReader(tc.body))
		if err != nil || img.Bounds() != image.Rect(0, 0, tc.w, tc.h) {
			t.Fatalf("expected a rotated %dx%d JPEG, error %v", tc.w, tc.h, err)
		}
		top, _, _, _ := img.At(tc.w/2, tc.h/4).RGBA()
		bottom, _, _, _ := img.At(tc.w/2, 3*tc.h/4).RGBA()
		if top > 0x1000 || bottom < 0xf000 {
			t.Fatal("EXIF rotation was lost or reversed")
		}
	}
	key := b4Objects(t, s, 1)[0].Name()
	if key == id {
		t.Fatal("public attachment ID is a private storage key")
	}
	wantProblem(t, s.call(t, a, "getAttachmentContent", book+"/"+key, "", 404), "not_found", nil)
}

// A solid red PDF page, optionally followed by a blue one. Generate the table from byte
// positions so every test exercises an actual well-formed document.
func b4PDF(twoPages bool) []byte {
	const paint = "1 0 0 rg 0 0 160 20 re f\n"
	const blue = "0 0 1 rg 0 0 160 20 re f\n"
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n")
	var offsets []int
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 160 20] /Resources << >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(paint), paint),
	}
	if twoPages {
		objects[1] = "<< /Type /Pages /Count 2 /Kids [3 0 R 5 0 R] >>"
		objects = append(objects,
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 160 20] /Resources << >> /Contents 6 0 R >>",
			fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(blue), blue))
	}
	for i, body := range objects {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	start := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return buf.Bytes()
}

func TestB4HTTPBookingPDFAndThumbnail(t *testing.T) {
	s, a, book, me := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	booking := s.call(t, a, "createBooking", book, itineraryBooking, 201)
	target := b4Target("booking", textField(t, booking.body, "id"))
	f := b4Form{filename: "星原.pdf", media: "application/pdf", file: b4PDF(false), target: target}
	added := f.send(t, s, a, "uploadAttachment", book, 201)
	id := textField(t, added.body, "id")
	path := book + "/" + id
	wantFields(t, added.body, object{
		"role": "voucher", "visibility": "book", "target": target, "taken_at": nil,
		"uploaded_by_member_id": me, "mime": f.media, "size": len(f.file), "filename": f.filename,
	})
	wantFields(t, s.call(t, b, "getAttachment", path, "", 200).body, added.body)
	content := b4Download(t, s, b, path, "getAttachmentContent", f.media, `attachment; filename="document.pdf"`)
	if !bytes.Equal(content, f.file) {
		t.Fatal("downloaded PDF differs from uploaded bytes")
	}
	img, err := jpeg.Decode(bytes.NewReader(b4Thumb(t, s, b, path)))
	if err != nil || img.Bounds() != image.Rect(0, 0, 384, 48) {
		t.Fatalf("expected a 384x48 PDF preview, error %v", err)
	}
	r, g, blue, _ := img.At(192, 24).RGBA()
	if r < 0xf000 || g > 0x1000 || blue > 0x1000 {
		t.Fatal("thumbnail does not contain the first page")
	}
	row := rowsOf(t, s.call(t, b, "listBookings", book, "", 200).body, "items", 1)[0]
	wantFields(t, row, object{"id": target["id"], "attachment_ids": []any{id}})
	s.call(t, b, "deleteAttachment", path, "", 204, "If-Match", `"1"`)
	if _, ok := rowsOf(t, s.call(t, a, "listBookings", book, "", 200).body, "items", 1)[0]["attachment_ids"]; ok {
		t.Fatal("empty booking attachment list should be omitted")
	}
}

func TestB4HTTPInvalidMediaAndMetadata(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	good := b4PNG(t)
	var wide bytes.Buffer
	if err := png.Encode(&wide, image.NewGray(image.Rect(0, 0, 16385, 1))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		label, field string
		change       func(*b4Form)
	}{
		{"html", "file", func(f *b4Form) { f.file = []byte("<html>示例之旅</html>") }},
		{"svg", "file", func(f *b4Form) { f.file = []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>0</script></svg>`) }},
		{"truncated", "file", func(f *b4Form) { f.file = f.file[:len(f.file)-12] }},
		{"unsupported", "file", func(f *b4Form) { f.file = []byte("示例之旅") }},
		{"declared", "mime", func(f *b4Form) { f.media = "image/jpeg" }},
		{"width", "file", func(f *b4Form) { f.file = wide.Bytes() }},
		{"relative", "filename", func(f *b4Form) { f.filename = "../雾川.png" }},
		{"absolute", "filename", func(f *b4Form) { f.filename = "/雾川.png" }},
		{"backslash", "filename", func(f *b4Form) { f.filename = `..\雾川.png` }},
		{"timestamp", "taken_at", func(f *b4Form) { f.taken = "2026-12-01T09:00:00+09:00" }},
		{"target", "target", func(f *b4Form) { f.target = b4Target("book", book) }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			f := good
			tc.change(&f)
			wantInvalid(t, f.send(t, s, a, "uploadAttachment", book, 400), tc.field)
		})
	}
	b4Objects(t, s, 0)
	rowsOf(t, s.call(t, a, "listInbox", book, "", 200).body, "items", 0)
	rowsOf(t, s.call(t, a, "listChanges", book, "", 200).body, "items", 1)
	good.media = "application/octet-stream"
	saved := good.send(t, s, a, "uploadAttachment", book, 201)
	wantFields(t, saved.body, object{"mime": "image/png"})
}

// Insert a private ancillary chunk before IEND, keeping the file valid
// on both sides of the byte limit without allocating a huge image.
func (f b4Form) padded(t *testing.T, n int) b4Form {
	t.Helper()
	img := f
	start := len(f.file) - 12
	length := n - len(f.file) - 12
	if length < 0 || length > b4Maximum {
		t.Fatal("invalid PNG padding length")
		return b4Form{}
	}
	img.file = make([]byte, n)
	copy(img.file, f.file[:start])
	binary.BigEndian.PutUint32(img.file[start:], uint32(length))
	copy(img.file[start+4:], "tpPa")
	binary.BigEndian.PutUint32(img.file[n-16:], crc32.ChecksumIEEE(img.file[start+4:n-16]))
	copy(img.file[n-12:], f.file[start:])
	return img
}

func TestB4HTTPUploadByteLimits(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	f := b4PNG(t)
	tooLarge := object{"error": object{
		"code": "payload_too_large", "message": "request body too large", "details": object{"fields": []any{"body"}},
	}}
	wantFields(t, f.padded(t, b4Maximum+1).send(t, s, a, "uploadAttachment", book, 413).body, tooLarge)
	// A legal file followed by a chunked epilogue exceeds only the body limit.
	r := f.request(t, s, a, "uploadAttachment", book)
	tail := make([]byte, b4Maximum+(64<<10)+1-r.ContentLength)
	r.Body = io.NopCloser(io.MultiReader(r.Body, bytes.NewReader(tail)))
	r.ContentLength = -1
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	wantFields(t, s.check(t, "uploadAttachment", w, 413).body, tooLarge)
	b4Objects(t, s, 0)
	accepted := f.padded(t, b4Maximum).send(t, s, a, "uploadAttachment", book, 201)
	wantFields(t, accepted.body, object{"mime": "image/png", "size": len(f.file)})
	wantFields(t, rowsOf(t, s.call(t, a, "listInbox", book, "", 200).body, "items", 1)[0], accepted.body)
}

func TestB4HTTPPhotoRequiresImageTargetAndCompleteSource(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	missing := b4Photo(t, "book", book)
	missing.photo = nil
	wantInvalid(t, missing.send(t, s, a, "addPhoto", book, 400), "photo")
	for _, key := range []string{"source_name", "source_url", "origin"} {
		t.Run(key, func(t *testing.T) {
			f := b4Photo(t, "book", book)
			delete(f.photo, key)
			wantInvalid(t, f.send(t, s, a, "addPhoto", book, 400), "photo")
		})
	}
	for key, value := range map[string]string{
		"source_name": " ", "source_url": "http://example.org/example.png", "origin": "unknown",
		"author": "阿树", "license": "CC0",
	} {
		f := b4Photo(t, "book", book)
		f.photo[key] = value
		wantInvalid(t, f.send(t, s, a, "addPhoto", book, 400), "photo")
	}
	missing = b4Photo(t, "book", book)
	missing.target = nil
	wantInvalid(t, missing.send(t, s, a, "addPhoto", book, 400), "target")
	pdf := b4Photo(t, "book", book)
	pdf.file, pdf.media, pdf.filename = b4PDF(false), "application/pdf", "星原.pdf"
	wantInvalid(t, pdf.send(t, s, a, "addPhoto", book, 400), "file")
	b4Objects(t, s, 0)
	valid := b4Photo(t, "book", book)
	photo := valid.send(t, s, a, "addPhoto", book, 201, "Idempotency-Key", "cover")
	wantReplay(t, photo, valid.send(t, s, a, "addPhoto", book, 201, "Idempotency-Key", "cover"))
	wantFields(t, photo.body, object{"photo": valid.photo, "target": valid.target, "role": "photo", "visibility": "book"})
	valid.photo["source_name"] = "团团"
	wantRule(t, valid.send(t, s, a, "addPhoto", book, 422, "Idempotency-Key", "cover"), "idempotency_key_reused")
	b4Objects(t, s, 1)
}

func TestB4HTTPPhotoOriginChecksAllImagesOnItemTypeChange(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	for _, detail := range []string{
		`{"type":"sight"}`,
		`{"type":"stay","stay":{"check_in_date":"2026-12-01","check_out_date":"2026-12-02","guests":2}}`,
	} {
		created := s.call(t, a, "createItem", book, itineraryItem, 201)
		id := textField(t, created.body, "id")
		path := book + "/" + id
		f := b4Photo(t, "item", id)
		first := f.send(t, s, a, "addPhoto", book, 201)
		f.photo["origin"] = "ai_generated"
		second := f.send(t, s, a, "addPhoto", book, 201)
		wantRule(t, s.call(t, a, "patchItem", path, detail, 422, "If-Match", `"1"`), "photo_origin_restricted")
		wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{
			"type": "other", "version": 1, "cover_photo_id": first.body["id"], "photo_ids": []any{first.body["id"], second.body["id"]},
		})
		s.call(t, a, "deleteAttachment", book+"/"+textField(t, second.body, "id"), "", 204, "If-Match", `"1"`)
		s.call(t, a, "patchItem", path, detail, 200, "If-Match", `"1"`)
		wantRule(t, f.send(t, s, a, "addPhoto", book, 422), "photo_origin_restricted")
		f.photo["origin"] = "own"
		f.send(t, s, a, "addPhoto", book, 201)
	}
}

func TestB4HTTPPhotoLimitIsIndependentOfVouchersAndRecheckedOnRestore(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	id := textField(t, s.call(t, a, "createItem", book, itineraryItem, 201).body, "id")
	f := b4Photo(t, "item", id)
	voucher := b4PNG(t)
	voucher.target = f.target
	ticket := voucher.send(t, s, a, "uploadAttachment", book, 201)
	first := f.send(t, s, a, "addPhoto", book, 201)
	ids := make([]any, 6)
	ids[0] = first.body["id"]
	for i := 1; i < len(ids); i++ {
		ids[i] = f.send(t, s, a, "addPhoto", book, 201).body["id"]
	}
	wantRule(t, f.send(t, s, b, "addPhoto", book, 422), "photo_limit")
	wantFields(t, s.call(t, b, "getItem", book+"/"+id, "", 200).body, object{
		"photo_ids": ids, "cover_photo_id": ids[0], "attachment_ids": []any{ticket.body["id"]},
	})
	notPhoto := ledgerInput(t, object{"cover_photo_id": ticket.body["id"]})
	wantProblem(t, s.call(t, b, "patchItem", book+"/"+id, notPhoto, 404, "If-Match", `"1"`), "not_found", nil)
	s.call(t, b, "deleteAttachment", book+"/"+textField(t, first.body, "id"), "", 204, "If-Match", `"1"`)
	trash := rowsOf(t, s.call(t, a, "listTrash", book, "", 200).body, "items", 1)[0]
	replacement := f.send(t, s, b, "addPhoto", book, 201)
	wantRule(t, s.call(t, a, "restoreTrashEntry", book+"/"+textField(t, trash, "id"), "", 422), "photo_limit")
	want := object{"photo_ids": append(ids[1:], replacement.body["id"]), "cover_photo_id": ids[1], "attachment_ids": []any{ticket.body["id"]}}
	wantTimeline(t, s, a, book+"/2026-12-01", want)
	b4Inbox(t, s, a, book)
	b4Inbox(t, s, b, book)
}

type b4PhotoParent struct {
	kind, id, path, op, field, match string
}

func (p b4PhotoParent) check(t *testing.T, s *site, viewer browser, book string, want object) {
	t.Helper()
	switch p.kind {
	case "book":
		wantFields(t, obj(t, s.call(t, viewer, "getBook", book, "", 200).body["book"]), want)
		wantFields(t, rowsOf(t, s.call(t, viewer, "listBooks", "", "", 200).body, "items", 1)[0], want)
	case "day":
		wantFields(t, obj(t, s.call(t, viewer, "getDay", p.path, "", 200).body["day"]), want)
		wantFields(t, rowsOf(t, s.call(t, viewer, "getBook", book, "", 200).body, "days", 5)[0], want)
		wantFields(t, rowsOf(t, s.call(t, viewer, "listDays", book, "", 200).body, "items", 5)[0], want)
	case "item":
		wantFields(t, s.call(t, viewer, "getItem", p.path, "", 200).body, want)
		wantTimeline(t, s, viewer, book+"/2026-12-01", want)
	default:
		t.Fatal("unrecognized photo target")
	}
}

func TestB4HTTPPhotoListsPrimarySelectionAndFallback(t *testing.T) {
	s, a, book, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, book)
	item := textField(t, s.call(t, a, "createItem", book, itineraryItem, 201).body, "id")
	wrong := b4Photo(t, "day", "2026-12-05").send(t, s, a, "addPhoto", book, 201)
	wantRule(t, s.call(t, a, "patchBook", book, `{"end_date":"2026-12-04"}`, 422, "If-Match", `"1"`), "date_outside_book")
	for _, p := range []b4PhotoParent{
		{"book", book, book, "patchBook", "cover_photo_id", `"1"`},
		{"day", "2026-12-01", book + "/2026-12-01", "patchDay", "photo_id", `"0"`},
		{"item", item, book + "/" + item, "patchItem", "cover_photo_id", `"1"`},
	} {
		t.Run(p.kind, func(t *testing.T) {
			form := b4Photo(t, p.kind, p.id)
			first := form.send(t, s, a, "addPhoto", book, 201)
			second := form.send(t, s, a, "addPhoto", book, 201)
			firstID, secondID := textField(t, first.body, "id"), textField(t, second.body, "id")
			wantFields(t, first.body, object{"role": "photo", "target": form.target, "photo": form.photo, "uploaded_by_member_id": me})
			path := book + "/" + secondID
			wantFields(t, s.call(t, b, "getAttachment", path, "", 200).body, second.body)
			want := object{"photo_ids": []any{firstID, secondID}, p.field: firstID}
			p.check(t, s, b, book, want)
			foreign := ledgerInput(t, object{p.field: wrong.body["id"]})
			wantProblem(t, s.call(t, b, p.op, p.path, foreign, 404, "If-Match", p.match), "not_found", nil)
			set := ledgerInput(t, object{p.field: secondID})
			selected := s.call(t, b, p.op, p.path, set, 200, "If-Match", p.match)
			want[p.field], want["updated_by_member_id"] = secondID, peer
			wantFields(t, selected.body, want)
			p.check(t, s, a, book, want)
			deleted := s.call(t, b, "deleteAttachment", path, "", 204, "If-Match", `"1"`)
			wantProblem(t, s.call(t, a, "getAttachment", path, "", 404), "not_found", nil)
			p.check(t, s, a, book, object{"photo_ids": []any{firstID}, p.field: firstID})
			undo := s.call(t, a, "revertChangeSet", book+"/"+deleted.header.Get("X-Change-Set"), "", 200)
			for _, op := range rowsOf(t, undo.body, "results", 2) {
				wantFields(t, op, object{"outcome": "reverted", "reason": nil})
			}
			want["updated_by_member_id"] = me
			p.check(t, s, b, book, want)
		})
	}
}

func TestB4HTTPVoucherLimitAppliesToDirectUploadFilingAndRestore(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	booking := textField(t, s.call(t, a, "createBooking", book, itineraryBooking, 201).body, "id")
	f := b4PNG(t)
	f.target = b4Target("booking", booking)
	first := f.send(t, s, a, "uploadAttachment", book, 201)
	ids := []any{first.body["id"]}
	for len(ids) < 100 {
		ids = append(ids, f.send(t, s, a, "uploadAttachment", book, 201).body["id"])
	}
	wantRule(t, f.send(t, s, b, "uploadAttachment", book, 422), "attachment_limit")
	pending := b4PNG(t).send(t, s, b, "uploadAttachment", book, 201)
	path := book + "/" + textField(t, pending.body, "id")
	in := b4FileInput(t, f.target)
	wantRule(t, s.call(t, b, "fileAttachment", path, in, 422, "If-Match", `"1"`), "attachment_limit")
	b4Inbox(t, s, b, book, pending.body)
	vouchers := func(want []any) {
		t.Helper()
		row := rowsOf(t, s.call(t, b, "listBookings", book, "", 200).body, "items", 1)[0]
		wantFields(t, row, object{"id": booking, "attachment_ids": want})
	}
	vouchers(ids)
	s.call(t, b, "deleteAttachment", book+"/"+textField(t, first.body, "id"), "", 204, "If-Match", `"1"`)
	saved := s.call(t, b, "fileAttachment", path, in, 200, "If-Match", `"1"`)
	wantFields(t, saved.body, object{"target": f.target, "role": "voucher", "version": 2, "visibility": "book"})
	removed := rowsOf(t, s.call(t, a, "listTrash", book, "", 200).body, "items", 1)[0]
	wantRule(t, s.call(t, a, "restoreTrashEntry", book+"/"+textField(t, removed, "id"), "", 422), "attachment_limit")
	vouchers(append(ids[1:], pending.body["id"]))
	b4Inbox(t, s, b, book)
	b4Objects(t, s, 1)
}
func TestB7HTTPPhotoDefaultsNullNameFromUploaderOnly(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, a, book)
	f := b4Photo(t, "book", book)
	f.photo = object{"origin": "own", "source_name": nil}
	added := f.send(t, s, peer, "addPhoto", book, 201)
	want := object{"source_name": "小禾", "source_url": nil, "origin": "own"}
	wantFields(t, added.body, object{"photo": want})
	wantFields(t, s.call(t, a, "getAttachment", book+"/"+textField(t, added.body, "id"), "", 200).body, object{"photo": want})
	for _, origin := range []string{"ai_generated", "external"} {
		f.photo = object{"origin": origin, "source_name": nil, "source_url": "https://example.org/slot.png"}
		wantInvalid(t, f.send(t, s, peer, "addPhoto", book, 400), "photo")
	}
}
