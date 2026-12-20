package calc

import (
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func exampleInput(expenses ...Expense) Input {
	return Input{
		Members: []Member{{"a", 1, "active"}, {"b", 2, "active"}, {"c", 3, "active"}, {"d", 4, "active"}},
		Settle:  "CNY", Rates: exampleRates(), Expenses: expenses,
	}
}

func shared(m Money) Expense {
	return Expense{
		Amount: m, Payers: []Payer{{"a", m.Amount}},
		Split: Split{"equal", []Part{{MemberID: "a"}, {MemberID: "b"}}},
	}
}

func requireBalances(t *testing.T, in Input, want ...Balance) {
	t.Helper()
	got, err := Balances(in)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestBalanceExamplesFromFrontend(t *testing.T) {
	personal := shared(yen(5000))
	personal.Split = Split{"personal", []Part{{MemberID: "a"}}}
	euro := shared(Money{900, "EUR"})
	euro.Split.Parts = nil
	charged := shared(yen(10000))
	charged.Charged = new(cny(50000))
	exact := shared(cny(6000))
	exact.Split = Split{"exact", []Part{{MemberID: "a", Amount: 2000}, {MemberID: "b", Amount: 2500}, {MemberID: "c", Amount: 1500}}}
	foreign := exact
	foreign.Amount = yen(6000)
	two := shared(cny(10000))
	two.Payers = []Payer{{"a", 7000}, {"b", 3000}}
	for _, tc := range []struct {
		name     string
		expenses []Expense
		a, b, c  Balance
	}{
		{"personal and missing rate", []Expense{personal, euro},
			Balance{MemberID: "a"}, Balance{MemberID: "b"}, Balance{MemberID: "c"}},
		{"charged", []Expense{charged},
			Balance{"a", 50000, 25000, 25000, 0}, Balance{"b", 0, 25000, -25000, 0}, Balance{MemberID: "c"}},
		{"exact", []Expense{exact},
			Balance{"a", 6000, 2000, 4000, 0}, Balance{"b", 0, 2500, -2500, 0}, Balance{"c", 0, 1500, -1500, 0}},
		{"converted exact", []Expense{foreign},
			Balance{"a", 29100, 9700, 19400, 0}, Balance{"b", 0, 12125, -12125, 0}, Balance{"c", 0, 7275, -7275, 0}},
		{"two payers", []Expense{two},
			Balance{"a", 7000, 5000, 2000, 0}, Balance{"b", 3000, 5000, -2000, 0}, Balance{MemberID: "c"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireBalances(t, exampleInput(tc.expenses...), tc.a, tc.b, tc.c, Balance{MemberID: "d"})
		})
	}
}

func TestRefundReducesEffectivePaidAndOwedOnlyWhenReceived(t *testing.T) {
	for _, tc := range []struct {
		status                    string
		effective, share, pending int64
	}{
		{"pending_customs", 106700, 53350, 9700},
		{"customs_confirmed", 106700, 53350, 9700},
		{"failed", 106700, 53350, 0},
		{"refunded", 97970, 48985, 0},
	} {
		t.Run(tc.status, func(t *testing.T) {
			e := shared(yen(22000))
			e.TaxRefund = &TaxRefund{Status: tc.status, EstimatedRefund: yen(2000)}
			if tc.status == "refunded" {
				e.TaxRefund.Refunded = new(yen(1800))
			}
			in := exampleInput(e)
			got, err := Effective(e, in.Settle, in.Rates)
			if err != nil || got == nil || *got != cny(tc.effective) {
				t.Fatalf("got %v, %v, want %d", got, err, tc.effective)
			}
			requireBalances(t, in,
				Balance{"a", tc.effective, tc.share, tc.share, tc.pending},
				Balance{"b", 0, tc.share, -tc.share, 0},
				Balance{MemberID: "c"}, Balance{MemberID: "d"})
		})
	}
}

func TestTwoPayersReceivePendingAndNegativeRefundShares(t *testing.T) {
	e := shared(yen(100))
	e.Charged = new(cny(8))
	e.Payers = []Payer{{"b", 30}, {"a", 70}}
	e.TaxRefund = &TaxRefund{Status: "pending_customs", EstimatedRefund: yen(4)}
	in := exampleInput(e)
	in.Members = in.Members[:2]
	// Pending 19 fen are split 14 / 5. A 19 fen credit against 8
	// leaves a negative cost of 11, split -8 / -3 and owed -6 / -5.
	requireBalances(t, in, Balance{"a", 6, 4, 2, 14}, Balance{"b", 2, 4, -2, 5})
	e.TaxRefund.Status = "refunded"
	e.TaxRefund.Refunded = new(yen(4))
	requireBalances(t, in, Balance{"a", -8, -6, -2, 0}, Balance{"b", -3, -5, 2, 0})
	delete(in.Rates, "JPY")
	requireBalances(t, in, Balance{"a", 6, 4, 2, 0}, Balance{"b", 2, 4, -2, 0})
}

func TestBalanceRevaluesAtCurrentRateAndSkipsPersonalRefunds(t *testing.T) {
	personal := shared(yen(5000))
	personal.Split = Split{Mode: "personal"}
	personal.TaxRefund = &TaxRefund{Status: "customs_confirmed", EstimatedRefund: yen(500)}
	in := exampleInput(personal, shared(yen(1)))
	in.Members = in.Members[:2]
	requireBalances(t, in, Balance{"a", 5, 3, 2, 0}, Balance{"b", 0, 2, -2, 0})
	in.Rates["JPY"] = "0.06"
	requireBalances(t, in, Balance{"a", 6, 3, 3, 0}, Balance{"b", 0, 3, -3, 0})
	delete(in.Rates, "JPY")
	requireBalances(t, in, Balance{MemberID: "a"}, Balance{MemberID: "b"})
}

func TestBalanceKeepsFormerMemberInHistoricalSplitAndExcludesFromDefault(t *testing.T) {
	in := exampleInput(shared(cny(10)))
	in.Members = []Member{{"c", 3, "active"}, {"b", 2, "left"}, {"a", 1, "active"}}
	requireBalances(t, in, Balance{MemberID: "c"}, Balance{"b", 0, 5, -5, 0}, Balance{"a", 10, 5, 5, 0})
	in.Expenses[0].Split.Parts = nil
	requireBalances(t, in, Balance{"c", 0, 5, -5, 0}, Balance{MemberID: "b"}, Balance{"a", 10, 5, 5, 0})
}

func TestOnlyConfirmedTransfersMoveNet(t *testing.T) {
	in := exampleInput(shared(cny(100)))
	in.Members = in.Members[:2]
	in.Transfers = []Transfer{{"b", "a", cny(20), "sent"}}
	requireBalances(t, in, Balance{"a", 100, 50, 50, 0}, Balance{"b", 0, 50, -50, 0})
	in.Transfers[0].Status = "confirmed"
	requireBalances(t, in, Balance{"a", 100, 50, 30, 0}, Balance{"b", 0, 50, -30, 0})
	in.Transfers = append(in.Transfers, Transfer{"b", "a", cny(30), "confirmed"})
	requireBalances(t, in, Balance{"a", 100, 50, 0, 0}, Balance{"b", 0, 50, 0, 0})
}

func TestBalancesRejectOutOfRangeFieldsWithoutPartialResults(t *testing.T) {
	full := shared(cny(fields.MaxAmount))
	owed := full
	owed.Split = Split{"subset", []Part{{MemberID: "a"}}}
	one := shared(cny(1))
	one.Payers = []Payer{{"b", 1}}
	pending := one
	pending.TaxRefund = &TaxRefund{Status: "pending_customs", EstimatedRefund: cny(fields.MaxAmount)}
	net := exampleInput()
	net.Transfers = []Transfer{{"b", "a", cny(fields.MaxAmount), "confirmed"}, {"b", "a", cny(1), "confirmed"}}
	charge := shared(yen(fields.MaxAmount))
	charge.Charged = new(cny(1))
	charge.TaxRefund = &TaxRefund{Status: "refunded", Refunded: new(yen(fields.MaxAmount))}
	estimate := charge
	estimate.TaxRefund = &TaxRefund{Status: "customs_confirmed", EstimatedRefund: yen(fields.MaxAmount)}
	for name, in := range map[string]Input{
		"paid":                exampleInput(full, shared(cny(1))),
		"owed":                exampleInput(owed, one),
		"net":                 net,
		"pending":             exampleInput(pending, pending),
		"conversion":          exampleInput(shared(yen(fields.MaxAmount))),
		"refund conversion":   exampleInput(charge),
		"estimate conversion": exampleInput(estimate),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Balances(in)
			requireRangeError(t, err)
			if got != nil {
				t.Fatalf("partial balances: %v", got)
			}
		})
	}
}

func TestBalancesCheckFinalTotalsAfterOffsettingCredits(t *testing.T) {
	full := shared(cny(fields.MaxAmount))
	credit := shared(yen(2))
	credit.Charged = new(cny(4))
	credit.TaxRefund = &TaxRefund{Status: "refunded", Refunded: new(yen(1))}
	in := exampleInput(full, shared(cny(1)), credit)
	in.Members = in.Members[:2]
	want := []Balance{{"a", fields.MaxAmount, 4503599627370496, 4503599627370495, 0}, {"b", 0, 4503599627370495, -4503599627370495, 0}}
	requireBalances(t, in, want...)
	slices.Reverse(in.Expenses)
	requireBalances(t, in, want...)
}
