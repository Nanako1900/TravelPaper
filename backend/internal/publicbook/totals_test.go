package publicbook_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func amount(n int64, currency string) core.Data {
	return core.Data{"amount": n, "currency": currency}
}

func expense(f *testkit.Fixture, category string, n int64, cur, status string, refund int64) core.Record {
	d := core.Data{
		"date": first, "description": "private", "amount": amount(n, cur), "charged": nil, "category": category,
		"split": core.Data{"mode": "equal", "parts": []any{}}, "payers": []any{core.Data{"member_id": f.Actor.MemberID, "amount": n}},
		"tax_refund": nil,
	}
	if status != "" {
		tr := core.Data{"status": status, "store": "private", "passport_member_id": f.Actor.MemberID, "purchase_date": first,
			"tax_included": amount(n, cur), "tax_rate": "0.10", "estimated_refund": amount(refund, cur), "refunded": nil, "refund_method": "private"}
		if status == "refunded" {
			tr["refunded"] = amount(refund, cur)
			tr["estimated_refund"] = amount(refund+1, cur)
		}
		d["tax_refund"] = tr
	}
	return f.Seed("expense", "", d)
}

func reports() core.Data { return core.Data{"ledger": true, "tax_refunds": true} }

func taxAmounts(pending, confirmed, refunded int64) core.Data {
	return core.Data{"pending_customs": amount(pending, "JPY"), "customs_confirmed": amount(confirmed, "JPY"), "refunded": amount(refunded, "JPY")}
}

func addPeople(f *testkit.Fixture) {
	f.Seed("member", "", core.Data{"name": "小禾", "status": "active", "order": 2, "color": 1})
	f.Seed("member", "", core.Data{"name": "团团", "status": "left", "order": 3, "color": 2})
}

func TestSpendingAndRefundsAreIndependentAndNeverCountPersonalRows(t *testing.T) {
	f := fixture()
	addPeople(f)
	// 1 JPY = 4.5 CNY minor units. Convert each charge and refund
	// independently. 101 -> 455, 1 -> 5 and actual charge 200 -> 200.
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.045"})
	a := expense(f, "food", 101, "JPY", "pending_customs", 9)
	b := expense(f, "food", 101, "JPY", "customs_confirmed", 8)
	c := expense(f, "transport", 51, "JPY", "refunded", 1)
	d := expense(f, "shop", 100, "CNY", "refunded", 10)
	c.Data["charged"] = amount(200, "CNY")
	for i, r := range []core.Record{a, b, c, d} {
		core.Object(r.Data["split"])["mode"] = []string{"equal", "shares", "subset", "exact"}[i]
		addExtension(r.Data)
	}
	expense(f, "shop", 100, "JPY", "failed", 7)
	personal := expense(f, "stay", 808, "JPY", "pending_customs", 88)
	core.Object(personal.Data["split"])["mode"] = "personal"
	private := expense(f, "sight", 909, "JPY", "refunded", 99)
	private.PrivateTo = f.Actor.UserID
	f.Image.Records[private.Key] = private
	unknown := expense(f, "stay", 808, "JPY", "customs_confirmed", 99)
	core.Object(unknown.Data["split"])["mode"] = "future"
	f.Seed("transfer", "", core.Data{"status": "confirmed", "amount": amount(200, "CNY")})
	f.Seed("item", "", core.Data{"type": "sight", "date": first, "title": "星原", "estimate": core.Data{"min": 100, "max": 200, "currency": "CNY"}})
	spend := core.Data{"total": amount(1645, "CNY"), "per_person": amount(822, "CNY"), "by_category": []core.Data{
		{"category": "transport", "actual": amount(195, "CNY")}, {"category": "food", "actual": amount(910, "CNY")}, {"category": "shop", "actual": amount(540, "CNY")},
	}}
	for flags := range 4 {
		body, _ := project(t, f, "live", core.Data{"ledger": flags&1 != 0, "tax_refunds": flags&2 != 0})
		var wantSpend, wantTax any
		if flags&1 != 0 {
			wantSpend = spend
		}
		if flags&2 != 0 {
			wantTax = taxAmounts(9, 8, 1)
		}
		equalJSON(t, body["spending"], wantSpend)
		equalJSON(t, body["tax_refunds"], wantTax)
	}
}

