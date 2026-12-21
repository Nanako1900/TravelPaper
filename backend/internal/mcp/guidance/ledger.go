package guidance

const expenseVersion = "Version from list_expenses."

var expenseFields = hints{
	"version":                 expenseVersion,
	"date":                    "Local purchase date.",
	"description":             "Purchase note.",
	"category":                "Default other.",
	"amount":                  "Purchase total.",
	"amount.amount":           "Integer ISO 4217 minor units. 1200 means 12.00 TWD or CNY and 1200 JPY or KRW.",
	"amount.currency":         "ISO 4217 code.",
	"charged":                 "Actual foreign debit.",
	"charged.amount":          "In settlement currency minor units.",
	"charged.currency":        "Match settle_currency.",
	"payers":                  "Payers, default self.",
	"payers[]":                "One contribution.",
	"payers[].member_id":      "Paying member ID.",
	"payers[].amount":         "Per payer, original currency minor units.",
	"split":                   "Default equal.",
	"split.mode":              "Allocation method.",
	"split.parts":             "[] means all for equal, self for personal.",
	"split.parts[]":           "One allocation.",
	"split.parts[].member_id": "Unique member ID.",
	"split.parts[].amount":    "For exact splits, original currency minor units.",
	"split.parts[].shares":    "Relative weight.",
	"item_id":                 "Linked stop ID.",
	"booking_id":              "One expense per booking. Shared only.",
}

// set_tax_refund accepts these fields at the top level as well as inside
// tax_refund. Only the top-level version refers to the expense itself.
var refundFields = hints{
	"version":                   expenseVersion,
	"status":                    "Refund stage.",
	"passport_member_id":        "Passport holder ID.",
	"store":                     "Store on receipt.",
	"purchase_date":             "Local receipt date.",
	"tax_rate":                  "Decimal string.",
	"tax_included":              "Tax-inclusive price.",
	"tax_included.amount":       "Gross minor units.",
	"tax_included.currency":     "Purchase currency.",
	"estimated_refund":          "Omit to calculate.",
	"estimated_refund.amount":   "Expected minor units.",
	"estimated_refund.currency": "Purchase currency.",
	"refunded":                  "Required once refunded.",
	"refunded.amount":           "Minor units, at most tax_included.amount (tax_refund_exceeds_included).",
	"refunded.currency":         "Purchase currency.",
	"refund_method":             "Refund channel.",
}
