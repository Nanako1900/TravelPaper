package bookexport_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestArchiveMissingListsOnlyAuthorizedIDsAndContinues(t *testing.T) {
	for _, absent := range [][]int{{0}, {1}, {0, 1, 2}} {
		f := example()
		private := f.upload(t, f.peer, nil, false, "示例之旅")
		var missing []string
		for i := range 3 {
			id := f.upload(t, f.Request(), nil, false, "示例之旅")
			if slices.Contains(absent, i) {
				missing = append(missing, id)
			}
		}
		for _, row := range f.Image.Records {
			if row.Kind == "attachment" && (row.ID == private || slices.Contains(missing, row.ID)) {
				delete(f.objects, row.Data.String("_object"))
			}
		}
		entries := f.export(t, f.Request())
		if len(entries) != 6-len(absent) || len(entries["book.json"]) == 0 || len(entries["history.json"]) == 0 {
			t.Fatal("remaining files and both manifests must be readable")
		}
		for name, data := range entries {
			if bytes.Contains(data, []byte(private)) || strings.Contains(name, private) {
				t.Fatalf("peer's private attachment leaked in %s", name)
			}
		}
		got := decode(t, entries["missing.json"])
		ids, ok := got["attachment_ids"].([]any)
		if !ok || len(got) != 1 || len(ids) != len(missing) {
			t.Fatalf("missing list = %v, want IDs only", got)
		}
		for i, id := range missing {
			if ids[i] != id {
				t.Fatalf("missing IDs = %v, want %v", ids, missing)
			}
		}
	}
}
