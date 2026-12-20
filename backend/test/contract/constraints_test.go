package contract_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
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
		{"MarkBookedBody", "", "additionalProperties", object{}, object{"expense_id": sample}},
		{"MarkBookedBody", "/record_expense", "type", object{"record_expense": true}, object{"record_expense": "true"}},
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

func TestChangeOfMarkdownCanClearText(t *testing.T) {
	d := load(t)
	d.check(t, schemas+"FieldChange", object{"name": "body_md", "before": "雾川", "after": ""})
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
		sourceRequired, ok := base["required"].([]any)
		if !ok {
			t.Fatalf("%s must list its required properties", source)
		}
		for key, raw := range obj(t, base["properties"]) {
			field := obj(t, obj(t, projection["properties"])[key])
			if field["$ref"] != ref+"/properties/"+key || field["readOnly"] != obj(t, raw)["readOnly"] ||
				slices.Contains(required, any(key)) != slices.Contains(sourceRequired, any(key)) {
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
		for _, value := range d.samples(t, m) {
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

func TestCompanionAndDisplayNameLimits(t *testing.T) {
	d := load(t)
	long := strings.Repeat("🌱", 21)
	d.check(t, schemas+"User/properties/display_name", long)
	d.check(t, schemas+"Name", strings.Repeat("🌱", 20))
	d.reject(t, schemas+"Name", long, "", "maxLength")
	d.check(t, schemas+"Name", strings.Repeat("🌱", 18)+"·2")
	names := []any{"阿树", "小禾", "团团"}
	for i := 1; i <= 8; i++ {
		names = append(names, "团团"+strings.Repeat("🌱", i))
	}
	input := object{"title": "示例之旅", "start_date": "2026-12-28", "end_date": "2027-01-01",
		"timezone": "Asia/Tokyo", "local_currency": "JPY", "settle_currency": "CNY", "member_names": names}
	d.check(t, schemas+"CreateBookInput", input)
	input["member_names"] = append(names, "小禾🌱")
	d.reject(t, schemas+"CreateBookInput", input, "/member_names", "maxItems")
	input["member_names"] = names
	names[1] = names[0]
	d.reject(t, schemas+"CreateBookInput", input, "/member_names", "uniqueItems")
}

func TestSessionRetriesHaveNoChangeSetOrCredentialBody(t *testing.T) {
	d := load(t)
	for _, path := range []string{"/auth/dev-login", "/auth/logout"} {
		op := obj(t, obj(t, obj(t, d.root["paths"])[path])["post"])
		resp := obj(t, op["responses"])
		success, _ := d.resolve(t, obj(t, resp["204"]), "")
		headers := obj(t, success["headers"])
		if success["content"] != nil || headers["Set-Cookie"] == nil || headers["X-Change-Set"] != nil {
			t.Errorf("%s must set or clear the cookie without a response body or change set", path)
		}
		for status, code := range map[string]string{"401": "unauthenticated", "422": "rule_violation"} {
			example := d.example(t, resp[status], "default")
			problem := obj(t, example["error"])
			if problem["code"] != code {
				t.Errorf("%s %s code = %v, want %s", path, status, problem["code"], code)
			}
			if status == "422" && obj(t, problem["details"])["rule"] != "idempotency_key_reused" {
				t.Errorf("%s must explain the mismatched idempotency key", path)
			}
		}
	}
}

func TestBookMemberInputContractsApplyLimitsAfterTrimming(t *testing.T) {
	d := load(t)
	full := "\u3000" + strings.Repeat("小禾", 10) + "  "
	for _, path := range []string{"DevLoginInput", "MemberPatch", "CreateMemberInput"} {
		d.check(t, schemas+path, object{"name": full})
		d.check(t, schemas+path, object{"name": "小\u0301禾"})
		d.check(t, schemas+path, object{"name": "小\U000f0000禾"})
		d.check(t, schemas+path, object{"name": "\U000dffff"})
		d.check(t, schemas+path, object{"name": "\U000e1000"})
		for _, name := range []string{"小禾❤️", "团团👩‍🚀", "小\u034f禾", "小\u2060禾", "\ufeff团团", "小\U000e0001禾", "团\u180b团", "小禾\U000e0100", "团\u3164团", "团\U000e0fff团"} {
			d.check(t, schemas+path, object{"name": name})
		}
		for _, invisible := range []string{"\u3164", "\ufe0f", "\u200d", "\u034f", "\u2065", "\U000e0000", "\U000e0100", "\U000e0fff", "\u200c \u3000\u3164\ufe0f\U000e0061"} {
			d.reject(t, schemas+path, object{"name": invisible}, "/name", "not")
		}
		d.reject(t, schemas+path, object{"name": full + "树"}, "/name", "pattern")
		d.reject(t, schemas+path, object{"name": "　 "}, "/name", "pattern")
		for _, control := range []string{"\t", "\n", "\u0085", "\u200b", "\u2028", "\u2029", "\u061c", "\u200e", "\u200f", "\u202a", "\u202b", "\u202c", "\u202d", "\u202e", "\u2066", "\u2067", "\u2068", "\u2069"} {
			d.reject(t, schemas+path, object{"name": "小禾" + control}, "/name", "not")
		}
	}
	book := object{"title": "示例之旅", "start_date": "2026-12-01", "end_date": "2026-12-05", "timezone": "Asia/Tokyo", "local_currency": "JPY", "settle_currency": "CNY", "member_names": []any{full}}
	d.check(t, schemas+"CreateBookInput", book)
	book["member_names"] = []any{"小禾❤️", "团团👩‍🚀"}
	d.check(t, schemas+"CreateBookInput", book)
	for _, invalid := range []string{"小\u202e禾", "\u3164", "\ufe0f"} {
		book["member_names"] = []any{invalid}
		d.reject(t, schemas+"CreateBookInput", book, "/member_names/0", "not")
	}
}

// Spectral validates OpenAPI regex syntax with JavaScript. Keep the MCP
// client's equivalent in sync, including any nested Unicode constraints.
func TestCreateBookMemberNameSchemaMatchesOpenAPI(t *testing.T) {
	d := load(t)
	expected := obj(t, obj(t, obj(t, d.root["components"])["schemas"])["NameInput"])
	delete(expected, "description")
	for _, tool := range catalog.Tools(true) {
		if tool.Name != "create_book" {
			continue
		}
		names := core.Object(core.Object(tool.Input["properties"])["member_names"])
		actual := core.Object(names["items"])
		delete(actual, "description")
		if !reflect.DeepEqual(core.Clone[any](actual), core.Clone[any](expected)) {
			t.Fatal("MCP and HTTP disagree about member name constraints")
		}
		return
	}
	t.Fatal("missing create_book")
}
