package ledger

import (
	"errors"
	"math/big"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func wantAmounts(transit, below int64, missing, unknown int) core.Data {
	return core.Data{
		"in_transit": cny(transit), "below_threshold": cny(below),
		"missing_rate_count": missing, "unknown_threshold_count": unknown,
	}
}

func (f *trip) checkRefunds(t *testing.T, actor core.Actor, shared, mine core.Data, visible int64) core.Data {
	t.Helper()
	want := core.Data{"shared": shared, "mine": mine}
	b := f.read(t, actor, Balances)
	equal(t, b["pending_refunds"], cny(visible))
	equal(t, b["refund_summary"], want)
	equal(t, f.read(t, actor, TaxRefunds)["refund_summary"], want)
	return b
}

func TestRefundThresholdUsesVisiblePurchasesButNeverChangesSharedPayerRows(t *testing.T) {
	f := example()
	me, peer := f.Actor.MemberID, f.peer.MemberID
	// 970 fen split by the original 1:3 contributions, in join order:
	// 243 for me, 727 for the other payer. The passport is mine.
	f.add(t, f.Actor, core.Data{"amount": yen(2200), "tax_refund": refund(me, "pending_customs", 200),
		"payers": []core.Data{{"member_id": peer, "amount": 1650}, {"member_id": me, "amount": 550}}})
	// Confirmed refunds count even under the threshold. 48.5 fen rounds
	// to 49 before allocating 10 and 39 to the two payers.
	f.add(t, f.peer, core.Data{"amount": yen(110), "tax_refund": refund(peer, "customs_confirmed", 10),
		"payers": []core.Data{{"member_id": peer, "amount": 88}, {"member_id": me, "amount": 22}}})
	shared := wantAmounts(49, 970, 0, 0)
	before := f.checkRefunds(t, f.peer, shared, wantAmounts(39, 727, 0, 0), 49)
	list := f.read(t, f.peer, TaxRefunds)
	settlement := f.read(t, f.Actor, Settlement)
	f.checkRefunds(t, f.Actor, shared, wantAmounts(10, 243, 0, 0), 49)

	private := personal(yen(3300))
	private["tax_refund"] = refund(me, "pending_customs", 300)
	f.add(t, f.Actor, private)
	after := f.checkRefunds(t, f.Actor, shared, wantAmounts(1708, 0, 0, 0), 2474)
	equal(t, after["balances"], before["balances"])
	rows, _ := after["balances"].([]core.Data)
	equal(t, rows[0]["pending_refunds"], cny(10))
	equal(t, rows[1]["pending_refunds"], cny(39))
	equal(t, f.read(t, f.Actor, Settlement), settlement)
	equal(t, f.read(t, f.peer, Balances), before)
	equal(t, f.read(t, f.peer, TaxRefunds), list)
}

func TestRefundThresholdFloorsEachPurchaseBeforeGroupingAcrossPayers(t *testing.T) {
	f := example()
	me := f.Actor.MemberID
	tr := refund(me, "pending_customs", 420)
	tr["tax_included"], tr["estimated_refund"] = yen(4621), yen(333)
	// The ledger date is deliberately different from purchase_date.
	f.add(t, f.Actor, core.Data{"date": "2026-12-20", "amount": yen(4621), "tax_refund": tr})
	confirmed := refund(me, "customs_confirmed", 79)
	confirmed["tax_included"] = yen(879)
	f.add(t, f.peer, core.Data{"amount": yen(879), "tax_refund": confirmed})
	// 4621 + 879 would reach the threshold if truncated only once.
	// Individually the receipts contribute 4200 + 799. A failed purchase
	// or a different passport, date or store cannot bridge the gap.
	for key, value := range (core.Data{
		"status": "failed", "passport_member_id": f.peer.MemberID, "purchase_date": "2026-12-20", "store": "星原",
	}) {
		other := refund(me, "refunded", 1)
		other[key] = value
		if key == "status" {
			delete(other, "refunded")
		}
		f.add(t, f.Actor, core.Data{"amount": yen(11), "tax_refund": other})
	}
	f.checkRefunds(t, f.Actor, wantAmounts(383, 1615, 0, 0), wantAmounts(0, 1615, 0, 0), 383)
	// A received refund contributes its purchase but no longer its estimate.
	back := refund(me, "refunded", 1)
	back["tax_included"], back["estimated_refund"] = yen(2), yen(0)
	f.add(t, f.peer, core.Data{"amount": yen(2), "tax_refund": back})
	f.checkRefunds(t, f.Actor, wantAmounts(1998, 0, 0, 0), wantAmounts(1615, 0, 0, 0), 1998)
	f.checkRefunds(t, f.peer, wantAmounts(1998, 0, 0, 0), wantAmounts(383, 0, 0, 0), 1998)
}

func TestPrivateRefundFollowsOwnerAfterNameIsReclaimed(t *testing.T) {
	f := example()
	private := personal(yen(5500))
	private["tax_refund"] = refund(f.Actor.MemberID, "pending_customs", 500)
	f.add(t, f.Actor, private)
	f.Image.Records[core.Key{Kind: "member", ID: f.Actor.MemberID}].Data["_user_id"] = f.peer.UserID
	f.Image.Records[core.Key{Kind: "member", ID: f.peer.MemberID}].Data["_user_id"] = f.Actor.UserID
	empty := wantAmounts(0, 0, 0, 0)
	f.checkRefunds(t, f.Actor, empty, wantAmounts(2425, 0, 0, 0), 2425)
	f.checkRefunds(t, f.peer, empty, empty, 0)
	equal(t, f.read(t, f.peer, TaxRefunds)["groups"], []core.Data{})
}

func TestBalancesExcludeExpensesWithInconsistentPrivateMarkers(t *testing.T) {
	f := example()
	saved := f.add(t, f.Actor, core.Data{"amount": yen(5500), "tax_refund": refund(f.Actor.MemberID, "pending_customs", 500)})
	r := f.Image.Records[core.Key{Kind: "expense", ID: saved.String("id")}]
	empty := wantAmounts(0, 0, 0, 0)
	for _, private := range []bool{true, false} {
		if private {
			r.PrivateTo = f.Actor.UserID
		} else {
			r.PrivateTo = ""
			core.Object(r.Data["split"])["mode"] = "personal"
		}
		f.Image.Records[r.Key] = r
		for _, viewer := range []core.Actor{f.Actor, f.peer} {
			b := f.read(t, viewer, Balances)
			equal(t, b["refund_summary"], core.Data{"shared": empty, "mine": empty})
			equal(t, b["pending_refunds"], cny(0))
			equal(t, b["my_spent"], cny(0))
		}
	}
}

func TestRefundPayerSharesConserveRoundedTotalAtLargeWeights(t *testing.T) {
	// Exercise tiny shares, half-unit ties and products far beyond int64.
	const total = fields.MaxAmount
	for _, estimate := range []int64{0, 1, 10, total / 11} {
		for i, paid := range []int64{1, total / 3, total / 2, total - 1} {
			f := example()
			tr := refund(f.Actor.MemberID, "pending_customs", total/11)
			tr["tax_included"], tr["estimated_refund"] = yen(total), yen(estimate)
			payers := []core.Data{{"member_id": f.Actor.MemberID, "amount": total - paid}, {"member_id": f.peer.MemberID, "amount": paid}}
			if i%2 == 0 {
				payers[0], payers[1] = payers[1], payers[0]
			}
			f.add(t, f.Actor, core.Data{"amount": yen(total), "charged": cny(100), "tax_refund": tr, "payers": payers})
			// 1 yen = 97/20 fen. The later payer gets the floor of their
			// fraction, and the earlier payer keeps the final minor unit.
			converted := (estimate*97 + 10) / 20
			product := new(big.Int).Mul(big.NewInt(converted), big.NewInt(paid))
			last := product.Quo(product, big.NewInt(total)).Int64()
			shared := wantAmounts(converted, 0, 0, 0)
			b := f.checkRefunds(t, f.Actor, shared, wantAmounts(converted-last, 0, 0, 0), converted)
			peer := f.checkRefunds(t, f.peer, shared, wantAmounts(last, 0, 0, 0), converted)
			equal(t, b["balances"], peer["balances"])
			rows, _ := b["balances"].([]core.Data)
			equal(t, rows[0]["pending_refunds"], cny(converted-last))
			equal(t, rows[1]["pending_refunds"], cny(last))
		}
	}
}

func TestRefundCountsDistinguishUnknownThresholdFromMissingRate(t *testing.T) {
	f := example()
	for k := range f.Image.Records {
		if k.Kind == "rate" {
			delete(f.Image.Records, k)
		}
	}
	add := func(actor core.Actor, status, cur string, n int64, own bool) {
		t.Helper()
		tr := refund(actor.MemberID, status, n)
		tr["tax_included"], tr["estimated_refund"] = money(n*11, cur), money(n, cur)
		d := core.Data{"amount": tr["tax_included"]}
		if own {
			d = personal(money(n*11, cur))
		}
		if cur != "CNY" {
			d["charged"] = cny(100)
		}
		d["tax_refund"] = tr
		f.add(t, actor, d)
	}
	add(f.Actor, "pending_customs", "JPY", 500, false)
	add(f.peer, "pending_customs", "JPY", 100, false)
	add(f.peer, "pending_customs", "USD", 100, false)
	add(f.Actor, "pending_customs", "CNY", 100, false)
	add(f.Actor, "customs_confirmed", "USD", 10, false)
	add(f.Actor, "customs_confirmed", "USD", 20, true)
	add(f.Actor, "pending_customs", "USD", 20, true)
	add(f.Actor, "failed", "JPY", 100, false)
	add(f.Actor, "refunded", "JPY", 100, false)
	shared := wantAmounts(0, 0, 3, 2)
	f.checkRefunds(t, f.Actor, shared, wantAmounts(0, 0, 3, 2), 0)
	f.checkRefunds(t, f.peer, shared, wantAmounts(0, 0, 1, 1), 0)

	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.05"})
	f.Seed("rate", "", core.Data{"currency": "USD", "rate": "7"})
	shared = wantAmounts(2570, 500, 0, 2)
	f.checkRefunds(t, f.Actor, shared, wantAmounts(2710, 0, 0, 2), 2710)
	f.checkRefunds(t, f.peer, shared, wantAmounts(0, 500, 0, 1), 2570)
}

func TestMissingRefundRateCountsOnePurchasePerPayerEvenWithNoEffectiveCost(t *testing.T) {
	f := example()
	guest := f.Seed("member", "", core.Data{"name": "星原", "order": 3, "status": "active"}).ID
	tr := refund(guest, "customs_confirmed", 10)
	tr["tax_included"], tr["estimated_refund"] = money(110, "USD"), money(10, "USD")
	f.add(t, f.Actor, core.Data{"amount": tr["tax_included"], "tax_refund": tr, "payers": []core.Data{
		{"member_id": f.Actor.MemberID, "amount": 60}, {"member_id": f.peer.MemberID, "amount": 50},
	}})
	missing := wantAmounts(0, 0, 1, 0)
	for _, actor := range []core.Actor{f.Actor, f.peer} {
		b := f.checkRefunds(t, actor, missing, missing, 0)
		equal(t, b["my_spent"], cny(0))
		equal(t, b["settled"], false)
	}
}

func TestSettlementIgnoresOutstandingEstimatesAboveSafeRange(t *testing.T) {
	f := example()
	// A known charge keeps each purchase small. Only the expected refunds
	// overflow when combined, and neither has actually arrived.
	for range 3 {
		tr := refund(f.Actor.MemberID, "customs_confirmed", fields.MaxAmount/12)
		f.add(t, f.Actor, core.Data{
			"amount": tr["tax_included"], "tax_refund": tr, "charged": cny(100),
			"split": core.Data{"mode": "subset", "parts": []core.Data{{"member_id": f.Actor.MemberID}}},
		})
	}
	equal(t, f.read(t, f.Actor, Settlement), core.Data{"settled": true, "transfers": []core.Data{}})
	for _, fn := range []report{Balances, TaxRefunds} {
		err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error { _, e := fn(v); return e })
		if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != core.RuleViolation || p.Rule != "amount_out_of_range" {
			t.Fatal(err)
		}
	}
}
