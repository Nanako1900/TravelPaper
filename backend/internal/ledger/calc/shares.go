package calc

import (
	"cmp"
	"maps"
	"math/big"
	"slices"
)

// Allocate divides an integer total among positive weights in join order.
// Quo truncates toward zero, so a negative total gets exactly the opposite
// shares, including the sign of every leftover unit.
func Allocate(total int64, weights []int64) []int64 {
	parts := make([]int64, len(weights))
	var sum big.Int
	for _, w := range weights {
		if w > 0 {
			sum.Add(&sum, big.NewInt(w))
		}
	}
	if sum.Sign() == 0 {
		return parts
	}
	left := total
	for i, w := range weights {
		if w > 0 {
			product := new(big.Int).Mul(big.NewInt(total), big.NewInt(w))
			parts[i] = product.Quo(product, &sum).Int64()
			left -= parts[i]
		}
	}
	// Each truncation loses less than one unit. One pass always suffices.
	unit := int64(1)
	if total < 0 {
		unit = -1
	}
	for i, w := range weights {
		if left == 0 {
			break
		}
		if w > 0 {
			parts[i] += unit
			left -= unit
		}
	}
	return parts
}

// OwedShares uses the original amounts as weights for an exact split, so it
// still reconciles after converting, replacing a charge or receiving a refund.
func OwedShares(e Expense, total int64, members []Member, everyone []string) map[string]int64 {
	weights := make(map[string]int64)
	if e.Split.Mode == "equal" && len(e.Split.Parts) == 0 {
		for _, id := range everyone {
			weights[id] = 1
		}
	}
	if e.Split.Mode == "personal" && len(e.Payers) > 0 {
		weights[e.Payers[0].MemberID] = 1
	}
	for _, p := range e.Split.Parts {
		switch e.Split.Mode {
		case "equal", "subset":
			weights[p.MemberID] = 1
		case "shares":
			if p.Shares > 0 {
				weights[p.MemberID] = p.Shares
			}
		case "exact":
			if p.Amount > 0 {
				weights[p.MemberID] = p.Amount
			}
		}
	}
	return splitByWeight(total, weights, members)
}

// PaidShares credits both charges and refunds to the original payers in
// proportion to their contributions.
func PaidShares(e Expense, total int64, members []Member) map[string]int64 {
	weights := make(map[string]int64)
	for _, p := range e.Payers {
		weights[p.MemberID] += p.Amount
	}
	return splitByWeight(total, weights, members)
}

func splitByWeight(total int64, weights map[string]int64, members []Member) map[string]int64 {
	order := make(map[string]int64, len(members))
	for _, m := range members {
		order[m.ID] = m.Order
	}
	ids := slices.SortedFunc(maps.Keys(weights), func(a, b string) int {
		x, knownA := order[a]
		y, knownB := order[b]
		switch {
		case knownA && !knownB:
			return -1
		case knownB && !knownA:
			return 1
		default:
			return cmp.Or(cmp.Compare(x, y), cmp.Compare(a, b))
		}
	})
	values := make([]int64, len(ids))
	for i, id := range ids {
		values[i] = weights[id]
	}
	shares := Allocate(total, values)
	out := make(map[string]int64, len(ids))
	for i, id := range ids {
		out[id] = shares[i]
	}
	return out
}
