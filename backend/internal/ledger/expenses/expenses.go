// Package expenses manages shared and account-private ledger entries.
package expenses

import (
	"errors"
	"io/fs"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Register installs the same handlers, replay checks and projections for
// every transport. Only the expense owns the link to a booking.
func Register(e *changes.Engine) {
	e.Register("createExpense", changes.Policy{}, create)
	e.Register("patchExpense", changes.Policy{}, edit)
	e.Register("deleteExpense", changes.Policy{}, edit)
	e.Guard("expense", guard)
	e.Project("expense", project)
	e.TrackLink("expense", "booking_id", "booking", "expense_id")
}

// Create lets a booking record the payment in its own change set.
func Create(ed *changes.Editor, input core.Data) (core.Record, error) {
	d, err := document(ed.View, nil, input)
	if err != nil {
		return core.Record{}, err
	}
	var owner string
	if personal(d) {
		owner = ed.Actor.UserID
	}
	row, err := ed.Create("expense", "", d, owner)
	return row, diagnostic.At("expenses", "create expense", err)
}

func create(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if cmd.Target != "" {
		return changes.Result{}, core.Invalid("expense_id")
	}
	if cmd.Version != nil {
		return changes.Result{}, core.Invalid("If-Match")
	}
	r, err := Create(ed, cmd.Input)
	if err != nil {
		return changes.Result{}, err
	}
	body, err := render(ed.View, r)
	return changes.Result{Status: 201, Body: body}, err
}

func edit(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	r, err := ed.Check("expense", cmd.Target, cmd.Version)
	if err != nil {
		if conflict, ok := errors.AsType[*core.Error](err); ok && conflict.Code == core.VersionConflict && core.Object(conflict.Current) == nil {
			return changes.Result{}, diagnostic.At("expenses", "read expense", fs.ErrInvalid)
		}
		return changes.Result{}, diagnostic.At("expenses", "check version", err)
	}
	if cmd.Name == "deleteExpense" {
		if len(cmd.Input) != 0 {
			return changes.Result{}, core.Invalid("body")
		}
		if err = ed.Delete(r, cmd.Version); err != nil {
			return changes.Result{}, diagnostic.At("expenses", "delete expense", err)
		}
		return changes.Result{Status: 204}, nil
	}
	d, err := document(ed.View, &r, cmd.Input)
	if err != nil {
		return changes.Result{}, err
	}
	next, err := ed.Update(r, cmd.Version, d)
	if err != nil {
		return changes.Result{}, diagnostic.At("expenses", "update expense", err)
	}
	body, err := render(ed.View, next)
	return changes.Result{Body: body}, err
}
