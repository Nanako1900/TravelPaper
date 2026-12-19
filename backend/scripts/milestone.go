// Command milestone emits the B0 and B1 operations for Spectral. The whole
// source, including later milestones, is validated separately.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"go.yaml.in/yaml/v4"
)

type object = map[string]any

func main() {
	raw, err := os.ReadFile("../docs/contract/openapi.yaml")
	check(err)
	var spec object
	check(yaml.Load(raw, &spec))
	paths := asObject(spec["paths"])
	for path, item := range paths {
		if removeLater(asObject(item)) == 0 {
			delete(paths, path)
		}
	}
	removeLater(asObject(asObject(spec["components"])["schemas"]))
	check(json.NewEncoder(os.Stdout).Encode(spec))
}

func removeLater(items object) int {
	kept := 0
	for key, value := range items {
		v, ok := value.(object)
		if !ok {
			continue // Path-level parameters are arrays.
		}
		if _, later := v["x-milestone"]; later {
			delete(items, key)
		} else {
			kept++
		}
	}
	return kept
}

func asObject(v any) object {
	m, ok := v.(object)
	if !ok {
		check(fmt.Errorf("expected OpenAPI object, got %T", v))
	}
	return m
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
