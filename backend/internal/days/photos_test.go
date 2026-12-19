package days

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestUneditedDayPhotosAreScopedAndClearingRestoresFallback(t *testing.T) {
	f := fixture()
	add := func(date string) string {
		row := f.Seed("attachment", "", core.Data{"role": "photo", "visibility": "book", "target": core.Data{"type": "day", "id": date}})
		row.CreatedAt = time.Unix(int64(len(f.Image.Records)), 0)
		f.Image.Records[row.Key] = row
		return row.ID
	}
	a, b, c := add(first), add(first), add("2026-12-02")
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		rows, err := List(v)
		if err != nil {
			return err
		}
		if rows[0]["version"] != 0 || rows[0]["photo_id"] != a || !reflect.DeepEqual(rows[0]["photo_ids"], []any{a, b}) || rows[1]["photo_id"] != c || rows[2]["photo_id"] != nil {
			t.Fatalf("day projections %v", rows)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, err := write(t, f, first, 0, core.Data{"photo_id": c})
	if e, ok := errors.AsType[*core.Error](err); !ok || e.Code != core.NotFound {
		t.Fatalf("foreign day photo: %v", err)
	}
	for i, want := range []string{b, a} {
		selected, err := write(t, f, first, int64(i), core.Data{"photo_id": []any{b, nil}[i]})
		if err != nil || core.Object(selected.Body)["photo_id"] != want {
			t.Fatalf("selection #%d: %v %v", i, selected.Body, err)
		}
	}
}
