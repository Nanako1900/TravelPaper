package bookexport_test

import (
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestArchiveExcludesBookOnlyPhotosFromFilesSnapshotsAndHistory(t *testing.T) {
	for _, origin := range []string{"external", "ai_generated"} {
		t.Run(origin, func(t *testing.T) {
			f := example()
			own := f.upload(t, f.Request(), target("book", f.BookID), true, "示例之旅")
			before := f.snapshot(t)
			// Existing books can have these records without retained upload operations.
			key := core.NewID()
			raw := []byte("示例之旅-" + origin)
			f.objects[key] = raw
			hidden := f.Seed("attachment", "", core.Data{
				"role": "photo", "visibility": "book", "target": target("day", first),
				"mime": "image/jpeg", "size": len(raw), "filename": "星原.jpg", "_object": key,
				"_digest": strings.Repeat(strings.ReplaceAll(key, "-", ""), 2),
				"photo":   core.Data{"source_name": "星原", "source_url": "https://example.org/hidden", "origin": origin},
			})
			mixed := f.run(t, f.Request(), changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"title": "雾川", "photo_id": hidden.ID}})
			photoOnly := f.run(t, f.Request(), changes.Command{Name: "patchDay", Target: first, Version: number(1), Input: core.Data{"photo_id": nil}})
			saved := f.snapshot(t)
			entries := f.export(t, f.Request())
			checkFiles(t, f, entries, own)
			absent(t, entries, hidden.ID, origin, "星原.jpg", "https://example.org/hidden", photoOnly.GroupID)
			doc := decode(t, entries["book.json"])
			same(t, find(t, doc, "snapshots", before)["diff_to_now"], 1)
			same(t, find(t, doc, "snapshots", saved)["diff_to_now"], 0)
			for _, view := range []core.Data{doc, core.Object(find(t, doc, "snapshots", saved)["data"])} {
				same(t, rows(t, view, "days")[0]["photo_id"], nil)
				same(t, rows(t, view, "attachments")[0]["id"], own)
			}
			m := find(t, decode(t, entries["history.json"]), "changes", mixed.GroupID)
			same(t, rows(t, m, "ops")[0]["fields"], []core.Data{{"name": "title", "before": nil, "after": "雾川"}})
			if strings.Contains(f.markdown(t), hidden.ID) || strings.Contains(f.markdown(t), "https://example.org/hidden") {
				t.Fatal("Markdown exposed book-only photo")
			}
		})
	}
}
