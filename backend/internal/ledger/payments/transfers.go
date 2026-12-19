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
	e.Register("cancelTransfer", changes.Policy{HumanOnly: true}, cancel)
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
	payer, found := v.Get("member", from)
	recipient, ok := v.Get("member", to)
	if !found || !ok || payer.Data.String("status") != "active" || recipient.Data.String("status") != "active" {
		return "", &core.Error{Code: core.NotFound}
	}
	if from != v.Actor.MemberID && payer.Data["_user_id"] != nil {
		return "", &core.Error{Code: core.Forbidden}
	}
	if recipient.Data["_user_id"] == nil {
		return "confirmed", nil
	}
	return "sent", nil
}

// Check the actor first, even for stale requests. Only the appropriate party
// may see a conflict response or act on a pending transfer.
func pending(ed *changes.Editor, cmd changes.Command, party, rule string) (core.Record, error) {
	r, ok := ed.Get("transfer", cmd.Target)
	if !ok {
		return core.Record{}, &core.Error{Code: core.NotFound}
	}
	if r.Data.String(party) != ed.Actor.MemberID {
		return core.Record{}, &core.Error{Code: core.Forbidden}
	}
	if _, err := ed.Check("transfer", r.ID, cmd.Version); err != nil {
		return core.Record{}, err
	}
	if len(cmd.Input) != 0 {
		return core.Record{}, core.Invalid("body")
	}
	if r.Data.String("status") != "sent" {
		return core.Record{}, core.Rule(rule)
	}
	return r, nil
}

func confirm(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	r, err := pending(ed, cmd, "to_member_id", "not_sent")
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
	r, err := pending(ed, cmd, "from_member_id", "already_confirmed")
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

// A held operation may only mark a new transfer. Check both claims again:
// an unclaimed recipient may now have to confirm receipt in person.
func guardTransfer(v *changes.View, before *core.Record, after core.Record) error {
	forbidden := &core.Error{Code: core.Forbidden}
	if !shared(v, before, after) {
		return forbidden
	}
	if before != nil {
		// A web payer may undo a mark or undo a cancellation. Neither
		// direction can edit the amount, participants or receipt status.
		toggled := (before.DeletedAt == nil) != (after.DeletedAt == nil)
		if !v.Reverting() || v.Actor.Via != core.Web || before.Data.String("from_member_id") != v.Actor.MemberID ||
			before.Data.String("status") != "sent" || !toggled || !reflect.DeepEqual(before.Data, after.Data) {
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
