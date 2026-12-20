package core

import "slices"

// A rule name is part of the public API. Keep this list sorted, and update
// RuleName in the API document and clients in the same change.
var rules = []string{
	"already_exists",
	"booking_already_claimed",
	"change_set_not_appendable",
	"date_outside_book",
	"day_item_limit",
	"idempotency_key_reused",
	"invalid_date_range",
	"invalid_leg_endpoints",
	"invalid_move_target",
	"invalid_time_range",
	"item_type_details_mismatch",
	"member_already_claimed",
	"member_limit",
	"member_name_taken",
	"no_pending_request",
	"not_applied",
	"not_held",
	"pending_request_exists",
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
