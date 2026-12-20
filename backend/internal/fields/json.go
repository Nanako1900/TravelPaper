package fields

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// DecodeObject enforces identical JSON boundaries for REST and tool arguments.
func DecodeObject(b []byte) (core.Data, error) {
	if !utf8.Valid(b) || !json.Valid(b) {
		return nil, core.Invalid("body")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	obj := core.Object(readValue(dec, 0))
	if obj == nil {
		return nil, core.Invalid("body")
	}
	return obj, nil
}

// readValue receives syntactically valid JSON. Reject duplicate keys,
// internal metadata, unsupported depth and strings PostgreSQL cannot store.
func readValue(dec *json.Decoder, depth int) any {
	v, err := dec.Token()
	if err != nil || depth > 32 {
		return invalid{}
	}
	switch v {
	case json.Delim('{'):
		out := core.Data{}
		for dec.More() {
			k, keyErr := dec.Token()
			name, ok := k.(string)
			if keyErr != nil || !ok || strings.HasPrefix(name, "_") || strings.ContainsRune(name, 0) {
				return invalid{}
			}
			if _, exists := out[name]; exists {
				return invalid{}
			}
			value := readValue(dec, depth+1)
			if _, bad := value.(invalid); bad {
				return invalid{}
			}
			out[name] = value
		}
		if _, err = dec.Token(); err != nil {
			return invalid{}
		}
		return out
	case json.Delim('['):
		out := []any{}
		for dec.More() {
			value := readValue(dec, depth+1)
			if _, bad := value.(invalid); bad {
				return invalid{}
			}
			out = append(out, value)
		}
		if _, err = dec.Token(); err != nil {
			return invalid{}
		}
		return out
	default:
		if s, ok := v.(string); ok && strings.ContainsRune(s, 0) {
			return invalid{}
		}
		return v
	}
}

type invalid struct{}
