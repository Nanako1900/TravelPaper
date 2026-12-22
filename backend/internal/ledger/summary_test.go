package ledger

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/payments"
)

type trip struct {
	*testkit.Fixture
	peer core.Actor
}

func example() *trip {
	f := testkit.New()
	expenses.Register(f.Engine)
	payments.Register(f.Engine)
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "start_date": "2026-12-19", "end_date": "2026-12-20", "local_currency": "JPY", "settle_currency": "CNY", "timezone": "Asia/Tokyo"})
	other := core.Actor{UserID: core.NewID(), MemberID: core.NewID(), Via: core.Web}
	f.Seed("member", other.MemberID, core.Data{"name": "小禾", "order": 2, "status": "active", "_user_id": other.UserID})
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.0485", "_settle_currency": "CNY"})
	return &trip{f, other}
}

type report func(*changes.View) (core.Data, error)

func (f *trip) read(t *testing.T, a core.Actor, fn report) core.Data {
	t.Helper()
	var d core.Data
	if err := f.Engine.Read(t.Context(), a, f.BookID, func(v *changes.View) error { var e error; d, e = fn(v); return e }); err != nil {
		t.Fatal(err)
	}
	return d
}
func (f *trip) add(t *testing.T, a core.Actor, input core.Data) core.Data {
	t.Helper()
	result, err := f.Engine.Execute(t.Context(), changes.Request{Actor: a, BookID: f.BookID}, changes.Command{Name: "createExpense", Input: input})
	if err != nil {
		p, _ := errors.AsType[*core.Error](err)
		t.Fatalf("create expense: %#v %v", p, err)
	}
	return core.Object(result.Body)
}
func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(core.Clone[any](got), core.Clone[any](want)) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
func cny(n int64) core.Data { return money(n, "CNY") }
func yen(n int64) core.Data { return money(n, "JPY") }
func personal(m core.Data) core.Data {
	return core.Data{"amount": m, "split": core.Data{"mode": "personal", "parts": []any{}}}
}
func refund(id, status string, n int64) core.Data {
	r := core.Data{"passport_member_id": id, "purchase_date": "2026-12-19", "status": status, "store": "雾川", "tax_rate": "0.10", "tax_included": yen(n * 11), "estimated_refund": yen(n)}
	if status == "refunded" {
		r["refunded"] = yen(n - 1)
	}
	return r
}

func TestSharedAndPersonalCostsUseDifferentScopes(t *testing.T) {
	f := example()
	me, peer := f.Actor.MemberID, f.peer.MemberID
	mine := personal(yen(1100))
	mine["tax_refund"] = refund(me, "pending_customs", 100)
	f.add(t, f.Actor, mine)
	summary := f.read(t, f.Actor, Balances)
	if summary["suggested_payer_member_id"] != nil || summary.Bool("settled") {
		t.Fatal(summary)
	}
	equal(t, summary["my_spent"], cny(5335))
	equal(t, summary["pending_refunds"], cny(0))
	equal(t, summary["refund_summary"], core.Data{"shared": wantAmounts(0, 0, 0, 0), "mine": wantAmounts(0, 485, 0, 0)})
	f.add(t, f.Actor, core.Data{"amount": cny(101)})
	f.add(t, f.peer, core.Data{"amount": money(100, "USD")})
	f.add(t, f.peer, core.Data{"amount": yen(110), "tax_refund": refund(peer, "customs_confirmed", 10)})
	rows := []core.Data{
		{"member_id": me, "paid": cny(101), "owed": cny(318), "net": cny(-217), "pending_refunds": cny(0)},
		{"member_id": peer, "paid": cny(534), "owed": cny(317), "net": cny(217), "pending_refunds": cny(49)},
	}
	want := core.Data{"balances": rows, "my_net": cny(-217), "my_spent": cny(5653), "pending_refunds": cny(49), "suggested_payer_member_id": me, "settled": false,
		"refund_summary": core.Data{"shared": wantAmounts(49, 0, 0, 0), "mine": wantAmounts(0, 485, 0, 0)}}
	equal(t, f.read(t, f.Actor, Balances), want)
	want["my_net"], want["my_spent"] = cny(217), cny(317)
	core.Object(want["refund_summary"])["mine"] = wantAmounts(49, 0, 0, 0)
	equal(t, f.read(t, f.peer, Balances), want)
}

func TestInFlightOnlyOffsetsSuggestionsAndConfirmedChangesNet(t *testing.T) {
	f := example()
	f.add(t, f.Actor, core.Data{"amount": cny(100)})
	me, peer := f.Actor.MemberID, f.peer.MemberID
	transfer := func(n int64, status string) core.Data {
		return core.Data{"from_member_id": peer, "to_member_id": me, "amount": cny(n), "status": status}
	}
	suggest := transfer(50, "suggested")
	suggest["id"], suggest["version"] = nil, nil
	equal(t, f.read(t, f.Actor, Settlement), core.Data{"settled": false, "transfers": []core.Data{suggest}})
	one := f.Seed("transfer", "", transfer(10, "confirmed"))
	two := f.Seed("transfer", "", transfer(15, "sent"))
	suggest["amount"] = cny(25)
	equal(t, f.read(t, f.Actor, Settlement), core.Data{"settled": false, "transfers": []core.Data{suggest, two.Public(), one.Public()}})
	equal(t, f.read(t, f.Actor, Balances)["my_net"], cny(40))
	three := f.Seed("transfer", "", transfer(25, "sent"))
	equal(t, f.read(t, f.Actor, Settlement), core.Data{"settled": false, "transfers": []core.Data{three.Public(), two.Public(), one.Public()}})
	for _, tr := range []core.Record{two, three} {
		tr.Data["status"] = "confirmed"
		f.Image.Records[tr.Key] = tr
	}
	for _, fn := range []report{Balances, Settlement} {
		if !f.read(t, f.Actor, fn).Bool("settled") {
			t.Fatal("expected settlement")
		}
	}
	f.add(t, f.Actor, core.Data{"amount": cny(2)})
	if f.read(t, f.Actor, Settlement).Bool("settled") {
		t.Fatal("new shared cost did not reopen settlement")
	}
}

