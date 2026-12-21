package guidance

const (
	itemVersion  = "Item version from get_day."
	placeName    = "Venue name for maps."
	placeAddress = "Verified street address. For transport use the local station (arrival for inbound, departure for outbound)."
	placeURL     = "HTTP(S) map link."
)

var itemFields = hints{
	"version":                  itemVersion,
	"date":                     "Local date. For stays, use check-in.",
	"after":                    "Omit for time order, null for first, ID to follow.",
	"title":                    "Name only. No city names. Use transport.from and transport.to for stations, preferences in note.",
	"type":                     "Category, default other.",
	"candidates":               "2 to 6 options, best match first. Hidden in shares.",
	"candidates[]":             "Include pros and cons. Use add_photo for one or two photos.",
	"decide_by":                "YYYY-MM-DD or null. decision_due starts three days before and includes overdue choices.",
	"note":                     "Short plain-text paragraphs.",
	"links":                    "Full list. [] clears.",
	"links[]":                  "Label and URL.",
	"links[].label":            "Display text.",
	"links[].url":              "HTTP(S), max 2048 characters.",
	"time":                     "Local time. Edits preserve order.",
	"time.kind":                "Clock precision.",
	"time.start":               "Local HH:MM start.",
	"time.end":                 "Later HH:MM, same day.",
	"time.label":               "Nonblank period, 1–10 characters. Local order uses 凌晨 / pre-dawn 03:00, 清晨 / dawn 06:00, 早上 / early 08:00, 上午 / morning 09:00, 中午 / noon 12:00, 下午 / afternoon 15:00, 傍晚 / dusk 18:00, 晚上 / evening 20:00, 深夜 / night 23:00. Also match whole labels 早晨/早饭/早餐/breakfast 08:00, 午饭/午餐/lunch 12:00, 下午茶 15:00, 黄昏 18:00, 夜/晚饭/晚餐/dinner 20:00. New ties follow existing ones. Custom labels sort after known times and before none.",
	"participant_ids":          "[] includes everyone, even later arrivals.",
	"participant_ids[]":        "Active member ID.",
	"place":                    "Venue details.",
	"place.name":               placeName,
	"place.address":            placeAddress,
	"place.maps_url":           placeURL,
	"estimate":                 "Check connected tools or ask.",
	"estimate.min":             "Lower bound, minor units.",
	"estimate.max":             "Upper bound, minor units.",
	"estimate.currency":        "ISO 4217 code.",
	"estimate_per_person":      "False for group total.",
	"needs_booking":            "True adds a booking. False detaches it. Wait for a choice.",
	"highlight":                "Key sight. Add a photo.",
	"cover_photo_id":           "Item photo ID. Null restores first.",
	"transport":                "Intercity ticket.",
	"transport.from":           "Departure station.",
	"transport.to":             "Arrival station.",
	"transport.service":        "Service or line.",
	"transport.number":         "Train or flight number.",
	"transport.pax":            "Passenger count.",
	"transport.depart_time":    "Depart HH:MM.",
	"transport.arrive_time":    "Arrive HH:MM.",
	"transport.seat_class":     "Travel class.",
	"transport.fare":           "Per-person fare.",
	"transport.fare.amount":    "Minor units per person.",
	"transport.fare.currency":  "ISO 4217 code.",
	"transport.booking_rule":   "Sale key from get_rules.",
	"transport.reservation_no": "Booking code.",
	"transport.seats":          "Assigned seats.",
	"transport.pickup":         "Ticket pickup.",
	"stay":                     "Lodging dates and room.",
	"stay.check_in_date":       "Check-in on item date.",
	"stay.check_out_date":      "Later checkout date.",
	"stay.check_in_time":       "Check-in HH:MM.",
	"stay.check_out_time":      "Checkout HH:MM.",
	"stay.room":                "Room category.",
	"stay.guests":              "Guest count.",
	"stay.confirmation_no":     "Booking code.",
}

// The same content fields describe a candidate nested in an initial list and
// one edited directly. Candidates have their own ID and share the item version.
func candidateHelp(path string) string {
	switch path {
	case "name":
		return "Real name, 1–80. Omit city, rank and status."
	case "note":
		return "Pros and cons."
	case "version":
		return "Parent item version from get_day."
	case "candidate_id":
		return "Candidate UUIDv7 from get_day."
	default:
		return itemFields[path]
	}
}

var legFields = hints{
	"date":            "Local leg date.",
	"leg_id":          "Leg ID for edits.",
	"version":         "Leg version for edits.",
	"mode":            "Required even on edits.",
	"line":            "Line, 1–100 characters. Omit to preserve or use null to clear.",
	"minutes":         "Travel minutes.",
	"note":            "Flag estimates here.",
	"cost":            "Full fare and currency.",
	"cost.amount":     "Minor units, zero if free.",
	"cost.currency":   "ISO 4217 code.",
	"cost_per_person": "False for group total.",
	"maps_url":        "HTTP(S) verified route after checkout. Null uses automatic directions.",
}

var bookingFields = hints{
	"booking_id":         "Booking ID for edits.",
	"version":            "Booking version for edits.",
	"title":              "New task name.",
	"item_id":            "Decided item ID or null for standalone.",
	"assignee_member_id": "Responsible member ID.",
	"due_date":           "Booking deadline.",
	"status":             "Default todo.",
	"paid":               "Paid price, separate from ledger.",
	"paid.amount":        "Paid minor units.",
	"paid.currency":      "ISO 4217 code.",
	"free_cancel_until":  "Last free cancellation date.",
	"confirmation_no":    "Booking code.",
	"note":               "Booking terms.",
}
