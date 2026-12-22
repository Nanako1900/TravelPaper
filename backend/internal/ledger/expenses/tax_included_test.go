package expenses

import (
	"errors"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestTaxIncludedCannotExceedPurchaseOnCreationOrMergedEdits(t *testing.T) {
	f := example()
	f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["settle_currency"] = "JPY"
	tr := fields.Merge(refund(f.Actor.MemberID), core.Data{
		"status": "refunded", "tax_included": yen(11000), "refunded": yen(1000),
	})
	created := f.run(t, f.Actor, add(core.Data{"amount": yen(11000), "tax_refund": tr}))
	id := idOf(created)
	same(t, core.Object(created.Body)["effective"], yen(10000))
	want := core.Rule("tax_included_exceeds_amount")
	f.reject(t, f.peer, patch(id, 1, core.Data{"amount": core.Data{"amount": 500}}), want)
	f.reject(t, f.ai(f.Actor), patch(id, 1, core.Data{"tax_refund": core.Data{"tax_included": core.Data{"amount": 11001}}}), want)
	same(t, f.get(t, f.Actor, id), created.Body)
	f.reject(t, f.Actor, add(core.Data{"amount": yen(10999), "tax_refund": tr}), want)
	reduced := f.run(t, f.peer, patch(id, 1, core.Data{
		"amount": yen(500), "tax_refund": core.Data{"tax_included": yen(500), "refunded": yen(45), "estimated_refund": yen(45)},
	}))
	same(t, core.Object(reduced.Body)["effective"], yen(455))
}

func TestTaxIncludedUsesOriginalCurrencyAndAppliesBeforeRefundArrival(t *testing.T) {
	f := example()
	tr := refund(f.Actor.MemberID)
	// A different settlement charge is not the taxable purchase amount.
	id := idOf(f.run(t, f.Actor, add(core.Data{"charged": amount(100, "CNY"), "tax_refund": tr})))
	tooMuch := core.Data{"tax_included": yen(4621)}
	f.reject(t, f.Actor, patch(id, 1, core.Data{"tax_refund": tooMuch}), core.Rule("tax_included_exceeds_amount"))
	f.reject(t, f.Actor, patch(id, 1, core.Data{"tax_refund": core.Data{"tax_included": amount(4621, "CNY")}}), core.Invalid("tax_refund"))
	for _, status := range []string{"pending_customs", "customs_confirmed", "failed"} {
		tr["status"] = status
		f.reject(t, f.Actor, add(core.Data{"amount": yen(4619), "tax_refund": tr}), core.Rule("tax_included_exceeds_amount"))
	}
}

func TestTaxIncludedRejectsAIBatchAndStaleProposalsWithoutPublishingChanges(t *testing.T) {
	f := example()
	id := idOf(f.run(t, f.Actor, add(core.Data{"tax_refund": refund(f.Actor.MemberID)})))
	for _, hold := range []bool{false, true} {
		req := changes.Request{Actor: f.ai(f.Actor), BookID: f.BookID}
		req.Actor.Connection.HoldChanges = hold
		before := f.Image
		ops := []changes.Command{add(nil), patch(id, 1, core.Data{"amount": yen(4619)})}
		res, err := f.Engine.ApplyChanges(t.Context(), req, ops, "")
		problem(t, err, core.Rule("tax_included_exceeds_amount"))
		op, ok := errors.AsType[*changes.OperationError](err)
		if !ok || op.Index != 1 || res != (changes.Result{}) || f.Image != before {
			t.Fatalf("hold=%t: expected rollback at ops[1], got %+v and %v", hold, res, err)
		}
	}
	row := f.row(id)
	oldProposal := fields.Merge(core.Object(row.Data["tax_refund"]), core.Data{"tax_included": yen(4621)})
	f.decide(t, f.Propose(row, "tax_refund", oldProposal), false)
}

func TestTaxIncludedLegacyExpenseIsReadableAndCorrectableButCannotBeReintroduced(t *testing.T) {
	f := example()
	id := idOf(f.run(t, f.Actor, add(core.Data{"tax_refund": refund(f.Actor.MemberID)})))
	// Simulate a receipt written before the purchase bound was enforced.
	core.Object(f.row(id).Data["tax_refund"])["tax_included"] = yen(4621)
	same(t, core.Object(f.get(t, f.peer, id)["tax_refund"])["tax_included"], yen(4621))
	f.reject(t, f.Actor, patch(id, 1, core.Data{"description": "示例之旅"}), core.Rule("tax_included_exceeds_amount"))
	correction := f.run(t, f.peer, patch(id, 1, core.Data{"amount": yen(4621)}))
	revert := f.run(t, f.Actor, changes.Command{Name: "revertChangeSet", Target: correction.GroupID})
	same(t, core.Object(revert.Body)["results"], []core.Data{{
		"op_id": f.Image.Groups[correction.GroupID].Ops[0].ID, "outcome": "skipped", "reason": "changed_since",
	}})
	same(t, f.get(t, f.Actor, id), correction.Body)
}

func TestTaxIncludedLegacyPersonalExpenseRemainsPrivateAndRefundCanBeCleared(t *testing.T) {
	f := example()
	created := f.run(t, f.Actor, f.private())
	id := idOf(created)
	core.Object(f.row(id).Data["tax_refund"])["tax_included"] = yen(4621)
	for _, peer := range []core.Actor{f.peer, f.ai(f.peer)} {
		f.invisible(t, peer, created)
	}
	same(t, core.Object(f.get(t, f.Actor, id)["tax_refund"])["tax_included"], yen(4621))
	f.reject(t, f.ai(f.Actor), patch(id, 1, core.Data{"description": "示例之旅"}), core.Rule("tax_included_exceeds_amount"))
	cleared := f.run(t, f.Actor, patch(id, 1, core.Data{"tax_refund": nil}))
	same(t, core.Object(cleared.Body)["tax_refund"], nil)
	same(t, f.row(id).PrivateTo, f.Actor.UserID)
}
