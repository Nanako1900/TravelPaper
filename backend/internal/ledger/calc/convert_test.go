package calc

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func yen(amount int64) Money { return Money{Amount: amount, Currency: "JPY"} }
func cny(amount int64) Money { return Money{Amount: amount, Currency: "CNY"} }

func exampleRates() Rates { return Rates{"JPY": "0.0485", "USD": "7.1234"} }

func requireRangeError(t *testing.T, err error) {
	t.Helper()
	e, ok := errors.AsType[*core.Error](err)
	if !ok || e.Code != core.RuleViolation || e.Rule != "amount_out_of_range" {
		t.Fatalf("expected rule_violation amount_out_of_range, got %+v", e)
	}
}

// The first three cases match frontend/src/features/ledger/engine/engine.test.ts.
func TestConvertRoundsOnceInSettlementUnits(t *testing.T) {
	for _, tc := range []struct {
		from Money
		rate string
		want Money
	}{
		{yen(13200), "0.0485", cny(64020)},
		{yen(1), "0.0485", cny(5)},
		{Money{2500, "USD"}, "7.1234", cny(17809)},
		{Money{-2500, "USD"}, "7.1234", cny(-17809)},
		{Money{499, "KWD"}, "1", yen(0)},
		{Money{500, "KWD"}, "1", yen(1)},
		{Money{-499, "KWD"}, "1", yen(0)},
		{Money{-500, "KWD"}, "1", yen(-1)},
		{Money{500, "KWD"}, "1.2345", cny(62)},
		{Money{50, "CLF"}, "1", cny(1)},
		{yen(1), " 0007.500 ", Money{7500, "KWD"}},
		{cny(-100), "100", cny(-100)},
		{Money{fields.MaxAmount, "USD"}, "0.999999999999", cny(9007199254731984)},
		{Money{-fields.MaxAmount, "USD"}, "1", cny(-fields.MaxAmount)},
	} {
		got, err := Convert(tc.from, tc.want.Currency, Rates{tc.from.Currency: tc.rate})
		if err != nil || got == nil || *got != tc.want {
			t.Errorf("%v at %q = %v, %v, want %v", tc.from, tc.rate, got, err, tc.want)
		}
	}
}

func TestConvertMatchesIntlMinorUnits(t *testing.T) {
	// One unit at parity for currencies where ICU 78 and x/text v0.45 differ.
	for _, code := range []string{"AMD", "GYD", "MNT", "MUR", "RSD", "TZS", "UZS", "HUF"} {
		want := Money{100, code}
		if code == "HUF" {
			want.Amount = 1
		}
		got, err := Convert(yen(1), code, Rates{"JPY": "1"})
		if err != nil || got == nil || *got != want {
			t.Errorf("%s = %v, %v, want %v", code, got, err, want)
		}
	}
}

func TestConvertMissingAndUnusableRatesStayUnknown(t *testing.T) {
	if got, err := Convert(Money{100, "EUR"}, "CNY", exampleRates()); err != nil || got != nil {
		t.Fatalf("missing EUR rate: %v, %v", got, err)
	}
	for _, s := range []string{"", " ", "0", "0.000", "0/1", "1/2", "-1", "+1", "1e4", "1.", ".1", "1.2.3", "1_000"} {
		if got, err := Convert(yen(1), "CNY", Rates{"JPY": s}); err != nil || got != nil {
			t.Errorf("rate %q: %v, %v", s, got, err)
		}
	}
}

func TestConvertDoesNotGuessUnknownCurrencyScale(t *testing.T) {
	for _, tc := range []struct{ from, to string }{{"ZZZ", "JPY"}, {"JPY", "ZZZ"}} {
		got, err := Convert(Money{1, tc.from}, tc.to, Rates{tc.from: "1"})
		if err != nil || got != nil {
			t.Errorf("%s to %s: got %v, %v", tc.from, tc.to, got, err)
		}
	}
}

func TestConvertRejectsAmountsOutsideWireRange(t *testing.T) {
	for _, tc := range []struct {
		m    Money
		rate string
	}{
		{cny(fields.MaxAmount + 1), ""},
		{Money{fields.MaxAmount, "USD"}, "1.000000000001"},
		{Money{-fields.MaxAmount, "USD"}, "1.000000000001"},
		// The exact result is 2^64, which would wrap to zero if narrowed first.
		{Money{100000000, "USD"}, "184467440737.09551616"},
	} {
		got, err := Convert(tc.m, "CNY", Rates{"USD": tc.rate})
		requireRangeError(t, err)
		if got != nil {
			t.Errorf("partial result: %v", got)
		}
	}
}

