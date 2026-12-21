package bookexport

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestArchiveNestedCandidateLinksStayArraysAndOnlyNameIncludedFiles(t *testing.T) {
	saved, deleted := core.NewID(), core.NewID()
	selections := []any{
		core.Data{"photo_ids": []any{deleted, saved}},
		core.Data{"photo_ids": []any{deleted}},
	}
	item := core.Data{"candidates": selections, "cover_photo_id": deleted, "photo_ids": []any{deleted}}
	files{ids: map[string]bool{saved: true}}.filterLinks(item)
	want := core.Data{"cover_photo_id": nil, "candidates": []any{
		core.Data{"photo_ids": []any{saved}}, core.Data{"photo_ids": []any{}},
	}}
	if !reflect.DeepEqual(item, want) {
		t.Fatalf("candidate or parent photo links not filtered: %#v", item)
	}
}
