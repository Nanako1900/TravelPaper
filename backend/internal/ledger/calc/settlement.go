package calc

import (
	"cmp"
	"slices"
)

// SuggestTransfers pairs the largest debt with the largest credit each
// round. Join order resolves equal amounts. Each payment settles at least
// one member and the last settles two, so n members need at most n-1.
func SuggestTransfers(nets []Net) []Suggestion {
	ordered := slices.SortedStableFunc(slices.Values(nets), func(a, b Net) int {
		return cmp.Compare(a.Order, b.Order)
	})
	out := make([]Suggestion, 0)
	for len(ordered) > 0 {
		from, to := &ordered[0], &ordered[0]
		for i := range ordered {
			if ordered[i].Net < from.Net {
				from = &ordered[i]
			}
			if ordered[i].Net > to.Net {
				to = &ordered[i]
			}
		}
		if from.Net >= 0 || to.Net <= 0 {
			break
		}
		amount := to.Net
		if from.Net > -amount {
			amount = -from.Net
		}
		out = append(out, Suggestion{From: from.MemberID, To: to.MemberID, Amount: amount})
		from.Net += amount
		to.Net -= amount
	}
	return out
}
