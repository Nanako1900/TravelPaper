package calc

import (
	"math/big"
	"regexp"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"golang.org/x/text/currency"
)

var plainDecimal = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// Restrict Rat's syntax to the non-negative decimal strings used by the
// ledger. In particular, a fraction, exponent or signed rate is unusable.
func decimal(s string) *big.Rat {
	s = strings.TrimSpace(s)
	if !plainDecimal.MatchString(s) {
		return nil
	}
	r, _ := new(big.Rat).SetString(s)
	return r
}

// CurrencyDigits returns the number of decimal places used by the ledger
// for both conversions and exports.
func CurrencyDigits(code string) (int, bool) {
	u, err := currency.ParseISO(code)
	if err != nil {
		return 0, false
	}
	digits, _ := currency.Standard.Rounding(u)
	// Match frontend currencyDecimals (Intl.NumberFormat, ICU 78) where
	// the currency data in x/text v0.45 still has different minor units.
	switch code {
	case "AMD", "GYD", "MNT", "MUR", "RSD", "TZS", "UZS":
		digits = 2
	case "HUF":
		digits = 0
	}
	return digits, true
}

func unitScale(code string) *big.Int {
	digits, ok := CurrencyDigits(code)
	if !ok {
		return nil
	}
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
}

// round divides by a positive denominator, rounding halves away from zero.
func round(num, den *big.Int) *big.Int {
	q, r := new(big.Int), new(big.Int)
	q.QuoRem(num, den, r)
	if r.Lsh(r.Abs(r), 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(int64(num.Sign())))
	}
	return q
}

func inRange(n int64) bool {
	return -fields.MaxAmount <= n && n <= fields.MaxAmount
}

// CheckTotals applies the exact JSON integer range to completed sums only.
// Large intermediate totals may still be offset by a refund or transfer.
func CheckTotals(totals ...*big.Int) error {
	for _, n := range totals {
		if !n.IsInt64() || !inRange(n.Int64()) {
			return core.Rule("amount_out_of_range")
		}
	}
	return nil
}

// Convert rounds only once, after applying both minor-unit scales and the
// agreed rate. A missing or unusable rate leaves the amount unknown.
func Convert(m Money, settle string, rates Rates) (*Money, error) {
	if !inRange(m.Amount) {
		return nil, core.Rule("amount_out_of_range")
	}
	if m.Currency == settle {
		return &m, nil
	}
	rate := decimal(rates[m.Currency])
	if rate == nil || rate.Sign() == 0 {
		return nil, nil
	}
	from, to := unitScale(m.Currency), unitScale(settle)
	if from == nil || to == nil {
		return nil, nil
	}
	num := new(big.Int).Mul(big.NewInt(m.Amount), rate.Num())
	num.Mul(num, to)
	den := new(big.Int).Mul(rate.Denom(), from)
	amount := round(num, den)
	if err := CheckTotals(amount); err != nil {
		return nil, err
	}
	return &Money{Amount: amount.Int64(), Currency: settle}, nil
}

// Effective values the purchase and any received refund independently.
// An actual charge remains known while a refund awaits its own rate.
func Effective(e Expense, settle string, rates Rates) (*Money, error) {
	return effective(e, settle, rates, true)
}

// Amounts checks the purchase and expected refund independently. Even
// when a purchase lacks a rate, an outstanding refund may still be known.
func Amounts(e Expense, settle string, rates Rates) (cost, pending *Money, err error) {
	cost, err = Effective(e, settle, rates)
	if err == nil {
		pending, err = PendingRefund(e, settle, rates)
	}
	return cost, pending, err
}

// FullyPriced requires the purchase and any received refund to be included.
// A pending estimate has no effect on the current cost.
func FullyPriced(e Expense, settle string, rates Rates) bool {
	_, ok := CompleteCost(e, settle, rates)
	return ok
}

// CompleteCost excludes provisional charges when a received refund
// cannot yet be converted. Use it when there is no partial-total indicator.
func CompleteCost(e Expense, settle string, rates Rates) (int64, bool) {
	cost, err := effective(e, settle, rates, false)
	if err != nil || cost == nil {
		return 0, false
	}
	return cost.Amount, true
}

func effective(e Expense, settle string, rates Rates, allowPartial bool) (*Money, error) {
	purchase := e.Amount
	charged := e.Charged != nil && e.Charged.Currency == settle
	if charged {
		purchase = *e.Charged
	}
	cost, err := Convert(purchase, settle, rates)
	if err != nil || cost == nil {
		return nil, err
	}
	tr := e.TaxRefund
	if tr == nil || tr.Status != "refunded" || tr.Refunded == nil {
		return cost, nil
	}
	back, err := Convert(*tr.Refunded, settle, rates)
	if err == nil && back == nil && charged && allowPartial {
		return cost, nil
	}
	if err != nil || back == nil {
		return nil, err
	}
	cost.Amount -= back.Amount
	if !inRange(cost.Amount) {
		return nil, core.Rule("amount_out_of_range")
	}
	return cost, nil
}

// PendingRefund returns the estimated outstanding amount in settlement units.
func PendingRefund(e Expense, settle string, rates Rates) (*Money, error) {
	tr := e.TaxRefund
	if tr == nil || (tr.Status != "pending_customs" && tr.Status != "customs_confirmed") {
		return nil, nil
	}
	return Convert(tr.EstimatedRefund, settle, rates)
}

// EstimateRefund truncates price × rate / (1 + rate) in the original currency.
func EstimateRefund(included Money, rate string) *Money {
	return taxPart(included, rate, true)
}

// TaxExcluded truncates price / (1 + rate) independently. Subtracting the
// truncated refund instead would overstate some store-day totals by a unit.
func TaxExcluded(included Money, rate string) *Money {
	return taxPart(included, rate, false)
}

func taxPart(included Money, rate string, tax bool) *Money {
	r := decimal(rate)
	if r == nil || !inRange(included.Amount) {
		return nil
	}
	factor := r.Denom()
	if tax {
		factor = r.Num()
	}
	num := new(big.Int).Mul(big.NewInt(included.Amount), factor)
	den := new(big.Int).Add(r.Denom(), r.Num())
	included.Amount = num.Quo(num, den).Int64()
	return &included
}
