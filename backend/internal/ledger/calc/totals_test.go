package calc

import (
	"math/big"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestCheckTotalsRejectsOverflowInAnyPosition(t *testing.T) {
	lower, upper := big.NewInt(-fields.MaxAmount), big.NewInt(fields.MaxAmount)
	if err := CheckTotals(lower, new(big.Int), upper); err != nil {
		t.Fatal(err)
	}
	huge := new(big.Int).Lsh(big.NewInt(1), 90)
	for _, outside := range []*big.Int{big.NewInt(fields.MaxAmount + 1), big.NewInt(-fields.MaxAmount - 1), huge, new(big.Int).Neg(huge)} {
		requireRangeError(t, CheckTotals(lower, outside, upper))
	}
}

func TestAmountsKeepsIndependentRefundWhenPurchaseRateMissing(t *testing.T) {
	e := Expense{Amount: Money{Amount: 200, Currency: "EUR"}, TaxRefund: &TaxRefund{
		Status: "pending_customs", EstimatedRefund: Money{Amount: 5, Currency: "JPY"},
	}}
	cost, pending, err := Amounts(e, "CNY", Rates{"JPY": "0.05"})
	if err != nil || cost != nil || pending == nil || *pending != cny(25) {
		t.Fatal("lost independently priced refund")
	}
	e.TaxRefund.EstimatedRefund = yen(fields.MaxAmount)
	_, _, err = Amounts(e, "CNY", Rates{"JPY": "100"})
	requireRangeError(t, err)
}
