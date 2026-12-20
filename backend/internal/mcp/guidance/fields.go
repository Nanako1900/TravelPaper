package guidance

// Keys are argument paths. Shared paths have the same semantics in every
// tool that uses them unless a more specific entry appears in toolFields.
type hints map[string]string

var sharedFields = hints{
	"book_id":       "Lowercase UUIDv7 of the accessible trip from list_books. Use the same book for all referenced records.",
	"limit":         "Maximum results per page. Defaults to 20.",
	"cursor":        "Opaque next_cursor from the previous page with the same filters, 1–512 characters. Omit initially and stop when next_cursor is null.",
	"item_id":       "Itinerary item UUIDv7 from get_day for this book.",
	"expense_id":    "Visible expense UUIDv7 from list_expenses for this book.",
	"attachment_id": "UUIDv7 of a visible attachment from list_inbox or the target record.",
	"summary":       "Nonblank activity summary, 1–500 characters. Describe the work in one sentence and close the current group.",
	"filename":      "Nonblank file name, 1–200 characters without path separators or control characters. Avoid . and .. as names.",
	"mime":          "Declared type must match the file, or use application/octet-stream for detection. Only still images are supported for image types.",
	"taken_at":      "Capture time if known, as a UTC RFC 3339 timestamp ending in Z with up to 9 fractional digits. Supply it explicitly or omit for null.",
	"data_base64":   "Standard padded base64 of a file up to 20 MiB. Omit any data URI prefix or line breaks. Use exactly one of data_base64 and source_url.",
	"target.type":   "Destination record. An expense gets a receipt and a booking or item gets a voucher. Up to 100 files per target.",
	"target.id":     "UUIDv7 of the visible record matching target.type in this book.",
	"tax_refund":    "Refund details in the purchase currency. Use null to clear tracking or leave the purchase outside the refund list.",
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
		"member_names[]":  "One visible name, 1–20 characters after trimming spaces. Distinct in this book even after removing invisible separators. Emoji sequences are welcome.",
	},
	"get_day": {
		"date": "Local trip date in YYYY-MM-DD format, within the book's inclusive start and end dates.",
	},
	"check_book": {
		"date": "Local trip date in YYYY-MM-DD format. Omit to check every day, including empty days.",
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
		"ops":             "Ordered array of 1–500 writes in a single book. Add all stops before legs. Keep the request within 2 MiB and 16 inline photos. Groups with over 30 changes, 5 or more deletions or edits to a settled ledger need review.",
		"ops[]":           "One tool call with arguments. Add items before linking them to legs, bookings or photos.",
		"ops[].tool":      "Batch write tool.",
		"ops[].arguments": "Inputs for the selected tool. Omit book_id or repeat the enclosing book_id. Include current versions for edits.",
		"ops[].ref":       "Unique label on add_item only. Start with an ASCII letter, then letters, digits or underscores, 1–32 characters total. Use $name only in later supported fields.",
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
	"target":      "Destination for the illustration, with type and id. Up to six photos per target. The first is selected automatically.",
	"target.type": "Part of the book to illustrate.",
	"target.id":   "Use this book's UUIDv7 for a cover or an existing itinerary item's UUIDv7 for its illustration.",
	"origin":      "How the image was made. Never use ai_generated for a stay or sight item.",
	"source_name": "Nonblank source credit, 1–200 characters, including for personal and generated images.",
	"source_url":  "Original HTTPS URL, 9–2048 characters without credentials. With data_base64 it is attribution only. Otherwise the server fetches a direct public URL on port 443 without fragments or redirects.",
	"author":      "Nonblank photographer or creator credit, 1–200 characters. Required even for own photos.",
	"license":     "Nonblank license or usage terms, 1–200 characters. Required for every origin. Never guess permissions.",
	"data_base64": "Optional standard padded base64 image up to 20 MiB without line breaks or a data URI prefix. Omit for a download from source_url.",
}

var batchFields = hints{
	"add_photo.data_base64":  "Required inline image in standard padded base64 without line breaks or a data URI prefix. The entire batch must fit within 2 MiB.",
	"add_photo.source_url":   "Required HTTPS attribution URL, 9–2048 characters without credentials. Batch photos use data_base64 and never download from this URL.",
	"add_photo.target.id":    "For an item photo use its UUIDv7 or $name referring to an earlier add_item ref.",
	"upsert_booking.item_id": "Item UUIDv7 or $name from an earlier add_item. Use null for a standalone task. Avoid creating a second booking after needs_booking=true.",
}