func TestSpendingWithholdsPartialTotalsAndHonorsActualCharges(t *testing.T) {
	f := fixture()
	expense(f, "shop", 99, "CNY", "", 0)
	purchase := expense(f, "food", 100, "JPY", "pending_customs", 9)
	body, _ := project(t, f, "live", reports())
	equalJSON(t, body["spending"], nil)
	equalJSON(t, body["tax_refunds"], taxAmounts(9, 0, 0))
	purchase.Data["charged"] = amount(10, "CNY")
	body, _ = project(t, f, "live", reports())
	equalJSON(t, core.Object(body["spending"])["total"], amount(109, "CNY"))
	tr := core.Object(purchase.Data["tax_refund"])
	tr["status"], tr["refunded"] = "refunded", amount(8, "JPY")
	body, _ = project(t, f, "live", reports())
	equalJSON(t, body["spending"], nil)
	equalJSON(t, body["tax_refunds"], taxAmounts(0, 0, 8))
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.05"})
	body, _ = project(t, f, "live", reports())
	equalJSON(t, core.Object(body["spending"])["total"], amount(69, "CNY"))
	revise(f, core.Key{Kind: "member", ID: f.Actor.MemberID}, func(r *core.Record) { r.Data["status"] = "left" })
	body, _ = project(t, f, "live", reports())
	equalJSON(t, body["spending"], nil)
	equalJSON(t, body["tax_refunds"], taxAmounts(0, 0, 8))
}

func TestSpendingFloorsNegativeTotalsAndAvoidsIntegerOverflow(t *testing.T) {
	f := fixture()
	addPeople(f)
	// An actual card charge can be lower than a converted refund.
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.05"})
	negative := expense(f, "food", 100, "JPY", "refunded", 10)
	negative.Data["charged"] = amount(47, "CNY")
	body, _ := project(t, f, "live", reports())
	equalJSON(t, body["spending"], core.Data{"total": amount(-3, "CNY"), "per_person": amount(-2, "CNY"),
		"by_category": []core.Data{{"category": "food", "actual": amount(-3, "CNY")}}})
	expense(f, "food", fields.MaxAmount, "CNY", "", 0)
	expense(f, "food", 3, "CNY", "", 0)
	body, _ = project(t, f, "live", reports())
	equalJSON(t, core.Object(body["spending"])["total"], amount(fields.MaxAmount, "CNY"))
	expense(f, "other", 1, "CNY", "", 0)
	body, _ = project(t, f, "live", reports())
	equalJSON(t, body["spending"], nil)
	equalJSON(t, body["tax_refunds"], taxAmounts(0, 0, 10))
}

func TestCategoryOverflowWithAnInRangeOverallTotalWithholdsSpending(t *testing.T) {
	f := fixture()
	expense(f, "food", fields.MaxAmount, "CNY", "", 0)
	expense(f, "food", 1, "CNY", "", 0)
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.05"})
	negative := expense(f, "shop", 100, "JPY", "refunded", 10)
	negative.Data["charged"] = amount(49, "CNY")
	body, _ := project(t, f, "live", reports())
	equalJSON(t, body["spending"], nil)
	equalJSON(t, body["tax_refunds"], taxAmounts(0, 0, 10))
}

func TestInvalidOrOutOfRangeMoneyNeverBecomesAPartialReport(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(core.Data)
	}{
		{"invalid currency", func(d core.Data) { core.Object(d["amount"])["currency"] = "jpy" }},
		{"invalid charge", func(d core.Data) { d["charged"] = amount(1, "JPY") }},
		{"malformed amount", func(d core.Data) { core.Object(d["amount"])["amount"] = core.Data{"private": true} }},
		{"missing received amount", func(d core.Data) { core.Object(d["tax_refund"])["refunded"] = nil }},
		{"invalid status", func(d core.Data) { core.Object(d["tax_refund"])["status"] = "future" }},
		{"invalid category", func(d core.Data) { d["category"] = "private" }},
		{"conversion overflow", func(d core.Data) { d["amount"] = amount(fields.MaxAmount, "JPY") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture()
			f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.05"})
			expense(f, "transport", 100, "CNY", "", 0)
			e := expense(f, "food", 100, "JPY", "refunded", 5)
			tc.change(e.Data)
			body, _ := project(t, f, "live", reports())
			equalJSON(t, body["spending"], nil)
		})
	}
	f := fixture()
	expense(f, "food", fields.MaxAmount, "JPY", "pending_customs", fields.MaxAmount)
	expense(f, "food", 100, "JPY", "pending_customs", 1)
	body, _ := project(t, f, "live", reports())
	equalJSON(t, body["tax_refunds"], nil)
}
