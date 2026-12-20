// Package ledger builds viewer-scoped reports from one authorized snapshot.
// No totals, settlement suggestions or derived costs are stored.
package ledger

import (
	"cmp"
	"math/big"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

// Use an unbounded accumulator. Offsetting costs can bring a temporary
// out-of-range sum back into range, regardless of row order.
type sum struct{ big.Int }

func (s *sum) add(n int64) { s.Add(&s.Int, big.NewInt(n)) }
func (s *sum) checked() (int64, error) {
	if !s.IsInt64() || s.Int64() < -fields.MaxAmount || s.Int64() > fields.MaxAmount {
		return 0, core.Rule("amount_out_of_range")
	}
	return s.Int64(), nil
}
func money(n int64, cur string) core.Data { return core.Data{"amount": n, "currency": cur} }

func shared(in calc.Input) bool {
	return slices.ContainsFunc(in.Expenses, func(e calc.Expense) bool { return e.Split.Mode != "personal" })
}

func settled(in calc.Input, b []calc.Balance) bool {
	if slices.ContainsFunc(b, func(m calc.Balance) bool { return m.Net != 0 }) ||
		slices.ContainsFunc(in.Transfers, func(t calc.Transfer) bool { return t.Status == "sent" }) {
		return false
	}
	// Zero nets can also mean that the engine skipped an unpriced cost.
	// A missing rate for a private expense cannot affect anyone's settlement.
	hasShared := false
	for _, e := range in.Expenses {
		if e.Split.Mode == "personal" {
			continue
		}
		if cost, err := calc.Effective(e, in.Settle, in.Rates); err != nil || cost == nil {
			return false
		}
		hasShared = true
	}
	return hasShared
}

// Balances includes only the viewer's own personal spending in my_spent.
// Public rows (and the suggested payer) always exclude personal expenses.
func Balances(v *changes.View) (core.Data, error) {
	in := model.Input(v)
	balances, err := calc.Balances(in)
	if err != nil {
		return nil, err
	}
	var spent, pending sum
	var net int64
	cur := in.Settle
	rows := make([]core.Data, 0, len(balances))
	for _, b := range balances {
		rows = append(rows, core.Data{"member_id": b.MemberID, "paid": money(b.Paid, cur), "owed": money(b.Owed, cur), "net": money(b.Net, cur), "pending_refunds": money(b.PendingRefunds, cur)})
		pending.add(b.PendingRefunds)
		if b.MemberID == v.Actor.MemberID {
			net = b.Net
			spent.add(b.Owed)
		}
	}
	for _, e := range in.Expenses {
		if e.Split.Mode != "personal" {
			continue
		}
		cost, costErr := calc.Effective(e, cur, in.Rates)
		if costErr != nil {
			return nil, costErr
		}
		if cost != nil {
			spent.add(cost.Amount)
		}
		refund, refundErr := calc.PendingRefund(e, cur, in.Rates)
		if refundErr != nil {
			return nil, refundErr
		}
		if refund != nil {
			pending.add(refund.Amount)
		}
	}
	total, err := spent.checked()
	if err != nil {
		return nil, err
	}
	waiting, err := pending.checked()
	if err != nil {
		return nil, err
	}
	var suggestion any
	if id := calc.SuggestedPayer(balances, in.Members); id != "" && shared(in) {
		suggestion = id
	}
	return core.Data{"balances": rows, "my_net": money(net, cur), "my_spent": money(total, cur), "pending_refunds": money(waiting, cur), "suggested_payer_member_id": suggestion, "settled": settled(in, balances)}, nil
}

// Settlement treats in-flight payments as completed only for the next
// suggestion. Recalculate with all payments to preserve exact cancellation.
func Settlement(v *changes.View) (core.Data, error) {
	in := model.Input(v)
	balances, err := calc.Balances(in)
	if err != nil {
		return nil, err
	}
	done := settled(in, balances)
	for i := range in.Transfers {
		if in.Transfers[i].Status == "sent" {
			in.Transfers[i].Status = "confirmed"
		}
	}
	adjusted, err := calc.Balances(in)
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
	for _, r := range recorded {
		rows = append(rows, v.Render(r))
	}
	return core.Data{"settled": done, "transfers": rows}, nil
}
