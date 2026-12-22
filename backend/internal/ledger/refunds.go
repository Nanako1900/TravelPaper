package ledger

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
	"github.com/Nanako1900/TravelPaper/backend/internal/rules"
)

type passport struct {
	expenses            []core.Data
	estimated, refunded sum
}

// Retain the original local-currency breakdown. A received purchase keeps
// its estimate in the passport group and uses its actual amount in totals.
func (g *passport) add(row core.Data, cur string, amounts *Totals) {
	g.expenses = append(g.expenses, row)
	tr := core.Object(row["tax_refund"])
	status := tr.String("status")
	if status == "failed" {
		return
	}
	value := model.Money(tr["estimated_refund"])
	if value.Currency == cur {
		g.estimated.add(value.Amount)
	}
	if status == "refunded" {
		value = model.Money(tr["refunded"])
		if value.Currency == cur {
			g.refunded.add(value.Amount)
		}
	}
	if value.Currency == cur {
		amounts.Add(status, value.Amount)
	}
}

// Refunds always includes the three reportable statuses, even with no purchases.
func (t Totals) Refunds(currency string) (core.Data, error) {
	out := core.Data{}
	for _, status := range []string{"pending_customs", "customs_confirmed", "refunded"} {
		n, err := t.Amount(status)
		if err != nil {
			return nil, err
		}
		out[status] = money(n, currency)
	}
	return out, nil
}

// TaxRefunds keeps local-currency totals by recorded status alongside
// the threshold-aware summary in the settlement currency.
func TaxRefunds(v *changes.View) (core.Data, error) {
	rows, err := expenses.List(v, core.Data{"tax_refund": "any"})
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	data := v.Book().Data
	in := calc.Input{Members: model.Members(v), Settle: data.String("settle_currency"), Rates: model.Rates(v)}
	refunds, err := summarizeRefunds(rows, in, v.Actor.MemberID)
	if err != nil {
		return nil, err
	}
	cur := data.String("local_currency")
	amounts := Totals{}
	groups := map[string]*passport{}
	for _, row := range rows {
		id := core.Object(row["tax_refund"]).String("passport_member_id")
		if groups[id] == nil {
			groups[id] = &passport{}
		}
		groups[id].add(row, cur, &amounts)
	}
	totals, err := amounts.Refunds(cur)
	if err != nil {
		return nil, err
	}
	ordered := make([]core.Data, 0, len(groups))
	for _, m := range in.Members {
		g := groups[m.ID]
		if g == nil {
			continue
		}
		if err := calc.CheckTotals(&g.estimated.Int, &g.refunded.Int); err != nil {
			return nil, err
		}
		ordered = append(ordered, core.Data{"passport_member_id": m.ID, "expenses": g.expenses, "estimated": money(g.estimated.Int64(), cur), "refunded": money(g.refunded.Int64(), cur)})
	}
	return core.Data{
		"totals": totals, "groups": ordered, "departure_date": data["end_date"],
		"rules": rules.Japan().Country, "refund_summary": refunds.summary(in.Settle),
	}, nil
}
