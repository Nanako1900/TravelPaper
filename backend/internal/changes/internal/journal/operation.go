package journal

import (
	"reflect"
	"regexp"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func title(r core.Record) any {
	switch r.Kind {
	case "member":
		return nullable(r.Data.String("name"))
	case "expense":
		return nullable(r.Data.String("description"))
	default:
		return nullable(r.Data.String("title"))
	}
}

func (v View) operation(op state.Operation) core.Data {
	r := op.After
	_, reversed := v.Image.Reversed[op.ID]
	out := core.Data{
		"id": op.ID, "entity": r.Kind, "entity_id": r.ID, "action": op.Action,
		"title": title(r), "reverted": reversed,
	}
	if r.Kind == "invite" {
		// A rotation changes only the book's invite setting on the wire.
		// Neither the invite's identifier nor its stored fields are public.
		var before any
		if op.Before != nil {
			before = op.Before.Data.Bool("enabled")
		}
		out["entity"], out["entity_id"], out["action"], out["title"] = "book", v.BookID, "update", nil
		out["fields"] = []core.Data{{"name": "invite_enabled", "before": before, "after": r.Data.Bool("enabled")}}
		return out
	}
	if r.Kind == "day" {
		out["entity_id"], out["date"] = nil, r.ID
	}
	if op.Action == "delete" && op.Before != nil {
		out["title"] = title(*op.Before)
	}
	out["fields"] = publicFields(op.Fields)
	return out
}

var fieldName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,127}$`)

func publicFields(fields []core.Data) []core.Data {
	out := make([]core.Data, 0, len(fields))
	for _, field := range fields {
		name := field.String("name")
		if !fieldName.MatchString(name) {
			continue
		}
		before, after := core.Clone(field["before"]), core.Clone(field["after"])
		stripInternal(before)
		stripInternal(after)
		if !reflect.DeepEqual(before, after) {
			out = append(out, core.Data{"name": name, "before": before, "after": after})
		}
	}
	return out
}

// Values have been detached and normalized to JSON maps and slices. Removing
// storage metadata here must never change the edit used by a later revert.
func stripInternal(v any) {
	switch obj := v.(type) {
	case map[string]any:
		for k, value := range obj {
			if strings.HasPrefix(k, "_") {
				delete(obj, k)
			} else {
				stripInternal(value)
			}
		}
	case []any:
		for _, value := range obj {
			stripInternal(value)
		}
	}
}
