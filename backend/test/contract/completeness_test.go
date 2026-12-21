package contract_test

import (
	"strings"
	"testing"
)

func TestB7CompletenessOnlyAllowsIdentifiersSpecificToTheIssue(t *testing.T) {
	d := load(t)
	path := schemas + "CompletenessIssue"
	const a = "019b0000-0000-7000-8000-000000000001"
	const b = "019b0000-0000-7000-8000-000000000002"
	for _, code := range []string{"missing_day_city", "missing_day_title", "empty_day", "missing_day_photo"} {
		d.check(t, path, object{"code": code})
	}
	for _, code := range []string{"missing_time", "missing_address", "missing_item_photo", "missing_booking", "title_has_city", "title_has_status", "too_few_candidates"} {
		d.check(t, path, object{"code": code, "item_id": a})
	}
	for _, deadline := range []any{nil, "2026-12-01"} {
		d.check(t, path, object{"code": "undecided_item", "item_id": a, "decide_by": deadline})
	}
	for _, code := range []string{"missing_candidate_estimate", "missing_candidate_link", "missing_candidate_address", "missing_candidate_photo"} {
		d.check(t, path, object{"code": code, "item_id": a, "candidate_id": b})
		d.reject(t, path, object{"code": code, "item_id": a}, "", "oneOf")
	}
	d.check(t, path, object{"code": "time_order_conflict", "previous_item_id": a, "item_id": b})
	for _, pair := range [][2]any{{nil, a}, {b, nil}, {a, b}} {
		d.check(t, path, object{"code": "missing_leg", "from_item_id": pair[0], "to_item_id": pair[1]})
	}
	for _, invalid := range []object{
		{"code": "unknown"}, {"code": "missing_address"}, {"code": "empty_day", "item_id": a},
		{"code": "missing_time", "item_id": a, "title": "雾川"}, {"code": "missing_item_photo", "item_id": "星原"},
		{"code": "missing_leg", "from_item_id": nil, "to_item_id": nil}, {"code": "missing_leg", "from_item_id": a},
		{"code": "time_order_conflict", "item_id": b}, {"code": "missing_day_photo", "message": "星原"},
		{"code": "undecided_item", "item_id": a}, {"code": "title_has_status", "item_id": a, "candidate_id": b},
		{"code": "missing_candidate_photo", "candidate_id": b}, {"code": "missing_item_photo", "item_id": a, "candidate_id": b},
	} {
		d.reject(t, path, invalid, "", "oneOf")
	}
	report := schemas + "BookCompleteness"
	days := []any{object{"date": "2026-12-01", "issues": []any{}}}
	d.check(t, report, object{"days": days, "issue_count": 0})
	d.reject(t, report, object{"days": []any{}, "issue_count": 0}, "/days", "minItems")
	d.reject(t, report, object{"days": days}, "", "required")
	d.reject(t, report, object{"days": days, "issue_count": -1}, "/issue_count", "minimum")
}

func TestB7TimeReferenceContractIncludesEveryPresetAndBothFallbacks(t *testing.T) {
	d := load(t)
	text, _ := obj(t, obj(t, obj(t, d.root["components"])["schemas"])["ItemTime"])["description"].(string)
	checkPeriodAliases(t, text)
	for _, hint := range []string{
		"凌晨 / pre-dawn 03:00", "清晨 / dawn 06:00", "早上 / early 08:00",
		"上午 / morning 09:00", "中午 / noon 12:00", "下午 / afternoon 15:00",
		"傍晚 / dusk 18:00", "晚上 / evening 20:00", "深夜 / night 23:00",
		"自定义时段", "none 最后", "不写回 start",
	} {
		if !strings.Contains(text, hint) {
			t.Error("missing time rule", hint)
		}
	}
}

func checkPeriodAliases(t *testing.T, text string) {
	t.Helper()
	for _, hint := range []string{
		"早晨、早饭、早餐、breakfast 按早上 08:00", "午饭、午餐、lunch 按中午 12:00",
		"下午茶按下午 15:00", "黄昏按傍晚 18:00", "夜、晚饭、晚餐、dinner 按晚上 20:00",
	} {
		if !strings.Contains(text, hint) {
			t.Errorf("undocumented period alias %q", hint)
		}
	}
}