func TestEffectiveConvertsChargeAndRefundIndependently(t *testing.T) {
	refund := &TaxRefund{Status: "refunded", Refunded: new(yen(1))}
	for _, tc := range []struct {
		name    string
		charged *Money
		refund  *TaxRefund
		rates   Rates
		want    *Money
	}{
		{"agreed", nil, nil, exampleRates(), new(cny(19))},
		{"charged", new(cny(42)), nil, exampleRates(), new(cny(42))},
		{"foreign charge", new(yen(42)), nil, exampleRates(), new(cny(19))},
		{"no rate needed", new(cny(42)), nil, nil, new(cny(42))},
		{"no purchase rate", nil, nil, nil, nil},
		{"no refund rate", new(cny(42)), refund, nil, new(cny(42))},
		{"no rate or usable charge", new(yen(42)), refund, nil, nil},
		// 4 JPY and 1 JPY round to 19 and 5 fen. Rounding 3 JPY would give 15.
		{"independent rounding", nil, refund, exampleRates(), new(cny(14))},
		{"refund exceeds charge", new(cny(1)), refund, exampleRates(), new(cny(-4))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := Expense{Amount: yen(4), Charged: tc.charged, TaxRefund: tc.refund}
			original := core.Clone(e)
			got, err := Effective(e, "CNY", tc.rates)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, %v, want %v", got, err, tc.want)
			}
			if got != nil {
				got.Amount++
			}
			if !reflect.DeepEqual(e, original) {
				t.Fatal("expense modified by calculation or aliased by result")
			}
		})
	}
}

func TestEffectiveRejectsSignedDifferenceBelowWireLimit(t *testing.T) {
	e := Expense{Amount: cny(-fields.MaxAmount), TaxRefund: &TaxRefund{Status: "refunded", Refunded: new(cny(1))}}
	got, err := Effective(e, "CNY", nil)
	requireRangeError(t, err)
	if got != nil {
		t.Fatalf("partial result: %v", got)
	}
}

func TestPendingRefundRequiresOpenStatusAndRate(t *testing.T) {
	for _, tc := range []struct {
		status string
		rates  Rates
		want   *Money
	}{
		{"pending_customs", exampleRates(), new(cny(9700))},
		{"customs_confirmed", exampleRates(), new(cny(9700))},
		{"pending_customs", nil, nil},
		{"failed", exampleRates(), nil},
		{"refunded", exampleRates(), nil},
	} {
		tr := TaxRefund{Status: tc.status, EstimatedRefund: yen(2000)}
		if tc.status == "refunded" {
			tr.Refunded = new(yen(1800))
		}
		got, err := PendingRefund(Expense{TaxRefund: &tr}, "CNY", tc.rates)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, %v, want %v", tc.status, got, err, tc.want)
		}
	}
	if got, err := PendingRefund(Expense{}, "CNY", exampleRates()); got != nil || err != nil {
		t.Fatalf("no refund: %v, %v", got, err)
	}
}

func TestTaxPartsTruncateSeparately(t *testing.T) {
	for _, tc := range []struct {
		price            int64
		rate             string
		refund, excluded int64
	}{
		{22000, "0.10", 2000, 20000},
		{4620, "0.10", 420, 4200},
		{1080, "0.08", 80, 1000},
		{1000, "0.10", 90, 909},
		{5499, "0.10", 499, 4999},
		{5500, "0.10", 500, 5000},
		{7500, "0", 0, 7500},
		{fields.MaxAmount, "0.08", 667199944795628, 8339999309945362},
	} {
		refund := EstimateRefund(yen(tc.price), tc.rate)
		base := TaxExcluded(yen(tc.price), tc.rate)
		if refund == nil || *refund != yen(tc.refund) || base == nil || *base != yen(tc.excluded) {
			t.Errorf("%d at %q returned %v, %v, want %d and %d", tc.price, tc.rate, refund, base, tc.refund, tc.excluded)
		}
	}
	for _, rate := range []string{"", "-0.1", "0.1e0", "10%"} {
		if EstimateRefund(yen(110), rate) != nil || TaxExcluded(yen(110), rate) != nil {
			t.Errorf("accepted invalid tax rate %q", rate)
		}
	}
}
