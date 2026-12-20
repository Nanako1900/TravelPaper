package core

import (
	"os"
	"slices"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestRuleNamesExactlyMatchOpenAPI(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/contract/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct{ Enum []string }
		}
	}
	if err := yaml.Load(raw, &doc); err != nil {
		t.Fatal(err)
	}
	names := RuleNames()
	if len(names) == 0 || !slices.IsSorted(names) || !slices.Equal(names, doc.Components.Schemas["RuleName"].Enum) {
		t.Fatalf("public rules = %v, OpenAPI = %v", names, doc.Components.Schemas["RuleName"].Enum)
	}
	for i, name := range names {
		if !ValidRule(name) || i > 0 && names[i-1] == name {
			t.Errorf("missing or duplicate rule %s", name)
		}
	}
	names[0] = "unknown_internal_key"
	if ValidRule(names[0]) || RuleNames()[0] == names[0] {
		t.Error("caller can change public vocabulary")
	}
}
