package mcp

import (
	"encoding/json"
	"maps"
	"slices"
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
			if (key == "items" || key == "contains") && len(strings.TrimSpace(core.Object(child).String("description"))) < 12 {
				t.Errorf("%s.%s missing array element help", path, key)
			}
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
	if err != nil || len(list.Tools) != 50 || list.NextCursor != "" {
		t.Fatal("expected 50 tools on a connection that may open books")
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
		expanded := expandToolSchema(t, core.Object(raw))
		checkPlanningHelp(t, tool.Name, expanded)
		n := checkProperties(t, tool.Name, expanded)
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
		case "add_item":
			if !strings.Contains(text, "station's address in place.address") {
				t.Error("add_item does not say where to put the station address")
			}
		case "restore_change":
			version, _ := core.Int64(core.Object(args)["version"])
			if !strings.Contains(text, "whole item") || version < 2 || core.Object(args)["field"] != "title" {
				t.Fatal("use a previously edited title for single-field restore and explain how to recover choices")
			}
		case "check_book":
			if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
				t.Fatal("check_book must be read-only")
			}
		case "reorder_day":
			if tool.Annotations == nil || tool.Annotations.ReadOnlyHint || tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint {
				t.Fatal("reorder_day can move items and remove legs")
			}
		case "apply_changes":
			if len(core.Object(core.Object(raw)["$defs"])) == 0 {
				t.Fatal("apply_changes must share repeated argument schemas")
			}
			encoded, encodeErr := json.Marshal(raw)
			if encodeErr != nil {
				t.Fatal(encodeErr)
			}
			t.Logf("apply_changes inputSchema: %d bytes", len(encoded))
			checkBatchGuidance(t, core.Object(expanded))
		case "set_leg":
			for _, part := range []string{"previous item to transport", "transport to the next item", "Skip only the stay leg"} {
				if !strings.Contains(text, part) {
					t.Errorf("set_leg omitted %q", part)
				}
			}
			checkLegGuidance(t, core.Object(expanded))
		case "add_candidate", "update_candidate", "remove_candidate", "choose_candidate":
			if tool.Annotations == nil || tool.Annotations.ReadOnlyHint {
				t.Fatalf("%s marked read only", tool.Name)
			}
			checkCandidateGuidance(t, tool.Name, core.Object(expanded))
		}
	}
	wire, err := json.Marshal(list)
	if err != nil || len(wire) > 150_000 {
		t.Fatalf("tools/list size %d, error %v", len(wire), err)
	}
	t.Logf("tools/list: %d tools, %d described properties, %d valid examples, descriptions %d..%d bytes, %d bytes total", len(list.Tools), fields, len(list.Tools), shortest, longest, len(wire))
}

func schemaField(schema core.Data, key string) core.Data {
	return core.Object(core.Object(schema["properties"])[key])
}

func checkCandidateGuidance(t *testing.T, name string, schema core.Data) {
	t.Helper()
	version := schemaField(schema, "version").String("description")
	if !strings.Contains(version, "Parent item version") || !strings.Contains(version, "get_day") {
		t.Errorf("%s omitted parent version", name)
	}
	if name != "add_candidate" {
		id := schemaField(schema, "candidate_id").String("description")
		if !strings.Contains(id, "UUIDv7") || strings.Contains(id, "null") != (name == "choose_candidate") {
			t.Errorf("%s wrong candidate_id choices %s", name, id)
		}
	}
}

func checkLegGuidance(t *testing.T, schema core.Data) {
	t.Helper()
	var got []string
	modes, _ := schemaField(schema, "mode")["enum"].([]any)
	for _, raw := range modes {
		value, _ := raw.(string)
		got = append(got, value)
	}
	slices.Sort(got)
	want := []string{"bike", "bus", "car", "ferry", "flight", "high_speed_rail", "metro", "other", "taxi", "train", "tram", "walk"}
	if !slices.Equal(got, want) {
		t.Errorf("wrong mode choices %v", got)
	}
	line := schemaField(schema, "line").String("description")
	if !strings.Contains(line, "1–100 characters") || !strings.Contains(line, "Omit to preserve or use null to clear") {
		t.Errorf("missing route line choices %s", line)
	}
}

