package payments

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func quote(currency, value string) changes.Command {
	return changes.Command{Name: "setRate", Target: currency, Input: core.Data{"rate": value}}
}

func (f *trip) expectRates(t *testing.T, actor core.Actor, settle string, rates []core.Data, missing []string) {
	t.Helper()
	want := core.Data{"settle_currency": settle, "rates": rates, "missing": missing}
	err := f.Engine.Read(t.Context(), actor, f.BookID, func(v *changes.View) error {
		got, readErr := Rates(v)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("rate table %+v, want %+v", got, want)
		}
		return readErr
	})
	if err != nil {
		t.Fatalf("reading rates %v", err)
	}
}

func TestRatesProjectExactDecimalAndRequireExistingVersion(t *testing.T) {
	f := example()
	f.expectRates(t, f.Actor, "CNY", []core.Data{}, []string{})
	cmd := quote("JPY", "0.0500")
	missing := cmd
	missing.Version = new(int64(1))
	f.reject(t, f.Actor, missing, core.Error{Code: core.NotFound})
	res := f.write(t, f.Actor, cmd, 201)
	want := core.Clone(core.Data{"currency": "JPY", "rate": "0.0500", "version": 1,
		"updated_by_member_id": f.Actor.MemberID, "updated_at": f.Last.Now})
	if !f.Last.History || !reflect.DeepEqual(res.Body, want) {
		t.Fatalf("got %+v/history=%v, want %+v with history", res.Body, f.Last.History, want)
	}
	f.expectRates(t, f.peer, "CNY", []core.Data{want}, []string{})
	f.reject(t, f.peer, cmd, core.Error{Code: core.VersionConflict, Current: want})
	next := quote("JPY", "0.0485")
	next.Version = new(int64(1))
	updated := f.write(t, f.ai(f.peer), next, 200)
	want["rate"], want["version"] = "0.0485", json.Number("2")
	want["updated_at"], want["updated_by_member_id"] = f.Last.Now, f.peer.MemberID
	want = core.Clone(want)
	ops := f.Image.Groups[updated.GroupID].Ops
	if !reflect.DeepEqual(updated.Body, want) || len(ops) != 1 || ops[0].Action != "update" ||
		!reflect.DeepEqual(ops[0].Fields, []core.Data{{"name": "rate", "before": "0.0500", "after": "0.0485"}}) {
		t.Fatalf("update got %+v and %+v, want %+v", updated, ops, want)
	}
	f.reject(t, f.Actor, next, core.Error{Code: core.VersionConflict, Current: want})
	f.reject(t, f.ai(f.Actor), cmd, core.Error{Code: core.VersionConflict, Current: want})
	f.expectRates(t, f.Actor, "CNY", []core.Data{want}, []string{})
	f.undo(t, f.Actor, updated.GroupID, true)
	restored := f.Image.Records[ops[0].After.Key]
	if restored.Version != 3 || restored.Data["rate"] != "0.0500" || restored.By != f.Actor.MemberID {
		t.Fatalf("failed to restore exact rate %+v", restored)
	}
}

