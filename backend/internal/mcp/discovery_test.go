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
		var args any
		if core.Decode([]byte(lines[2]), &args) != nil {
			t.Fatalf("invalid %s example", tool.Name)
		}
		raw := core.Clone[any](tool.InputSchema)
		checkPlanningHelp(t, tool.Name, raw)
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

func checkPlanningHelp(t *testing.T, name string, schema any) {
	t.Helper()
	b, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	switch name {
	case "add_item", "update_item", "apply_changes":
		for _, phrase := range []string{
			"凌晨 / pre-dawn 03:00", "清晨 / dawn 06:00", "早上 / early 08:00",
			"上午 / morning 09:00", "中午 / noon 12:00", "下午 / afternoon 15:00",
			"傍晚 / dusk 18:00", "晚上 / evening 20:00", "深夜 / night 23:00",
			"早晨/早饭/早餐/breakfast 08:00", "午饭/午餐/lunch 12:00", "下午茶 15:00", "黄昏 18:00", "夜/晚饭/晚餐/dinner 20:00",
			"New ties follow existing ones", "before none", "preferences in note",
		} {
			if !strings.Contains(text, phrase) {
				t.Errorf("%s omitted %q", name, phrase)
			}
		}
	case "reorder_day":
		if !strings.Contains(text, "Include each leg exactly once") || !strings.Contains(text, "including for legs that will remain adjacent") {
			t.Error("missing route version requirements")
		}
	}
	if name == "attach_file" || name == "add_photo" || name == "apply_changes" {
		if !strings.Contains(text, "Supply it explicitly or omit for null") || strings.Contains(text, "Embedded capture time takes priority") {
			t.Errorf("%s misstates taken_at", name)
		}
	}
}
