// Package guidance documents TravelPaper's MCP tools and their input fields.
package guidance

import (
	"fmt"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Describe returns discovery text and an independently annotated copy. The
// catalog shares schema fragments between tools and between batch branches.
func Describe(name string, input core.Data) (string, core.Data) {
	schema := core.Clone(input)
	d, ok := descriptions[name]
	if !ok {
		return "", schema
	}
	location{tool: name}.visit(schema)
	return d.text(), schema
}

// path follows the argument as a caller sees it, ignoring schema combinators.
// For example, the cost of one split is split.parts[].amount.
type location struct {
	tool, path, operation string
}

func (l location) visit(schema core.Data) {
	// In an apply_changes operation the sibling if selects the tool whose
	// input schema appears under then.properties.arguments.
	// Other conditions (such as restricting ref) do not select a schema.
	then := core.Object(schema["then"])
	if l.tool == "apply_changes" && l.path == "ops[]" && core.Object(then["properties"])["arguments"] != nil {
		condition := core.Object(schema["if"])
		test := core.Object(condition["properties"])
		l.operation = onlyChoice(core.Object(test["tool"]))
	}
	props := core.Object(schema["properties"])
	for name, field := range props {
		child := l
		child.path = name
		if l.path != "" {
			child.path = l.path + "." + name
		}
		child.annotate(core.Object(field), props)
	}
	for _, key := range []string{"items", "contains"} {
		if element := core.Object(schema[key]); element != nil {
			child := l
			child.path += "[]"
			child.annotate(element, nil)
		}
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf", "if", "then", "else", "not"} {
		switch branch := schema[key].(type) {
		case map[string]any:
			l.visit(branch)
		case []any:
			for _, nested := range branch {
				l.visit(core.Object(nested))
			}
		}
	}
}

func (l location) annotate(schema, siblings core.Data) {
	if schema == nil {
		return
	}
	if hint := l.hint(schema, siblings); hint != "" {
		schema["description"] = hint + choices(schema)
	}
	if l.path == "ops[].arguments" && l.operation != "" {
		l.tool, l.path = l.operation, ""
	}
	l.visit(schema)
}

func onlyChoice(schema core.Data) string {
	if options, ok := schema["enum"].([]any); ok && len(options) == 1 {
		return fmt.Sprint(options[0])
	}
	return schema.String("const")
}

// Use the exact alternatives and numeric bounds for this branch, including
// single-value enum restrictions on time kinds and conditional item types.
func choices(schema core.Data) string {
	if value := onlyChoice(schema); value != "" {
		return " Use " + value + "."
	}
	if options, ok := schema["enum"].([]any); ok && len(options) > 0 {
		values := make([]string, len(options))
		for i, option := range options {
			values[i] = fmt.Sprint(option)
		}
		last := len(values) - 1
		return " Choose " + strings.Join(values[:last], ", ") + " or " + values[last] + "."
	}
	if schema.String("type") == "integer" && schema["minimum"] != nil && schema["maximum"] != nil {
		return fmt.Sprintf(" Integer range %v–%v.", schema["minimum"], schema["maximum"])
	}
	return ""
}

func (l location) hint(schema, siblings core.Data) string {
	if l.tool == "set_leg" && (l.path == "from_item_id" || l.path == "to_item_id") {
		return l.endpoint(schema)
	}
	if l.tool == "add_photo" && l.path == "target.id" {
		switch onlyChoice(core.Object(siblings["type"])) {
		case "day":
			return "For a day photo use the local trip date in YYYY-MM-DD format."
		case "book":
			return "For the cover use the same book UUIDv7 as book_id."
		}
	}
	if l.tool == "add_item" && l.path == "type" && onlyChoice(schema) != "" {
		return "The supplied detail object requires a matching activity category."
	}
	if l.tool == "add_item" && (l.path == "transport" || l.path == "stay") && schema.String("type") == "object" {
		return "Supplying this object requires an item of type " + l.path + "."
	}
	if l.operation != "" {
		if l.path == "ops[].arguments" {
			return "Inputs for " + l.operation + ". Omit book_id or repeat the enclosing book_id."
		}
		if l.path == "book_id" {
			return "Optional book UUIDv7. If supplied, it must match the enclosing book_id."
		}
		if hint := batchFields[l.tool+"."+l.path]; hint != "" {
			return hint
		}
	}
	if path, ok := strings.CutPrefix(l.path, "tax_refund."); ok {
		return refundFields[path]
	}
	if hint := toolFields[l.tool][l.path]; hint != "" {
		return hint
	}
	return sharedFields[l.path]
}

// Each endpoint may represent the overnight stay. The anyOf branches also
// describe the non-null item required at the opposite end of that leg.
func (l location) endpoint(schema core.Data) string {
	hint, stay := "Starting item UUIDv7 from get_day", "from the overnight stay to the first item"
	if l.path == "to_item_id" {
		hint, stay = "Next item UUIDv7 from get_day", "from the last item to the overnight stay"
	}
	if l.operation != "" {
		hint += " or $name from an earlier add_item"
	}
	hint += ". Follow timeline order."
	variants, _ := schema["anyOf"].([]any)
	for _, variant := range variants {
		if core.Object(variant).String("type") == "null" {
			return hint + " Omit or use null only for the leg " + stay + "."
		}
	}
	return hint
}
