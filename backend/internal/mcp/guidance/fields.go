package guidance

// Keys are argument paths. Shared paths have the same semantics in every
// tool that uses them unless a more specific entry appears in toolFields.
type hints map[string]string

var sharedFields = hints{
	"book_id":       "Lowercase trip UUIDv7 from list_books.",
	"limit":         "Maximum results per page. Defaults to 20.",
	"cursor":        "Previous next_cursor, 1–512 characters. Keep filters. Stop at null.",
	"item_id":       "Item UUIDv7 from get_day.",
	"expense_id":    "Expense UUIDv7 from list_expenses.",
	"attachment_id": "Attachment UUIDv7 from list_inbox or its parent.",
	"summary":       "Nonblank summary, 1–500 characters. Closes the group.",
	"filename":      "File name, 1–200 characters. No path separators, controls, . or ..",
	"mime":          "Match file type or use application/octet-stream for detection. Images must be still.",
	"taken_at":      "UTC RFC 3339 with Z, up to 9 fractional digits. Supply it explicitly or omit for null.",
	"data_base64":   "Standard padded base64 of a file up to 20 MiB. Omit any data URI prefix or line breaks. Use exactly one of data_base64 and source_url.",
	"target.type":   "Destination record. An expense gets a receipt and a booking or item gets a voucher. Up to 100 files per target.",
	"target.id":     "UUIDv7 of the visible record matching target.type in this book.",
	"tax_refund":    "Refund in purchase currency. Null clears it.",
}

