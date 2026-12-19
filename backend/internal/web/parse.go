package web

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type matchPolicy int

const (
	noMatch matchPolicy = iota
	matchRequired
	matchOptional
)

type bodyPolicy int

const (
	requiredObject bodyPolicy = iota
	optionalObject
)

var (
	versionPattern = regexp.MustCompile(`^"(0|[1-9][0-9]{0,14})"$`)
	keyPattern     = regexp.MustCompile(`^[!-~]{1,128}$`)
)

func command(r *http.Request, actor core.Actor, name, target string, match matchPolicy, body bodyPolicy) (changes.Request, changes.Command, error) {
	req := changes.Request{Actor: actor, BookID: r.PathValue("book_id")}
	c := changes.Command{Name: name, Target: r.PathValue(target)}
	if values := r.Header.Values("X-Change-Set"); len(values) > 0 {
		if len(values) != 1 || !core.ValidID(values[0]) {
			return req, c, core.Invalid("X-Change-Set")
		}
		req.GroupID = values[0]
	}
	if values := r.Header.Values("Idempotency-Key"); len(values) > 0 {
		if len(values) != 1 || r.Method != "POST" || !keyPattern.MatchString(values[0]) {
			return req, c, core.Invalid("Idempotency-Key")
		}
		req.IdempotencyKey = values[0]
	}
	var err error
	c.Version, err = parseVersion(r.Header.Values("If-Match"), match)
	if err != nil {
		return req, c, err
	}
	c.Input, err = readObject(r, body)
	return req, c, err
}

func parseVersion(values []string, policy matchPolicy) (*int64, error) {
	if len(values) == 0 && (policy == matchOptional || policy == noMatch) {
		return nil, nil
	}
	if policy == noMatch || len(values) != 1 || !versionPattern.MatchString(values[0]) {
		return nil, core.Invalid("If-Match")
	}
	n, err := strconv.ParseInt(strings.Trim(values[0], "\""), 10, 64)
	if err != nil {
		return nil, core.Invalid("If-Match")
	}
	return &n, nil
}

func readObject(r *http.Request, policy bodyPolicy) (core.Data, error) {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, core.Invalid("body")
	}
	if len(b) == 0 && policy == optionalObject {
		return core.Data{}, nil
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" && (media != "application/merge-patch+json" || r.Method != "PATCH") {
		return nil, core.Invalid("Content-Type")
	}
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
