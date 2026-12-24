package core

import "slices"

// A rule name is part of the public API. Keep this list sorted, and update
// RuleName in the API document and clients in the same change.
var rules = []string{
	"already_confirmed",
	"already_exists",
	"amount_out_of_range",
	"attachment_already_filed",
	"attachment_limit",
	"booking_already_claimed",
	"booking_payment_required",
	"candidate_limit",
	"candidate_selected",
	"candidate_type",
	"change_set_not_appendable",
	"date_outside_book",
	"day_item_limit",
	"expense_visibility_fixed",
	"feedback_duplicate_invalid",
	"feedback_key_expired",
	"feedback_reply_limit",
	"feedback_screenshot_quota_exceeded",
	"feedback_transition_invalid",
	"idempotency_key_reused",
	"invalid_date_range",
	"invalid_leg_endpoints",
	"invalid_move_target",
	"invalid_refund_transition",
	"invalid_time_range",
	"item_type_details_mismatch",
	"item_undecided",
	"member_already_claimed",
	"member_limit",
	"member_name_taken",
	"no_final",
	"no_pending_request",
	"not_applied",
	"not_held",
	"not_sent",
	"payers_total",
	"pending_request_exists",
	"personal_is_mine",
	"photo_limit",
	"photo_origin_restricted",
	"receipt_exceeds_balance",
	"refunded_amount_required",
	"settle_currency_locked",
	"split_total",
	"storage_quota_exceeded",
	"tax_included_exceeds_amount",
	"tax_refund_exceeds_included",
}

// RuleNames returns a copy of the closed vocabulary.
func RuleNames() []string { return slices.Clone(rules) }

// ValidRule prevents a private message or a typo from becoming an API code.
func ValidRule(rule string) bool {
	_, ok := slices.BinarySearch(rules, rule)
	return ok
}

// Rule reports a domain constraint. HTTP rejects unknown names.
func Rule(rule string) error { return &Error{Code: RuleViolation, Rule: rule} }

// Invalid identifies fields with structurally invalid input.
func Invalid(fields ...string) error { return &Error{Code: InvalidRequest, Fields: fields} }
