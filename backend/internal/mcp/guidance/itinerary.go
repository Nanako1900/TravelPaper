package guidance

const (
	itemVersion  = "Current item version from get_day. Reread on conflict."
	placeName    = "Venue or stop name for map searches, 1–120 characters."
	placeAddress = "Verified address, 1–500 characters or null. Ask if missing."
	placeURL     = "HTTP(S) map URL, max 2048 characters, no credentials. Null enables search."
)

var itemFields = hints{
	"version":                  itemVersion,
	"date":                     "Local trip day in YYYY-MM-DD format. Use the check-in date for a stay. A day holds up to 300 items.",
	"after":                    "Omit for chronological insertion. Use null to go first or another item's UUIDv7 to follow it on the same date. Existing items keep their order.",
	"title":                    "Name only. No city names. For transport, put stations in transport.from and transport.to. Keep preferences in note and status on the booking.",
	"type":                     "Item category, default other. Only stay, food, transport and sight allow candidates.",
	"candidates":               "Initial list of 2 to 6 options, best match first. No favorite, voting or choosing for the user. Hidden in shares. Use candidate tools for edits.",
	"candidates[]":             "One option. Give address, price, links, pros and cons, stay or transport details. Use add_photo for one or two candidate photos.",
	"decide_by":                "Local YYYY-MM-DD deadline for candidates or null to clear. decision_due starts three days before and continues while overdue and undecided.",
	"note":                     "Plain text in short paragraphs separated by line breaks, 1–2000 characters, or null to clear.",
	"links":                    "Full list of up to 20 links. [] clears it.",
	"links[]":                  "One label and absolute URL.",
	"links[].label":            "Link text, 1–80 characters.",
	"links[].url":              "Absolute HTTP(S) URL, max 2048 characters, no credentials or spaces.",
	"time":                     "Local time. Use kind exact with start, range with start and end, period with label or none alone. A time edit preserves the existing order.",
	"time.kind":                "Time representation. Include only the fields for the selected kind.",
	"time.start":               "Local start in 24-hour HH:MM format for exact or range.",
	"time.end":                 "Local end in 24-hour HH:MM format for range only. It must be later than start on the same day.",
	"time.label":               "Nonblank period, 1–10 characters. Local order uses 凌晨 / pre-dawn 03:00, 清晨 / dawn 06:00, 早上 / early 08:00, 上午 / morning 09:00, 中午 / noon 12:00, 下午 / afternoon 15:00, 傍晚 / dusk 18:00, 晚上 / evening 20:00, 深夜 / night 23:00. Also match whole labels 早晨/早饭/早餐/breakfast 08:00, 午饭/午餐/lunch 12:00, 下午茶 15:00, 黄昏 18:00, 夜/晚饭/晚餐/dinner 20:00. New ties follow existing ones. Custom labels sort after known times and before none.",
	"participant_ids":          "Up to 12 distinct active member UUIDs. Use [] for everyone, including people who join later.",
	"participant_ids[]":        "UUIDv7 of a participating member from get_book, including unclaimed names.",
	"place":                    "Place name, address and optional maps_url. Null clears it.",
	"place.name":               placeName,
	"place.address":            placeAddress,
	"place.maps_url":           placeURL,
	"estimate":                 "Quote min, max and currency. Use equal bounds for a fixed price or null to clear. Verify prices with connected tools or ask.",
	"estimate.min":             "Lower bound in minor units, at most max.",
	"estimate.max":             "Upper bound in minor units, at least min.",
	"estimate.currency":        "Uppercase ISO 4217 currency of both bounds.",
	"estimate_per_person":      "True for per-person prices. False (default) for party totals.",
	"needs_booking":            "True creates a linked todo booking if needed. Wait until a choice is made for items with candidates. False clears the request and detaches any booking without deleting it.",
	"highlight":                "True marks a featured stop. Aim for two or three per day at most. Add a photo for each highlight and every stay. False is the default on creation.",
	"cover_photo_id":           "Primary photo UUIDv7 from this item's photo_ids. Null restores automatic selection of the first available photo.",
	"transport":                "Ticket for type transport. Supply from, to, service and pax. Null clears it.",
	"transport.from":           "Departure station, 1–120 characters.",
	"transport.to":             "Arrival station, 1–120 characters.",
	"transport.service":        "Line or service, 1–80 characters. Put the train number in number.",
	"transport.number":         "Train or service number, 1–60 characters or null.",
	"transport.pax":            "Passenger count.",
	"transport.depart_time":    "Local departure HH:MM or null.",
	"transport.arrive_time":    "Local arrival HH:MM or null. May cross midnight.",
	"transport.seat_class":     "Seat or fare class, 1–60 characters or null.",
	"transport.fare":           "Fare per passenger or null.",
	"transport.fare.amount":    "Minor units per passenger.",
	"transport.fare.currency":  "Uppercase ISO 4217 fare currency.",
	"transport.booking_rule":   "Sale key from get_rules or null, up to 100 characters. Dot-separated lowercase ASCII letters, digits or underscores.",
	"transport.reservation_no": "Reservation code, 1–60 characters or null.",
	"transport.seats":          "Assigned seats, 1–200 characters or null.",
	"transport.pickup":         "Ticket pickup details, 1–500 characters or null.",
	"stay":                     "For type stay, give both dates. Null clears it.",
	"stay.check_in_date":       "Check-in YYYY-MM-DD matching the item date.",
	"stay.check_out_date":      "Checkout YYYY-MM-DD after check-in, within trip.",
	"stay.check_in_time":       "Local check-in HH:MM or null.",
	"stay.check_out_time":      "Local checkout HH:MM or null.",
	"stay.room":                "Room type, 1–120 characters or null.",
	"stay.guests":              "1 to 12 guests or null.",
	"stay.confirmation_no":     "Lodging code, 1–60 characters or null.",
}

