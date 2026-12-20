package books

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestOverviewProjectsDatesAndCountsOnlyOpenOrBooked(t *testing.T) {
	f := fixture()
	for _, status := range []string{"todo", "dropped", "booked", "booked"} {
		f.Seed("booking", "", core.Data{"status": status})
	}
	d := f.Seed("day", "2026-12-29", core.Data{"city": "雾川"})
	f.Seed("item", "", core.Data{"date": d.ID, "title": "星原"})
	read := func() error {
		return f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			out, err := Overview(v)
			if err != nil {
				return err
			}
			rows, ok := out["days"].([]core.Data)
			if !ok || len(rows) != 5 || rows[1]["date"] != d.ID || rows[1]["city"] != "雾川" || rows[1]["item_count"] != 1 {
				t.Fatalf("missing day content %v", rows)
			}
			if !reflect.DeepEqual(out["counts"], core.Data{"bookings_todo": 1, "bookings_total": 3, "inbox": 0}) {
				t.Error(out["counts"])
			}
			return nil
		})
	}
	if err := read(); err != nil {
		t.Fatal(err)
	}
	f.Seed("booking", "", core.Data{"status": "invalid"})
	if !errors.Is(read(), fs.ErrInvalid) {
		t.Fatal("invalid booking status not detected")
	}
}
