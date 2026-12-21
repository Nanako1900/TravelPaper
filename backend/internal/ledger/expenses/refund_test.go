package expenses

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func refund(id string) core.Data {
	return core.Data{
		"status": "pending_customs", "passport_member_id": id, "store": "雾川",
		"purchase_date": "2026-12-30", "tax_rate": "0.10", "tax_included": yen(4620),
	}
}

func hints(body any) any { return core.Object(core.Object(body)["tax_refund"])["hints"] }

func below(n int64) core.Data {
	return core.Data{"kind": "below_threshold", "store_day_total": yen(n), "shortfall": yen(5000 - n)}
}

func leave() core.Data { return core.Data{"kind": "leave_by", "date": "2027-03-30"} }

func TestTaxDefaultsPatchAndClearWithoutPersistingHints(t *testing.T) {
	f := example()
	id := idOf(f.run(t, f.Actor, add(nil)))
	tr := refund(f.peer.MemberID)
	tr["tax_included"] = yen(1000)
	added := f.run(t, f.Actor, patch(id, 1, core.Data{"tax_refund": tr}))
	expected := fields.Merge(tr, core.Data{
		"refunded": nil, "refund_method": nil, "estimated_refund": yen(90), "hints": []any{below(909), leave()},
	})
	same(t, core.Object(added.Body)["tax_refund"], expected)
	delete(expected, "hints")
	same(t, f.row(id).Data["tax_refund"], expected)
	next := core.Data{
		"tax_rate": "0.08", "tax_included": core.Data{"amount": 1080}, "estimated_refund": core.Data{"amount": 76},
		"purchase_date": "2028-01-01", "refund_method": "星原",
	}
	updated := f.run(t, f.peer, patch(id, 2, core.Data{"tax_refund": next}))
	expected = fields.Merge(expected, next)
	expected["hints"] = []any{below(1000), core.Data{"kind": "leave_by", "date": "2028-03-31"}}
	same(t, core.Object(updated.Body)["tax_refund"], expected)
	clearedMethod := f.run(t, f.Actor, patch(id, 3, core.Data{"tax_refund": core.Data{"refund_method": nil}}))
	expected["refund_method"] = nil
	same(t, core.Object(clearedMethod.Body)["tax_refund"], expected)
	cleared := f.run(t, f.Actor, patch(id, 4, core.Data{"tax_refund": nil}))
	if value, present := core.Object(cleared.Body)["tax_refund"]; !present || value != nil {
		t.Fatalf("expected explicit null, got %v", cleared)
	}
}

func TestHintsGroupVisibleStoreDayByPassportCurrencyAndStatus(t *testing.T) {
	f := example()
	me := f.Actor.MemberID
	first := f.run(t, f.Actor, add(core.Data{"category": "food", "tax_refund": refund(me)}))
	id := idOf(first)
	food := core.Data{"kind": "consumable"}
	same(t, hints(first.Body), []any{below(4200), leave(), food})
	for k, value := range (core.Data{"passport_member_id": f.peer.MemberID, "store": "星原", "purchase_date": "2026-12-29", "status": "failed"}) {
		other := refund(me)
		other[k] = value
		f.run(t, f.Actor, add(core.Data{"tax_refund": other}))
		same(t, hints(f.get(t, f.Actor, id)), []any{below(4200), leave(), food})
	}
	foreign := refund(me)
	foreign["tax_included"] = amount(4620, "CNY")
	res := f.run(t, f.Actor, add(core.Data{"amount": amount(4620, "CNY"), "tax_refund": foreign}))
	same(t, hints(res.Body), []any{leave()})
	same(t, hints(f.get(t, f.Actor, id)), []any{below(4200), leave(), food})
	// The two other purchases round down individually to 799 and 1 yen.
	confirmed := fields.Merge(refund(me), core.Data{"status": "customs_confirmed", "tax_included": yen(879)})
	res = f.run(t, f.Actor, add(core.Data{"amount": yen(879), "tax_refund": confirmed}))
	same(t, hints(res.Body), []any{})
	same(t, hints(f.get(t, f.Actor, id)), []any{below(4999), leave(), food})
	received := fields.Merge(refund(me), core.Data{"status": "refunded", "refunded": yen(0), "tax_included": yen(2)})
	res = f.run(t, f.Actor, add(core.Data{"amount": yen(2), "tax_refund": received}))
	same(t, hints(res.Body), []any{})
	f.read(t, f.peer, func(v *changes.View) {
		rows, err := List(v, core.Data{"category": "food", "tax_refund": "pending_customs"})
		if err != nil || len(rows) != 1 || rows[0]["id"] != id {
			t.Fatalf("filter failed: %v %v", rows, err)
		}
		same(t, hints(rows[0]), []any{leave(), food})
	})
	f.run(t, f.Actor, remove(idOf(res), 1))
	same(t, hints(f.get(t, f.Actor, id)), []any{below(4999), leave(), food})
}

func received(status string) core.Data {
	next := core.Data{"status": status, "refunded": nil}
	if status == "refunded" {
		next["refunded"] = yen(420)
	}
	return next
}

