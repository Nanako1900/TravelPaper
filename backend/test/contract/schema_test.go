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
	"sync"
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

// Parse YAML once per test binary. Several schema tests deliberately edit
// nested examples, so keep only JSON bytes, never a shared mutable document.
var openAPIJSON = sync.OnceValues(func() ([]byte, error) {
	b, err := os.ReadFile("../../../docs/contract/openapi.yaml")
	if err != nil {
		return nil, err
	}
	var raw object
	if err := yaml.Load(b, &raw); err != nil {
		return nil, err
	}
	return json.Marshal(raw)
})

func load(t *testing.T) document {
	t.Helper()
	// Keep independent compilers and the same scalar types as HTTP responses.
	data, err := openAPIJSON()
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

func TestContractLoadsShareOnlyTheEncodedSource(t *testing.T) {
	raw, err := openAPIJSON()
	if err != nil || len(raw) == 0 {
		t.Fatal("missing encoded OpenAPI source")
	}
	first := load(t)
	delete(obj(t, first.root["components"]), "examples")
	second := load(t)
	if first.c == second.c || len(obj(t, obj(t, second.root["components"])["examples"])) == 0 {
		t.Fatal("one test mutated another test's contract or compiler")
	}
	again, err := openAPIJSON()
	if err != nil || len(again) != len(raw) || &again[0] != &raw[0] {
		t.Fatal("loading a document reparsed the source")
	}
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
		if _, ok := v[key]; !ok {
			t.Fatalf("unresolved reference %s at %s", ref, path)
		}
		v = obj(t, v[key])
	}
	return v, ref
}

// The list and conflict schemas specialize a shared schema in one allOf arm.
func (d document) specialization(t *testing.T, model object, base string) (object, object) {
	t.Helper()
	parts, ok := model["allOf"].([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("expected allOf with %s and its specialization", base)
	}
	for i, raw := range parts {
		if shared, ref := d.resolve(t, obj(t, raw), ""); ref == schemas+base {
			return shared, obj(t, parts[1-i])
		}
	}
	t.Fatalf("missing allOf reference to %s", base)
	return nil, nil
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
		for _, example := range d.samples(t, m) {
			d.check(t, path+"/schema", example)
			examples++
		}
	})
	t.Logf("%d schemas, %d examples, %d defaults", len(models), examples, defaults)
}

func (d document) samples(t *testing.T, m object) []any {
	t.Helper()
	if v, ok := m["example"]; ok {
		return []any{v} // Parameters and headers use a single example.
	}
	var values []any
	if examples, ok := m["examples"]; ok {
		for _, example := range obj(t, examples) {
			values = append(values, d.exampleValue(t, example))
		}
	}
	return values
}

func (d document) exampleValue(t *testing.T, link any) any {
	t.Helper()
	example, ref := d.resolve(t, obj(t, link), "")
	value, ok := example["value"]
	if !ok || !strings.HasPrefix(ref, "#/components/examples/") {
		t.Fatalf("expected a local Example Object with a value, got %q", ref)
	}
	return value
}

func (d document) example(t *testing.T, message any, name string) object {
	t.Helper()
	resolved, _ := d.resolve(t, obj(t, message), "")
	examples := obj(t, mediaType(t, resolved)["examples"])
	if examples[name] == nil {
		t.Fatalf("missing example %q", name)
	}
	return obj(t, d.exampleValue(t, examples[name]))
}

func TestMediaExamplesReferenceUniqueComponents(t *testing.T) {
	d := load(t)
	examples, _ := obj(t, d.root["components"])["examples"].(object)
	if len(examples) == 0 {
		t.Fatal("missing components/examples")
	}
	used := map[string]bool{}
	walk(d.root, "#", func(m object, path string) {
		content, ok := m["content"].(object)
		// AttachmentUrls has a field named content. Its definition is a
		// schema property, not a media type map.
		if !ok || strings.HasSuffix(path, "/properties") {
			return
		}
		for mime, raw := range content {
			media := obj(t, raw)
			refs, _ := media["examples"].(object)
			if _, inline := media["example"]; inline || len(refs) == 0 {
				t.Errorf("%s %s must use examples with component references", path, mime)
			}
			for name, entry := range refs {
				link := obj(t, entry)
				ref, _ := link["$ref"].(string)
				key, local := strings.CutPrefix(ref, "#/components/examples/")
				if !local || len(link) != 1 || examples[key] == nil {
					t.Errorf("%s %s example %s needs a direct component reference, got %q", path, mime, name, ref)
				}
				used[key] = true
			}
		}
	})
	values := map[string]string{}
	for name, raw := range examples {
		if !used[name] {
			t.Errorf("unreferenced example %s", name)
		}
		component := obj(t, raw)
		if _, ok := component["value"]; !ok || component["externalValue"] != nil {
			t.Errorf("example %s must contain a local value", name)
		}
		value, err := json.Marshal(component["value"])
		if err != nil {
			t.Fatal(err)
		}
		if other, ok := values[string(value)]; ok {
			t.Errorf("examples %s and %s duplicate the same value", name, other)
		}
		values[string(value)] = name
	}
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
