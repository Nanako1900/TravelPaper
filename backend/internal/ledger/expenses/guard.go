package expenses

import (
	"errors"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

// History may restore an earlier refund state, but cannot transfer a private
// row, reserve someone else's booking or alter the data in a deletion.
func guard(v *changes.View, current *core.Record, next core.Record) error {
	if !core.ValidID(next.ID) || next.BookID != v.BookID || next.PrivateTo != "" && next.PrivateTo != v.Actor.UserID ||
		current != nil && (current.Key != next.Key || current.BookID != v.BookID || current.PrivateTo != next.PrivateTo) ||
		personal(next.Data) != (next.PrivateTo != "") {
		return &core.Error{Code: core.Forbidden}
	}
	if next.DeletedAt != nil {
		return changes.CheckDeletion(current, next)
	}
	// The engine hands the guard detached records. Validate the exact stored
	// fields so a proposal cannot store incomplete defaults or computed data.
	d := next.Data
	if _, restored := d["_restored_from"]; restored {
		if !core.ValidID(d.String("_restored_from")) || current == nil ||
			current.DeletedAt == nil && d["_restored_from"] != current.Data["_restored_from"] {
			return &core.Error{Code: core.Forbidden}
		}
		delete(d, "_restored_from")
	}
	if !fields.Exact(d, editable...) {
		return &core.Error{Code: core.Forbidden}
	}
	err := checkWrite(v, current, d)
	if problem, ok := errors.AsType[*core.Error](err); ok && problem.Code == core.InvalidRequest {
		return &core.Error{Code: core.Forbidden}
	}
	return err
}

func checkWrite(v *changes.View, current *core.Record, d core.Data) error {
	var previous core.Record
	if current != nil {
		previous = *current
		switch core.Object(d["split"]).String("mode") {
		case "equal", "subset", "shares", "exact", "personal":
		default:
			return core.Invalid("split")
		}
		if personal(d) != (current.PrivateTo != "") {
			return core.Rule("expense_visibility_fixed")
		}
		if !v.Reverting() && !transition(core.Object(previous.Data["tax_refund"]), core.Object(d["tax_refund"])) {
			return core.Rule("invalid_refund_transition")
		}
	}
	if err := validate(d); err != nil {
		return err
	}
	// Check the merged receipt on every write, including historical replay.
	// Older receipts must remain readable so their amounts can be corrected.
	expense := model.Expense(d)
	if tr := expense.TaxRefund; tr != nil {
		included := model.Money(core.Object(d["tax_refund"])["tax_included"]).Amount
		if tr.Refunded != nil && tr.Refunded.Amount > included {
			return core.Rule("tax_refund_exceeds_included")
		}
		if included > expense.Amount.Amount {
			return core.Rule("tax_included_exceeds_amount")
		}
	}
	if personal(d) && !mine(v.Actor, previous, d, expense) {
		return core.Rule("personal_is_mine")
	}
	if err := references(v, previous, d); err != nil {
		return err
	}
	settle := v.Book().Data.String("settle_currency")
	// A private purchase must not lock the settlement currency for everyone.
	// Keep its old charge for the owner, but only value a matching charge.
	if charge := expense.Charged; charge != nil {
		historical := personal(d) && charge.Currency != settle && (v.Reverting() || model.Money(previous.Data["charged"]) == *charge)
		if !historical && (charge.Currency != settle || expense.Amount.Currency == settle) {
			return core.Invalid("charged")
		}
	}
	_, _, err := calc.Amounts(expense, settle, model.Rates(v))
	return err
}

func transition(old, next core.Data) bool {
	from, to := old.String("status"), next.String("status")
	if old == nil || next == nil || !refundStatus(to) || from == to || from == "pending_customs" {
		return true
	}
	return from == "customs_confirmed" && (to == "refunded" || to == "failed")
}

// Only the same account can retain an earlier personal allocation after it
// claims a different name. New assignments always use its current name.
func mine(actor core.Actor, previous core.Record, d core.Data, expense calc.Expense) bool {
	if d["booking_id"] != nil || len(expense.Payers) != 1 || len(expense.Split.Parts) != 1 {
		return false
	}
	if previous.PrivateTo != "" && previous.PrivateTo != actor.UserID {
		return false
	}
	payer := expense.Payers[0].MemberID
	if payer != expense.Split.Parts[0].MemberID || payer != actor.MemberID && !includes(people(previous.Data, "payers"), payer) {
		return false
	}
	passport := core.Object(d["tax_refund"]).String("passport_member_id")
	return passport == "" || passport == actor.MemberID || passport == core.Object(previous.Data["tax_refund"]).String("passport_member_id")
}

func references(v *changes.View, previous core.Record, d core.Data) error {
	id, old := previous.ID, previous.Data
	if err := members(v, old, d); err != nil {
		return err
	}
	// An unchanged historical link must not shorten a purchase's own
	// recovery period. New associations still require live shared targets.
	for _, kind := range []string{"item", "booking"} {
		key := kind + "_id"
		if d[key] == nil || old[key] == d[key] {
			continue
		}
		row, ok := v.Get(kind, d.String(key))
		if !ok || row.PrivateTo != "" {
			return &core.Error{Code: core.NotFound}
		}
	}
	if booking := d.String("booking_id"); booking != "" {
		for _, row := range v.List("expense") {
			if row.ID != id && row.Data.String("booking_id") == booking {
				return core.Rule("already_exists")
			}
		}
	}
	return nil
}

func members(v *changes.View, old, d core.Data) error {
	known := func(id string, existing bool) bool {
		row, ok := v.Get("member", id)
		return ok && row.PrivateTo == "" && (existing || row.Data.String("status") == "active")
	}
	for _, key := range []string{"payers", "parts"} {
		before := people(old, key)
		for _, raw := range people(d, key) {
			id := core.Object(raw).String("member_id")
			if !known(id, includes(before, id)) {
				return &core.Error{Code: core.NotFound}
			}
		}
	}
	passport := core.Object(d["tax_refund"]).String("passport_member_id")
	if passport != "" && !known(passport, passport == core.Object(old["tax_refund"]).String("passport_member_id")) {
		return &core.Error{Code: core.NotFound}
	}
	return nil
}

func people(d core.Data, key string) []any {
	if key == "parts" {
		d = core.Object(d["split"])
	}
	return array(d[key])
}

func includes(people []any, id string) bool {
	return slices.ContainsFunc(people, func(raw any) bool { return core.Object(raw).String("member_id") == id })
}

// Involves checks both sides of the split, including historical allocations.
func Involves(d core.Data, id string) bool {
	return includes(people(d, "payers"), id) || includes(people(d, "parts"), id)
}
