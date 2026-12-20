package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Inspect the SDK's actual wire representation, including conditional
// properties nested inside each apply_changes operation.
func checkProperties(t *testing.T, path string, value any) int {
	t.Helper()
	count := 0
	switch node := value.(type) {
	case []any:
		for _, branch := range node {
			count += checkProperties(t, path, branch)
		}
	case map[string]any:
		for key, child := range node {
			if key == "properties" {
				for field, raw := range core.Object(child) {
					data := core.Object(raw)
					desc := strings.TrimSpace(data.String("description"))
					if len(desc) < 12 {
						t.Errorf("%s.%s missing help", path, field)
					}
					if choices, ok := data["enum"].([]any); ok {
						for _, choice := range choices {
							if label, isText := choice.(string); !isText || !strings.Contains(desc, label) {
								t.Errorf("%s.%s omits %q", path, field, choice)
							}
						}
					}
					count++
				}
			}
			count += checkProperties(t, path+"."+key, child)
		}
	}
	return count
}

func TestSDKToolsListDocumentsEveryFieldAndEachExampleValidates(t *testing.T) {
	s := visitSDK(t, true)
	list, err := s.ListTools(t.Context(), nil)
	if err != nil || len(list.Tools) != 44 || list.NextCursor != "" {
		t.Fatal("expected 44 tools on a connection that may open books")
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	shortest, longest, fields := 1024, 0, 0
	for _, tool := range list.Tools {
		text := tool.Description
		lines := strings.Split(text, "\n")
		if len(lines) != 4 || len(text) < 180 || len(text) > 1024 {
			t.Fatalf("incomplete or oversized %s description", tool.Name)
		}
		shortest, longest = min(shortest, len(text)), max(longest, len(text))
		example, ok := strings.CutPrefix(lines[2], "Example: ")
		var args any
		if !ok || core.Decode([]byte(example), &args) != nil {
			t.Fatalf("invalid %s example", tool.Name)
		}
		raw := core.Clone[any](tool.InputSchema)
		n := checkProperties(t, tool.Name, raw)
		if n == 0 {
			t.Fatalf("%s has no described fields", tool.Name)
		}
		fields += n
		uri := "urn:travelpaper:wire:" + tool.Name
		if err = compiler.AddResource(uri, raw); err != nil {
			t.Fatal(err)
		}
		if err = compiler.MustCompile(uri).Validate(args); err != nil {
			t.Fatalf("%s example does not match the published schema: %v", tool.Name, err)
		}
		switch tool.Name {
		case "check_book":
			if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
				t.Fatal("check_book must be read-only")
			}
		case "reorder_day":
			if tool.Annotations == nil || tool.Annotations.ReadOnlyHint || tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint {
				t.Fatal("reorder_day can move items and remove legs")
			}
		}
	}
	wire, err := json.Marshal(list)
	if err != nil || len(wire) > 256<<10 {
		t.Fatalf("tools/list size %d, error %v", len(wire), err)
	}
	t.Logf("tools/list: %d tools, %d described properties, %d valid examples, descriptions %d..%d bytes, %d bytes total", len(list.Tools), fields, len(list.Tools), shortest, longest, len(wire))
}
