// Package model adapts validated, viewer-scoped records to the ledger engine.
// It contains neither write permissions nor presentation rules.
package model

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

// Members includes departed members so existing allocations stay intact.
func Members(v *changes.View) []calc.Member {
	rows := members.Ordered(v, false)
	out := make([]calc.Member, len(rows))
	for i, row := range rows {
		order, _ := core.Int64(row.Data["order"])
		out[i] = calc.Member{ID: row.ID, Order: order, Status: row.Data.String("status")}
	}
	return out
}

// Active selects members for newly created equal splits.
func Active(members []calc.Member) []string { return calc.Active(members) }

// Rates reads the current agreements for this book.
func Rates(v *changes.View) calc.Rates {
	rates := calc.Rates{}
	for _, r := range v.List("rate") {
		rates[r.Data.String("currency")] = r.Data.String("rate")
	}
	return rates
}

// Money and Expense take records after validation. Callers must not use
// these helpers to parse untrusted command payloads.
func Money(value any) calc.Money {
	d := core.Object(value)
	n, _ := core.Int64(d["amount"])
	return calc.Money{Amount: n, Currency: d.String("currency")}
}

func optionalMoney(value any) *calc.Money {
	if value == nil {
		return nil
	}
	m := Money(value)
	return &m
}

// Expense keeps the exact original weights from a validated record.
func Expense(d core.Data) calc.Expense {
	split := core.Object(d["split"])
	e := calc.Expense{Amount: Money(d["amount"]), Charged: optionalMoney(d["charged"]), Split: calc.Split{Mode: split.String("mode")}}
	payers, _ := d["payers"].([]any)
	for _, raw := range payers {
		p := core.Object(raw)
		n, _ := core.Int64(p["amount"])
		e.Payers = append(e.Payers, calc.Payer{MemberID: p.String("member_id"), Amount: n})
	}
	parts, _ := split["parts"].([]any)
	for _, raw := range parts {
		p := core.Object(raw)
		n, _ := core.Int64(p["amount"])
		shares, _ := core.Int64(p["shares"])
		e.Split.Parts = append(e.Split.Parts, calc.Part{MemberID: p.String("member_id"), Amount: n, Shares: shares})
	}
	if tr := core.Object(d["tax_refund"]); tr != nil {
		e.TaxRefund = &calc.TaxRefund{Status: tr.String("status"), EstimatedRefund: Money(tr["estimated_refund"]), Refunded: optionalMoney(tr["refunded"])}
	}
	return e
}

// Input uses one authorized view for all parts of the calculation.
func Input(v *changes.View) calc.Input {
	in, _ := InputAndRefunds(v)
	return in
}

// InputAndRefunds retains the receipt fields needed for store-day thresholds
// without fetching a second copy of all the viewer's expenses.
func InputAndRefunds(v *changes.View) (calc.Input, []core.Data) {
	in := calc.Input{Members: Members(v), Settle: v.Book().Data.String("settle_currency"), Rates: Rates(v)}
	var receipts []core.Data
	for _, r := range v.List("expense") {
		e := Expense(r.Data)
		if (e.Split.Mode == "personal") != (r.PrivateTo != "") {
			continue
		}
		in.Expenses = append(in.Expenses, e)
		if e.TaxRefund != nil {
			receipts = append(receipts, r.Data)
		}
	}
	for _, r := range v.List("transfer") {
		d := r.Data
		in.Transfers = append(in.Transfers, calc.Transfer{From: d.String("from_member_id"), To: d.String("to_member_id"), Amount: Money(d["amount"]), Status: d.String("status")})
	}
	return in, receipts
}
