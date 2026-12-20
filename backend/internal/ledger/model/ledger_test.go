package model

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
)

func TestInputPreservesJoinOrderWeightsMoneyAndPrivateScope(t *testing.T) {
	f := testkit.New()
	f.Seed("book", f.BookID, core.Data{"settle_currency": "CNY"})
	first := f.Seed("member", "", core.Data{"order": 0, "status": "left"})
	second := f.Actor.MemberID
	third := f.Seed("member", "", core.Data{"order": 2, "status": "active"})
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.0485"})
	value := calc.Expense{Amount: calc.Money{Amount: 9007199254740991, Currency: "JPY"}, Charged: &calc.Money{Amount: 80, Currency: "CNY"}, Split: calc.Split{Mode: "shares", Parts: []calc.Part{{MemberID: second, Shares: 2}, {MemberID: third.ID, Shares: 1}}}, Payers: []calc.Payer{{MemberID: third.ID, Amount: 9007199254740991}}, TaxRefund: &calc.TaxRefund{Status: "refunded", EstimatedRefund: calc.Money{Amount: 80, Currency: "JPY"}, Refunded: &calc.Money{Amount: 70, Currency: "JPY"}}}
	f.Seed("expense", "", core.Object(core.Clone[any](value)))
	private := f.Seed("expense", "", core.Data{})
	private.PrivateTo = core.NewID()
	f.Image.Records[private.Key] = private
	transfer := calc.Transfer{From: third.ID, To: second, Amount: calc.Money{Amount: 10, Currency: "CNY"}, Status: "sent"}
	f.Seed("transfer", "", core.Object(core.Clone[any](transfer)))
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		in := Input(v)
		want := calc.Input{Members: []calc.Member{{ID: first.ID, Order: 0, Status: "left"}, {ID: second, Order: 1, Status: "active"}, {ID: third.ID, Order: 2, Status: "active"}}, Settle: "CNY", Rates: calc.Rates{"JPY": "0.0485"}, Expenses: []calc.Expense{value}, Transfers: []calc.Transfer{transfer}}
		if !reflect.DeepEqual(in, want) || !slices.Equal(Active(in.Members), []string{second, third.ID}) {
			t.Fatalf("%+v", in)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestExpenseKeepsExactWeightsAndAbsentRefunds(t *testing.T) {
	m := calc.Money{Amount: 42, Currency: "JPY"}
	e := calc.Expense{Amount: m, Split: calc.Split{Mode: "exact", Parts: []calc.Part{{MemberID: core.NewID(), Amount: 42}}}}
	if got := Expense(core.Object(core.Clone[any](e))); !reflect.DeepEqual(got, e) {
		t.Fatal(got)
	}
	e.TaxRefund = &calc.TaxRefund{Status: "pending_customs", EstimatedRefund: m}
	if got := Expense(core.Object(core.Clone[any](e))); !reflect.DeepEqual(got, e) {
		t.Fatal(got)
	}
}
