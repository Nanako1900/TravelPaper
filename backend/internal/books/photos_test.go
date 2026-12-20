package books

import (
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestOverviewCountsOnlyOwnInboxAndListsBookPhotos(t *testing.T) {
	f := fixture()
	attachments.Register(f.Engine)
	add := func() string {
		row := f.Seed("attachment", "", core.Data{"role": "photo", "visibility": "book", "target": core.Data{"type": "book", "id": f.BookID}})
		row.CreatedAt = time.Unix(int64(len(f.Image.Records)), 0)
		f.Image.Records[row.Key] = row
		return row.ID
	}
	a, b := add(), add()
	for _, user := range []string{f.Actor.UserID, core.NewID()} {
		r := f.Seed("attachment", "", core.Data{"role": "inbox", "visibility": "private"})
		r.PrivateTo = user
		f.Image.Records[r.Key] = r
	}
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		d, err := Overview(v)
		if err != nil {
			return err
		}
		row := core.Object(d["book"])
		if core.Object(d["counts"])["inbox"] != 1 || row["cover_photo_id"] != a || !reflect.DeepEqual(row["photo_ids"], []any{a, b}) {
			t.Fatalf("overview %v", d)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	write(t, f, f.Request(), update(f, 1, core.Data{"cover_photo_id": b}))
	cleared := write(t, f, f.Request(), update(f, 2, core.Data{"cover_photo_id": nil}))
	if core.Object(cleared.Body)["cover_photo_id"] != a || book(f).Data["cover_photo_id"] != nil {
		t.Fatalf("default persisted or hidden: %v", cleared)
	}
}
