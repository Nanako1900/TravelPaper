// Package inventory_test checks that the OpenAPI inventory tracks its Markdown sources.
package inventory_test

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

const contractDir = "../../../docs/contract/"

var successStatus = regexp.MustCompile(`^[23][0-9]{2}$`)

type operation struct {
	Summary   string
	Milestone yaml.Node `yaml:"x-milestone"`
	Responses map[string]map[string]yaml.Node
}

type pathItem struct {
	Summary, Description string
	Parameters, Servers  yaml.Node
	Operations           map[string]operation `yaml:",inline"`
}

type schema struct {
	Properties map[string]yaml.Node
	AllOf      []yaml.Node `yaml:"allOf"`
	OneOf      []yaml.Node `yaml:"oneOf"`
	AnyOf      []yaml.Node `yaml:"anyOf"`
}

func TestOpenAPIInventory(t *testing.T) {
	var spec struct {
		Info       struct{ Version string }
		Paths      map[string]pathItem
		Components struct {
			Schemas map[string]schema
		}
	}
	if err := yaml.Load(readDoc(t, "openapi.yaml"), &spec); err != nil {
		t.Fatal(err)
	}
	t.Run("version", func(t *testing.T) {
		// B9 adds native login alongside the existing application endpoints.
		var major, minor, patch uint
		if _, err := fmt.Sscanf(spec.Info.Version, "%d.%d.%d", &major, &minor, &patch); err != nil || major == 0 && minor < 11 {
			t.Fatalf("expected the App session contract at 0.11.0 or later, got %q", spec.Info.Version)
		}
	})
	t.Run("operations", func(t *testing.T) {
		want := documentedOperations(t)
		for route, item := range spec.Paths {
			if _, ok := want[route]; !ok {
				t.Errorf("unexpected path %s", route)
				continue
			}
			for method, op := range item.Operations {
				label := strings.ToUpper(method) + " " + route
				stage, ok := want[route][method]
				if !ok {
					t.Errorf("unexpected operation %s", label)
					continue
				}
				checkMilestone(t, label, stage, op)
				delete(want[route], method)
			}
		}
		for route, methods := range want {
			for method, stage := range methods {
				t.Errorf("missing B%s operation %s %s", stage, strings.ToUpper(method), route)
			}
		}
	})
	t.Run("composites", func(t *testing.T) {
		for _, row := range tableRows(t, "data-model.md", "组合结构") {
			name := strings.Trim(row.first, "`")
			s := spec.Components.Schemas[name]
			if len(s.Properties)+len(s.AllOf)+len(s.OneOf)+len(s.AnyOf) == 0 {
				t.Errorf("missing or empty composite schema %s", name)
			}
		}
	})
}

func checkMilestone(t *testing.T, label, stage string, op operation) {
	t.Helper()
	if strings.TrimSpace(op.Summary) == "" {
		t.Errorf("%s needs a summary", label)
	}
	if stage == "0" || stage == "1" {
		if op.Milestone.Kind != 0 {
			t.Errorf("%s must not carry a later milestone tag", label)
		}
	} else if op.Milestone.Tag != "!!int" || op.Milestone.Value != stage {
		t.Errorf("%s has x-milestone %q, want integer %s", label, op.Milestone.Value, stage)
	}
	if _, placeholder := op.Responses["501"]; placeholder {
		t.Errorf("%s is B%s and cannot be a placeholder", label, stage)
	}
	for code, response := range op.Responses {
		if len(response) > 0 && successStatus.MatchString(code) {
			return
		}
	}
	t.Errorf("%s has no success or redirect response", label)
}

