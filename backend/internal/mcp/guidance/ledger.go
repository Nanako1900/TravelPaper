package guidance

const expenseVersion = "Current expense version from list_expenses. Reread the purchase after a version_conflict."

var expenseFields = hints{
	"version":                 expenseVersion,
	"date":                    "Purchase date in local YYYY-MM-DD format. Defaults to today in the book's timezone on creation.",
	"description":             "Purchase details, 1–200 characters, or null to clear.",
	"category":                "Spending category for the ledger. Defaults to other on creation.",
	"amount":                  "Original purchase total with a positive integer amount in minor units and its currency.",
	"amount.amount":           "Original total in integer minor units, for example 1200 for 12.00 CNY or 1200 JPY.",
	"amount.currency":         "Original purchase currency as a three-letter uppercase ISO 4217 code.",
	"charged":                 "Actual card charge for a foreign purchase in settlement currency. Null uses the agreed exchange rate.",
	"charged.amount":          "Actual debit in integer settlement currency minor units.",
	"charged.currency":        "Three-letter uppercase ISO 4217 code equal to the book's settle_currency.",
	"payers":                  "One or two distinct payers whose contributions sum to the original total. Defaults to the connected member on creation.",
	"payers[]":                "One member's contribution with member_id and amount. Send the full payer list when changing it.",
	"payers[].member_id":      "Paying member's UUIDv7 from get_book. Only the connected member can pay a personal expense.",
	"payers[].amount":         "This payer's contribution in original currency minor units, as an integer.",
	"split":                   "Allocation with mode and parts. New expenses default to equal shares. Personal spending is private and cannot switch to shared later.",
	"split.mode":              "Allocation method. Use subset for equal shares among selected members or personal for the connected member alone.",
	"split.parts":             "Up to 12 distinct members. For equal, [] selects all active members at save time. For personal use [] or only the connected member.",
	"split.parts[]":           "One participant with member_id. Include shares only in shares mode or amount only in exact mode.",
	"split.parts[].member_id": "Member UUIDv7 assigned this share. Include each participant only once.",
	"split.parts[].amount":    "Required only for exact splits, in original currency minor units. All parts must sum to the original total.",
	"split.parts[].shares":    "Required only for shares mode. Relative weight for this participant.",
	"item_id":                 "Related itinerary item UUIDv7 from get_day, or null to unlink.",
	"booking_id":              "Related booking UUIDv7 from list_bookings, or null. Only one expense per booking. Personal expenses cannot link to bookings.",
}

// set_tax_refund accepts these fields at the top level as well as inside
// tax_refund. Only the top-level version refers to the expense itself.
var refundFields = hints{
	"version":                   expenseVersion,
	"status":                    "Refund stage. Advance from pending_customs to customs_confirmed or a final outcome. Refunded and failed are final.",
	"passport_member_id":        "Passport holder's member UUIDv7 from get_book. For a personal expense this must be the connected member.",
	"store":                     "Nonblank store name on the receipt, 1–120 characters. Use consistent spelling for same-day totals.",
	"purchase_date":             "Local receipt date in YYYY-MM-DD format for store totals and departure reminders.",
	"tax_rate":                  "Tax fraction as a decimal string, including the trailing zero for ten percent.",
	"tax_included":              "Tax-inclusive price as a positive amount and currency from the original purchase.",
	"tax_included.amount":       "Tax-inclusive total in original currency minor units.",
	"tax_included.currency":     "Three-letter uppercase ISO 4217 code matching the original expense currency.",
	"estimated_refund":          "Expected refund with amount and currency. Omit on creation to calculate it from tax_included and tax_rate.",
	"estimated_refund.amount":   "Expected refund in original currency minor units.",
	"estimated_refund.currency": "Three-letter uppercase ISO 4217 code matching the original expense currency.",
	"refunded":                  "Actual refund with amount and currency. Required when status is refunded. Use null for every other stage.",
	"refunded.amount":           "Actual amount received in original currency minor units.",
	"refunded.currency":         "Three-letter uppercase ISO 4217 code matching the original expense currency.",
	"refund_method":             "How the refund will arrive, 1–200 characters, or null if unknown.",
}