// Check the actual conditional branches, since the same argument name can
// accept a batch label in one place and only a UUID or date in another.
func checkBatchGuidance(t *testing.T, schema core.Data) {
	t.Helper()
	require := func(s core.Data, phrases ...string) {
		t.Helper()
		for _, phrase := range phrases {
			if !strings.Contains(s.String("description"), phrase) {
				t.Errorf("missing %q in batch field help %q", phrase, s.String("description"))
			}
		}
	}
	ops := schemaField(schema, "ops")
	require(ops, "1–500", "2 MiB", "16 photos", "29 MiB", "30 changes", "5 or more deletions", "settled book", "held")
	op := core.Object(ops["items"])
	require(schemaField(op, "ref"), "add_item", "add_candidate", "new upsert_booking", "upsert_page", "1–32", "ASCII")
	require(schemaField(core.Object(op["then"]), "arguments"), "Omit booking_id and page_id")
	require(schemaField(op, "arguments"), "current versions", "never in text")

	args := map[string]core.Data{}
	branches, _ := op["allOf"].([]any)
	for _, value := range branches {
		branch := core.Object(value)
		name := schemaField(core.Object(branch["if"]), "tool").String("const")
		args[name] = schemaField(core.Object(branch["then"]), "arguments")
	}
	checkLegGuidance(t, args["set_leg"])
	for _, name := range []string{"add_candidate", "update_candidate", "remove_candidate", "choose_candidate"} {
		checkCandidateGuidance(t, name, args[name])
	}
	for _, tc := range []struct{ tool, key, from string }{
		{"update_item", "item_id", "add_item"},
		{"add_item", "after", "add_item"},
		{"move_item", "after_item_id", "add_item"},
		{"set_leg", "from_item_id", "add_item"},
		{"set_leg", "to_item_id", "add_item"},
		{"upsert_booking", "item_id", "add_item"},
		{"add_expense", "booking_id", "upsert_booking"},
		{"update_expense", "item_id", "add_item"},
		{"upsert_page", "page_id", "upsert_page"},
		{"add_candidate", "item_id", "add_item"},
		{"update_candidate", "candidate_id", "add_candidate"},
		{"remove_candidate", "candidate_id", "candidates[]"},
		{"choose_candidate", "candidate_id", "candidates[]"},
	} {
		field := schemaField(args[tc.tool], tc.key)
		require(field, tc.from, "$name", `{"ref":"name"}`)
		require(labelField(field), tc.from, "without $")
	}
	for _, name := range []string{"add_item", "update_item"} {
		candidate := core.Object(schemaField(args[name], "candidates")["items"])
		require(schemaField(candidate, "ref"), "new candidate", "1–32")
	}
	photo := args["add_photo"]
	require(schemaField(photo, "data_base64"), "Required for own", "Optional", "2 MiB", "small")
	require(schemaField(photo, "source_url"), "Prefer", "fetches and saves", "HTTPS", "attribution")
	require(schemaField(photo, "target"), "candidate", "even after selection")
	targets, _ := schemaField(photo, "target")["oneOf"].([]any)
	var found []string
	for _, raw := range targets {
		target := core.Object(raw)
		kinds, _ := schemaField(target, "type")["enum"].([]any)
		field := schemaField(target, "id")
		for _, kind := range kinds {
			name, _ := kind.(string)
			found = append(found, name)
			switch name {
			case "day", "book":
				if labelField(field) != nil || strings.Contains(field.String("description"), "$name") {
					t.Errorf("%s photos must use an existing ID or date", name)
				}
			case "candidate", "item":
				require(field, "$name", `{"ref":"name"}`, "add_candidate", "add_item")
				require(labelField(field), "add_candidate", "candidates[]", "without $")
			}
		}
	}
	slices.Sort(found)
	if !slices.Equal(found, []string{"book", "candidate", "day", "item"}) {
		t.Fatalf("wrong photo destinations %v", found)
	}
}

func labelField(schema core.Data) core.Data {
	if label := schemaField(schema, "ref"); label != nil {
		return label
	}
	alternatives, _ := schema["anyOf"].([]any)
	for _, raw := range alternatives {
		if label := labelField(core.Object(raw)); label != nil {
			return label
		}
	}
	return nil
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
			"No city names", "transport.from and transport.to", "local station", "arrival for inbound", "departure for outbound",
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
	if name == "add_photo" || name == "apply_changes" {
		for _, stale := range []string{`"author"`, `"license"`, "never download", "Required inline image"} {
			if strings.Contains(text, stale) {
				t.Errorf("%s still advertises %s", name, stale)
			}
		}
	}
	if name != "apply_changes" && (strings.Contains(text, `"ref"`) || strings.Contains(text, "$name")) {
		t.Errorf("%s advertises batch references outside a batch", name)
	}
	switch name {
	case "add_expense", "update_expense", "set_tax_refund", "apply_changes":
		if !strings.Contains(text, "at most tax_included.amount (tax_refund_exceeds_included)") {
			t.Errorf("%s omits refund ceiling", name)
		}
	}
}

// Follow local draft 2020-12 references when inspecting field guidance. The
// actual, unexpanded schemas still have to compile and accept the examples.
func expandToolSchema(t *testing.T, root core.Data) any {
	t.Helper()
	defs := core.Object(root["$defs"])
	used := map[string]bool{}
	var expand func(any) any
	expand = func(v any) any {
		switch value := v.(type) {
		case []any:
			list := make([]any, len(value))
			for i, x := range value {
				list[i] = expand(x)
			}
			return list
		case map[string]any:
			out := map[string]any{}
			if ref, ok := value["$ref"]; ok {
				path, _ := ref.(string)
				id, local := strings.CutPrefix(path, "#/$defs/")
				if !local || defs[id] == nil {
					t.Fatalf("unresolved or cyclic reference %q", path)
				}
				def := defs[id]
				delete(defs, id)
				maps.Copy(out, core.Object(expand(def)))
				defs[id] = def
				used[id] = true
			}
			for key, child := range value {
				if key == "$defs" || key == "$ref" {
					continue
				}
				if _, overlap := out[key]; overlap {
					t.Fatalf("ambiguous sibling of $ref: %s", key)
				}
				out[key] = expand(child)
			}
			return out
		default:
			return v
		}
	}
	result := expand(map[string]any(root))
	if len(used) != len(defs) {
		t.Fatal("unreferenced tool definitions")
	}
	return result
}

func TestToolsListFitsClientBudgetOnWire(t *testing.T) {
	const payload = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	grant, auth := authorized(t)
	grant.actor.Connection.CanCreateBooks = true
	h, _ := serveMCP(t, grant, NewAccess(grant))
	q := bodyRequest(t, payload, int64(len(payload)))
	q.Header.Set("Authorization", auth.Header.Get("Authorization"))
	w := send(h, q)
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, `"name":"create_book"`) || !strings.Contains(body, `"name":"apply_changes"`) || strings.Contains(body, `"nextCursor":`) {
		t.Fatalf("expected a full inventory for a creator, HTTP %d", w.Code)
	}
	if len(body) > 150_000 {
		t.Fatalf("tools/list including JSON-RPC and streaming envelope: %d bytes", len(body))
	}
	t.Logf("tools/list with JSON-RPC and SSE framing: %d bytes", len(body))
}