func documentedOperations(t *testing.T) map[string]map[string]string {
	want := map[string]map[string]string{
		"/api/v1/healthz": {"get": "0"},
		"/api/v1/readyz":  {"get": "0"},
	}
	milestone := regexp.MustCompile(`里程碑\s*([1-9][0-9]*)\b`)
	for _, row := range tableRows(t, "api.md", "接口清单") {
		match := milestone.FindStringSubmatch(row.heading)
		if match == nil || row.first == "" {
			t.Fatalf("missing milestone or method for %s under %q", row.second, row.heading)
		}
		routes := strings.Split(row.second, "、")
		for i, route := range routes {
			route = strings.Trim(strings.TrimSpace(route), "`")
			if !strings.HasPrefix(route, "/") || len(strings.Fields(route)) != 1 {
				t.Fatalf("invalid path in api.md: %s", row.second)
			}
			if i > 0 { // /claim、/unclaim share a parent directory.
				route = path.Join(path.Dir(routes[0]), route)
			}
			routes[i] = route
		}
		// The approval actions are mentioned in the description column.
		if strings.Contains(row.third, "`/"+path.Base(routes[0])+"/approve`") {
			routes = append(routes, routes[0]+"/approve")
		}
		for _, route := range routes {
			if !strings.HasPrefix(route, "/auth/") && !strings.HasPrefix(route, "/.well-known/") {
				route = "/api/v1" + route
			}
			if want[route] == nil {
				want[route] = make(map[string]string)
			}
			for method := range strings.FieldsSeq(strings.ToLower(row.first)) {
				if _, exists := want[route][method]; exists {
					t.Fatalf("duplicate operation in api.md: %s %s", method, route)
				}
				want[route][method] = match[1]
			}
		}
	}
	// The B5 movement and token-scoped photo operations have separate
	// paths in OpenAPI while the Markdown inventory is being updated.
	for route, method := range map[string]string{
		"/api/v1/books/{book_id}/pages/{page_id}/move":   "post",
		"/api/v1/public/books/{token}/photos/{photo_id}": "get",
	} {
		if want[route] == nil {
			want[route] = map[string]string{method: "5"}
		} else if want[route][method] != "5" {
			t.Errorf("B5 method differs in api.md for %s", route)
		}
	}
	// B7 publishes the same report over MCP and REST. Keep both contracts
	// in the inventory until api.md also lists the route.
	const check = "/api/v1/books/{book_id}/completeness"
	if !strings.Contains(string(readDoc(t, "mcp-tools.md")), "`GET "+check+"`") {
		t.Error("missing REST counterpart of check_book in mcp-tools.md")
	}
	if want[check] == nil {
		want[check] = map[string]string{"get": "7"}
	} else if want[check]["get"] != "7" {
		t.Error("B7 completeness method differs in api.md")
	}
	// The candidate list uses the parent version for all six mutations.
	const item = "/api/v1/books/{book_id}/items/{item_id}"
	for suffix, methods := range map[string]string{
		"/candidates": "post", "/candidates/{candidate_id}": "patch delete",
		"/candidates/order": "put", "/choice": "put delete",
	} {
		route := item + suffix
		declared := want[route] != nil
		if !declared {
			want[route] = make(map[string]string)
		}
		for method := range strings.FieldsSeq(methods) {
			if declared && want[route][method] != "7" {
				t.Errorf("B7 method differs in api.md for %s %s", method, route)
			}
			want[route][method] = "7"
		}
	}
	return want
}

type row struct{ heading, first, second, third string }

func tableRows(t *testing.T, file, section string) []row {
	t.Helper()
	_, body, ok := strings.Cut(string(readDoc(t, file)), "## "+section)
	if !ok {
		t.Fatalf("missing %s section in %s", section, file)
	}
	body, _, _ = strings.Cut(body, "\n## ")
	var rows []row
	var heading string
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "### ") {
			heading = line
		}
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.SplitN(strings.TrimSuffix(line[1:], "|"), "|", 3)
		if len(cells) != 3 {
			t.Fatalf("invalid %s row: %s", file, line)
		}
		first := strings.TrimSpace(cells[0])
		if first == "方法" || first == "结构" || strings.HasPrefix(strings.TrimPrefix(first, ":"), "---") {
			continue
		}
		rows = append(rows, row{heading, first, strings.TrimSpace(cells[1]), cells[2]})
	}
	if len(rows) == 0 {
		t.Fatalf("empty %s table in %s", section, file)
	}
	return rows
}

func readDoc(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS(contractDir), name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