func TestRecreateRateRetainsIdentityAndRejectsOldVersion(t *testing.T) {
	f := example()
	cmd := quote("JPY", "0.05")
	res := f.write(t, f.Actor, cmd, 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	f.undo(t, f.peer, res.GroupID, true)
	f.expectRates(t, f.Actor, "CNY", []core.Data{}, []string{})
	stale := quote("JPY", "0.04")
	stale.Version = &row.Version
	f.reject(t, f.Actor, stale, core.Error{Code: core.NotFound})
	again := f.write(t, f.peer, quote("JPY", "0.06"), 201)
	current := f.Image.Groups[again.GroupID].Ops[0].After
	if current.ID != row.ID || current.Version != 3 || current.Data["rate"] != "0.06" {
		t.Fatalf("old %+v, recreated %+v", row, current)
	}
	f.reject(t, f.Actor, stale, core.Error{Code: core.VersionConflict, Current: again.Body})
	stale.Version = &current.Version
	latest := f.write(t, f.Actor, stale, 200)
	if got := core.Object(latest.Body); got["version"] != json.Number("4") || got["rate"] != "0.04" {
		t.Fatalf("recreated rate must remain editable, got %+v", got)
	}
}

func TestRateSyntaxCurrencyAndBody(t *testing.T) {
	f := example()
	for _, currency := range []string{"CNY", "", "JPY ", "jpy", "J1Y", "ZZZ"} {
		f.reject(t, f.Actor, quote(currency, "0.05"), invalid("currency"))
	}
	for _, invalidRate := range []any{nil, 1, "", "0", "0.00", "0.000000000000", "-1", "+1", " 1", "1\n", "01", "1.", ".1", "1/2", "1e-3", "1000000000000", "0.0000000000001"} {
		cmd := quote("JPY", "0.05")
		cmd.Input["rate"] = invalidRate
		f.reject(t, f.Actor, cmd, invalid("rate"))
	}
	cmd := quote("JPY", "0.05")
	cmd.Input["currency"] = "USD"
	f.reject(t, f.Actor, cmd, invalid("body"))
	for _, value := range []string{"1", "0.000000000001", "999999999999.999999999999"} {
		f = example()
		res := f.write(t, f.Actor, quote("JPY", value), 201)
		if core.Object(res.Body)["rate"] != value {
			t.Fatalf("lost precision for %q", value)
		}
	}
}

func TestRateRejectsSharedConversionOverflow(t *testing.T) {
	f := example()
	f.Seed("expense", "", f.purchase("JPY", fields.MaxAmount, false))
	created := f.write(t, f.Actor, quote("JPY", "0.01"), 201)
	next := quote("JPY", "0.02")
	next.Version = new(int64(1))
	f.reject(t, f.Actor, next, core.Error{Code: core.RuleViolation, Rule: "amount_out_of_range"})
	f.expectRates(t, f.Actor, "CNY", []core.Data{core.Object(created.Body)}, []string{})
}

func (f *trip) purchase(currency string, value int64, personal bool) core.Data {
	mode := "equal"
	parts := []core.Data{{"member_id": f.Actor.MemberID}}
	if personal {
		mode = "personal"
	} else {
		parts = append(parts, core.Data{"member_id": f.peer.MemberID}, core.Data{"member_id": f.guest})
	}
	return core.Data{
		"date": "2026-12-19", "description": nil, "category": "food",
		"amount": money(currency, value), "charged": nil, "tax_refund": nil,
		"payers": []core.Data{{"member_id": f.Actor.MemberID, "amount": value}},
		"split":  core.Data{"mode": mode, "parts": parts}, "item_id": nil, "booking_id": nil,
	}
}

func (f *trip) charge(currency, refund string) core.Data {
	d := f.purchase(currency, 11000, false)
	d["charged"] = money("CNY", 50000)
	if refund != "" {
		tr := core.Data{
			"status": refund, "passport_member_id": f.Actor.MemberID, "store": "雾川",
			"purchase_date": d["date"], "tax_rate": "0.10", "tax_included": d["amount"],
			"estimated_refund": money(currency, 1000), "refunded": nil, "refund_method": nil,
		}
		if refund == "refunded" {
			tr["refunded"] = money(currency, 990)
		}
		d["tax_refund"] = tr
	}
	return d
}

func (f *trip) personal(currency string, amount int64) {
	row := f.Seed("expense", "", f.purchase(currency, amount, true))
	row.PrivateTo = f.Actor.UserID
	f.Image.Records[row.Key] = row
}

func TestMissingUsesOnlyVisibleLiveExpensesAndSortsBothLists(t *testing.T) {
	f := example()
	usd := f.write(t, f.Actor, quote("USD", "7.1"), 201)
	jpy := f.write(t, f.peer, quote("JPY", "0.05"), 201)
	rates := []core.Data{core.Object(jpy.Body), core.Object(usd.Body)}
	for _, currency := range []string{"USD", "CNY", "JPY", "GBP", "EUR", "GBP"} {
		f.Seed("expense", "", f.purchase(currency, 11000, false))
	}
	f.personal("AUD", 100)
	deleted := f.Seed("expense", "", f.purchase("CAD", 1100, false))
	deleted.DeletedAt = &deleted.CreatedAt
	f.Image.Records[deleted.Key] = deleted
	f.expectRates(t, f.peer, "CNY", rates, []string{"EUR", "GBP"})
	f.expectRates(t, f.ai(f.peer), "CNY", rates, []string{"EUR", "GBP"})
	f.expectRates(t, f.Actor, "CNY", rates, []string{"AUD", "EUR", "GBP"})
}

func TestChargedExpensesNeedRatesOnlyForActualOrPendingRefunds(t *testing.T) {
	for _, status := range []string{"", "pending_customs", "customs_confirmed", "refunded", "failed"} {
		t.Run(status, func(t *testing.T) {
			f := example()
			f.Seed("expense", "", f.charge("JPY", status))
			missing := []string{"JPY"}
			if status == "" || status == "failed" {
				missing = []string{}
			}
			f.expectRates(t, f.Actor, "CNY", []core.Data{}, missing)
			res := f.write(t, f.Actor, quote("JPY", "0.05"), 201)
			f.expectRates(t, f.Actor, "CNY", []core.Data{core.Object(res.Body)}, []string{})
		})
	}
}

func TestChargeInFormerSettlementCurrencyNeedsOriginalCurrencyRate(t *testing.T) {
	f := example()
	row := f.charge("JPY", "")
	row["split"] = f.purchase("JPY", 11000, true)["split"]
	personal := f.Seed("expense", "", row)
	personal.PrivateTo = f.Actor.UserID
	f.Image.Records[personal.Key] = personal
	f.expectRates(t, f.Actor, "CNY", []core.Data{}, []string{})
	f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["settle_currency"] = "USD"
	f.expectRates(t, f.Actor, "USD", []core.Data{}, []string{"JPY"})
	f.expectRates(t, f.peer, "USD", []core.Data{}, []string{})
}

func TestChargeBypassesPurchaseOverflowButDoesNotMaskRefundOverflow(t *testing.T) {
	for _, status := range []string{"", "pending_customs", "customs_confirmed", "refunded", "failed"} {
		t.Run(status, func(t *testing.T) {
			f := example()
			f.Seed("expense", "", f.charge("JPY", status))
			huge := quote("JPY", "999999999999")
			if status == "" || status == "failed" {
				f.write(t, f.Actor, huge, 201)
				return
			}
			f.reject(t, f.Actor, huge, core.Error{Code: core.RuleViolation, Rule: "amount_out_of_range"})
			f.write(t, f.Actor, quote("JPY", "0.05"), 201)
		})
	}
}

func TestRateWritesCannotRevealPrivateAmounts(t *testing.T) {
	f := example()
	f.personal("JPY", fields.MaxAmount)
	created := f.write(t, f.peer, quote("JPY", "0.05"), 201)
	f.expectRates(t, f.peer, "CNY", []core.Data{core.Object(created.Body)}, []string{})
	cmd := quote("JPY", "0.06")
	cmd.Version = new(int64(1))
	updated := f.write(t, f.Actor, cmd, 200)
	f.expectRates(t, f.peer, "CNY", []core.Data{core.Object(updated.Body)}, []string{})
	f.undo(t, f.Actor, updated.GroupID, true)
}
