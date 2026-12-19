package contract_test

import (
	"slices"
	"strings"
	"testing"
)

func TestPatchNullability(t *testing.T) {
	d := load(t)
	for _, tc := range []struct{ model, nonNull, clearable string }{
		{"Book", "title start_date end_date timezone local_currency settle_currency", "cover_photo_id"},
		{"Member", "name", ""},
		{"Day", "", "city title photo_id"},
		{"Item", "title type links time estimate_per_person participant_ids needs_booking highlight", "note place estimate transport stay cover_photo_id"},
		{"ItemTime", "kind start end label", ""},
		{"Transport", "from to service pax", "number depart_time arrive_time seat_class fare booking_rule reservation_no seats pickup"},
		{"Stay", "check_in_date check_out_date", "check_in_time check_out_time room guests confirmation_no"},
		{"Place", "name", "address maps_url"},
		{"Leg", "mode cost_per_person", "minutes cost note maps_url"},
		{"Booking", "title status", "item_id assignee_member_id due_date paid free_cancel_until confirmation_no note"},
		{"Money", "amount currency", ""},
		{"MoneyRange", "min max currency", ""},
	} {
		name := tc.model + "Patch"
		for _, col := range []struct {
			fields string
			valid  bool
		}{{tc.nonNull, false}, {tc.clearable, true}} {
			for field := range strings.FieldsSeq(col.fields) {
				d.validator(t, schemas+name+"/properties/"+field)
				if col.valid {
					d.check(t, schemas+name, object{field: nil})
				} else {
					d.reject(t, schemas+name, object{field: nil}, "/"+field, "type")
				}
			}
		}
	}
}

func TestContractBoundaries(t *testing.T) {
	d := load(t)
	const sample = "0195f000-0000-7000-8000-000000000101"
	for _, tc := range []struct {
		name, field, keyword string
		good, bad            any
	}{
		{"QuotedVersion", "", "pattern", `"0"`, "0"},
		{"QuotedVersion", "", "pattern", `"1"`, `"-1"`},
		{"QuotedVersion", "", "pattern", `"12"`, `"01"`},
		{"Id", "", "pattern", sample, "0195f000-0000-4000-8000-000000000101"},
		{"Name", "", "maxLength", strings.Repeat("树", 20), strings.Repeat("树", 21)},
		{"Title", "", "maxLength", strings.Repeat("旅", 80), strings.Repeat("旅", 81)},
		{"TimeString", "", "pattern", "23:59", "24:00"},
		{"DateString", "", "format", "2028-02-29", "2027-02-29"},
		{"HttpUrl", "", "pattern", "https://example.org", "file:///tmp/example"},
		{"AcceptInviteInput", "", "additionalProperties", object{}, object{"name": "团团"}},
		{"AcceptInviteInput", "/member_id", "type", object{"member_id": sample}, object{"member_id": nil}},
		{"MarkBookedBody", "", "additionalProperties", object{}, object{"record_expense": true}},
		{"Money", "/amount", "type", object{"amount": -1, "currency": "CNY"}, object{"amount": 1.5, "currency": "CNY"}},
		{"NonNegativeMoney", "/amount", "minimum", object{"amount": 0, "currency": "JPY"}, object{"amount": -1, "currency": "JPY"}},
		{"InviteState", "/url", "type", object{"enabled": false, "url": nil}, object{"enabled": true, "url": nil}},
		{"ItemPatch", "", "additionalProperties", object{"time": object{"kind": "none"}},
			object{"time": object{"kind": "none"}, "sort": "manual"}},
		{"RevertOpOutcome", "/reason", "type", object{"op_id": sample, "outcome": "skipped", "reason": "changed_since"},
			object{"op_id": sample, "outcome": "skipped", "reason": nil}},
	} {
		d.check(t, schemas+tc.name, tc.good)
		d.reject(t, schemas+tc.name, tc.bad, tc.field, tc.keyword)
	}
}

func TestChangeValuesSupportObjectsArraysAndNull(t *testing.T) {
	d := load(t)
	values := []any{
		nil,
		[]any{object{"label": "示例之旅", "url": "https://example.org"}},
		object{"kind": "range", "start": "10:30", "end": "16:30"},
		object{"members": []any{"阿树", "小禾", "团团"}},
	}
	for i, before := range values {
		d.check(t, schemas+"FieldChange", object{
			"name": "time", "before": before, "after": values[(i+1)%len(values)],
		})
	}
}

