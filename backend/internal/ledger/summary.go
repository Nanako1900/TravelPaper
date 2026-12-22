// Package ledger builds viewer-scoped reports from one authorized snapshot.
// No totals, settlement suggestions or derived costs are stored.
package ledger

import (
	"cmp"
	"math/big"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

// Use an unbounded accumulator. Offsetting costs can bring a temporary
// out-of-range sum back into range, regardless of row order.
type sum struct{ big.Int }

func (s *sum) add(n int64) { s.Add(&s.Int, big.NewInt(n)) }
func (s *sum) checked() (int64, error) {
	if s == nil {
		return 0, nil
	}
	if err := calc.CheckTotals(&s.Int); err != nil {
		return 0, err
	}
	return s.Int64(), nil
}

// Totals keeps exact grouped amounts. Callers select eligible rows before adding them.
type Totals struct{ groups map[string]*sum }

// Add accumulates a signed amount in a single currency.
func (t *Totals) Add(key string, n int64) {
	if t.groups == nil {
		t.groups = make(map[string]*sum)
	}
	if t.groups[key] == nil {
		t.groups[key] = new(sum)
	}
	t.groups[key].add(n)
}

// Amount validates the final sum, returning zero for an empty group.
func (t Totals) Amount(key string) (int64, error) { return t.groups[key].checked() }

func money(n int64, cur string) core.Data { return core.Data{"amount": n, "currency": cur} }

func shared(in calc.Input) bool {
	return slices.ContainsFunc(in.Expenses, func(e calc.Expense) bool { return e.Split.Mode != "personal" })
}

func settled(in calc.Input, b []calc.Balance) bool {
	if slices.ContainsFunc(b, func(m calc.Balance) bool { return m.Net != 0 }) ||
		slices.ContainsFunc(in.Transfers, func(t calc.Transfer) bool { return t.Status == "sent" }) {
		return false
	}
	// Zero nets can also mean that the engine skipped a cost or a refund.
	// A missing rate for a private expense cannot affect anyone's settlement.
	hasShared := false
	for _, e := range in.Expenses {
		if e.Split.Mode == "personal" {
			continue
		}
		if !calc.FullyPriced(e, in.Settle, in.Rates) {
			return false
		}
		hasShared = true
	}
	return hasShared
}

// Balances includes only the viewer's own personal spending in my_spent.
// Public rows (and the suggested payer) always exclude personal expenses.
func Balances(v *changes.View) (core.Data, error) {
	in, receipts := model.InputAndRefunds(v)
	balances, err := calc.CostBalances(in)
	if err != nil {
		return nil, err
	}
	refunds, err := summarizeRefunds(receipts, in, v.Actor.MemberID)
	if err != nil {
		return nil, err
	}
	var spent sum
	var net int64
	cur := in.Settle
	rows := make([]core.Data, 0, len(balances))
	for _, b := range balances {
		pending, amountErr := refunds.byPayer.Amount(b.MemberID)
		if amountErr != nil {
			return nil, amountErr
		}
		rows = append(rows, core.Data{"member_id": b.MemberID, "paid": money(b.Paid, cur), "owed": money(b.Owed, cur), "net": money(b.Net, cur), "pending_refunds": money(pending, cur)})
		if b.MemberID == v.Actor.MemberID {
			net = b.Net
			spent.add(b.Owed)
		}
	}
	for _, e := range in.Expenses {
		if e.Split.Mode != "personal" {
			continue
		}
		cost, priceErr := calc.Effective(e, cur, in.Rates)
		if priceErr != nil {
			return nil, priceErr
		}
		if cost != nil {
			spent.add(cost.Amount)
		}
	}
	if err := calc.CheckTotals(&spent.Int, &refunds.visible.Int); err != nil {
		return nil, err
	}
	var suggestion any
	if id := calc.SuggestedPayer(balances, in.Members); id != "" && shared(in) {
		suggestion = id
	}
	return core.Data{
		"balances": rows, "my_net": money(net, cur), "my_spent": money(spent.Int64(), cur),
		"pending_refunds": money(refunds.visible.Int64(), cur), "refund_summary": refunds.summary(cur),
		"suggested_payer_member_id": suggestion, "settled": settled(in, balances),
	}, nil
}

// Settlement treats in-flight payments as completed only for the next
// suggestion. Recalculate with all payments to preserve exact cancellation.
func Settlement(v *changes.View) (core.Data, error) {
	in := model.Input(v)
	balances, err := calc.CostBalances(in)
	if err != nil {
		return nil, err
	}
	done := settled(in, balances)
	for i := range in.Transfers {
		if in.Transfers[i].Status == "sent" {
			in.Transfers[i].Status = "confirmed"
		}
	}
	adjusted, err := calc.CostBalances(in)
	if err != nil {
		return nil, err
	}
	nets := make([]calc.Net, len(adjusted))
	for i, b := range adjusted {
		nets[i] = calc.Net{MemberID: b.MemberID, Net: b.Net, Order: in.Members[i].Order}
	}
	rows := []core.Data{}
	for _, t := range calc.SuggestTransfers(nets) {
		rows = append(rows, core.Data{"from_member_id": t.From, "to_member_id": t.To, "amount": money(t.Amount, in.Settle), "status": "suggested", "id": nil, "version": nil})
	}
	recorded := v.List("transfer")
	slices.SortFunc(recorded, func(a, b core.Record) int { return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID)) })
	rows = append(rows, v.RenderAll(recorded)...)
	return core.Data{"settled": done, "transfers": rows}, nil
}
