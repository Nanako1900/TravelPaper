// Package bookings manages standalone and item-linked reservations in a book.
package bookings

import (
	"errors"
	"io/fs"
	"maps"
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
	e.Register("patchBooking", changes.Policy{}, edit)
	e.Register("deleteBooking", changes.Policy{}, edit)
	e.Register("claimBooking", changes.Policy{}, edit)
	e.Register("unclaimBooking", changes.Policy{}, edit)
	e.Register("markBookingBooked", changes.Policy{}, edit)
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
	out := make([]core.Data, 0, len(rows))
	for _, row := range rows {
		body := v.Render(row)
		if body == nil {
			return nil, diagnostic.At("bookings", "read booking", fs.ErrInvalid)
		}
		out = append(out, body)
	}
	return out, nil
}

func create(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if cmd.Target != "" {
		return changes.Result{}, core.Invalid("booking_id")
	}
	if cmd.Version != nil {
		return changes.Result{}, core.Invalid("If-Match")
	}
	if !fields.Only(cmd.Input, editable...) {
		return changes.Result{}, core.Invalid("body")
	}
	d := document(cmd.Input)
	if _, specified := cmd.Input["status"]; !specified {
		d["status"] = "todo"
	}
	if err := validate(d); err != nil {
		return changes.Result{}, err
	}
	if err := references(ed.View, "", d, false); err != nil {
		return changes.Result{}, err
	}
	r, err := ed.Create("booking", cmd.ReservedID, d, "")
	if err != nil {
		return changes.Result{}, diagnostic.At("bookings", "create booking", err)
	}
	return changes.Result{Status: 201, Body: ed.Render(r)}, nil
}

func edit(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	r, err := ed.Check("booking", cmd.Target, cmd.Version)
	if err != nil {
		if conflict, ok := errors.AsType[*core.Error](err); ok && conflict.Code == core.VersionConflict && core.Object(conflict.Current) == nil {
			return changes.Result{}, diagnostic.At("bookings", "read booking", fs.ErrInvalid)
		}
		return changes.Result{}, diagnostic.At("bookings", "check version", err)
	}
	if validate(r.Data) != nil {
		return changes.Result{}, diagnostic.At("bookings", "read booking", fs.ErrInvalid)
	}
	if cmd.Name == "deleteBooking" {
		if len(cmd.Input) != 0 {
			return changes.Result{}, core.Invalid("body")
		}
		if err = ed.Delete(r, cmd.Version); err != nil {
			return changes.Result{}, diagnostic.At("bookings", "delete booking", err)
		}
		return changes.Result{Status: 204}, nil
	}
	d, err := apply(r.Data, ed.Actor.MemberID, cmd)
	if err != nil {
		return changes.Result{}, err
	}
	if err = validate(d); err != nil {
		return changes.Result{}, err
	}
	if err = references(ed.View, r.ID, d, false); err != nil {
		return changes.Result{}, err
	}
	next, err := ed.Update(r, cmd.Version, d)
	if err != nil {
		return changes.Result{}, diagnostic.At("bookings", "update booking", err)
	}
	if cmd.Name == "markBookingBooked" && cmd.Input.Bool("record_expense") {
		if err = recordPayment(ed, next); err != nil {
			return changes.Result{}, diagnostic.At("bookings", "record payment", err)
		}
	}
	return changes.Result{Body: ed.Render(next)}, nil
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
		if cmd.Name == "claimBooking" {
			if owner != "" && owner != member {
				return nil, core.Rule("booking_already_claimed")
			}
			d["assignee_member_id"] = member
		} else {
			if owner != member {
				return nil, &core.Error{Code: core.Forbidden}
			}
			d["assignee_member_id"] = nil
		}
	case "markBookingBooked":
		if in != nil && !fields.Only(in, "paid", "confirmation_no", "record_expense") {
			return nil, core.Invalid("body")
		}
		if raw, present := in["record_expense"]; present {
			if _, ok := raw.(bool); !ok {
				return nil, core.Invalid("record_expense")
			}
		}
		values := maps.Clone(in)
		delete(values, "record_expense")
		maps.Copy(d, values)
		d["status"] = "booked"
		if d["assignee_member_id"] == nil {
			d["assignee_member_id"] = member
		}
	default:
		return nil, core.Invalid("operation")
	}
	return d, nil
}
