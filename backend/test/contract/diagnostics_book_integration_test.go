//go:build integration

package contract_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestB5PageJournalAndShareStorageFailuresLeaveNoEdits(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	day := book + "/" + b5Day
	before := s.call(t, a, "listChanges", book, "", 200).body
	for _, q := range []struct {
		table, op, ids, input string
		headers               []string
	}{
		{"tp_pages", "createPage", book, `{"title":"星原","body_md":"雾川"}`, nil},
		{"tp_journals", "writeJournal", day, `{"body_md":"星原"}`, nil},
		{"tp_shares", "setShare", book, `{"enabled":true}`, []string{"If-Match", `"0"`}},
	} {
		_, err := s.pool.Exec(t.Context(), "ALTER TABLE "+q.table+" ADD CONSTRAINT test_book_failure CHECK (false)")
		testdb.Require(t, err)
		s.logs.Reset()
		r := s.call(t, a, q.op, q.ids, q.input, 500, q.headers...)
		_, route := s.route(t, q.op)
		restDiagnostic(t, s, a, book, r, object{"route": route, "modules": []any{"changes", "storage"}, "steps": []any{"write book", "insert entity"}, "sqlstate": "23514", "db_message": "check violation"})
		wantFields(t, s.call(t, a, "listChanges", book, "", 200).body, before)
	}
	rowsOf(t, s.call(t, a, "listPages", book, "", 200).body, "items", 0)
	rowsOf(t, s.call(t, a, "listJournals", day, "", 200).body, "entries", 0)
	wantFields(t, s.call(t, a, "getShare", book, "", 200).body, object{"enabled": false, "version": 0, "url": nil, "token": nil})
}

func TestB5ShareLookupFailureKeepsAnonymousHeadersAndHidesToken(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	share := s.call(t, a, "setShare", book, `{"enabled":true}`, 200, "If-Match", `"0"`)
	token := textField(t, share.body, "token")
	s.call(t, browser{}, "getPublicBook", token, "", 200)
	_, err := s.pool.Exec(t.Context(), "ALTER TABLE tp_shares RENAME TO test_missing_shares")
	testdb.Require(t, err)
	s.logs.Reset()
	r := s.call(t, browser{}, "getPublicBook", token, "", 500)
	if r.header.Get("X-Robots-Tag") != "noindex" || r.header.Get("Cache-Control") != "no-store" || r.header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("missing anonymous error policy")
	}
	wantFields(t, obj(t, r.body["error"]), object{"code": "internal", "message": "internal error", "details": object{}})
	checkBookFailure(t, s, r.header.Get("X-Request-ID"), object{"modules": []any{"sharing", "changes", "storage"}, "steps": []any{"read public book", "find share", "resolve share"}, "sqlstate": "42P01", "db_message": "undefined table", "route": "/api/v1/public/books/{token}", "operation": "handle request"}, book, token, a.token, a.csrf, "tp_shares")
	s.call(t, a, "getBook", book, "", 200)
}

func TestMissingPhotoFailsDirectReadButOnlyCorruptionAbortsArchiveBeforeHeaders(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	f := b4Photo(t, "book", book)
	f.photo["origin"] = "own"
	id := textField(t, f.send(t, s, a, "addPhoto", book, 201).body, "id")
	share := s.call(t, a, "setShare", book, `{"enabled":true}`, 200, "If-Match", `"0"`)
	token := textField(t, share.body, "token")
	key := b4Objects(t, s, 1)[0].Name()
	testdb.Require(t, s.store.Delete(t.Context(), key))
	s.logs.Reset()
	r := s.call(t, browser{}, "getPublicPhoto", token+"/"+id, "", 500)
	restDiagnostic(t, s, a, book, r, object{"modules": []any{"sharing", "attachments", "attachments"}, "steps": []any{"open public photo", "load file", "read object"}, "reason": "file not found"}, token, id, key, s.dir)
	if r.header.Get("Content-Disposition") != "" {
		t.Fatal("committed image headers")
	}
	raw := exportResponse(t, s, a, book, "archive", http.MethodGet, 200)
	s.d.checkArchive(t, raw)
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	testdb.Require(t, err)
	list, err := fs.ReadFile(z, "missing.json")
	testdb.Require(t, err)
	if string(list) != `{"attachment_ids":["`+id+`"]}` || bytes.Contains(raw, []byte(key)) {
		t.Fatal("expected only the visible missing photo ID")
	}
	testdb.Require(t, s.store.Put(t.Context(), key, []byte("damaged")))
	s.logs.Reset()
	r = s.call(t, a, "exportBook", book+"?format=archive", "", 500)
	restDiagnostic(t, s, a, book, r, object{"modules": []any{"bookexport", "bookexport", "attachments"}, "steps": []any{"stream archive", "open attachment", "verify file"}, "reason": "invalid argument"}, token, id, key, s.dir)
	if r.header.Get("Content-Disposition") != "" || r.header.Get("Content-Length") != "" || r.header.Get("Cache-Control") != "no-store" {
		t.Fatal("committed download headers")
	}
	s.call(t, a, "exportBook", book+"?format=markdown", "", 200)
}