func TestAllRefundTransitionsAndHistoricalCreation(t *testing.T) {
	statuses := []string{"pending_customs", "customs_confirmed", "refunded", "failed"}
	for i, from := range statuses {
		for j, to := range statuses {
			t.Run(from+"-"+to, func(t *testing.T) {
				f := example()
				tr := fields.Merge(refund(f.peer.MemberID), received(from))
				id := idOf(f.run(t, f.Actor, add(core.Data{"tax_refund": tr})))
				cmd := patch(id, 1, core.Data{"tax_refund": received(to)})
				if j != i && (i >= 2 || j < i) {
					f.reject(t, f.Actor, cmd, core.Rule("invalid_refund_transition"))
					return
				}
				next := core.Object(f.run(t, f.Actor, cmd).Body)
				got := core.Object(next["tax_refund"])
				same(t, got["status"], to)
				same(t, got["refunded"], received(to)["refunded"])
				same(t, next["version"], 2)
				if to != "pending_customs" {
					same(t, got["hints"], []any{})
				}
			})
		}
	}
}

func TestRefundUsesAgreedRateForActualArrivalAndUndoRestoresPending(t *testing.T) {
	f := example()
	input := core.Data{"tax_refund": refund(f.peer.MemberID), "charged": amount(2000, "CNY")}
	created := f.run(t, f.Actor, add(input))
	id := idOf(created)
	same(t, core.Object(created.Body)["effective"], amount(2000, "CNY"))
	arrived := f.run(t, f.peer, patch(id, 1, core.Data{"tax_refund": received("refunded")}))
	same(t, core.Object(arrived.Body)["effective"], amount(2000, "CNY"))
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.05"})
	same(t, f.get(t, f.Actor, id)["effective"], amount(-100, "CNY"))
	undo := f.run(t, f.Actor, changes.Command{Name: "revertChangeSet", Target: arrived.GroupID})
	same(t, core.Object(undo.Body)["results"], []core.Data{{
		"op_id": f.Image.Groups[arrived.GroupID].Ops[0].ID, "outcome": "reverted", "reason": nil,
	}})
	restored := f.get(t, f.Actor, id)
	same(t, restored["version"], 3)
	same(t, restored["tax_refund"], core.Object(created.Body)["tax_refund"])
	same(t, restored["effective"], amount(2000, "CNY"))
}

func TestReceivedRefundCannotExceedMergedTaxIncludedAmount(t *testing.T) {
	f := example()
	tr := fields.Merge(refund(f.Actor.MemberID), received("refunded"))
	tr["tax_included"] = yen(419)
	// The purchase is larger than the taxable portion on this receipt.
	f.reject(t, f.Actor, add(core.Data{"tax_refund": tr}), core.Rule("tax_refund_exceeds_included"))
	tr["tax_included"] = yen(420)
	id := idOf(f.run(t, f.Actor, add(core.Data{"tax_refund": tr})))
	row := f.row(id)
	for field, n := range map[string]int64{"refunded": 421, "tax_included": 419} {
		change := core.Data{field: core.Data{"amount": n}}
		cmd := patch(id, 1, core.Data{"tax_refund": change})
		f.reject(t, f.ai(f.Actor), cmd, core.Rule("tax_refund_exceeds_included"))
		merged := fields.Merge(core.Object(row.Data["tax_refund"]), change)
		f.decide(t, f.Propose(row, "tax_refund", merged), false)
	}
	f.run(t, f.peer, patch(id, 1, core.Data{"tax_refund": core.Data{"refunded": yen(419), "tax_included": yen(419)}}))
	same(t, core.Object(f.row(id).Data["tax_refund"])["refunded"], yen(419))
}

func TestOlderExcessRefundRemainsReadableAndCanBeCorrected(t *testing.T) {
	f := example()
	tr := fields.Merge(refund(f.Actor.MemberID), received("refunded"))
	id := idOf(f.run(t, f.Actor, add(core.Data{"tax_refund": tr})))
	core.Object(f.row(id).Data["tax_refund"])["refunded"] = yen(4621)
	same(t, core.Object(f.get(t, f.peer, id)["tax_refund"])["refunded"], yen(4621))
	f.reject(t, f.Actor, patch(id, 1, core.Data{"description": "雾川"}), core.Rule("tax_refund_exceeds_included"))
	correction := f.run(t, f.Actor, patch(id, 1, core.Data{"tax_refund": core.Data{"refunded": yen(420)}}))
	revert := f.run(t, f.Actor, changes.Command{Name: "revertChangeSet", Target: correction.GroupID})
	same(t, core.Object(revert.Body)["results"], []core.Data{{
		"op_id": f.Image.Groups[correction.GroupID].Ops[0].ID, "outcome": "skipped", "reason": "changed_since",
	}})
	same(t, core.Object(f.get(t, f.peer, id)["tax_refund"])["refunded"], yen(420))
}

func TestAmountBoundsAtWriteAndReadAfterRateChange(t *testing.T) {
	f := example()
	large := add(core.Data{"amount": yen(fields.MaxAmount)})
	created := f.run(t, f.Actor, large)
	id := idOf(created)
	same(t, core.Object(created.Body)["amount"], yen(fields.MaxAmount))
	same(t, core.Object(created.Body)["effective"], nil)
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.05"})
	same(t, f.get(t, f.Actor, id)["effective"], nil)
	f.reject(t, f.Actor, large, core.Rule("amount_out_of_range"))
	f.reject(t, f.Actor, patch(id, 1, core.Data{"description": "星原"}), core.Rule("amount_out_of_range"))
	tr := refund(f.Actor.MemberID)
	tr["estimated_refund"] = yen(fields.MaxAmount)
	f.reject(t, f.Actor, add(core.Data{"tax_refund": tr}), core.Rule("amount_out_of_range"))
	updated := f.run(t, f.Actor, patch(id, 1, core.Data{"charged": amount(1, "CNY")}))
	same(t, core.Object(updated.Body)["effective"], amount(1, "CNY"))
}
