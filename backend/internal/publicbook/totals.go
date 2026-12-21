package publicbook

import (
	"math/big"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

func totals(v *changes.View, include core.Data, people int, result core.Data) {
	spend, tax := include.Bool("ledger") && people > 0, include.Bool("tax_refunds")
	if !spend && !tax {
		return
	}
	settle, local := result.String("settle_currency"), result.String("local_currency")
	var rates calc.Rates
	if spend {
		rates = model.Rates(v)
	}
	var costs, refunds ledger.Totals
	for _, row := range v.List("expense") {
		d := row.Data
		// The view excludes private rows. Both reports also require a known shared split.
		switch core.Object(d["split"]).String("mode") {
		case "equal", "subset", "shares", "exact":
		default:
			continue
		}
		cur := core.Object(d["amount"]).String("currency")
		if d["tax_refund"] != nil {
			tr := core.Object(d["tax_refund"])
			status := tr.String("status")
			switch status {
			case "pending_customs", "customs_confirmed":
				// A bad estimate only invalidates the refund report.
				tax = tax && addRefund(&refunds, status, tr["estimated_refund"], cur, local)
			case "refunded":
				if !addRefund(&refunds, status, tr["refunded"], cur, local) {
					return
				}
			case "failed":
			default:
				return
			}
		}
		if spend {
			spend = addCost(&costs, d, cur, settle, rates)
		}
	}
	if spend {
		result["spending"] = spending(costs, settle, int64(people))
	}
	if tax {
		if data, err := refunds.Refunds(local); err == nil {
			result["tax_refunds"] = data
		}
	}
}

func money(amount int64, currency string) core.Data {
	return core.Data{"amount": amount, "currency": currency}
}

func validMoney(raw any, currency string, minimum int64) bool {
	d := core.Object(raw)
	return fields.Currency(currency) && d.String("currency") == currency && fields.Integer(d["amount"], minimum, fields.MaxAmount)
}

func addRefund(values *ledger.Totals, status string, raw any, cur, local string) bool {
	if !validMoney(raw, cur, 0) {
		return false
	}
	if cur == local {
		values.Add(status, model.Money(raw).Amount)
	}
	return true
}

// Public spending cannot signal a missing rate or a partial refund.
func addCost(values *ledger.Totals, d core.Data, cur, settle string, rates calc.Rates) bool {
	if !fields.Category(d.String("category")) || !validMoney(d["amount"], cur, 1) ||
		d["charged"] != nil && !validMoney(d["charged"], settle, 1) {
		return false
	}
	cost, ok := calc.CompleteCost(model.Expense(d), settle, rates)
	if ok {
		values.Add("total", cost)
		values.Add(d.String("category"), cost)
	}
	return ok
}

func spending(values ledger.Totals, settle string, people int64) any {
	total, err := values.Amount("total")
	if err != nil {
		return nil
	}
	categories := []core.Data{}
	for _, category := range fields.Categories() {
		n, e := values.Amount(category)
		if e != nil {
			return nil
		}
		if n != 0 {
			categories = append(categories, core.Data{"category": category, "actual": money(n, settle)})
		}
	}
	// Euclidean division by a positive count floors even a net refund.
	each := new(big.Int).Div(big.NewInt(total), big.NewInt(people)).Int64()
	return core.Data{"total": money(total, settle), "per_person": money(each, settle), "by_category": categories}
}
