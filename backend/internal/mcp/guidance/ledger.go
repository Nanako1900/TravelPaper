package guidance

const expenseVersion = "Expense version from list_expenses. Reread on conflict."

var expenseFields = hints{
	"version":                 expenseVersion,
	"date":                    "Purchase YYYY-MM-DD. Defaults to today in book time.",
	"description":             "Purchase details, 1–200 characters or null.",
	"category":                "Ledger category. Default other.",
	"amount":                  "Original total in positive minor units with currency.",
	"amount.amount":           "Integer ISO 4217 minor units. 1200 means 12.00 TWD or CNY and 1200 JPY or KRW.",
	"amount.currency":         "Uppercase ISO 4217 purchase currency.",
	"charged":                 "Actual debit for a foreign purchase. Null uses the agreed rate.",
	"charged.amount":          "Actual debit in settlement currency minor units.",
	"charged.currency":        "Must match settle_currency.",
	"payers":                  "One or two distinct payers covering the total. Default is the connected member.",
	"payers[]":                "One payer's contribution. Send the full list on edits.",
	"payers[].member_id":      "Payer UUIDv7. For personal spending, the connected member only.",
	"payers[].amount":         "This payer's share in original currency minor units.",
	"split":                   "Allocation mode and parts. Default equal. Personal stays private.",
	"split.mode":              "Use subset for equal shares among selected members or personal for yourself.",
	"split.parts":             "Up to 12 unique members. For equal, [] means all active now. For personal, [] or self.",
	"split.parts[]":           "Member with shares for shares mode or amount for exact.",
	"split.parts[].member_id": "Participant UUIDv7, once per member.",
	"split.parts[].amount":    "For exact splits only, original currency minor units. Must sum to total.",
	"split.parts[].shares":    "Participant weight for shares mode only.",
	"item_id":                 "Linked item UUIDv7 or null to unlink.",
	"booking_id":              "Booking UUIDv7 or null. One expense per booking. Omit for personal expenses.",
}

// set_tax_refund accepts these fields at the top level as well as inside
// tax_refund. Only the top-level version refers to the expense itself.
var refundFields = hints{
	"version":                   expenseVersion,
	"status":                    "Refund stage. Refunded and failed are final.",
	"passport_member_id":        "Passport holder UUIDv7. Self for personal spending.",
	"store":                     "Store, 1–120 characters. Match receipts for daily totals.",
	"purchase_date":             "Local receipt date YYYY-MM-DD for totals and reminders.",
	"tax_rate":                  "Decimal string. Keep trailing zero for 10%.",
	"tax_included":              "Positive tax-inclusive purchase price.",
	"tax_included.amount":       "Tax-inclusive total in purchase minor units.",
	"tax_included.currency":     "Match the ISO 4217 purchase currency.",
	"estimated_refund":          "Expected refund. Omit for calculation from price and tax rate.",
	"estimated_refund.amount":   "Estimate in purchase minor units.",
	"estimated_refund.currency": "Match the ISO 4217 purchase currency.",
	"refunded":                  "Required for refunded status, otherwise null.",
	"refunded.amount":           "Received minor units, at most tax_included.amount (tax_refund_exceeds_included).",
	"refunded.currency":         "Match the ISO 4217 purchase currency.",
	"refund_method":             "Refund method, 1–200 characters or null.",
}
