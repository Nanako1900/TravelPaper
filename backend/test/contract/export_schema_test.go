package contract_test

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

func TestArchiveExampleMatchesDownloadedManifestSchemas(t *testing.T) {
	d := load(t)
	s := obj(t, obj(t, obj(t, d.root["components"])["examples"])["ArchivedBook"])["value"]
	raw, ok := s.(string)
	if !ok {
		t.Fatal("missing archive sample")
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatal(err)
	}
	d.checkArchive(t, data)
}

// Apply the same constraints used on each API response to both the embedded
// documentation example and the actual member's download.
func (d document) checkArchive(t *testing.T, data []byte) {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) object {
		t.Helper()
		b, err := fs.ReadFile(z, name)
		if err != nil {
			t.Fatal(err)
		}
		var v object
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	book, history := read("book.json"), read("history.json")
	if book["export_version"] != 1.0 || len(book) != 15 || len(history) != 2 {
		t.Fatal("unexpected manifest keys or version")
	}
	d.check(t, schemas+"Timestamp", book["exported_at"])
	d.checkBookData(t, book, false)
	for _, val := range exportArray(t, book, "snapshots") {
		s := obj(t, val)
		d.checkBookData(t, obj(t, s["data"]), true)
		delete(s, "data")
		d.check(t, schemas+"Snapshot", s)
	}
	for field, schema := range map[string]string{"changes": "ChangeSet", "trash": "TrashEntry"} {
		for _, val := range exportArray(t, history, field) {
			d.check(t, schemas+schema, val)
		}
	}
	files := map[string]bool{}
	for _, val := range exportArray(t, book, "attachments") {
		id, _ := obj(t, val)["id"].(string)
		files[id] = true
	}
	listed := false
	for _, f := range z.File {
		if f.Name == "missing.json" {
			list := read(f.Name)
			ids := exportArray(t, list, "attachment_ids")
			if listed || len(ids) == 0 || len(list) != 1 {
				t.Fatal("invalid missing list")
			}
			listed = true
			for _, raw := range ids {
				id, ok := raw.(string)
				if !ok || !files[id] {
					t.Fatal("unexpected, repeated or inaccessible missing ID")
				}
				delete(files, id)
			}
			continue
		}
		if f.Name == "book.json" || f.Name == "history.json" {
			continue
		}
		name, ok := strings.CutPrefix(f.Name, "attachments/")
		if !ok || !fs.ValidPath(name) || strings.ContainsAny(name, "/\\") || len(name) <= 37 || name[36] != '-' || !files[name[:36]] {
			t.Fatal("unexpected ZIP member")
		}
		delete(files, name[:36])
	}
	if len(files) != 0 {
		t.Fatal("missing attachment bytes")
	}
}

func exportArray(t *testing.T, d object, key string) []any {
	t.Helper()
	values, ok := d[key].([]any)
	if !ok {
		t.Fatalf("expected array at %s", key)
	}
	return values
}

func (d document) checkBookData(t *testing.T, book object, past bool) {
	t.Helper()
	if !past || book["book"] != nil {
		d.check(t, schemas+"Book", book["book"])
	}
	if past && len(book) != 12 {
		t.Fatal("unexpected snapshot keys")
	}
	for key, schema := range map[string]string{
		"members": "Member", "days": "DaySummary", "items": "Item", "legs": "Leg", "bookings": "Booking", "expenses": "Expense", "rates": "Rate",
		"transfers": "StoredTransfer", "pages": "Page", "journals": "Journal", "attachments": "Attachment",
	} {
		for _, value := range exportArray(t, book, key) {
			if key == "attachments" && past {
				r := obj(t, value)
				if len(r) != 3 {
					t.Fatal("expected historical attachment reference")
				}
				for _, attr := range []string{"id", "role", "target"} {
					val, ok := r[attr]
					if !ok {
						t.Fatalf("missing snapshot reference %s", attr)
					}
					d.check(t, schemas+"Attachment/properties/"+attr, val)
				}
				continue
			}
			d.check(t, schemas+schema, value)
		}
	}
}