// The same content fields describe a candidate nested in an initial list and
// one edited directly. Candidates have their own ID and share the item version.
func candidateHelp(path string) string {
	switch path {
	case "name":
		return "Real name only, 1–80 characters. Omit city, rank and status."
	case "note":
		return "Pros and cons, 1–2000 plain text characters or null."
	case "version":
		return "Parent item version from get_day. No candidate version."
	case "candidate_id":
		return "Candidate UUIDv7 from the parent item in get_day."
	default:
		return itemFields[path]
	}
}

var legFields = hints{
	"date":            "Trip date YYYY-MM-DD for these adjacent stops.",
	"leg_id":          "Leg UUIDv7 from get_day for edits. Omit on creation.",
	"version":         "Leg version from get_day for edits. Omit on creation.",
	"mode":            "Travel method, required even on edits.",
	"line":            "Optional line, train or flight, 1–100 characters. Omit to preserve or use null to clear.",
	"minutes":         "Travel minutes, 0–1440 or null.",
	"note":            "Route details, 1–500 characters or null. Flag estimated minutes or cost.",
	"cost":            "Amount and currency together, even on edits. Null clears.",
	"cost.amount":     "Minor units. Use 0 for free travel.",
	"cost.currency":   "Uppercase ISO 4217 fare currency.",
	"cost_per_person": "True per person. False for group (default). Omit to preserve.",
	"maps_url":        "HTTP(S) route URL. Null restores automatic directions. Use a verified route after checkout if departing elsewhere.",
}

var bookingFields = hints{
	"booking_id":         "Booking UUIDv7 from list_bookings. Omit on creation.",
	"version":            "Booking version from list_bookings. Include with booking_id only.",
	"title":              "Task name, 1–100 characters. Required on creation.",
	"item_id":            "Item UUIDv7 or null for standalone. One booking per decided item. Check list_bookings after needs_booking=true.",
	"assignee_member_id": "Active member UUIDv7 from get_book or null for unassigned.",
	"due_date":           "Booking deadline YYYY-MM-DD or null. Can precede trip.",
	"status":             "Default todo. Use booked for confirmed or dropped for canceled.",
	"paid":               "Amount paid and currency or null. Use add_expense for ledger.",
	"paid.amount":        "Minor units paid, including zero if free.",
	"paid.currency":      "Uppercase ISO 4217 payment currency.",
	"free_cancel_until":  "Last free cancellation date YYYY-MM-DD or null.",
	"confirmation_no":    "Confirmation code, 1–60 characters or null.",
	"note":               "Conditions, 1–500 characters or null.",
}
