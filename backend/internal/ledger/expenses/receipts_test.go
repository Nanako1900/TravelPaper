package expenses

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestExpenseLinksOnlyCurrentReceiptsForEachReader(t *testing.T) {
	f := example()
	id := idOf(f.run(t, f.Actor, add(nil)))
	receipt := f.Seed("attachment", "", core.Data{"role": "receipt", "target": core.Data{"type": "expense", "id": id}})
	f.Seed("attachment", "", core.Data{"role": "voucher", "target": core.Data{"type": "booking", "id": id}})
	for _, actor := range []core.Actor{f.Actor, f.peer} {
		f.read(t, actor, func(v *changes.View) {
			row, err := Get(v, id)
			if err != nil {
				t.Fatal(err)
			}
			same(t, row["attachment_ids"], []any{receipt.ID})
		})
	}
}
