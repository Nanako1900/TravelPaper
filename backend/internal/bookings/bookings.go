// Package bookings manages standalone and item-linked reservations in a book.
package bookings

import (
	"io/fs"
	"slices"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
)

// Register installs the booking commands, public projection and replay rules.
func Register(e *changes.Engine) {
	e.Project("booking", project)
	e.Guard("booking", guard)
	e.Register("createBooking", changes.Policy{}, create)
	for _, name := range []string{"patchBooking", "deleteBooking", "claimBooking", "unclaimBooking", "markBookingBooked"} {
		e.Register(name, changes.Policy{}, edit)
	}
}

// List returns the live reservations by deadline, undated entries last.
func List(v *changes.View) ([]core.Data, error) {
	rows := v.List("booking")
	// View.List orders by ID. Preserve that tie-breaker for equal dates.
	slices.SortStableFunc(rows, func(a, b core.Record) int {
		x, y := a.Data.String("due_date"), b.Data.String("due_date")
		if x == "" || y == "" {
			return strings.Compare(y, x)
		}
		return strings.Compare(x, y)
	})
	out := v.RenderAll(rows)
	if slices.ContainsFunc(out, func(d core.Data) bool { return d == nil }) {
		return nil, diagnostic.At("bookings", "read booking", fs.ErrInvalid)
	}
	return out, nil
}

func create(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if err := cmd.CheckCreate("booking_id"); err != nil {
		return changes.Result{}, err
	}
	if !fields.Only(cmd.Input, editable...) {
		return changes.Result{}, core.Invalid("body")
	}
	d := document(cmd.Input)
	if _, specified := cmd.Input["status"]; !specified {
		d["status"] = "todo"
	}
	return saveBooking(ed, cmd, core.Record{}, d)
}

func edit(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	r, err := ed.CheckEdit(cmd, "booking", "bookings", "read booking")
	if err != nil {
		return changes.Result{}, err
	}
	if validate(r.Data) != nil {
		return changes.Result{}, diagnostic.At("bookings", "read booking", fs.ErrInvalid)
	}
	if cmd.Name == "deleteBooking" {
		return ed.Remove(cmd, r, "bookings", "delete booking")
	}
	d, err := apply(r.Data, ed.Actor.MemberID, cmd)
	if err != nil {
		return changes.Result{}, err
	}
	return saveBooking(ed, cmd, r, d)
}

func saveBooking(ed *changes.Editor, cmd changes.Command, r core.Record, d core.Data) (changes.Result, error) {
	if err := validate(d); err != nil {
		return changes.Result{}, err
	}
	if err := references(ed.View, r.ID, d, false); err != nil {
		return changes.Result{}, err
	}
	if r.ID == "" {
		created, err := ed.Create("booking", cmd.ReservedID, d, "")
		return ed.Reply(201, created, diagnostic.At("bookings", "create booking", err))
	}
	next, err := ed.Update(r, cmd.Version, d)
	if err != nil {
		return changes.Result{}, diagnostic.At("bookings", "update booking", err)
	}
	if cmd.Name == "markBookingBooked" && cmd.Input.Bool("record_expense") {
		err = diagnostic.At("bookings", "record payment", recordPayment(ed, next))
	}
	return ed.Reply(0, next, err)
}

func recordPayment(ed *changes.Editor, booking core.Record) error {
	d := booking.Data
	if !fields.Integer(core.Object(d["paid"])["amount"], 1, fields.MaxAmount) {
		return core.Rule("booking_payment_required")
	}
	input := core.Data{"booking_id": booking.ID, "item_id": d["item_id"], "amount": d["paid"], "description": d["title"]}
	if item, ok := ed.Get("item", d.String("item_id")); ok {
		input["category"] = item.Data["type"]
	}
	_, err := expenses.Create(ed, input)
	return err
}

// Only PATCH merges a partial money object. Marking as booked takes a
// complete payment or null, and leaves omitted fields untouched.
func apply(d core.Data, member string, cmd changes.Command) (core.Data, error) {
	in := cmd.Input
	switch cmd.Name {
	case "patchBooking":
		if len(in) == 0 || !fields.Only(in, editable...) {
			return nil, core.Invalid("body")
		}
		if in["paid"] != nil && len(core.Object(in["paid"])) == 0 {
			return nil, core.Invalid("paid")
		}
		return fields.Merge(d, in), nil
	case "claimBooking", "unclaimBooking":
		if len(in) != 0 {
			return nil, core.Invalid("body")
		}
		owner := d.String("assignee_member_id")
		switch {
		case cmd.Name == "unclaimBooking" && owner != member:
			return nil, &core.Error{Code: core.Forbidden}
		case cmd.Name == "unclaimBooking":
			d["assignee_member_id"] = nil
		case owner != "" && owner != member:
			return nil, core.Rule("booking_already_claimed")
		default:
			d["assignee_member_id"] = member
		}
	case "markBookingBooked":
		if in != nil && !fields.Only(in, "paid", "confirmation_no", "record_expense") {
			return nil, core.Invalid("body")
		}
		if !fields.OptionalBool(in, "record_expense") {
			return nil, core.Invalid("record_expense")
		}
		for _, key := range []string{"paid", "confirmation_no"} {
			if value, present := in[key]; present {
				d[key] = value
			}
		}
		d["status"] = "booked"
		if d["assignee_member_id"] == nil {
			d["assignee_member_id"] = member
		}
	default:
		return nil, core.Invalid("operation")
	}
	return d, nil
}
