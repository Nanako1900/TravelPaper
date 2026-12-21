package schedule

import (
	"strconv"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestSlotIndexAtDayLimitAndAfterReorder(t *testing.T) {
	items := make([]core.Record, MaxItems)
	for i := range items {
		items[i].ID = strconv.Itoa(i + 1)
	}
	check := func(rows []core.Record) {
		t.Helper()
		slots := Slots(rows)
		if len(slots) != len(rows)+1 {
			t.Fatal("expected one slot between each pair and both open ends")
		}
		ids := []string{""}
		for _, item := range rows {
			ids = append(ids, item.ID)
		}
		ids = append(ids, "")
		for i := 0; i < len(ids)-1; i++ {
			d := core.Data{"from_item_id": ids[i], "to_item_id": ids[i+1]}
			if pos, ok := slots.Position(d); !ok || pos != i {
				t.Fatalf("slot %d returned %d, %v", i, pos, ok)
			}
			if i+2 < len(ids) {
				d["to_item_id"] = ids[i+2]
				if _, ok := slots.Position(d); ok {
					t.Fatalf("accepted skipped stop at %d", i)
				}
			}
		}
	}
	check(items)
	items[0], items[len(items)-1] = items[len(items)-1], items[0]
	check(items)
	if len(Slots(nil)) != 0 {
		t.Fatal("empty day has a route")
	}
}
