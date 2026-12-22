package ledger

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

type refundAmounts struct {
	inTransit, below sum
	missing, unknown int
}

func (a *refundAmounts) add(eligible bool, amount int64) {
	if eligible {
		a.inTransit.add(amount)
	} else {
		a.below.add(amount)
	}
}

func (a *refundAmounts) omitted(knownThreshold bool) {
	if knownThreshold {
		a.missing++
	} else {
		a.unknown++
	}
}

func (a *refundAmounts) render(cur string) core.Data {
	return core.Data{
		"in_transit": money(a.inTransit.Int64(), cur), "below_threshold": money(a.below.Int64(), cur),
		"missing_rate_count": a.missing, "unknown_threshold_count": a.unknown,
	}
}

type refundReport struct {
	shared, mine refundAmounts
	visible      sum    // All visible in-transit estimates, including other payers.
	byPayer      Totals // Shared in-transit estimates only.
}

func (r *refundReport) summary(cur string) core.Data {
	return core.Data{"shared": r.shared.render(cur), "mine": r.mine.render(cur)}
}

// Both reports use the same authorized receipts, regardless of their order.
// Determine thresholds before selecting payers, statuses or convertible amounts.
func summarizeRefunds(rows []core.Data, in calc.Input, viewer string) (*refundReport, error) {
	days := expenses.StoreDays{}
	for _, d := range rows {
		days.Add(d)
	}
	r := &refundReport{}
	for _, d := range rows {
		if err := r.purchase(d, days, in, viewer); err != nil {
			return nil, err
		}
	}
	if err := calc.CheckTotals(&r.shared.inTransit.Int, &r.shared.below.Int, &r.mine.inTransit.Int, &r.mine.below.Int); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *refundReport) purchase(d core.Data, days expenses.StoreDays, in calc.Input, viewer string) error {
	tr := core.Object(d["tax_refund"])
	shared, visible, known := true, true, true
	switch tr.String("status") {
	case "pending_customs":
		shared, visible, known = days.MeetsThreshold(tr)
	case "customs_confirmed":
		// Confirmation supersedes any store-day threshold.
	default:
		return nil
	}
	e := model.Expense(d)
	private := e.Split.Mode == "personal"
	var amount *calc.Money
	if known {
		var err error
		amount, err = calc.PendingRefund(e, in.Settle, in.Rates)
		if err != nil {
			return err
		}
	}
	if amount == nil {
		if !private {
			r.shared.omitted(known)
		}
		if private || slices.ContainsFunc(e.Payers, func(p calc.Payer) bool { return p.MemberID == viewer }) {
			r.mine.omitted(known)
		}
		return nil
	}
	if visible {
		r.visible.add(amount.Amount)
	}
	if private {
		// The owner keeps a personal purchase after reclaiming another name.
		r.mine.add(visible, amount.Amount)
		return nil
	}
	r.shared.add(shared, amount.Amount)
	for id, n := range calc.PaidShares(e, amount.Amount, in.Members) {
		if shared {
			r.byPayer.Add(id, n)
		}
		if id == viewer {
			r.mine.add(visible, n)
		}
	}
	return nil
}