var toolFields = map[string]hints{
	"create_book": {
		"title":           "Nonblank trip title, 1–80 characters.",
		"start_date":      "First local day of the trip, inclusive, in YYYY-MM-DD format.",
		"end_date":        "Last local day, inclusive, in YYYY-MM-DD format. Use start_date or a later date up to 365 days after it.",
		"timezone":        "Destination IANA time zone, up to 64 characters, such as Asia/Tokyo. This determines the local calendar and clock.",
		"local_currency":  "Default spending currency at the destination. Use a three-letter uppercase ISO 4217 code such as JPY.",
		"settle_currency": "Currency for shared balances, exchange rates and transfers. Use a three-letter uppercase ISO 4217 code such as CNY.",
		"member_names":    "Up to 11 unique names for unclaimed companions besides the creator. Omit or send [] to start alone. No invitations are sent.",
		"member_names[]":  "Visible name, 1–20 characters after trimming spaces. No controls, line or paragraph separators, U+200B or bidi controls. Distinct even after removing invisible separators. Emoji sequences are welcome.",
	},
	"get_day": {
		"date": "Local trip date in YYYY-MM-DD format, within the book's inclusive start and end dates.",
	},
	"check_book": {
		"date": "Local trip date in YYYY-MM-DD format. Omit to check every day, including empty days. issue_count sums issues only for the requested dates.",
	},
	"list_bookings": {
		"status": "Optional booking status filter. Omit for all reservation tasks, including dropped ones.",
	},
	"list_expenses": {
		"date":       "Limit results to purchases on this local calendar date in YYYY-MM-DD format.",
		"category":   "Filter by the expense's category.",
		"member_id":  "Member UUIDv7 in this book. Matches both payers and people assigned a share.",
		"item_id":    "Filter by a linked itinerary item UUIDv7 from get_day.",
		"tax_refund": "Filter by refund stage. Use any for every tracked refund or omit for all expenses.",
	},
	"get_page": {
		"page_id": "UUIDv7 of the page selected from list_pages in the same book.",
	},
	"get_activity": {
		"status":        "Filter the list by change set state. Omit in a request for one group's details.",
		"change_set_id": "UUIDv7 of one change set. Send only this and book_id for the full operation list.",
	},
	"search": {
		"query": "Nonblank literal phrase, 1–200 characters. Matching ignores case and trims surrounding spaces.",
	},
	"get_rules": {
		"country": "Two lowercase letters. Only jp is supported for booking and tax refund rules.",
	},
	"add_item":    itemFields,
	"update_item": itemFields,
	"move_item": {
		"version":       itemVersion,
		"date":          "Destination day in YYYY-MM-DD format within this trip. Moving a stay shifts its checkout by the same number of days.",
		"after_item_id": "Preceding item's UUIDv7 on the destination day. Omit or send null for first position. The item cannot follow itself.",
	},
	"remove_item": {"version": itemVersion},
	"reorder_day": {
		"date":            "Local trip day in YYYY-MM-DD format whose manual order the user wants replaced.",
		"items":           "All 0–300 items in the exact order returned by get_day. Send [] only for an empty day. Do not sort before sending.",
		"items[]":         "One existing item with its own version at this position in the current timeline.",
		"items[].item_id": "UUIDv7 of the item at this position in get_day. Include each item exactly once.",
		"items[].version": itemVersion,
		"legs":            "All 0–301 legs from the same get_day, in any order. Omit or send [] only when there are no legs.",
		"legs[]":          "One existing leg, including routes to or from the stay.",
		"legs[].leg_id":   "UUIDv7 of a leg on this date. Include each leg exactly once.",
		"legs[].version":  "Current leg version from get_day, including for legs that will remain adjacent.",
	},
	"set_place": {
		"version":  itemVersion,
		"name":     placeName,
		"address":  placeAddress,
		"maps_url": placeURL,
	},
	"set_leg": legFields,
	"set_day": {
		"date":     "Existing local day in YYYY-MM-DD format within the trip.",
		"version":  "Current day version from get_day. Use 0 only for a previously unedited day.",
		"city":     "City for the day, 1–40 characters, or null to clear.",
		"title":    "Nonblank headline for this day, 1–80 characters, or null to clear.",
		"photo_id": "Primary photo UUIDv7 from this day's photo_ids. Use null to return to the first available photo.",
	},
	"upsert_booking": bookingFields,
	"add_expense":    expenseFields,
	"update_expense": expenseFields,
	"remove_expense": {"version": expenseVersion},
	"set_tax_refund": refundFields,
	"set_rate": {
		"currency": "Foreign currency to convert. Use a three-letter uppercase ISO 4217 code different from settle_currency.",
		"rate":     "Settlement units per one foreign unit. Send a positive decimal string with up to 12 digits on each side of the point, no exponent or leading zeros.",
		"version":  "Current rate version from get_balances for this currency. Omit when setting its first rate.",
	},
	"mark_transfer_sent": {
		"to_member_id":    "Recipient's active member UUIDv7 in this book. The connected member is the sender and cannot also be the recipient.",
		"amount":          "Payment already sent, as a positive minor-unit amount with the book's settlement currency.",
		"amount.amount":   "Amount sent in integer settlement currency minor units.",
		"amount.currency": "Three-letter uppercase ISO 4217 code matching settle_currency from get_book.",
	},
	"upsert_page": {
		"page_id":     "Page UUIDv7 from list_pages. Include with version to edit and omit both to create.",
		"version":     "Current page version from get_page. Required with page_id and omitted on creation.",
		"title":       "Nonblank page heading, 1–80 characters. Required for a new page.",
		"body_md":     "Markdown text, 0–65536 characters. Required on creation. Use HTTP or HTTPS links. An empty string clears the body.",
		"sort":        "Nonblank ordering key, 1–128 characters. Omit to append a new page or preserve an existing page's position.",
		"kind":        "Use page for a regular page (default) or original to retain pasted source material.",
		"pinned_date": "Local trip day in YYYY-MM-DD format to display this page alongside the timeline. Null removes the pin.",
	},
	"write_journal": {
		"date":    "Local trip date in YYYY-MM-DD format for the connected member's own entry.",
		"body_md": "Full Markdown entry, 0–65536 characters. An empty string is saved as text. Null is invalid.",
		"version": "Version of the connected member's entry from get_day. For a new entry omit or use 0.",
	},
	"add_photo": photoFields,
	"attach_file": {
		"target":     "Optional expense, booking or item with type and id. Omit to save the upload privately in the connected user's inbox.",
		"source_url": "Direct public HTTPS URL, 9–2048 characters on port 443, without credentials, fragments or redirects. Omit when supplying data_base64.",
	},
	"file_inbox_item": {
		"attachment_id": "UUIDv7 of an unfiled upload in the connected user's list_inbox.",
		"version":       "Current attachment version from list_inbox. Use the file's version even when the target has a different version.",
		"target":        "Destination with type and id. The file becomes visible to everyone with access to that record.",
	},
	"remove_photo": {
		"attachment_id": "UUIDv7 of the illustration from the target's photo_ids. Only files with role photo can be removed here.",
		"version":       "Current photo attachment version from get_attachment.",
	},
	"apply_changes": {
		"ops":             "1–500 ordered writes in one book. Limit the request to 2 MiB and 16 photos (29 MiB processed including previews and packaging). Review applies for groups over 30 changes, 5 or more deletions or shared spending changes in a settled book. If held, stop for website review.",
		"ops[]":           "One write. Use only earlier labels. Invalid references reject the batch. Check details.fields for the step.",
		"ops[].tool":      "Batch write tool.",
		"ops[].arguments": "Match the enclosing book_id or omit it. Edits need current versions. References work only in matching ID fields, never in text.",
		"ops[].ref":       "Optional on add_item, add_candidate and new upsert_booking or upsert_page only. " + defineRef,
	},
	"undo_change": {
		"change_set_id": "UUIDv7 of an applied change set made by this connection in this book.",
		"op_ids":        "List 1–10000 distinct operation IDs to undo only those operations. Omit to undo the entire group.",
		"op_ids[]":      "UUIDv7 of an operation in this group from get_activity.",
	},
	"create_snapshot": {
		"name": "Nonblank manual snapshot name, 1–80 characters. Choose a label that identifies this planning milestone.",
	},
	"compare_versions": {
		"from":        "Source snapshot UUIDv7 from list_snapshots in this book.",
		"to":          "Destination snapshot UUIDv7 in the same book. Omit or use now for the current applied content.",
		"via_ai_only": "Set true to show only changes via AI. False or omission includes manual edits too.",
	},
	"restore_change": {
		"change_set_id": "Change set UUIDv7 for a group restore. Use with book_id alone.",
		"from":          "Source snapshot UUIDv7 used in compare_versions. Required to restore a single difference.",
		"entity":        "Record kind copied from the comparison entry. Use date for day and entity_id for other kinds.",
		"entity_id":     "UUIDv7 of the record in the comparison entry. For day supply date instead.",
		"date":          "Local trip date in YYYY-MM-DD format identifying a day entry in compare_versions.",
		"version":       "Current record version from compare_versions. Use 0 if the record no longer exists.",
		"field":         "Top-level field name from the comparison, 1–128 lowercase snake_case characters. Omit for the whole record. Attachments restore as a whole even with role.",
	},
}

var photoFields = hints{
	"target":      "Up to six per target. First is primary. Use candidate for items with options, even after selection.",
	"target.type": "Part of the book to illustrate.",
	"target.id":   "Item or candidate UUIDv7 from get_day matching target.type. Use the chosen candidate ID after selection.",
	"origin":      "Reserve own for the uploader's photos. External and AI images stay in the book, out of shares, public APIs and exports. Never use ai_generated for a stay, sight or any real place, including candidates.",
	"source_name": "Real source, 1–200 characters. Required for external and ai_generated. For own, omit or use null for uploader name.",
	"source_url":  "Prefer a public HTTPS image, 9–2048 characters, port 443, no credentials, fragments or redirects. The server fetches and saves it. With bytes, use HTTPS for attribution. Optional only for own with bytes.",
	"data_base64": "Optional padded base64, still image up to 20 MiB, no prefix or line breaks. Use only for small files without a public image URL. Overrides download.",
}
