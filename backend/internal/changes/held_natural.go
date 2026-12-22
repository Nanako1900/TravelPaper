package changes

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Different calls can each see an absent rate, leg or journal. Only
// another creation in this proposal can supply its provisional ID. Never
// adopt an external creation, even one with the same key and version.
func bindHeldKeys(ops []state.Operation) []state.Operation {
	first := make(map[[4]string]core.Key)
	aliases := make(map[core.Key]core.Key)
	for i, op := range ops {
		r := op.After
		if id, found := aliases[r.Key]; found {
			// The next command in the same batch saw the second provisional ID.
			ops[i].After.Key = id
			if op.Before != nil {
				before := *op.Before
				before.Key = id
				ops[i].Before = &before
			}
			continue
		}
		if op.Action != "create" || op.Before != nil || op.Explicit == nil || op.Restoring || op.Reverses != "" {
			continue
		}
		var key [4]string
		switch r.Kind {
		case "rate":
			key = [4]string{r.Kind, r.Data.String("currency")}
		case "journal":
			key = [4]string{r.Kind, r.Data.String("date"), r.Data.String("member_id")}
		case "leg":
			key = [4]string{r.Kind, r.Data.String("date"), r.Data.String("from_item_id"), r.Data.String("to_item_id")}
		default:
			continue
		}
		id, seen := first[key]
		if !seen {
			first[key] = r.Key
			continue
		}
		if len(aliases) == 0 {
			ops = slices.Clone(ops)
		}
		aliases[r.Key] = id
		ops[i].After.Key, ops[i].Action = id, "update"
		// Treat the provisional defaults as unchanged. The explicit key
		// tree still identifies the supplied fields, including nulls.
		ops[i].Before = &core.Record{Key: id, BookID: r.BookID, Data: r.Data}
	}
	return ops
}
