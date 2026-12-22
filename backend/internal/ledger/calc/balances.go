package calc

import "math/big"

// An intermediate total can exceed the wire limit before an offsetting
// refund or transfer. Check only the final fields, independently of row order.
type totals struct {
	paid, owed, pending, moved big.Int
}

type accounts map[string]*totals

func (a accounts) member(id string) *totals {
	if a[id] == nil {
		a[id] = &totals{}
	}
	return a[id]
}

func (a accounts) expense(e Expense, in Input, everyone []string, withEstimates bool) error {
	if e.Split.Mode == "personal" {
		return nil
	}
	cost, err := Effective(e, in.Settle, in.Rates)
	if err != nil || cost == nil {
		return err
	}
	for id, n := range OwedShares(e, cost.Amount, in.Members, everyone) {
		v := a.member(id)
		v.owed.Add(&v.owed, big.NewInt(n))
	}
	for id, n := range PaidShares(e, cost.Amount, in.Members) {
		v := a.member(id)
		v.paid.Add(&v.paid, big.NewInt(n))
	}
	if !withEstimates {
		return nil
	}
	pending, err := PendingRefund(e, in.Settle, in.Rates)
	if err != nil || pending == nil {
		return err
	}
	for id, n := range PaidShares(e, pending.Amount, in.Members) {
		v := a.member(id)
		v.pending.Add(&v.pending, big.NewInt(n))
	}
	return nil
}

func (v *totals) balance(id string) (Balance, error) {
	net := new(big.Int).Sub(&v.paid, &v.owed)
	net.Add(net, &v.moved)
	if err := CheckTotals(&v.paid, &v.owed, net, &v.pending); err != nil {
		return Balance{}, err
	}
	return Balance{
		MemberID: id, Paid: v.paid.Int64(), Owed: v.owed.Int64(),
		Net: net.Int64(), PendingRefunds: v.pending.Int64(),
	}, nil
}

// Active preserves the input order and excludes former members only
// for allocations which do not already name their participants.
func Active(members []Member) []string {
	ids := make([]string, 0, len(members))
	for _, m := range members {
		if m.Status == "active" {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// Balances returns every member's shared totals in input order. Historical
// splits can still reference members who have left. Only confirmed transfers
// change net balances. PendingRefunds uses raw status, without a store or
// passport threshold. Viewer-specific reports must apply their own scopes.
func Balances(in Input) ([]Balance, error) {
	return balances(in, true)
}

// CostBalances excludes estimates so their conversion and aggregate limits
// can never affect net balances, transfers or settlement.
func CostBalances(in Input) ([]Balance, error) {
	return balances(in, false)
}

func balances(in Input, withEstimates bool) ([]Balance, error) {
	everyone := Active(in.Members)
	a := make(accounts, len(in.Members))
	for _, e := range in.Expenses {
		if err := a.expense(e, in, everyone, withEstimates); err != nil {
			return nil, err
		}
	}
	for _, t := range in.Transfers {
		if t.Status == "confirmed" {
			from, to := a.member(t.From), a.member(t.To)
			amount := big.NewInt(t.Amount.Amount)
			from.moved.Add(&from.moved, amount)
			to.moved.Sub(&to.moved, amount)
		}
	}
	out := make([]Balance, 0, len(in.Members))
	for _, m := range in.Members {
		b, err := a.member(m.ID).balance(m.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// SuggestedPayer picks the active member who has advanced least. A tie
// goes to the earlier joiner. With fewer than two, no suggestion is useful.
func SuggestedPayer(b []Balance, members []Member) string {
	paid := make(map[string]int64, len(b))
	for _, v := range b {
		paid[v.MemberID] = v.Paid
	}
	var best Member
	active := 0
	for _, m := range members {
		if m.Status != "active" {
			continue
		}
		if active == 0 || paid[m.ID] < paid[best.ID] || (paid[m.ID] == paid[best.ID] && m.Order < best.Order) {
			best = m
		}
		active++
	}
	if active < 2 {
		return ""
	}
	return best.ID
}
