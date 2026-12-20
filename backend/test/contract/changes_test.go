package contract_test

import (
	"strings"
	"testing"
)

func TestDayChangeUsesDateAndNullEntityID(t *testing.T) {
	d := load(t)
	const path = schemas + "ChangeOp"
	change := object{
		"id": "0195f000-0000-7000-8000-000000000501", "entity": "day", "entity_id": nil,
		"date": "2026-12-30", "action": "update", "title": nil, "fields": []any{}, "reverted": false,
	}
	d.check(t, path, change)
	change["entity_id"] = "0195f000-0000-7000-8000-000000000101"
	d.reject(t, path, change, "/entity_id", "type")
	change["entity_id"] = nil
	change["date"] = "2026-02-29"
	d.reject(t, path, change, "/date", "format")
	delete(change, "date")
	d.reject(t, path, change, "", "required")
}

func TestOtherChangesRequireAnIDAndForbidDate(t *testing.T) {
	d := load(t)
	const path = schemas + "ChangeOp"
	for _, entity := range []string{"book", "member", "item", "leg", "booking", "expense", "transfer", "rate", "page", "attachment"} {
		t.Run(entity, func(t *testing.T) {
			change := object{
				"id": "0195f000-0000-7000-8000-000000000501", "entity": entity,
				"entity_id": "0195f000-0000-7000-8000-000000000101",
				"action":    "update", "title": nil, "fields": []any{}, "reverted": false,
			}
			d.check(t, path, change)
			change["date"] = "2026-12-30"
			d.reject(t, path, change, "", "not")
			delete(change, "date")
			change["entity_id"] = nil
			d.reject(t, path, change, "/entity_id", "type")
		})
	}
}

func TestChangeSetsDoNotExposePrivateStaging(t *testing.T) {
	d := load(t)
	for _, status := range []string{"applied", "held", "reverted", "partially_reverted", "discarded"} {
		d.check(t, schemas+"ChangeSetStatus", status)
	}
	for _, status := range []string{"open", "staged"} {
		d.reject(t, schemas+"ChangeSetStatus", status, "", "enum")
	}
	walk(d.root, "#", func(m object, path string) {
		for _, field := range []string{"summary", "description"} {
			text, _ := m[field].(string)
			for _, old := range []string{"暂存", "封组后", "change_set_open", "held_target_changed", "change_set_closed"} {
				if strings.Contains(text, old) {
					t.Errorf("%s/%s still documents %q", path, field, old)
				}
			}
		}
	})
}

func TestRuleViolationRejectsUnknownAndRetiredRuleNames(t *testing.T) {
	d := load(t)
	const path = schemas + "RuleViolationError"
	models := obj(t, obj(t, d.root["components"])["schemas"])
	rule := obj(t, obj(t, obj(t, models["RuleDetails"])["properties"])["rule"])
	if rule["$ref"] != schemas+"RuleName" {
		t.Errorf("rule violations must reference RuleName, got %v", rule)
	}
	details := object{}
	payload := object{"error": object{"code": "rule_violation", "message": "rule violation", "details": details}}
	for _, name := range []string{"change_set_not_appendable", "member_already_claimed", "not_held"} {
		details["rule"] = name
		d.check(t, path, payload)
	}
	for _, name := range []string{"unknown_rule", "change_set_open", "held_target_changed", "change_set_closed"} {
		details["rule"] = name
		d.reject(t, path, payload, "/error/details/rule", "enum")
	}
}
