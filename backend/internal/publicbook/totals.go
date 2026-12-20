package publicbook

import (
	"math/big"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

func totals(v *changes.View, include core.Data, people int, result core.Data) {
	spend, tax := include.Bool("ledger"), include.Bool("tax_refunds")
	if !spend && !tax {
		return
	}
	var shared []core.Data
	for _, row := range v.List("expense") {
		// View already excludes account-private records. Also require a
		// known shared split before either report can use the row.
		switch core.Object(row.Data["split"]).String("mode") {
		case "equal", "subset", "shares", "exact":
			shared = append(shared, row.Data)
		}
	}
	if spend && people > 0 {
		result["spending"] = spending(shared, result.String("settle_currency"), model.Rates(v), int64(people))
	}
	if tax {
		result["tax_refunds"] = refunds(shared, result.String("local_currency"))
	}
}

// Match the ledger's exact accumulators: a refund may offset a temporary
// overflow. Enforce the wire range on the final sums, including categories.
type sums map[string]*big.Int

func (s sums) add(key string, n int64) {
	if s[key] == nil {
		s[key] = new(big.Int)
	}
	s[key].Add(s[key], big.NewInt(n))
}

func (s sums) read(key string) (int64, bool) {
	n := s[key]
	if n == nil {
		return 0, true
	}
	return n.Int64(), n.IsInt64() && n.Int64() >= -fields.MaxAmount && n.Int64() <= fields.MaxAmount
}

func money(amount int64, currency string) core.Data {
	return core.Data{"amount": amount, "currency": currency}
}

func validMoney(raw any, currency string, minimum int64) bool {
	d := core.Object(raw)
	return fields.Currency(currency) && d.String("currency") == currency && fields.Integer(d["amount"], minimum, fields.MaxAmount)
}

func effective(d core.Data, settle string, rates calc.Rates) (int64, bool) {
	cur := core.Object(d["amount"]).String("currency")
	if !itemType(d.String("category")) || !validMoney(d["amount"], cur, 1) ||
		d["charged"] != nil && !validMoney(d["charged"], settle, 1) {
		return 0, false
	}
	if tr := core.Object(d["tax_refund"]); d["tax_refund"] != nil {
		switch tr.String("status") {
		case "pending_customs", "customs_confirmed", "failed":
		case "refunded":
			if !validMoney(tr["refunded"], cur, 0) {
				return 0, false
			}
			// Members can see a provisional charge and the missing rate.
			// The public projection has no such indicator. Publish only a
			// complete total, even when the charge alone is known.
			if back, err := calc.Convert(model.Money(tr["refunded"]), settle, rates); err != nil || back == nil {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	cost, err := calc.Effective(model.Expense(d), settle, rates)
	if err != nil || cost == nil {
		return 0, false
	}
	return cost.Amount, true
}

func spending(rows []core.Data, settle string, rates calc.Rates, people int64) any {
	values := sums{}
	for _, d := range rows {
		cost, ok := effective(d, settle, rates)
		if !ok {
			// There is no field in PublicSpending to mark a partial total
			// when a purchase or a received refund lacks an exchange rate.
			return nil
		}
		values.add("total", cost)
		values.add(d.String("category"), cost)
	}
	total, ok := values.read("total")
	if !ok {
		return nil
	}
	categories := []core.Data{}
	for _, category := range itemTypes {
		n, valid := values.read(category)
		if !valid {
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

// As in ledger.TaxRefunds, use estimates until receipt, actual amounts
// afterwards, and only the book's local currency. No exchange rate is needed.
func refunds(rows []core.Data, local string) any {
	values := sums{}
	for _, d := range rows {
		if d["tax_refund"] == nil {
			continue
		}
		tr := core.Object(d["tax_refund"])
		status := tr.String("status")
		var value any
		switch status {
		case "failed":
			continue
		case "pending_customs", "customs_confirmed":
			value = tr["estimated_refund"]
		case "refunded":
			value = tr["refunded"]
		default:
			return nil
		}
		cur := core.Object(d["amount"]).String("currency")
		if !validMoney(value, cur, 0) {
			return nil
		}
		if cur == local {
			values.add(status, model.Money(value).Amount)
		}
	}
	result := core.Data{}
	for _, status := range []string{"pending_customs", "customs_confirmed", "refunded"} {
		n, ok := values.read(status)
		if !ok {
			return nil
		}
		result[status] = money(n, local)
	}
	return result
}
