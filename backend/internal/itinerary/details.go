package itinerary

import (
	"regexp"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

var bookingRule = regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)*$`)

// Complete nullable fields only after validating the merged values. Required
// inputs such as pax and check_out_date never have inferred defaults.
func completeDetails(d core.Data) (changed bool) {
	fill := func(key string, names ...string) {
		if obj := core.Object(d[key]); obj != nil {
			for _, name := range names {
				if _, ok := obj[name]; !ok {
					obj[name] = nil
					changed = true
				}
			}
		}
	}
	fill("place", "address", "maps_url")
	fill("transport", "number", "depart_time", "arrive_time", "seat_class", "fare", "booking_rule", "reservation_no", "seats", "pickup")
	fill("stay", "check_in_time", "check_out_time", "room", "guests", "confirmation_no")
	return changed
}

func details(v *changes.View, parent, d core.Data) error {
	for _, key := range []string{"stay", "transport"} {
		if d[key] != nil && parent.String("type") != key {
			return core.Rule("item_type_details_mismatch")
		}
	}
	if d["transport"] != nil && !validTransport(core.Object(d["transport"])) {
		return core.Invalid("transport")
	}
	if d["stay"] != nil {
		return checkStay(v, parent.String("date"), core.Object(d["stay"]))
	}
	return nil
}

func validTransport(d core.Data) bool {
	if !fields.Only(d, "from", "to", "service", "pax", "number", "depart_time", "arrive_time",
		"seat_class", "fare", "booking_rule", "reservation_no", "seats", "pickup") {
		return false
	}
	if !fields.Text(d["from"], 120) || !fields.Text(d["to"], 120) ||
		!fields.Text(d["service"], 80) || !fields.Integer(d["pax"], 1, 12) {
		return false
	}
	if d["fare"] != nil && !fields.Money(d["fare"]) ||
		d["reservation_no"] != nil && !fields.Text(d["reservation_no"], 60) ||
		d["booking_rule"] != nil && (!fields.String(d["booking_rule"], 100) || !bookingRule.MatchString(d.String("booking_rule"))) {
		return false
	}
	for key, limit := range map[string]int{"number": 60, "seat_class": 60, "seats": 200, "pickup": 500} {
		if d[key] != nil && !fields.String(d[key], limit) {
			return false
		}
	}
	// Ticket times can span midnight, independently of the item's time range.
	return clocks(d, "depart_time", "arrive_time")
}

func clocks(d core.Data, keys ...string) bool {
	for _, key := range keys {
		if d[key] != nil && !fields.Clock(d.String(key)) {
			return false
		}
	}
	return true
}

func checkStay(v *changes.View, date string, d core.Data) error {
	in, out := d.String("check_in_date"), d.String("check_out_date")
	if !fields.Only(d, "check_in_date", "check_out_date", "check_in_time", "check_out_time", "room", "guests", "confirmation_no") ||
		!fields.Date(in) || !fields.Date(out) || !clocks(d, "check_in_time", "check_out_time") ||
		d["room"] != nil && !fields.String(d["room"], 120) ||
		d["guests"] != nil && !fields.Integer(d["guests"], 1, 12) ||
		d["confirmation_no"] != nil && !fields.Text(d["confirmation_no"], 60) {
		return core.Invalid("stay")
	}
	if in != date || out <= in {
		return core.Rule("invalid_date_range")
	}
	if !schedule.InBook(v, out) {
		return core.Rule("date_outside_book")
	}
	return nil
}
