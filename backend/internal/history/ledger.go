package history

import (
	"cmp"
	"maps"
	"reflect"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

type accounts struct {
	before, after calc.Input
	unchanged     map[string][]calc.Expense
	budget        core.Data
}

func inputs(d image) calc.Input {
	return calc.Input{Members: model.Members(d.view), Settle: d.view.Book().Data.String("settle_currency"), Rates: model.Rates(d.view)}
}

func sameAllocation(before, after core.Record) bool {
	return before.ID != "" && after.ID != "" &&
		reflect.DeepEqual(model.Expense(before.Data), model.Expense(after.Data))
}

// The automatic image preceding AI creation contains no book, calendar or
// settlement agreement. A zero total borrows the opposite side's currency;
// if both endpoints are empty, use the live book's unit.
func budgetTotal(d image, opposite, current string) (core.Data, error) {
	if d.view.Book().ID == "" && len(d.view.LiveKeys()) == 0 {
		return core.Data{"estimate": nil, "actual": core.Data{"amount": 0, "currency": cmp.Or(opposite, current)}}, nil
	}
	report, err := ledger.Budget(d.view)
	return core.Object(report["total"]), err
}

func compareLedger(before, after image, current string) (accounts, error) {
	a := accounts{
		before: inputs(before), after: inputs(after),
		unchanged: map[string][]calc.Expense{},
	}
	left, err := budgetTotal(before, a.after.Settle, current)
	if err != nil {
		return accounts{}, err
	}
	right, err := budgetTotal(after, a.before.Settle, current)
	if err != nil {
		return accounts{}, err
	}
	a.budget = core.Data{"before": left, "after": right}
	// Assign each revaluation once. Edited purchases carry their own full
	// delta. A rate entry covers unchanged purchases in that currency only.
	if maps.Equal(a.before.Rates, a.after.Rates) {
		return a, nil
	}
	for key := range before.rows {
		if key.Kind != "expense" {
			continue
		}
		r := before.record(key)
		if r.PrivateTo != "" || !sameAllocation(r, after.record(key)) {
			continue
		}
		e := model.Expense(r.Data)
		cur := e.Amount.Currency
		a.unchanged[cur] = append(a.unchanged[cur], e)
	}
	return a, nil
}

func (a accounts) balances(in calc.Input, r core.Record, currency string) ([]calc.Balance, error) {
	if currency != "" {
		// The absence of a rate is itself a valuation state. Already
		// charged purchases may still have a known cost on this side.
		in.Expenses = a.unchanged[currency]
		return calc.CostBalances(in)
	}
	if r.ID == "" || r.PrivateTo != "" {
		return nil, nil
	}
	switch r.Kind {
	case "expense":
		in.Expenses = []calc.Expense{model.Expense(r.Data)}
	case "transfer":
		in.Transfers = []calc.Transfer{{
			From: r.Data.String("from_member_id"), To: r.Data.String("to_member_id"),
			Amount: model.Money(r.Data["amount"]), Status: r.Data.String("status"),
		}}
	}
	return calc.CostBalances(in)
}

type account struct{ id, currency string }

func (a accounts) effects(d difference) ([]core.Data, error) {
	if d.key.Kind == "expense" && sameAllocation(d.before, d.after) {
		return []core.Data{}, nil
	}
	currency := d.content().Data.String("currency")
	before, err := a.balances(a.before, d.before, currency)
	if err != nil {
		return nil, err
	}
	after, err := a.balances(a.after, d.after, currency)
	if err != nil {
		return nil, err
	}
	deltas := map[account]int64{}
	for _, b := range before {
		deltas[account{b.MemberID, a.before.Settle}] -= b.Net
	}
	for _, b := range after {
		deltas[account{b.MemberID, a.after.Settle}] += b.Net
	}
	keys := slices.SortedFunc(maps.Keys(deltas), func(x, y account) int {
		return cmp.Or(cmp.Compare(x.id, y.id), cmp.Compare(x.currency, y.currency))
	})
	out := []core.Data{}
	for _, k := range keys {
		n := deltas[k]
		if n == 0 {
			continue
		}
		// Each operand is JSON-safe, so subtraction fits int64 but can
		// still exceed the wire range.
		if n < -fields.MaxAmount || n > fields.MaxAmount {
			return nil, core.Rule("amount_out_of_range")
		}
		out = append(out, core.Data{"member_id": k.id, "delta": core.Data{"amount": n, "currency": k.currency}})
	}
	return out, nil
}
