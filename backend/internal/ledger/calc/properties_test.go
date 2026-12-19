package calc

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Reproduce engine.test.ts's seeded cases. The state and interval products
// in these fixtures fit in int64, so both the update and scaling stay exact.
type sequence int64

func (s *sequence) pick(lo, hi int64) int64 {
	*s = (*s*1664525 + 1013904223) & (1<<32 - 1)
	return lo + int64(*s)*(hi-lo+1)>>32
}

func TestSeededAllocationsConserveTotalsAndSigns(t *testing.T) {
	s := sequence(7)
	for round := range 500 {
		total := s.pick(-1000000, 1000000)
		weights := make([]int64, s.pick(1, 6))
		var sum int64
		for i := range weights {
			weights[i] = s.pick(0, 9)
			sum += weights[i]
		}
		if sum == 0 {
			weights[0] = 1
		}
		original := slices.Clone(weights)
		got := Allocate(total, weights)
		negative := Allocate(-total, weights)
		if len(got) != len(weights) || len(negative) != len(got) || !slices.Equal(got, Allocate(total, weights)) || !slices.Equal(original, weights) {
			t.Fatalf("case %d: %d %v gave inconsistent shares %v", round, total, original, got)
		}
		var allocated int64
		for i, n := range got {
			if n != -negative[i] || (weights[i] == 0 && n != 0) {
				t.Fatalf("case %d: %d %v gave %v and %v", round, total, weights, got, negative)
			}
			allocated += n
		}
		if allocated != total {
			t.Fatalf("case %d: %v add to %d, want %d", round, got, allocated, total)
		}
	}
}

func randomSplit(s *sequence, mode, payer string, amount int64, ids []string) Split {
	var parts []Part
	for _, id := range ids {
		if s.pick(0, 1) == 1 {
			parts = append(parts, Part{MemberID: id})
		}
	}
	if len(parts) == 0 {
		parts = []Part{{MemberID: "c"}}
	}
	switch mode {
	case "equal":
		parts = nil
		for _, id := range ids {
			parts = append(parts, Part{MemberID: id})
		}
	case "shares":
		for i := range parts {
			parts[i].Shares = s.pick(1, 4)
		}
	case "exact":
		weights := make([]int64, len(parts))
		for i := range weights {
			weights[i] = s.pick(1, 9)
		}
		for i, n := range Allocate(amount, weights) {
			parts[i].Amount = n
		}
	case "personal":
		parts = []Part{{MemberID: payer}}
	}
	return Split{Mode: mode, Parts: parts}
}

func randomExpense(s *sequence) Expense {
	ids := []string{"a", "b", "c", "d"}
	code := []string{"JPY", "CNY", "USD"}[s.pick(0, 2)]
	amount := s.pick(1, 500000)
	mode := []string{"equal", "subset", "shares", "exact", "personal"}[s.pick(0, 4)]
	payer := ids[s.pick(0, 3)]
	first := amount
	if s.pick(0, 3) == 0 && mode != "personal" {
		first = s.pick(1, amount)
	}
	e := Expense{Amount: Money{amount, code}, Payers: []Payer{{payer, first}}}
	if first < amount {
		other := "a"
		if payer == "a" {
			other = "b"
		}
		e.Payers = append(e.Payers, Payer{other, amount - first})
	}
	e.Split = randomSplit(s, mode, payer, amount, ids)
	if code != "CNY" && s.pick(0, 4) == 0 {
		e.Charged = new(cny(s.pick(1, 100000)))
	}
	return e
}

func TestSeededLedgersSettleInAtMostNMinusOneTransfers(t *testing.T) {
	s := sequence(42)
	for round := range 200 {
		in := exampleInput()
		for range s.pick(1, 12) {
			in.Expenses = append(in.Expenses, randomExpense(&s))
		}
		original := core.Clone(in)
		b, err := Balances(in)
		if err != nil || !reflect.DeepEqual(original, in) {
			t.Fatalf("case %d: input modified or error %v", round, err)
		}
		requireBalances(t, in, b...)
		nets := make([]Net, len(b))
		var sum int64
		for i, v := range b {
			nets[i] = Net{v.MemberID, v.Net, in.Members[i].Order}
			sum += v.Net
		}
		if sum != 0 || len(b) != len(in.Members) {
			t.Fatalf("case %d: balances %+v sum to %d", round, b, sum)
		}
		transfers := SuggestTransfers(nets)
		if len(transfers) > len(in.Members)-1 || !slices.Equal(transfers, SuggestTransfers(nets)) {
			t.Fatalf("case %d: invalid or inconsistent suggestions %+v", round, transfers)
		}
		for _, p := range transfers {
			if p.Amount <= 0 || p.From == p.To {
				t.Fatalf("case %d: invalid transfer %+v", round, p)
			}
			in.Transfers = append(in.Transfers, Transfer{p.From, p.To, cny(p.Amount), "confirmed"})
		}
		for i := range b {
			b[i].Net = 0
		}
		requireBalances(t, in, b...)
	}
}

func TestSeededRefundsReduceTotalAndCreditOnlyPayers(t *testing.T) {
	s := sequence(17)
	for round := range 200 {
		e := randomExpense(&s)
		refund := Money{s.pick(1, e.Amount.Amount), e.Amount.Currency}
		e.TaxRefund = &TaxRefund{Status: "customs_confirmed", EstimatedRefund: refund}
		in := exampleInput(e)
		before, err := Balances(in)
		if err != nil {
			t.Fatal(err)
		}
		e.TaxRefund.Status = "refunded"
		e.TaxRefund.Refunded = &refund
		after, err := Balances(in)
		if err != nil {
			t.Fatal(err)
		}
		back, err := Convert(refund, in.Settle, in.Rates)
		if err != nil || back == nil {
			t.Fatalf("case %d: refund conversion %v %v", round, back, err)
		}
		var pending, paidDrop, owedDrop int64
		for i, b := range after {
			payer := slices.ContainsFunc(e.Payers, func(p Payer) bool { return p.MemberID == b.MemberID })
			if b.PendingRefunds != 0 || b.Paid > before[i].Paid || (!payer && (before[i].Paid != 0 || b.Paid != 0 || before[i].PendingRefunds != 0)) {
				t.Fatalf("case %d: wrong payer credit %+v -> %+v", round, before[i], b)
			}
			pending += before[i].PendingRefunds
			paidDrop += before[i].Paid - b.Paid
			owedDrop += before[i].Owed - b.Owed
		}
		want := back.Amount
		if e.Split.Mode == "personal" {
			want = 0
		}
		if pending != want || paidDrop != want || owedDrop != want {
			t.Fatalf("case %d: pending %d, paid drop %d, owed drop %d, want %d", round, pending, paidDrop, owedDrop, want)
		}
	}
}
