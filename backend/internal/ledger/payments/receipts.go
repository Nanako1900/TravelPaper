package payments

import (
	"maps"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

func receive(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if err := cmd.CheckCreate("transfer_id"); err != nil {
		return changes.Result{}, err
	}
	if !fields.Only(cmd.Input, "from_member_id", "to_member_id", "amount") {
		return changes.Result{}, core.Invalid("body")
	}
	pending, err := receiptTarget(ed.View, cmd.Input)
	if err != nil {
		return changes.Result{}, err
	}
	if pending.ID != "" {
		return confirm(ed, pending)
	}
	data := maps.Clone(cmd.Input)
	data["status"] = "confirmed"
	row, err := ed.Create("transfer", "", data, "")
	return ed.Reply(201, row, err)
}

// An existing mark follows ordinary two-step confirmation rules. Only a
// new one-step receipt (zero target) needs room in both current balances.
func receiptTarget(v *changes.View, d core.Data) (core.Record, error) {
	_, recipient, err := validateTransfer(v, d)
	if err != nil {
		return core.Record{}, err
	}
	from, to := d.String("from_member_id"), d.String("to_member_id")
	if !recipient || to != v.Actor.MemberID {
		return core.Record{}, &core.Error{Code: core.Forbidden}
	}
	pending, match := pendingTransfer(v, d)
	if match {
		return pending, nil
	}
	if pending.ID != "" {
		return core.Record{}, &core.Error{Code: core.TransferAlreadySent, Current: v.Render(pending)}
	}
	balances, err := calc.CostBalances(model.Input(v))
	if err != nil {
		return core.Record{}, err
	}
	var debt, credit int64
	for _, b := range balances {
		switch b.MemberID {
		case from:
			debt = -b.Net
		case to:
			credit = b.Net
		}
	}
	if model.Money(d["amount"]).Amount > min(debt, credit) {
		return core.Record{}, core.Rule("receipt_exceeds_balance")
	}
	return core.Record{}, nil
}
