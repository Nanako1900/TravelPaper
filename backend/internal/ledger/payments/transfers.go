// Package payments records settlement transfers and per-book exchange rates.
package payments

import (
	"maps"
	"reflect"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

// Register installs the write policies and the checks used to replay history.
func Register(e *changes.Engine) {
	e.Register("markTransferSent", changes.Policy{}, mark)
	e.Register("recordTransferReceived", changes.Policy{HumanOnly: true, RequireIdempotency: true}, receive)
	e.Register("confirmTransfer", changes.Policy{HumanOnly: true}, changeTransfer)
	e.Register("cancelTransfer", changes.Policy{HumanOnly: true, History: true}, changeTransfer)
	e.Register("setRate", changes.Policy{History: true}, setRate)
	e.Guard("transfer", guardTransfer)
	e.Guard("rate", guardRate)
	e.Project("rate", projectRate)
}

func mark(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if !fields.Only(cmd.Input, "from_member_id", "to_member_id", "amount") {
		return changes.Result{}, core.Invalid("body")
	}
	data := maps.Clone(cmd.Input)
	if _, present := data["from_member_id"]; !present && ed.Actor.Via == core.MCP {
		data["from_member_id"] = ed.Actor.MemberID
	}
	status, err := initialStatus(ed.View, data)
	if err != nil {
		return changes.Result{}, err
	}
	data["status"] = status
	record, err := ed.Create("transfer", "", data, "")
	return ed.Reply(201, record, err)
}

// Both endpoints take the same transfer, but allow different actors.
func validateTransfer(v *changes.View, d core.Data) (payerClaimed, recipientClaimed bool, err error) {
	from, to := d.String("from_member_id"), d.String("to_member_id")
	if !core.ValidID(from) {
		return false, false, core.Invalid("from_member_id")
	}
	if !core.ValidID(to) || from == to {
		return false, false, core.Invalid("to_member_id")
	}
	amount := core.Object(d["amount"])
	if !fields.Money(amount) || !fields.Integer(amount["amount"], 1, fields.MaxAmount) ||
		amount.String("currency") != v.Book().Data.String("settle_currency") {
		return false, false, core.Invalid("amount")
	}
	payer, err := claimed(v, from)
	if err != nil {
		return false, false, err
	}
	recipient, err := claimed(v, to)
	return payer, recipient, err
}

func initialStatus(v *changes.View, d core.Data) (string, error) {
	payer, recipient, err := validateTransfer(v, d)
	if err != nil {
		return "", err
	}
	switch {
	case !recipient && v.Actor.Via != core.Web:
		return "", &core.Error{Code: core.HumanOnly}
	case d.String("from_member_id") != v.Actor.MemberID && payer:
		return "", &core.Error{Code: core.Forbidden}
	}
	// Recheck under the book lock on both creation and replay. Even if the
	// recipient has since left, an earlier mark still awaits confirmation.
	if row, match := pendingTransfer(v, d); match {
		return "", &core.Error{Code: core.TransferAlreadySent, Current: v.Render(row)}
	}
	if !recipient {
		return "confirmed", nil
	}
	return "sent", nil
}

// List is ordered by ID. Prefer the first exact match, falling back to
// the first in-flight record in this direction for a receipt conflict.
func pendingTransfer(v *changes.View, d core.Data) (core.Record, bool) {
	from, to := d.String("from_member_id"), d.String("to_member_id")
	value := model.Money(d["amount"])
	var first core.Record
	for _, row := range v.List("transfer") {
		if row.PrivateTo != "" || row.Data.String("status") != "sent" ||
			row.Data.String("from_member_id") != from || row.Data.String("to_member_id") != to {
			continue
		}
		if model.Money(row.Data["amount"]) == value {
			return row, true
		}
		if first.ID == "" {
			first = row
		}
	}
	return first, false
}

// A departed name keeps its account binding but can have a proxy.
func claimed(v *changes.View, id string) (bool, error) {
	m, ok := v.Get("member", id)
	if ok && m.PrivateTo == "" {
		switch m.Data.String("status") {
		case "active":
			return m.Data["_user_id"] != nil, nil
		case "left", "removed":
			return false, nil
		}
	}
	return false, &core.Error{Code: core.NotFound}
}

// Only the original marker can retract an immediate confirmation. A payer
// leaving the book never makes a two-step confirmation reversible.
func cancelStatus(v *changes.View, r core.Record) (string, error) {
	marker, oneStep := v.TransferMark(r.ID)
	if marker && oneStep {
		return "confirmed", nil
	}
	from := r.Data.String("from_member_id")
	if !oneStep && (marker || from == v.Actor.MemberID || canCancelForDepartedPayer(v, r)) {
		return "sent", nil
	}
	return "", &core.Error{Code: core.Forbidden}
}

// An active unclaimed name still has its original marker. The broader
// permission applies only when the payer has left or been removed.
func canCancelForDepartedPayer(v *changes.View, r core.Record) bool {
	if r.Data.String("status") != "sent" {
		return false
	}
	payer, ok := v.Get("member", r.Data.String("from_member_id"))
	if !ok || payer.PrivateTo != "" {
		return false
	}
	status := payer.Data.String("status")
	actor, ok := v.Get("member", v.Actor.MemberID)
	return (status == "left" || status == "removed") && ok && actor.Data.String("status") == "active"
}

func confirmStatus(v *changes.View, r core.Record) (string, error) {
	to := r.Data.String("to_member_id")
	recipient, err := claimed(v, to)
	if err != nil {
		return "", err
	}
	if recipient && to != v.Actor.MemberID {
		return "", &core.Error{Code: core.Forbidden}
	}
	return "sent", nil
}

// Check the actor before exposing a conflict, then the version before the
// business rule so authorized callers can refresh a stale transfer.
func changeTransfer(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	r, ok := ed.Get("transfer", cmd.Target)
	if !ok {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	cancel := cmd.Name == "cancelTransfer"
	allowed, rule := confirmStatus, "not_sent"
	if cancel {
		allowed, rule = cancelStatus, "already_confirmed"
	}
	status, err := allowed(ed.View, r)
	if err != nil {
		return changes.Result{}, err
	}
	if _, err = ed.Check("transfer", r.ID, cmd.Version); err != nil {
		return changes.Result{}, err
	}
	switch {
	case len(cmd.Input) != 0:
		return changes.Result{}, core.Invalid("body")
	case r.Data.String("status") != status:
		return changes.Result{}, core.Rule(rule)
	case cancel:
		if err = ed.Delete(r, cmd.Version); err != nil {
			return changes.Result{}, err
		}
		return changes.Result{Status: 204}, nil
	}
	return confirm(ed, r)
}

func confirm(ed *changes.Editor, r core.Record) (changes.Result, error) {
	r.Data["status"] = "confirmed"
	next, err := ed.Update(r, &r.Version, r.Data)
	return ed.Reply(200, next, err)
}

// Recheck both parties when approving a proposal or restoring a mark.
func guardTransfer(v *changes.View, before *core.Record, after core.Record) error {
	forbidden := &core.Error{Code: core.Forbidden}
	if !v.SharedChange(before, after) {
		return forbidden
	}
	if before == nil {
		// Approval runs as a web actor. Even a legacy AI proposal may
		// only create an in-flight payment, never confirm receipt.
		if after.Data.String("status") != "sent" {
			return forbidden
		}
	} else {
		// An inverse can only toggle presence, preserving all business fields.
		toggled := (before.DeletedAt == nil) != (after.DeletedAt == nil)
		if !v.Reverting() || v.Actor.Via != core.Web || !toggled || !reflect.DeepEqual(before.Data, after.Data) {
			return forbidden
		}
		status, err := cancelStatus(v, *before)
		if err != nil || status != before.Data.String("status") {
			return forbidden
		}
		if after.DeletedAt != nil {
			return nil
		}
	}
	d := after.Data
	if after.DeletedAt != nil || !fields.Only(d, "from_member_id", "to_member_id", "amount", "status") {
		return forbidden
	}
	if before != nil && d.String("status") == "confirmed" && v.RecordedReceipt(after.ID) {
		// A redo restores this exact receipt. It cannot implicitly confirm
		// a different mark that appeared after the cancellation.
		pending, err := receiptTarget(v, d)
		if err != nil || pending.ID != "" {
			return forbidden
		}
		return nil
	}
	status, err := initialStatus(v, d)
	if err != nil || status != d.String("status") {
		return forbidden
	}
	return nil
}