func TestSafeIntegerLimitAppliesToSumsAndInFlightOffsets(t *testing.T) {
	f := example()
	f.add(t, f.Actor, personal(cny(fields.MaxAmount)))
	f.add(t, f.Actor, personal(cny(1)))
	check := func(fn report) {
		t.Helper()
		err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error { _, e := fn(v); return e })
		if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != core.RuleViolation || p.Rule != "amount_out_of_range" {
			t.Fatal(err)
		}
	}
	check(Balances)
	equal(t, f.read(t, f.peer, Balances)["my_spent"], cny(0))
	for range 2 {
		f.Seed("transfer", "", core.Data{"from_member_id": f.peer.MemberID, "to_member_id": f.Actor.MemberID, "amount": cny(fields.MaxAmount), "status": "sent"})
		f.Seed("item", "", core.Data{"type": "sight", "date": "2026-12-19", "estimate": core.Data{"min": 1, "max": fields.MaxAmount, "currency": "CNY"}})
	}
	check(Settlement)
	check(Budget)
	var total sum
	total.add(-fields.MaxAmount)
	total.add(-1)
	if _, err := total.checked(); !reflect.DeepEqual(err, core.Rule("amount_out_of_range")) {
		t.Fatal("negative overflow")
	}
	total.add(1)
	if n, err := total.checked(); err != nil || n != -fields.MaxAmount {
		t.Fatal(n, err)
	}
	// Exactly 2048 copies of MaxAmount would wrap to -2048 on int64.
	for range 2049 {
		total.add(fields.MaxAmount)
	}
	if _, err := total.checked(); !reflect.DeepEqual(err, core.Rule("amount_out_of_range")) {
		t.Fatal("int64 overflow")
	}
}

func TestZeroNetsRequireEverySharedCostAndNoTransferWaiting(t *testing.T) {
	f := example()
	check := func(want bool) {
		t.Helper()
		for _, actor := range []core.Actor{f.Actor, f.peer} {
			for _, fn := range []report{Balances, Settlement} {
				equal(t, f.read(t, actor, fn)["settled"], want)
			}
		}
	}
	check(false)
	f.add(t, f.Actor, personal(money(100, "GBP")))
	check(false)
	cost := core.Data{"amount": money(80, "USD"), "split": core.Data{"mode": "subset", "parts": []core.Data{{"member_id": f.Actor.MemberID}}}}
	f.add(t, f.Actor, cost)
	check(false)
	cost["amount"] = cny(12)
	f.add(t, f.Actor, cost)
	check(false)
	f.Seed("rate", "", core.Data{"currency": "USD", "rate": "7", "_settle_currency": "CNY"})
	check(true)
	f.Seed("transfer", "", core.Data{"from_member_id": f.peer.MemberID, "to_member_id": f.Actor.MemberID, "amount": cny(1), "status": "sent"})
	check(false)
}

func TestUnpricedReceivedRefundPreservesChargeUntilRateArrives(t *testing.T) {
	f := example()
	tr := refund(f.Actor.MemberID, "refunded", 11)
	tr["tax_included"], tr["estimated_refund"], tr["refunded"] = money(121, "USD"), money(11, "USD"), money(10, "USD")
	cost := f.add(t, f.Actor, core.Data{"amount": money(121, "USD"), "charged": cny(850), "tax_refund": tr})
	equal(t, cost["effective"], cny(850))
	// Both people have paid their share based on the available charge.
	f.Seed("transfer", "", core.Data{"from_member_id": f.peer.MemberID, "to_member_id": f.Actor.MemberID, "status": "confirmed", "amount": cny(425)})
	check := func(actual, net int64, missing []string) {
		t.Helper()
		b := f.read(t, f.Actor, Balances)
		equal(t, b["my_net"], cny(net))
		equal(t, b["my_spent"], cny(actual/2))
		equal(t, b["pending_refunds"], cny(0))
		settled := net == 0 && len(missing) == 0
		equal(t, b["settled"], settled)
		equal(t, f.read(t, f.peer, Settlement)["settled"], settled)
		equal(t, core.Object(f.read(t, f.peer, Budget)["total"])["actual"], cny(actual))
		equal(t, f.read(t, f.peer, payments.Rates)["missing"], missing)
	}
	check(850, 0, []string{"USD"})
	f.Seed("rate", "", core.Data{"currency": "USD", "rate": "7", "_settle_currency": "CNY"})
	check(780, -35, []string{})
	f.Seed("transfer", "", core.Data{"from_member_id": f.Actor.MemberID, "to_member_id": f.peer.MemberID, "status": "confirmed", "amount": cny(35)})
	check(780, 0, []string{})
}
