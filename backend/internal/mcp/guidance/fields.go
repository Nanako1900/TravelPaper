package guidance

// Keys are argument paths. Shared paths have the same semantics in every
// tool that uses them unless a more specific entry appears in toolFields.
type hints map[string]string

var sharedFields = hints{
	"book_id":       "UUIDv7 from list_books.",
	"limit":         "Page size, default 20.",
	"cursor":        "Reuse next_cursor and filters.",
	"item_id":       "UUIDv7 from get_day.",
	"expense_id":    "Expense ID from list_expenses.",
	"attachment_id": "File ID from list_inbox or target.",
	"summary":       "Label and close this group.",
	"filename":      "File name only, no paths or controls.",
	"mime":          "File type or octet-stream for detection.",
	"taken_at":      "UTC timestamp ending in Z. Supply it explicitly or omit for null.",
	"data_base64":   "Padded base64, 20 MiB max, no prefix or newlines. Use exactly one of bytes and URL.",
	"target.type":   "File destination.",
	"target.id":     "Visible record ID for target.type.",
	"tax_refund":    "Refund in purchase currency. Null clears.",
}

var toolFields = map[string]hints{
	"create_book": {
		"title":           "Trip title shown to members.",
		"start_date":      "First local date, inclusive.",
		"end_date":        "Last local date, 0–365 days after start.",
		"timezone":        "IANA time zone, e.g. Asia/Tokyo.",
		"local_currency":  "Local ISO 4217 spending code.",
		"settle_currency": "ISO 4217 code for shared balances.",
		"member_names":    "Extra unclaimed names. No invitations.",
		"member_names[]":  "Distinct visible name, 1–20 after trim. No controls, line breaks, U+200B or bidi controls.",
	},
	"get_day": {
		"date": "Local YYYY-MM-DD within trip.",
	},
	"check_book": {
		"date": "Local YYYY-MM-DD. Omit for every day.",
	},
	"list_bookings": {
		"status": "Omit for all statuses.",
	},
	"list_expenses": {
		"date":       "Local purchase date.",
		"category":   "Expense filter.",
		"member_id":  "Payer or participant ID.",
		"item_id":    "Linked ID from get_day.",
		"tax_refund": "Refund filter. Omit for all expenses.",
	},
	"get_page": {
		"page_id": "ID from list_pages.",
	},
	"get_activity": {
		"status":        "Group filter for listings.",
		"change_set_id": "Group ID alone with book_id.",
	},
	"search": {
		"query": "Case-insensitive literal text.",
	},
	"get_rules": {
		"country": "Only jp is supported.",
	},
	"add_item":    itemFields,
	"update_item": itemFields,
	"move_item": {
		"version":       itemVersion,
		"date":          "Target date. Checkout shifts too.",
		"after_item_id": "Preceding item ID. Omit or use null for first.",
	},
	"remove_item": {"version": itemVersion},
	"reorder_day": {
		"date":            "Local day to reorder.",
		"items":           "All items in get_day order.",
		"items[]":         "Item and current version.",
		"items[].item_id": "Include each item exactly once.",
		"items[].version": itemVersion,
		"legs":            "All get_day legs, any order.",
		"legs[]":          "Route and version.",
		"legs[].leg_id":   "Include each leg exactly once.",
		"legs[].version":  "Current version, including for legs that will remain adjacent.",
	},
	"set_place": {
		"version":  itemVersion,
		"name":     placeName,
		"address":  placeAddress,
		"maps_url": placeURL,
	},
	"set_leg": legFields,
	"set_day": {
		"date":     "Local trip date.",
		"version":  "From get_day. Use 0 for a new day.",
		"city":     "City for this day.",
		"title":    "One-sentence headline.",
		"photo_id": "Day photo ID. Null restores first.",
	},
	"upsert_booking": bookingFields,
	"add_expense":    expenseFields,
	"update_expense": expenseFields,
	"remove_expense": {"version": expenseVersion},
	"set_tax_refund": refundFields,
	"set_rate": {
		"currency": "Foreign ISO 4217 code.",
		"rate":     "Positive decimal string, settlement units per foreign unit.",
		"version":  "From get_balances. Omit for first rate.",
	},
	"mark_transfer_sent": {
		"to_member_id":    "Other active recipient ID.",
		"amount":          "Payment already sent.",
		"amount.amount":   "Settlement minor units.",
		"amount.currency": "Match settle_currency.",
	},
	"upsert_page": {
		"page_id":     "Page ID for edits.",
		"version":     "From get_page for edits.",
		"title":       "New page heading.",
		"body_md":     "Markdown. Empty string clears.",
		"sort":        "Order key. Omit to append or preserve.",
		"kind":        "Use original for source material.",
		"pinned_date": "Timeline date. Null unpins.",
	},
	"write_journal": {
		"date":    "Local date for your entry.",
		"body_md": "Full Markdown, empty allowed.",
		"version": "From get_day. Omit or use 0 if new.",
	},
	"get_album": {
		"date":         "Local YYYY-MM-DD. Omit for unsorted photos.",
		"member_id":    "Uploader member ID from get_book.",
		"without_item": "Unlinked photos on date only. Omit item_id and unsorted.",
		"unsorted":     "Photos without a day. Omit date and item_id.",
	},
	"use_album_photo": {
		"photo_id":    "Ready preview ID from get_album.",
		"target":      "Cover destination.",
		"target.type": "Cover target.",
		"target.id":   "Local YYYY-MM-DD for day, ID from get_day for item.",
		"version":     "Target version from get_day. Use 0 for an unedited day.",
	},
	"add_photo": photoFields,
	"attach_file": {
		"target":     "Omit for private inbox.",
		"source_url": "Public HTTPS file on port 443. No credentials, fragments or redirects.",
	},
	"file_inbox_item": {
		"attachment_id": "File ID from list_inbox.",
		"version":       "File version from list_inbox.",
		"target":        "Record whose readers gain access.",
	},
	"remove_photo": {
		"attachment_id": "ID from target photo_ids.",
		"version":       "Photo version from get_attachment.",
	},
	"apply_changes": {
		"ops":             "1–500 writes, 2 MiB, 16 photos (29 MiB processed). Expect held over 30 changes, for 5 or more deletions or shared costs in a settled book.",
		"ops[]":           "One write. Only earlier refs work.",
		"ops[].tool":      "Write method.",
		"ops[].arguments": "Use current versions. Use refs in IDs, never in text.",
		"ops[].ref":       "Optional on add_item, add_candidate and new upsert_booking or upsert_page only. " + defineRef,
	},
	"undo_change": {
		"change_set_id": "Your applied group ID.",
		"op_ids":        "Omit to undo the whole group.",
		"op_ids[]":      "Operation ID from get_activity.",
	},
	"create_snapshot": {
		"name": "Milestone label.",
	},
	"compare_versions": {
		"from":        "Source snapshot ID.",
		"to":          "Target ID or now.",
		"via_ai_only": "True filters out manual edits.",
	},
	"restore_change": {
		"change_set_id": "Group ID alone with book_id.",
		"from":          "Source snapshot ID.",
		"entity":        "Compared kind.",
		"entity_id":     "Compared record ID.",
		"date":          "Compared local date.",
		"version":       "Current version. Use 0 if deleted.",
		"field":         "Top-level key. Omit for whole record.",
	},
}

var photoFields = hints{
	"target":      "Max six. Use candidate even after selection.",
	"target.type": "Photo subject.",
	"target.id":   "Item or candidate ID from get_day.",
	"origin":      "Own needs bytes. Other sources stay out of shares, public APIs and exports. No AI for stay or sight candidates.",
	"source_name": "Required for external and ai_generated. For own, null uses uploader.",
	"source_url":  "Prefer a direct HTTPS image on port 443. No redirects. The server fetches and saves it. With bytes, attribution only.",
	"data_base64": "Required for own. Optional for small images. Padded base64, max 20 MiB. Overrides download.",
}
