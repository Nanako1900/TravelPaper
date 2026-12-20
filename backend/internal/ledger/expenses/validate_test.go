package expenses

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestCreateRejectsCommandMetadataComputedFieldsAndMissingAmount(t *testing.T) {
	f := example()
	base := add(nil)
	id := idOf(f.run(t, f.Actor, base))
	cmd := base
	cmd.Target = id
	f.reject(t, f.Actor, cmd, core.Invalid("expense_id"))
	cmd = base
	var version int64 = 1
	cmd.Version = &version
	f.reject(t, f.Actor, cmd, core.Invalid("If-Match"))
	cmd = add(nil)
	delete(cmd.Input, "amount")
	f.reject(t, f.Actor, cmd, core.Invalid("amount"))
	for _, key := range []string{
		"id", "book_id", "version", "created_at", "updated_at", "updated_by_member_id",
		"effective", "attachment_ids", "private_to", "_restored_from", "extra",
	} {
		bad := core.Data{key: nil}
		f.reject(t, f.Actor, add(bad), core.Invalid("body"))
		f.reject(t, f.Actor, patch(id, 1, bad), core.Invalid("body"))
	}
}

func TestScalarBoundsAndCurrencies(t *testing.T) {
	f := example()
	base := add(core.Data{"charged": amount(22400, "CNY"), "description": strings.Repeat("雾", 200)})
	id := idOf(f.run(t, f.Actor, base))
	for _, trial := range []struct {
		key   string
		value any
	}{
		{"date", "2025-02-29"}, {"date", "0000-01-01"}, {"date", "2026-1-01"}, {"date", nil},
		{"description", strings.Repeat("雾", 201)}, {"description", ""}, {"description", 1}, {"description", "\x00"},
		{"category", "meal"}, {"category", nil},
		{"item_id", "x"}, {"booking_id", "x"},
		{"amount", nil}, {"amount", yen(0)}, {"amount", yen(-1)}, {"amount", amount(1, "jpy")},
		{"amount", amount(1, "ZZZ")}, {"amount", core.Data{"amount": "4620", "currency": "JPY"}},
		{"amount", core.Data{"amount": json.Number("1.25"), "currency": "JPY"}},
		{"amount", core.Data{"amount": 1, "currency": "JPY", "extra": 1}},
		{"charged", amount(0, "CNY")}, {"charged", yen(22400)}, {"charged", amount(22400, "USD")},
	} {
		cmd := add(base.Input)
		cmd.Input[trial.key] = trial.value
		f.reject(t, f.Actor, cmd, core.Invalid(trial.key))
		f.reject(t, f.Actor, patch(id, 1, core.Data{trial.key: trial.value}), core.Invalid(trial.key))
	}
	sameCurrency := add(base.Input)
	sameCurrency.Input["amount"] = amount(4620, "CNY")
	f.reject(t, f.Actor, sameCurrency, core.Invalid("charged"))
	for _, n := range []any{int64(fields.MaxAmount + 1), json.Number("9223372036854775808")} {
		// A valid charge bypasses conversion of the original amount. The
		// original integer must still be representable on the wire.
		cmd := add(base.Input)
		cmd.Input["amount"] = core.Data{"amount": n, "currency": "JPY"}
		f.reject(t, f.Actor, cmd, core.Rule("amount_out_of_range"))
	}
}

func TestNestedObjectsCannotPatchToEmptyOrBypassAllowlist(t *testing.T) {
	f := example()
	tr := fields.Merge(refund(f.Actor.MemberID), received("refunded"))
	base := core.Data{"charged": amount(22400, "CNY"), "tax_refund": tr}
	id := idOf(f.run(t, f.Actor, add(base)))
	for _, key := range []string{"charged", "amount", "split", "tax_refund"} {
		for _, value := range []any{core.Data{}, core.Data{"extra": nil}, 1} {
			f.reject(t, f.Actor, patch(id, 1, core.Data{key: value}), core.Invalid(key))
		}
	}
	for _, key := range []string{"tax_included", "estimated_refund", "refunded"} {
		for _, value := range []any{core.Data{}, core.Data{"extra": nil}, 1} {
			cmd := patch(id, 1, core.Data{"tax_refund": core.Data{key: value}})
			f.reject(t, f.Actor, cmd, core.Invalid("tax_refund"))
		}
	}
}

func TestPayersRequireOneOrTwoUniquePositiveAmountsAndCorrectTotal(t *testing.T) {
	f := example()
	me, peer := f.Actor.MemberID, f.peer.MemberID
	p1, p2 := paid(me, 3000), paid(peer, 1620)
	id := idOf(f.run(t, f.Actor, add(core.Data{"payers": []any{p1, p2}})))
	for _, invalid := range []any{
		nil, "x", []any{}, []any{p1, paid(peer, 1619), paid(f.guest, 1)},
		[]any{p1, paid(me, 1620)}, []any{paid("x", 3000), p2},
		[]any{person(me), p2}, []any{paid(me, 0), paid(peer, 4620)}, []any{paid(me, -1), paid(peer, 4621)},
		[]any{fields.Merge(p1, core.Data{"shares": 1}), p2},
	} {
		f.reject(t, f.Actor, patch(id, 1, core.Data{"payers": invalid}), core.Invalid("payers"))
	}
	f.reject(t, f.Actor, patch(id, 1, core.Data{"payers": []any{paid(me, 3001), p2}}), core.Rule("payers_total"))
	f.reject(t, f.Actor, patch(id, 1, core.Data{"payers": []any{paid(me, fields.MaxAmount+1), p2}}), core.Rule("amount_out_of_range"))
}

