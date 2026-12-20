package ledger

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
	"github.com/Nanako1900/TravelPaper/backend/internal/rules"
)

type passport struct {
	id                  string
	expenses            []core.Data
	estimated, refunded sum
}

// TaxRefunds lists every visible purchase. Only amounts in the local
// currency contribute to the totals. There is no exchange-rate guess.
func TaxRefunds(v *changes.View) (core.Data, error) {
	rows, err := expenses.List(v, core.Data{"tax_refund": "any"})
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	data := v.Book().Data
	cur := data.String("local_currency")
	amounts := map[string]*sum{"pending_customs": {}, "customs_confirmed": {}, "refunded": {}}
	groups := map[string]*passport{}
	for _, row := range rows {
		tr := core.Object(row["tax_refund"])
		id := tr.String("passport_member_id")
		group := groups[id]
		if group == nil {
			group = &passport{id: id}
			groups[id] = group
		}
		group.expenses = append(group.expenses, row)
		status := tr.String("status")
		if status == "failed" {
			continue
		}
		est := model.Money(tr["estimated_refund"])
		if est.Currency == cur {
			group.estimated.add(est.Amount)
		}
		if status == "refunded" {
			back := model.Money(tr["refunded"])
			if back.Currency == cur {
				group.refunded.add(back.Amount)
				amounts[status].add(back.Amount)
			}
		} else if est.Currency == cur {
			amounts[status].add(est.Amount)
		}
	}
	totals := core.Data{}
	for key, a := range amounts {
		n, e := a.checked()
		if e != nil {
			return nil, e
		}
		totals[key] = money(n, cur)
	}
	ordered := make([]core.Data, 0, len(groups))
	for _, m := range model.Members(v) {
		g := groups[m.ID]
		if g == nil {
			continue
		}
		est, e := g.estimated.checked()
		if e != nil {
			return nil, e
		}
		back, e := g.refunded.checked()
		if e != nil {
			return nil, e
		}
		ordered = append(ordered, core.Data{"passport_member_id": g.id, "expenses": g.expenses, "estimated": money(est, cur), "refunded": money(back, cur)})
	}
	return core.Data{"totals": totals, "groups": ordered, "departure_date": data["end_date"], "rules": rules.Japan().Country}, nil
}
