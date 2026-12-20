package bookings

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestBookingListsOnlyItsLiveVouchers(t *testing.T) {
	f := fixture()
	r := save(t, f, fullInput(f))
	attach := func(id string) core.Record {
		return f.Seed("attachment", "", core.Data{"role": "voucher", "target": core.Data{"id": id, "type": "booking"}})
	}
	voucher, deleted := attach(r.ID), attach(r.ID)
	deleted.DeletedAt = &deleted.CreatedAt
	f.Image.Records[deleted.Key] = deleted
	attach(core.NewID())
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		rows, err := List(v)
		if err != nil {
			return err
		}
		if len(rows) != 1 || !reflect.DeepEqual(rows[0]["attachment_ids"], []any{voucher.ID}) {
			t.Fatalf("voucher links %v", rows)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
