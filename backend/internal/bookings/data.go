package bookings

import (
	"reflect"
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
	out := core.Data{"expense_id": nil}
	for _, key := range editable {
		out[key] = d[key]
	}
	return out
}

func validate(d core.Data) error {
	if !fields.Text(d["title"], 100) {
		return core.Invalid("title")
	}
	switch d.String("status") {
	case "todo", "booked", "dropped":
	default:
		return core.Invalid("status")
	}
	for _, key := range []string{"item_id", "assignee_member_id"} {
		if d[key] != nil && !core.ValidID(d.String(key)) {
			return core.Invalid(key)
		}
	}
	// Deadlines commonly precede the first day of the trip.
	for _, key := range []string{"due_date", "free_cancel_until"} {
		if d[key] != nil && !fields.Date(d.String(key)) {
			return core.Invalid(key)
		}
	}
	if d["paid"] != nil && !fields.Money(d["paid"]) {
		return core.Invalid("paid")
	}
	if d["confirmation_no"] != nil && !fields.Text(d["confirmation_no"], 60) {
		return core.Invalid("confirmation_no")
	}
	if d["note"] != nil && !fields.String(d["note"], 500) {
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
	for key := range after.Data {
		if key != "_restored_from" && key != "_candidate_id" && key != "expense_id" && !slices.Contains(editable, key) {
			return &core.Error{Code: core.Forbidden}
		}
	}
	if validate(after.Data) != nil {
		return &core.Error{Code: core.Forbidden}
	}
	if after.DeletedAt != nil {
		// A deletion cannot edit the booking that trash recovery will restore.
		if before == nil || before.DeletedAt != nil || !reflect.DeepEqual(before.Data, after.Data) {
			return &core.Error{Code: core.Forbidden}
		}
		return nil
	}
	return references(v, after.ID, after.Data, true)
}
