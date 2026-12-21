// Package schedule defines the ordering and cross-resource invariants shared
// by day views, items, legs and bookings. It never obtains a database handle.
package schedule

import (
	"cmp"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// MaxItems is the maximum size of a DayDetail timeline.
const MaxItems = 300

// InBook checks the inclusive span of local date labels.
func InBook(v *changes.View, date string) bool {
	d := v.Book().Data
	return fields.Date(date) && d.String("start_date") <= date && date <= d.String("end_date")
}

// Order breaks ties deterministically, including after a trash recovery.
func Order(a, b core.Record) int {
	return cmp.Or(cmp.Compare(a.Data.String("sort"), b.Data.String("sort")), cmp.Compare(a.ID, b.ID))
}

// Items returns the timeline that both reads and positional writes use.
func Items(v *changes.View, date string) []core.Record {
	return timeline(v.List("item"), date, core.Record{})
}

func timeline(all []core.Record, date string, next core.Record) []core.Record {
	rows := []core.Record{}
	for _, r := range all {
		if r.ID != next.ID && r.Data.String("date") == date {
			rows = append(rows, r)
		}
	}
	if next.ID != "" && next.DeletedAt == nil && next.Data.String("date") == date {
		rows = append(rows, next)
	}
	slices.SortFunc(rows, Order)
	return rows
}

// Night selects a stay on [check-in, check-out). Prefer the latest arrival,
// with the earlier timeline position as the tie breaker.
func Night(all []core.Record, date string) (core.Record, bool) {
	var chosen core.Record
	for _, r := range all {
		stay := core.Object(r.Data["stay"])
		if r.Data.String("type") != "stay" || stay == nil || date < stay.String("check_in_date") || date >= stay.String("check_out_date") {
			continue
		}
		d, prev := r.Data.String("date"), chosen.Data.String("date")
		if chosen.ID == "" || d > prev || d == prev && Order(r, chosen) < 0 {
			chosen = r
		}
	}
	return chosen, chosen.ID != ""
}

// Adjacent accepts one open end only at a timeline boundary. A stay
// need not have been booked before someone starts planning their route.
func Adjacent(items []core.Record, from, to string) bool {
	if len(items) == 0 || from == to {
		return false
	}
	if from == "" {
		return to == items[0].ID
	}
	if to == "" {
		return from == items[len(items)-1].ID
	}
	for i := 1; i < len(items); i++ {
		if items[i-1].ID == from && items[i].ID == to {
			return true
		}
	}
	return false
}

// Displaced returns legs whose endpoints would no longer be adjacent.
// Their deletion must precede the item operation so undo restores the
// timeline before it checks each leg.
func Displaced(v *changes.View, next core.Record) []core.Record {
	dates := map[string][]core.Record{next.Data.String("date"): nil}
	if old, ok := v.Get("item", next.ID); ok {
		dates[old.Data.String("date")] = nil
	}
	all := v.List("item")
	for d := range dates {
		dates[d] = timeline(all, d, next)
	}
	var bad []core.Record
	for _, leg := range v.List("leg") {
		d := leg.Data
		if rows, ok := dates[d.String("date")]; ok && !Adjacent(rows, d.String("from_item_id"), d.String("to_item_id")) {
			bad = append(bad, leg)
		}
	}
	return bad
}

// Linked returns the unique live booking for an item.
func Linked(v *changes.View, id string) (core.Record, bool) {
	if id != "" {
		for _, r := range v.List("booking") {
			if r.Data.String("item_id") == id {
				return r, true
			}
		}
	}
	return core.Record{}, false
}

// BindBooking remembers which property or service the item represented
// when this link was written. The item ID alone survives a change of choice.
func BindBooking(booking, item core.Data) {
	if chosen := item.String("chosen_candidate_id"); chosen != "" {
		booking["_candidate_id"] = chosen
	} else {
		delete(booking, "_candidate_id")
	}
}

// BookingMatches protects both directions of a historical link. Ordinary
// items and bookings without an item have no candidate binding.
func BookingMatches(booking, item core.Data) bool {
	value, bound := booking["_candidate_id"]
	if !bound {
		return item["chosen_candidate_id"] == nil
	}
	id, ok := value.(string)
	return ok && core.ValidID(id) && id == item["chosen_candidate_id"]
}

// SyncBooking translates an explicit needs_booking edit into a second
// operation in the same group. Detaching must never erase booking details.
func SyncBooking(ed *changes.Editor, item core.Record, need bool) error {
	if need && core.Undecided(item.Data) {
		return core.Rule("item_undecided")
	}
	b, ok := Linked(ed.View, item.ID)
	if ok == need {
		return nil
	}
	if ok {
		b.Data["item_id"] = nil
		BindBooking(b.Data, nil)
		_, err := ed.Update(b, &b.Version, b.Data)
		return err
	}
	data := core.Data{
		"item_id": item.ID, "title": item.Data["title"], "status": "todo",
		"paid": nil, "free_cancel_until": nil, "assignee_member_id": nil, "due_date": nil,
		"confirmation_no": nil, "note": nil, "expense_id": nil,
	}
	BindBooking(data, item.Data)
	_, err := ed.Create("booking", "", data, "")
	return err
}

// Photo allows only shared photos already visible in this book.
func Photo(v *changes.View, id string) bool {
	p, ok := v.Get("attachment", id)
	return ok && p.PrivateTo == "" && p.Data.String("visibility") == "book" && p.Data.String("role") == "photo"
}
