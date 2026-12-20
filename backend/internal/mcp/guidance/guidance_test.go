package guidance

import (
	"encoding/base64"
	"image/png"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestToolsGiveFourLinesAndUsableJSONExamples(t *testing.T) {
	if len(descriptions) != 44 {
		t.Fatalf("documented %d tools, want 44", len(descriptions))
	}
	for name := range descriptions {
		t.Run(name, func(t *testing.T) {
			body, _ := Describe(name, core.Data{})
			lines := strings.Split(body, "\n")
			if len(body) < 180 || len(body) > 1024 || len(lines) != 4 {
				t.Fatalf("got %d bytes and %d lines", len(body), len(lines))
			}
			for _, i := range []int{0, 1, 3} {
				if len(strings.Fields(lines[i])) < 4 {
					t.Errorf("line %d has too little guidance", i+1)
				}
			}
			var args core.Data
			if core.Decode([]byte(lines[2]), &args) != nil || args == nil {
				t.Fatal("example must be a one-line JSON object")
			}
			switch name {
			case "add_photo", "attach_file":
				raw := base64.NewDecoder(base64.StdEncoding.Strict(), strings.NewReader(args.String("data_base64")))
				if _, err := png.Decode(raw); err != nil || args.String("mime") != "image/png" {
					t.Fatalf("example needs a valid inline PNG, decode error %v", err)
				}
			case "apply_changes":
				for _, phrase := range []string{"entire itinerary", "held", "data_base64", "check_book", "Each result reflects that step", "reread get_day", "Forward references fail"} {
					if !strings.Contains(body, phrase) {
						t.Errorf("missing batch rule %q", phrase)
					}
				}
			}
		})
	}
}

func properties(fields core.Data) core.Data {
	return core.Data{"type": "object", "properties": fields, "additionalProperties": false}
}

func field(schema core.Data, name string) core.Data {
	return core.Object(core.Object(schema["properties"])[name])
}

func branch(t *testing.T, schema core.Data, key string, index int) core.Data {
	t.Helper()
	list, ok := schema[key].([]any)
	if !ok || len(list) <= index || core.Object(list[index]) == nil {
		t.Fatalf("missing %s branch %d", key, index)
	}
	return core.Object(list[index])
}

func requireHelp(t *testing.T, schema core.Data, phrases ...string) {
	t.Helper()
	help := schema.String("description")
	for _, phrase := range phrases {
		if !strings.Contains(help, phrase) {
			t.Errorf("missing %q in %q", phrase, help)
		}
	}
}

func TestDescribeDetachesReusedFieldsAndPreservesValidation(t *testing.T) {
	id := core.Data{"type": "string", "format": "uuid"}
	input := properties(core.Data{
		"book_id": id,
		"item_id": id,
		"version": core.Data{"type": "integer", "minimum": 1, "maximum": 999999999999999},
	})
	input["required"] = []string{"book_id", "item_id", "version"}
	before := core.Clone(input)
	_, result := Describe("remove_item", input)
	requireHelp(t, field(result, "book_id"), "list_books")
	requireHelp(t, field(result, "item_id"), "get_day")
	requireHelp(t, field(result, "version"), "1–999999999999999")

	for _, name := range []string{"book_id", "item_id", "version"} {
		delete(field(result, name), "description")
	}
	if !reflect.DeepEqual(before, result) {
		t.Fatal("field annotations changed validation")
	}
	field(result, "book_id")["format"] = "changed"
	if field(result, "item_id")["format"] != "uuid" || !reflect.DeepEqual(before, core.Clone(input)) {
		t.Fatal("mutation reached a reused fragment or the input schema")
	}
}

func TestArrayFieldsAndNestedAlternativesUseTheirOwnContext(t *testing.T) {
	amount := core.Data{"type": "integer", "minimum": 1, "maximum": 9007199254740991}
	part := properties(core.Data{"amount": amount})
	people := core.Data{"type": "array", "items": part}
	input := properties(core.Data{
		"description": core.Data{"type": "string"},
		"payers":      people,
		"split":       properties(core.Data{"parts": people}),
		"charged":     core.Data{"anyOf": []core.Data{part, {"type": "null"}}},
	})
	_, out := Describe("add_expense", input)
	requireHelp(t, field(out, "description"), "Purchase")
	payer := core.Object(field(out, "payers")["items"])
	requireHelp(t, payer, "contribution")
	requireHelp(t, field(payer, "amount"), "payer", "original currency", "9007199254740991")
	split := core.Object(field(field(out, "split"), "parts")["items"])
	requireHelp(t, field(split, "amount"), "exact splits", "original currency")
	charge := branch(t, field(out, "charged"), "anyOf", 0)
	requireHelp(t, field(charge, "amount"), "settlement currency")
}

func batchBranch(name string, args core.Data) core.Data {
	return core.Data{
		"if":   core.Data{"properties": core.Data{"tool": core.Data{"const": name}}},
		"then": core.Data{"properties": core.Data{"arguments": args}},
	}
}

func TestBatchHelpScopesReferencesAndPhotoRequirementsToTheSelectedWrite(t *testing.T) {
	dest := func(kind, format string) core.Data {
		return properties(core.Data{"type": core.Data{"enum": []string{kind}}, "id": core.Data{"format": format}})
	}
	target := core.Data{"oneOf": []core.Data{dest("day", "date"), dest("item", "uuid"), dest("book", "uuid")}}
	photo := properties(core.Data{"book_id": core.Data{}, "target": target, "source_url": core.Data{}, "data_base64": core.Data{}})
	booking := properties(core.Data{"item_id": core.Data{}})
	item := properties(core.Data{"item_id": core.Data{}})
	operation := properties(core.Data{"ref": core.Data{}, "tool": core.Data{}, "arguments": core.Data{}})
	operation["allOf"] = []core.Data{
		batchBranch("add_photo", photo), batchBranch("upsert_booking", booking), batchBranch("update_item", item),
	}
	_, output := Describe("apply_changes", properties(core.Data{
		"ops": core.Data{"type": "array", "items": operation, "contains": core.Data{"properties": core.Data{"tool": core.Data{"const": "add_photo"}}}},
	}))
	ops := field(output, "ops")
	requireHelp(t, field(core.Object(ops["contains"]), "tool"), "add_photo")
	op := core.Object(ops["items"])
	requireHelp(t, field(op, "ref"), "add_item", "1–32")
	args := func(i int) core.Data { return field(core.Object(branch(t, op, "allOf", i)["then"]), "arguments") }
	requireHelp(t, field(core.Object(branch(t, op, "allOf", 0)["if"]), "tool"), "add_photo")
	requireHelp(t, args(0), "add_photo")
	requireHelp(t, field(args(0), "book_id"), "Optional", "enclosing")
	requireHelp(t, field(args(0), "source_url"), "attribution", "never download")
	requireHelp(t, field(args(0), "data_base64"), "Required", "2 MiB")
	destinations := field(args(0), "target")
	requireHelp(t, field(branch(t, destinations, "oneOf", 0), "id"), "YYYY-MM-DD")
	requireHelp(t, field(branch(t, destinations, "oneOf", 1), "id"), "$name", "item")
	requireHelp(t, field(branch(t, destinations, "oneOf", 2), "id"), "book_id", "UUIDv7")
	requireHelp(t, field(args(1), "item_id"), "$name")
	requireHelp(t, field(args(2), "item_id"), "get_day")
	if strings.Contains(field(args(2), "item_id").String("description"), "$name") {
		t.Fatal("update_item cannot refer to a new item by batch label")
	}
	_, single := Describe("add_photo", photo)
	requireHelp(t, field(single, "data_base64"), "Optional", "20 MiB")
	requireHelp(t, field(single, "source_url"), "server fetches")
}

func TestConditionalItemTypeAndTimeAlternativesStateOnlyLegalChoices(t *testing.T) {
	kinds := []string{"exact", "range", "period", "none"}
	typeChoice := func(options ...string) core.Data { return core.Data{"enum": options} }
	input := properties(core.Data{
		"time": properties(core.Data{"kind": typeChoice(kinds...)}),
		"type": typeChoice("stay", "transport", "sight"),
	})
	input["if"] = core.Data{"properties": core.Data{"stay": core.Data{"type": "object"}}}
	input["then"] = core.Data{"properties": core.Data{"type": typeChoice("stay")}}
	_, out := Describe("add_item", input)
	requireHelp(t, field(field(out, "time"), "kind"), kinds...)
	requireHelp(t, field(out, "type"), "stay", "transport", "sight")
	requireHelp(t, field(core.Object(out["if"]), "stay"), "stay")
	constraint := field(core.Object(out["then"]), "type")
	requireHelp(t, constraint, "stay")
	if strings.Contains(constraint.String("description"), "transport") {
		t.Fatal("conditional category advertises an incompatible type")
	}
}

func TestLegEndpointsExplainStayOnlyOnNullableBranches(t *testing.T) {
	id := core.Data{"type": "string", "format": "uuid"}
	leg := func(endpoint core.Data) core.Data {
		nullable := core.Data{"anyOf": []core.Data{endpoint, {"type": "null"}}}
		input := properties(core.Data{"from_item_id": nullable, "to_item_id": nullable})
		input["anyOf"] = []core.Data{
			{"properties": core.Data{"from_item_id": endpoint}, "required": []string{"from_item_id"}},
			{"properties": core.Data{"to_item_id": endpoint}, "required": []string{"to_item_id"}},
		}
		return input
	}
	_, single := Describe("set_leg", leg(id))
	link := core.Data{"anyOf": []core.Data{id, {"type": "string", "pattern": "^[$]"}}}
	_, batch := Describe("apply_changes", properties(core.Data{
		"ops": core.Data{"type": "array", "items": batchBranch("set_leg", leg(link))},
	}))
	op := core.Object(field(batch, "ops")["items"])
	nested := field(core.Object(op["then"]), "arguments")
	for mode, out := range map[string]core.Data{"single": single, "batch": nested} {
		requireHelp(t, field(out, "from_item_id"), "null", "first item")
		requireHelp(t, field(out, "to_item_id"), "null", "last item")
		for i, name := range []string{"from_item_id", "to_item_id"} {
			required := field(branch(t, out, "anyOf", i), name)
			requireHelp(t, required, "UUIDv7")
			hint := required.String("description")
			if strings.Contains(hint, "null") || strings.Contains(hint, "$name") != (mode == "batch") {
				t.Errorf("%s %s has wrong alternatives in branch %d: %q", mode, name, i, hint)
			}
		}
	}
}

func TestUploadSourcesDescribeDirectDownloadsAndCreditRules(t *testing.T) {
	input := properties(core.Data{
		"source_url":  core.Data{"type": "string"},
		"data_base64": core.Data{"type": "string"},
		"origin":      core.Data{"enum": []string{"external", "own", "ai_generated"}},
		"author":      core.Data{"type": "string"},
		"license":     core.Data{"type": "string"},
	})
	_, photo := Describe("add_photo", input)
	requireHelp(t, field(photo, "origin"), "external", "own", "ai_generated", "stay", "sight")
	requireHelp(t, field(photo, "author"), "own photos")
	requireHelp(t, field(photo, "license"), "every origin")
	requireHelp(t, field(photo, "source_url"), "HTTPS", "attribution", "443", "redirects")
	_, file := Describe("attach_file", properties(core.Data{
		"source_url": field(input, "source_url"), "data_base64": field(input, "data_base64"),
		"mime": core.Data{"enum": []string{"image/png", "application/pdf"}},
	}))
	requireHelp(t, field(file, "mime"), "image/png", "application/pdf")
	requireHelp(t, field(file, "source_url"), "HTTPS", "443", "redirects")
	requireHelp(t, field(file, "data_base64"), "exactly one", "20 MiB")
}