func TestSplitPartsByModeAndTotal(t *testing.T) {
	f := example()
	me, peer := f.Actor.MemberID, f.peer.MemberID
	full := []core.Data{person(me), person(peer), person(f.guest)}
	for i := 4; i <= 12; i++ {
		m := f.Seed("member", "", core.Data{"order": i, "status": "active"})
		full = append(full, person(m.ID))
	}
	f.run(t, f.Actor, add(core.Data{"split": split("subset", full...)}))
	for _, invalid := range []any{
		nil, "x", core.Data{"mode": "equal"}, core.Data{"parts": []any{person(me)}},
		split("unknown", person(me)), split("payers", paid(me, 4620)), split("subset"),
		split("subset", append(full, person(core.NewID()))...), split("subset", person(me), person(me)),
		split("subset", person("x")), split("subset", paid(me, 4620)), split("equal", core.Data{"member_id": me, "shares": 1}),
		split("shares", person(me)), split("shares", core.Data{"member_id": me, "shares": 0}),
		split("shares", core.Data{"member_id": peer, "shares": 1000001}),
		split("shares", core.Data{"member_id": me, "shares": 1, "amount": 1}),
		split("exact", person(me)), split("exact", paid(me, 0)), split("exact", paid(me, -1)),
		split("exact", core.Data{"member_id": me, "amount": 4620, "shares": 1}),
	} {
		f.reject(t, f.Actor, add(core.Data{"split": invalid}), core.Invalid("split"))
	}
	f.reject(t, f.Actor, add(core.Data{"split": split("exact", paid(me, 4619))}), core.Rule("split_total"))
}

func TestRefundSchemaBoundsRequiredAndOptionalFields(t *testing.T) {
	f := example()
	tr := refund(f.peer.MemberID)
	tr["store"], tr["refund_method"] = strings.Repeat("雾", 120), strings.Repeat("星", 200)
	tr["estimated_refund"] = yen(0)
	f.run(t, f.Actor, add(core.Data{"tax_refund": tr}))
	for _, trial := range []struct {
		key   string
		value any
	}{
		{"status", "pending"}, {"passport_member_id", "x"},
		{"store", ""}, {"store", " "}, {"store", strings.Repeat("雾", 121)},
		{"purchase_date", "2025-02-29"}, {"purchase_date", "9999-12-31"},
		{"tax_rate", "0.1"}, {"tax_rate", "0.20"},
		{"tax_included", yen(0)}, {"tax_included", amount(4620, "CNY")},
		{"estimated_refund", nil}, {"estimated_refund", yen(-1)}, {"estimated_refund", amount(0, "CNY")},
		{"refund_method", ""}, {"refund_method", strings.Repeat("雾", 201)}, {"hints", []any{}},
		{"refunded", yen(1)},
	} {
		bad := core.Clone(tr)
		bad[trial.key] = trial.value
		f.reject(t, f.Actor, add(core.Data{"tax_refund": bad}), core.Invalid("tax_refund"))
	}
	for key := range refund(f.peer.MemberID) {
		bad := core.Clone(tr)
		delete(bad, key)
		f.reject(t, f.Actor, add(core.Data{"tax_refund": bad}), core.Invalid("tax_refund"))
	}
	tr["tax_included"] = yen(fields.MaxAmount + 1)
	f.reject(t, f.Actor, add(core.Data{"tax_refund": tr}), core.Rule("amount_out_of_range"))
}

func TestRefundArrivalRequiresNonnegativeOriginalCurrency(t *testing.T) {
	f := example()
	tr := fields.Merge(refund(f.Actor.MemberID), received("refunded"))
	f.run(t, f.Actor, add(core.Data{"tax_refund": tr}))
	for _, value := range []any{amount(420, "CNY"), yen(-1), core.Data{"amount": 420}} {
		tr["refunded"] = value
		f.reject(t, f.Actor, add(core.Data{"tax_refund": tr}), core.Invalid("tax_refund"))
	}
	delete(tr, "refunded")
	f.reject(t, f.Actor, add(core.Data{"tax_refund": tr}), core.Rule("refunded_amount_required"))
	id := idOf(f.run(t, f.Actor, add(core.Data{"tax_refund": refund(f.Actor.MemberID)})))
	f.reject(t, f.Actor, patch(id, 1, core.Data{"tax_refund": core.Data{"status": "refunded"}}), core.Rule("refunded_amount_required"))
}
