package expenses

import (
	"errors"
	"reflect"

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
		if current == nil || current.DeletedAt != nil || !reflect.DeepEqual(current.Data, next.Data) {
			return &core.Error{Code: core.Forbidden}
		}
		return nil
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
	if len(d) != len(editable) || !fields.Only(d, editable...) {
		return &core.Error{Code: core.Forbidden}
	}
	if err := checkWrite(v, current, d); err != nil {
		if problem, ok := errors.AsType[*core.Error](err); ok && problem.Code == core.InvalidRequest {
			return &core.Error{Code: core.Forbidden}
		}
		return err
	}
	return nil
}

func checkWrite(v *changes.View, current *core.Record, d core.Data) error {
	var old core.Data
	if current != nil {
		old = current.Data
		switch core.Object(d["split"]).String("mode") {
		case "equal", "subset", "shares", "exact", "personal":
		default:
			return core.Invalid("split")
		}
		if personal(d) != (current.PrivateTo != "") {
			return core.Rule("expense_visibility_fixed")
		}
		if !v.Reverting() && !transition(core.Object(old["tax_refund"]), core.Object(d["tax_refund"])) {
			return core.Rule("invalid_refund_transition")
		}
	}
	if err := validate(d); err != nil {
		return err
	}
	// Check the merged receipt on every write, including historical replay.
	// Older receipts must remain readable so their amounts can be corrected.
	if tr := core.Object(d["tax_refund"]); tr["refunded"] != nil &&
		model.Money(tr["refunded"]).Amount > model.Money(tr["tax_included"]).Amount {
		return core.Rule("tax_refund_exceeds_included")
	}
	expense := model.Expense(d)
	if personal(d) && !mine(v.Actor, current, d, expense) {
		return core.Rule("personal_is_mine")
	}
	if err := references(v, current, d); err != nil {
		return err
	}
	settle := v.Book().Data.String("settle_currency")
	// A private purchase must not lock the settlement currency for everyone.
	// Keep its old charge for the owner, but only value a matching charge.
	if charge := expense.Charged; charge != nil {
		historical := personal(d) && charge.Currency != settle && (v.Reverting() || model.Money(old["charged"]) == *charge)
		if !historical && (charge.Currency != settle || expense.Amount.Currency == settle) {
			return core.Invalid("charged")
		}
	}
	rates := model.Rates(v)
	if _, err := calc.Effective(expense, settle, rates); err != nil {
		return err
	}
	_, err := calc.PendingRefund(expense, settle, rates)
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
func mine(actor core.Actor, current *core.Record, d core.Data, expense calc.Expense) bool {
	if d["booking_id"] != nil || len(expense.Payers) != 1 || len(expense.Split.Parts) != 1 {
		return false
	}
	var old core.Data
	if current != nil {
		if current.PrivateTo != actor.UserID {
			return false
		}
		old = current.Data
	}
	payer := expense.Payers[0].MemberID
	if payer != expense.Split.Parts[0].MemberID || payer != actor.MemberID && !includes(people(old, "payers"), payer) {
		return false
	}
	passport := core.Object(d["tax_refund"]).String("passport_member_id")
	return passport == "" || passport == actor.MemberID || passport == core.Object(old["tax_refund"]).String("passport_member_id")
}

func references(v *changes.View, current *core.Record, d core.Data) error {
	var old core.Data
	var id string
	if current != nil {
		id = current.ID
		old = current.Data
	}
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
	for _, raw := range people {
		if core.Object(raw).String("member_id") == id {
			return true
		}
	}
	return false
}
