package catalog

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Each tool is a standalone JSON Schema document. Share repeated fragments
// within that document only. The same document drives validation and discovery.
func compact(schema core.Data) {
	_, batch := core.Object(schema["properties"])["ops"]
	lib := schemaLibrary{first: map[string]core.Data{}, defs: core.Data{}, batch: batch}
	lib.visit("", schema)
	if len(lib.defs) > 0 {
		schema["$defs"] = lib.defs
	}
}

type schemaLibrary struct {
	first map[string]core.Data
	defs  core.Data
	batch bool
}

// The catalog has already been cloned and annotated. A repeated constraint
// can keep its own field description next to $ref in draft 2020-12.
func (lib schemaLibrary) visit(name string, s core.Data) {
	if s == nil {
		return
	}
	if name != "" && lib.share(name, s) {
		return
	}
	props := core.Object(s["properties"])
	for _, field := range slices.Sorted(maps.Keys(props)) {
		lib.visit(field, core.Object(props[field]))
	}
	for _, key := range []string{"items", "contains", "if", "then", "else", "not", "allOf", "anyOf", "oneOf"} {
		if options, ok := s[key].([]any); ok {
			for _, o := range options {
				lib.visit(name, core.Object(o))
			}
		} else {
			lib.visit(name, core.Object(s[key]))
		}
	}
}

func (lib schemaLibrary) share(name string, s core.Data) bool {
	// Reuse ID, date and local time constraints across different field roles.
	// Preserve their role-specific help even when an unlabelled ID inside
	// an anyOf is the first occurrence. All other matches include the help.
	constraints := s
	kind := s.String("format")
	if s["pattern"] == clockTime["pattern"] {
		kind = "clock"
	}
	// Batch book IDs have identical help, so share the entire field.
	if (kind == "date" || kind == "uuid" || kind == "clock") && (!lib.batch || name != "book_id") {
		name = kind
		constraints = maps.Clone(s)
		delete(constraints, "description")
	}
	encoded, err := json.Marshal(constraints)
	if err != nil {
		panic(err)
	}
	// Two short fields can cost less than a definition and its references.
	if len(encoded) < 65 {
		return false
	}
	key := string(encoded)
	first := lib.first[key]
	if first == nil {
		lib.first[key] = s
		return false
	}
	preserveHelp := constraints["description"] == nil
	if first["$ref"] == nil {
		id := name
		for n := 2; lib.defs[id] != nil; n++ {
			id = name + strconv.Itoa(n)
		}
		def := maps.Clone(first)
		if preserveHelp {
			delete(def, "description")
		}
		lib.defs[id] = def
		refer(first, "#/$defs/"+id, preserveHelp)
	}
	refer(s, first.String("$ref"), preserveHelp)
	return true
}

func refer(s core.Data, ref string, preserveHelp bool) {
	help := s.String("description")
	clear(s)
	s["$ref"] = ref
	if preserveHelp && help != "" {
		s["description"] = help
	}
}
