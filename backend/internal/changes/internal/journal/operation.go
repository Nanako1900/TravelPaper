package journal

import (
	"reflect"
	"regexp"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func title(r core.Record) any {
	switch r.Kind {
	case "member":
		return nullable(r.Data.String("name"))
	case "expense":
		return nullable(r.Data.String("description"))
	case "attachment":
		return nullable(r.Data.String("filename"))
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
	if r.Kind == "invite" || r.Kind == "share" {
		// Project only the switch, including on rotation. Never expose
		// credential material, URLs or link settings in a change set.
		var before any
		if op.Before != nil {
			before = op.Before.Data.Bool("enabled")
		}
		out["entity"], out["entity_id"], out["action"], out["title"] = "book", v.BookID, "update", nil
		out["fields"] = []core.Data{{"name": r.Kind + "_enabled", "before": before, "after": r.Data.Bool("enabled")}}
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
		before, after := core.PublicValue(field["before"]), core.PublicValue(field["after"])
		if !reflect.DeepEqual(before, after) {
			out = append(out, core.Data{"name": name, "before": before, "after": after})
		}
	}
	return out
}
