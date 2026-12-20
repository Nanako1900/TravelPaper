//go:build integration

package contract_test

import (
	"bytes"
	"net/http"
	"testing"
)

func TestB7ExportDropsRestrictedPhotoBytesSourcesSelectedIDsAndTrash(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	own := uploadSharePhoto(t, s, owner, book, "day", "2026-12-02", "own", 1)
	cover := uploadSharePhoto(t, s, owner, book, "book", book, "external", 2)
	day := uploadSharePhoto(t, s, owner, book, "day", "2026-12-01", "ai_generated", 3)
	s.call(t, owner, "patchBook", book, ledgerInput(t, object{"cover_photo_id": cover.id}), 200, "If-Match", `"1"`)
	s.call(t, owner, "patchDay", book+"/2026-12-01", ledgerInput(t, object{"photo_id": day.id, "title": "星原"}), 200, "If-Match", `"0"`)
	saved := saveSnapshot(t, s, owner, book)
	check := func() {
		t.Helper()
		hidden := []string{cover.id, day.id, "external", "ai_generated", textField(t, cover.source, "source_url"), textField(t, day.source, "source_url")}
		md := exportResponse(t, s, owner, book, "markdown", http.MethodGet, 200)
		exportExcludes(t, md, hidden)
		data := exportResponse(t, s, owner, book, "archive", http.MethodGet, 200)
		files := exportUnzip(t, data, hidden)
		if len(files) != 3 || bytes.Contains(data, cover.file) || bytes.Contains(data, day.file) || !bytes.Contains(data, own.file) {
			t.Fatal("archive must contain only the permitted illustration and two manifests")
		}
		doc := exportDocument(t, files["book.json"])
		meta := exportRow(t, doc, "snapshots", saved)
		wantFields(t, meta, object{"diff_to_now": 0})
		for _, view := range []object{doc, obj(t, meta["data"])} {
			wantFields(t, obj(t, view["book"]), object{"cover_photo_id": nil})
			days := rowsOf(t, view, "days", 5)
			wantFields(t, days[0], object{"photo_id": nil, "title": "星原"})
			wantFields(t, days[1], object{"photo_id": own.id})
			wantFields(t, rowsOf(t, view, "attachments", 1)[0], object{"id": own.id})
		}
		rowsOf(t, exportDocument(t, files["history.json"]), "trash", 0)
	}
	check()
	s.call(t, owner, "deleteAttachment", book+"/"+day.id, "", 204, "If-Match", `"1"`)
	s.call(t, owner, "deleteAttachment", book+"/"+cover.id, "", 204, "If-Match", `"1"`)
	check()
}

func TestB7ArchiveCandidatePhotoLinksRequireAnExportableCurrentFile(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	const input = `{"title":"示例之旅","date":"2026-12-01","type":"food","candidates":[{"name":"雾川"},{"name":"星原"}]}`
	slot := s.call(t, owner, "createItem", book, input, 201).body
	item := textField(t, slot, "id")
	candidates := rowsOf(t, slot, "candidates", 2)
	a, b := textField(t, candidates[0], "id"), textField(t, candidates[1], "id")
	hidden := uploadSharePhoto(t, s, owner, book, "candidate", a, "external", 1)
	own := uploadSharePhoto(t, s, owner, book, "candidate", b, "own", 2)
	s.call(t, owner, "chooseCandidate", book+"/"+item, ledgerInput(t, object{"candidate_id": b}), 200, "If-Match", `"1"`)
	saved := saveSnapshot(t, s, owner, book)
	check := func(keep bool) {
		t.Helper()
		data := exportResponse(t, s, owner, book, "archive", http.MethodGet, 200)
		files := exportUnzip(t, data, []string{hidden.id, "external", textField(t, hidden.source, "source_url"), "_slot"})
		doc := exportDocument(t, files["book.json"])
		meta := exportRow(t, doc, "snapshots", saved)
		expected := []any{}
		if keep {
			expected = append(expected, own.id)
		} else {
			exportExcludes(t, files["book.json"], []string{own.id})
		}
		if len(files) != len(expected)+2 || bytes.Contains(data, hidden.file) || bytes.Contains(data, own.file) != keep {
			t.Fatal("wrong candidate image bytes")
		}
		for _, view := range []object{doc, obj(t, meta["data"])} {
			choices := rowsOf(t, exportRow(t, view, "items", item), "candidates", 2)
			wantFields(t, choices[0], object{"id": a, "photo_ids": []any{}})
			wantFields(t, choices[1], object{"id": b, "photo_ids": expected})
			rowsOf(t, view, "attachments", len(expected))
		}
	}
	check(true)
	s.call(t, owner, "deleteAttachment", book+"/"+own.id, "", 204, "If-Match", `"1"`)
	check(false)
}
func TestB7ArchiveCannotBypassAnInternalPhotoThroughAnOwnAlias(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	own := uploadSharePhoto(t, s, owner, book, "book", book, "own", 1)
	other := uploadSharePhoto(t, s, owner, book, "day", "2026-12-01", "own", 2)
	s.call(t, owner, "patchBook", book, ledgerInput(t, object{"cover_photo_id": own.id}), 200, "If-Match", `"1"`)
	saveSnapshot(t, s, owner, book)
	internal := uploadSharePhoto(t, s, owner, book, "day", "2026-12-02", "external", 1)
	if !bytes.Equal(own.file, internal.file) || bytes.Equal(other.file, internal.file) {
		t.Fatal("wrong alias fixture")
	}
	token := newShareToken(t, saveShare(t, s, owner, book, 0, openShare))
	r := anonymousShare(t, s)
	r.deniedPhoto(t, token, own)
	r.allowed(t, token, other)
	data := exportResponse(t, s, owner, book, "archive", http.MethodGet, 200)
	if bytes.Contains(data, internal.file) || !bytes.Contains(data, other.file) {
		t.Fatal("ZIP must exclude identical book-only bytes but keep independent own files")
	}
	files := exportUnzip(t, data, []string{own.id, internal.id, textField(t, internal.source, "source_url")})
	doc := exportDocument(t, files["book.json"])
	wantFields(t, obj(t, doc["book"]), object{"cover_photo_id": nil})
	wantFields(t, rowsOf(t, doc, "attachments", 1)[0], object{"id": other.id})
}