func TestChangeValuesRejectFractionalAmountsInsideArrays(t *testing.T) {
	d := load(t)
	payer := object{"member_id": "0195f000-0000-7000-8000-000000000101", "amount": 600}
	change := object{"name": "payers", "before": nil, "after": []any{payer}}
	d.check(t, schemas+"FieldChange", change)
	payer["amount"] = 600.5
	d.reject(t, schemas+"FieldChange", change, "/after/0/amount", "type")
	d.check(t, schemas+"ChangeValue", []any{[]any{1}})
	d.reject(t, schemas+"ChangeValue", []any{[]any{1.5}}, "/0/0", "type")
}

func TestOnlyProjectionsAcceptTheirAdditionalFields(t *testing.T) {
	d := load(t)
	user := object{
		"id": "0195f000-0000-7000-8000-000000000101", "display_name": "阿树", "avatar_url": nil,
	}
	d.check(t, schemas+"User", user)
	d.reject(t, schemas+"Me", user, "", "not")
	user["csrf_token"] = "sample"
	d.reject(t, schemas+"User", user, "", "additionalProperties")
	d.check(t, schemas+"Me", user)

	day := object{
		"date": "2026-12-30", "version": 0, "updated_by_member_id": nil, "city": "雾川",
		"title": nil, "photo_id": nil, "stay_item_id": nil, "drift": 0,
	}
	d.check(t, schemas+"Day", day)
	d.reject(t, schemas+"DaySummary", day, "", "not")
	day["item_count"] = 0
	d.reject(t, schemas+"Day", day, "", "additionalProperties")
	day["stay_title"] = nil
	d.check(t, schemas+"DaySummary", day)
}

// Schemas closed with additionalProperties cannot be extended via allOf.
// A projection must exclude the bare source but preserve its field constraints.
func TestFlatProjectionsPreserveSourceProperties(t *testing.T) {
	d := load(t)
	models := obj(t, obj(t, d.root["components"])["schemas"])
	for name, source := range map[string]string{"Me": "User", "DaySummary": "Day"} {
		projection := obj(t, models[name])
		base, ref := d.resolve(t, obj(t, projection["not"]), "")
		if ref != schemas+source {
			t.Fatalf("%s must project %s, got %q", name, source, ref)
		}
		required, ok := projection["required"].([]any)
		if !ok {
			t.Fatalf("%s must list its required properties", name)
		}
		for key, raw := range obj(t, base["properties"]) {
			field := obj(t, obj(t, projection["properties"])[key])
			if field["$ref"] != ref+"/properties/"+key || field["readOnly"] != obj(t, raw)["readOnly"] ||
				!slices.Contains(required, any(key)) {
				t.Errorf("%s must preserve %s.%s, including readOnly and required", name, source, key)
			}
		}
	}
}

func TestSampleTripAndFullEntityExamples(t *testing.T) {
	d := load(t)
	want := map[string]bool{"Item": false, "Leg": false, "Booking": false, "ChangeSet": false}
	var text strings.Builder
	walk(d.root, "#", func(m object, _ string) {
		schema, ok := m["schema"].(object)
		if !ok {
			return
		}
		ref, _ := schema["$ref"].(string)
		name := strings.TrimPrefix(ref, schemas)
		for _, value := range samples(t, m) {
			if _, required := want[name]; required {
				d.check(t, schemas+name, value)
				want[name] = true
			}
			walk(value, "", func(fields object, _ string) {
				for _, field := range fields {
					if s, ok := field.(string); ok {
						text.WriteString(s)
					}
				}
			})
		}
	})
	for name, ok := range want {
		if !ok {
			t.Errorf("missing full example of %s", name)
		}
	}
	for _, s := range []string{"示例之旅", "雾川", "星原", "阿树", "小禾", "团团"} {
		if !strings.Contains(text.String(), s) {
			t.Errorf("missing fixture text %s", s)
		}
	}
}

func TestLoginAndCallbackConstrainReturnPaths(t *testing.T) {
	d := load(t)
	for _, path := range []string{
		"#/paths/~1auth~1login/get/parameters/0/schema",
		"#/paths/~1auth~1callback/get/responses/302/headers/Location/schema",
	} {
		d.check(t, path, "/join/example")
		for _, bad := range []string{"//example.org", "https://example.org", "/\\example.org", "/a\nb"} {
			d.reject(t, path, bad, "", "pattern")
		}
	}
}
