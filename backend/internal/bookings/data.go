package bookings

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

var editable = []string{
	"title", "item_id", "assignee_member_id", "due_date", "status",
	"paid", "free_cancel_until", "confirmation_no", "note",
}

var stored = append(slices.Clone(editable), "_restored_from", "_candidate_id", "expense_id")

func project(v *changes.View, r core.Record) core.Data {
	if validate(r.Data) != nil {
		return nil
	}
	r.Data = document(r.Data)
	for _, expense := range v.List("expense") {
		if expense.PrivateTo == "" && expense.Data.String("booking_id") == r.ID {
			r.Data["expense_id"] = expense.ID
			break
		}
	}
	attachments.Include(v, "booking", r.ID, r.Data)
	return r.Public()
}

// Keep every nullable property in the response, including omitted inputs.
func document(d core.Data) core.Data {
	out := d.Pick(editable...)
	out["expense_id"] = nil
	return out
}

func validate(d core.Data) error {
	// A booking deadline may precede the trip.
	switch {
	case !fields.Text(d["title"], 100):
		return core.Invalid("title")
	case !slices.Contains([]string{"todo", "booked", "dropped"}, d.String("status")):
		return core.Invalid("status")
	case d["item_id"] != nil && !core.ValidID(d.String("item_id")):
		return core.Invalid("item_id")
	case d["assignee_member_id"] != nil && !core.ValidID(d.String("assignee_member_id")):
		return core.Invalid("assignee_member_id")
	case d["due_date"] != nil && !fields.Date(d.String("due_date")):
		return core.Invalid("due_date")
	case d["free_cancel_until"] != nil && !fields.Date(d.String("free_cancel_until")):
		return core.Invalid("free_cancel_until")
	case d["paid"] != nil && !fields.Money(d["paid"]):
		return core.Invalid("paid")
	case d["confirmation_no"] != nil && !fields.Text(d["confirmation_no"], 60):
		return core.Invalid("confirmation_no")
	case d["note"] != nil && !fields.String(d["note"], 500):
		return core.Invalid("note")
	}
	return nil
}

func references(v *changes.View, id string, d core.Data, replay bool) error {
	if memberID := d.String("assignee_member_id"); memberID != "" {
		m, ok := v.Get("member", memberID)
		if !ok || m.PrivateTo != "" || m.Data.String("status") != "active" {
			return &core.Error{Code: core.NotFound}
		}
	}
	var selected core.Data
	if itemID := d.String("item_id"); itemID != "" {
		item, ok := v.Get("item", itemID)
		if !ok || item.PrivateTo != "" {
			return &core.Error{Code: core.NotFound}
		}
		if core.Undecided(item.Data) {
			return core.Rule("item_undecided")
		}
		if linked, found := schedule.Linked(v, itemID); found && linked.ID != id {
			return core.Rule("already_exists")
		}
		selected = item.Data
	}
	if !replay {
		schedule.BindBooking(d, selected)
	} else if !schedule.BookingMatches(d, selected) {
		return &core.Error{Code: core.NotFound}
	}
	return nil
}

// Recheck old images against today's membership and links. A deleted
// booking does not reserve an item, so recovery may now conflict.
func guard(v *changes.View, before *core.Record, after core.Record) error {
	if after.PrivateTo != "" || before != nil && before.PrivateTo != "" || after.Data["expense_id"] != nil {
		return &core.Error{Code: core.Forbidden}
	}
	if !fields.Only(after.Data, stored...) || validate(after.Data) != nil {
		return &core.Error{Code: core.Forbidden}
	}
	if after.DeletedAt != nil {
		// A deletion cannot edit the booking that trash recovery will restore.
		return changes.CheckDeletion(before, after)
	}
	return references(v, after.ID, after.Data, true)
}
