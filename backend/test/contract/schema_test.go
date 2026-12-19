// Package contract_test verifies the actual OpenAPI document, including
// local references, against JSON Schema 2020-12. Tests never load remote refs.
package contract_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"go.yaml.in/yaml/v4"
)

type object = map[string]any

const (
	documentURL = "urn:travelpaper:openapi"
	schemas     = "#/components/schemas/"
)

type document struct {
	root object
	c    *jsonschema.Compiler
}

type noExternalRefs struct{}

func (noExternalRefs) Load(url string) (any, error) {
	return nil, fmt.Errorf("external reference %q", url)
}

func load(t *testing.T) document {
	t.Helper()
	b, err := os.ReadFile("../../../docs/contract/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var raw object
	if loadErr := yaml.Load(b, &raw); loadErr != nil {
		t.Fatal(loadErr)
	}
	// Use the same JSON scalar types for examples and actual HTTP responses.
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var root object
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	c.UseLoader(noExternalRefs{})
	if err := c.AddResource(documentURL, root); err != nil {
		t.Fatal(err)
	}
	return document{root, c}
}

func obj(t *testing.T, v any) object {
	t.Helper()
	m, ok := v.(object)
	if !ok {
		t.Fatalf("expected an object, got %T", v)
	}
	return m
}

func pointer(key string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(key)
}

// resolve follows OpenAPI Reference Objects. JSON Schema refs are left to
// the compiler, which also applies any constraints next to a $ref in 3.1.
func (d document) resolve(t *testing.T, m object, path string) (object, string) {
	t.Helper()
	ref, ok := m["$ref"].(string)
	if !ok {
		return m, path
	}
	if !strings.HasPrefix(ref, "#/components/") {
		t.Fatalf("unexpected reference %s at %s", ref, path)
	}
	v := d.root
	for _, key := range strings.Split(ref[2:], "/") {
		v = obj(t, v[key])
	}
	return v, ref
}

func (d document) validator(t *testing.T, path string) *jsonschema.Schema {
	t.Helper()
	s, err := d.c.Compile(documentURL + path)
	if err != nil {
		t.Fatalf("compile %s: %v", path, err)
	}
	return s
}

func (d document) check(t *testing.T, path string, value any) {
	t.Helper()
	if err := d.validator(t, path).Validate(value); err != nil {
		t.Errorf("invalid value for %s: %v", path, err)
	}
}

func (d document) reject(t *testing.T, path string, value any, field, keyword string) {
	t.Helper()
	err := d.validator(t, path).Validate(value)
	var problems *jsonschema.ValidationError
	if errors.As(err, &problems) && hasViolation(problems, field, keyword) {
		return
	}
	t.Errorf("expected %s to violate %s at %q, got %v", path, keyword, field, err)
}

// Follow the full cause tree, including failures within recursive array values.
func hasViolation(problem *jsonschema.ValidationError, field, keyword string) bool {
	var path string
	for _, part := range problem.InstanceLocation {
		path += "/" + pointer(part)
	}
	if path == field {
		keywords := problem.ErrorKind.KeywordPath()
		// Boolean schemas report the keyword in their absolute location.
		if _, ok := problem.ErrorKind.(*kind.FalseSchema); ok {
			return strings.HasSuffix(problem.SchemaURL, "/"+pointer(keyword))
		}
		_, negated := problem.ErrorKind.(*kind.Not)
		if (len(keywords) > 0 && keywords[0] == keyword) || (negated && keyword == "not") {
			return true
		}
	}
	for _, cause := range problem.Causes {
		if hasViolation(cause, field, keyword) {
			return true
		}
	}
	return false
}

func TestAllSchemasExamplesAndDefaults(t *testing.T) {
	d := load(t)
	components := obj(t, d.root["components"])
	models := obj(t, components["schemas"])
	for name := range models {
		d.validator(t, schemas+name)
	}
	var examples, defaults int
	walk(d.root, "#", func(m object, path string) {
		if value, ok := m["default"]; ok {
			d.check(t, path, value)
			defaults++
		}
		if values, ok := m["examples"].([]any); ok {
			for _, example := range values {
				d.check(t, path, example)
				examples++
			}
		}
		if _, ok := m["schema"]; !ok {
			return
		}
		for _, example := range samples(t, m) {
			d.check(t, path+"/schema", example)
			examples++
		}
	})
	t.Logf("%d schemas, %d examples, %d defaults", len(models), examples, defaults)
}

func samples(t *testing.T, m object) []any {
	t.Helper()
	if v, ok := m["example"]; ok {
		return []any{v}
	}
	var values []any
	if examples, ok := m["examples"]; ok {
		for name, example := range obj(t, examples) {
			v, exists := obj(t, example)["value"]
			if !exists {
				t.Fatalf("missing inline example %q", name)
			}
			values = append(values, v)
		}
	}
	return values
}

func walk(value any, path string, visit func(object, string)) {
	switch v := value.(type) {
	case object:
		visit(v, path)
		for k, child := range v {
			if k != "example" && k != "examples" {
				walk(child, path+"/"+pointer(k), visit)
			}
		}
	case []any:
		for i, child := range v {
			walk(child, path+"/"+strconv.Itoa(i), visit)
		}
	}
}