func TestMissingSecondFileLeavesCompleteZIPButDamagedFileInterruptsStream(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	x := b4PNG(t).send(t, s, a, "uploadAttachment", book, 201)
	y := b4Form{filename: "星原.jpg", media: "image/jpeg", file: b4CameraJPEG(t)}.send(t, s, a, "uploadAttachment", book, 201)
	first, last := textField(t, x.body, "id"), textField(t, y.body, "id")
	if first > last {
		first, last = last, first
	}
	var key string
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT data->>'_object' FROM tp_attachments WHERE entity_key=$1`, last).Scan(&key))
	b4Objects(t, s, 2)
	testdb.Require(t, s.store.Delete(t.Context(), key))
	archive := exportResponse(t, s, a, book, "archive", http.MethodGet, 200)
	s.d.checkArchive(t, archive)
	testdb.Require(t, s.store.Put(t.Context(), key, []byte("damaged")))
	s.logs.Reset()
	host := httptest.NewServer(s.handler)
	t.Cleanup(host.Close)
	host.Client().Timeout = 10 * time.Second
	req := s.request(t, a, "exportBook", book+"?format=archive", "")
	get, err := http.NewRequestWithContext(t.Context(), "GET", host.URL+req.URL.RequestURI(), nil)
	testdb.Require(t, err)
	get.Header = req.Header
	resp, err := host.Client().Do(get)
	if err != nil {
		t.Fatalf("first attachment did not reach the client: %T", err)
	}
	raw, readErr := io.ReadAll(resp.Body)
	testdb.Require(t, resp.Body.Close())
	host.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" || !errors.Is(readErr, io.ErrUnexpectedEOF) || !bytes.Contains(raw, []byte("attachments/"+first+"-")) || bytes.Contains(raw, []byte(last)) || bytes.Contains(raw, []byte(`"error"`)) {
		t.Fatalf("wanted the first file and an aborted stream, got %d, %d bytes, %T", resp.StatusCode, len(raw), readErr)
	}
	if _, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw))); !errors.Is(err, zip.ErrFormat) {
		t.Fatal("partial ZIP appeared complete")
	}
	checkBookFailure(t, s, resp.Header.Get("X-Request-ID"), object{"operation": "write response", "route": "/api/v1/books/{book_id}/export", "steps": []any{"stream archive", "open attachment", "verify file"}, "reason": "invalid argument"}, first, last, key, s.dir, book, a.token, a.csrf)
}

func checkBookFailure(t *testing.T, s *site, id string, want object, private ...string) {
	t.Helper()
	if id == "" {
		t.Fatal("missing request id")
	}
	log := s.logs.String()
	for _, secret := range append(private, "星原", "雾川", "示例之旅", "阿树") {
		if strings.Contains(log, secret) {
			t.Fatal("private data in diagnostic")
		}
	}
	count := 0
	for line := range strings.SplitSeq(strings.TrimSpace(log), "\n") {
		var data object
		testdb.Require(t, json.Unmarshal([]byte(line), &data))
		if data["level"] == "ERROR" {
			count++
			want["request_id"] = id
			wantFields(t, data, want)
			t.Log(line)
		}
	}
	if count != 1 {
		t.Fatalf("got %d diagnostics", count)
	}
}
