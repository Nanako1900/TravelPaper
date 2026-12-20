// Package payments records settlement transfers and per-book exchange rates.
package payments

import (
	"maps"
	"reflect"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// Register installs the write policies and the checks used to replay history.
func Register(e *changes.Engine) {
	e.Register("markTransferSent", changes.Policy{}, mark)
	e.Register("confirmTransfer", changes.Policy{HumanOnly: true}, confirm)
	e.Register("cancelTransfer", changes.Policy{HumanOnly: true, History: true}, cancel)
	e.Register("setRate", changes.Policy{History: true}, setRate)
	e.Guard("transfer", guardTransfer)
	e.Guard("rate", guardRate)
	e.Project("rate", projectRate)
}

func mark(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if !fields.Only(cmd.Input, "from_member_id", "to_member_id", "amount") {
		return changes.Result{}, core.Invalid("body")
	}
	if _, present := cmd.Input["from_member_id"]; !present && ed.Actor.Via == core.MCP && cmd.Input != nil {
		cmd.Input = maps.Clone(cmd.Input)
		cmd.Input["from_member_id"] = ed.Actor.MemberID
	}
	status, err := initialStatus(ed.View, cmd.Input)
	if err != nil {
		return changes.Result{}, err
	}
	data := maps.Clone(cmd.Input)
	data["status"] = status
	record, err := ed.Create("transfer", "", data, "")
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Status: 201, Body: ed.Render(record)}, nil
}

func initialStatus(v *changes.View, d core.Data) (string, error) {
	from, to := d.String("from_member_id"), d.String("to_member_id")
	if !core.ValidID(from) {
		return "", core.Invalid("from_member_id")
	}
	if !core.ValidID(to) || from == to {
		return "", core.Invalid("to_member_id")
	}
	amount := core.Object(d["amount"])
	if !fields.Money(amount) || !fields.Integer(amount["amount"], 1, fields.MaxAmount) ||
		amount.String("currency") != v.Book().Data.String("settle_currency") {
		return "", core.Invalid("amount")
	}
	payer, err := claimed(v, from)
	if err != nil {
		return "", err
	}
	recipient, err := claimed(v, to)
	if err != nil {
		return "", err
	}
	if !recipient && v.Actor.Via != core.Web {
		return "", &core.Error{Code: core.HumanOnly}
	}
	if from != v.Actor.MemberID && payer {
		return "", &core.Error{Code: core.Forbidden}
	}
	if !recipient {
		return "confirmed", nil
	}
	return "sent", nil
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
func checkTransfer(ed *changes.Editor, cmd changes.Command, allowed func(*changes.View, core.Record) (string, error), rule string) (core.Record, error) {
	r, ok := ed.Get("transfer", cmd.Target)
	if !ok {
		return core.Record{}, &core.Error{Code: core.NotFound}
	}
	status, err := allowed(ed.View, r)
	if err != nil {
		return core.Record{}, err
	}
	if _, err = ed.Check("transfer", r.ID, cmd.Version); err != nil {
		return core.Record{}, err
	}
	if len(cmd.Input) != 0 {
		return core.Record{}, core.Invalid("body")
	}
	if r.Data.String("status") != status {
		return core.Record{}, core.Rule(rule)
	}
	return r, nil
}

func confirm(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	r, err := checkTransfer(ed, cmd, confirmStatus, "not_sent")
	if err != nil {
		return changes.Result{}, err
	}
	r.Data["status"] = "confirmed"
	next, err := ed.Update(r, cmd.Version, r.Data)
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Body: ed.Render(next)}, nil
}

func cancel(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	r, err := checkTransfer(ed, cmd, cancelStatus, "already_confirmed")
	if err != nil {
		return changes.Result{}, err
	}
	if err = ed.Delete(r, cmd.Version); err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Status: 204}, nil
}

func shared(v *changes.View, before *core.Record, after core.Record) bool {
	return core.ValidID(after.ID) && after.BookID == v.BookID && after.PrivateTo == "" &&
		(before == nil || before.Key == after.Key && before.BookID == v.BookID && before.PrivateTo == "")
}

// Recheck both parties when approving a proposal or restoring a mark.
func guardTransfer(v *changes.View, before *core.Record, after core.Record) error {
	forbidden := &core.Error{Code: core.Forbidden}
	if !shared(v, before, after) {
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
	status, err := initialStatus(v, d)
	if err != nil || status != d.String("status") {
		return forbidden
	}
	return nil
}
