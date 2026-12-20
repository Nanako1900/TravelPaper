package contract_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/rules"
)

func TestBookingRulesMatchPublishedExampleAndRequireBothSites(t *testing.T) {
	d := load(t)
	example := obj(t, obj(t, obj(t, obj(t, d.root["components"])["examples"])["GetRules200"])["value"])
	wire, err := json.Marshal(rules.Japan())
	if err != nil {
		t.Fatal(err)
	}
	var actual object
	if err = json.Unmarshal(wire, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(example, actual) {
		t.Fatal("published rules and API example differ")
	}
	const model = schemas + "CountryRules"
	d.check(t, model, actual)
	rows, _ := actual["booking"].([]any)
	if len(rows) != 2 {
		t.Fatal("missing booking rules")
	}
	first, second := obj(t, rows[0]), obj(t, rows[1])
	noBooking := maps.Clone(actual)
	delete(noBooking, "booking")
	d.reject(t, model, noBooking, "", "required")
	for _, tc := range []struct {
		rows           []any
		field, keyword string
	}{
		{[]any{first}, "/booking", "minItems"},
		{[]any{second, first}, "/booking/0/key", "const"},
		{[]any{first, first}, "/booking/1/key", "const"},
		{[]any{first, second, first}, "/booking", "maxItems"},
	} {
		bad := maps.Clone(actual)
		bad["booking"] = tc.rows
		d.reject(t, model, bad, tc.field, tc.keyword)
	}
	const rule = schemas + "BookingRule"
	for _, key := range []string{"key", "name", "url", "time_zone", "sale", "advance", "sources", "verified_at"} {
		bad := maps.Clone(first)
		delete(bad, key)
		d.reject(t, rule, bad, "", "required")
	}
	for _, tc := range []struct {
		key, field string
		bad        any
		keyword    string
	}{
		{"url", "", "http://example.invalid", "pattern"}, {"time_zone", "", "UTC", "const"}, {"verified_at", "", "2026-02-29", "format"},
		{"sources", "", []any{}, "minItems"}, {"sale", "time", "24:00", "pattern"}, {"sale", "months_before", 0, "minimum"},
		{"sale", "missing_day", "last_day", "const"}, {"advance", "days_before", -1, "minimum"}, {"advance", "time", "5:30", "pattern"},
		{"advance", "kind", "instant", "enum"}, {"advance", "scope", "all", "enum"}, {"advance", "results_from", "09:60", "pattern"},
		{"advance", "closes_at", "09:54:00", "pattern"}, {"advance", "months_before", 13, "maximum"},
	} {
		bad := maps.Clone(first)
		where := "/" + tc.key
		if tc.field == "" {
			bad[tc.key] = tc.bad
		} else {
			sub := maps.Clone(obj(t, bad[tc.key]))
			sub[tc.field] = tc.bad
			bad[tc.key] = sub
			where += "/" + tc.field
		}
		d.reject(t, rule, bad, where, tc.keyword)
	}
}
