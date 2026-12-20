package inventory_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// Check both events against the repository inputs to the image. A PR can
// change only the SPA, without touching a single file under backend/.
func TestImageWorkflowWatchesBuildInputs(t *testing.T) {
	dockerfile, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../.github/workflows/backend.yml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		On map[string]struct{ Paths []string } `yaml:"on"`
	}
	if err = yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	inputs := []string{"backend/Dockerfile", "backend/Dockerfile.dockerignore", "docker-compose.coolify.yml"}
	for line := range strings.SplitSeq(string(dockerfile), "\n") {
		args := strings.Fields(line)
		if len(args) < 3 || args[0] != "COPY" || strings.HasPrefix(args[1], "--from=") {
			continue
		}
		inputs = append(inputs, args[1:len(args)-1]...)
	}
	for _, event := range []string{"pull_request", "push"} {
		t.Run(event, func(t *testing.T) {
			paths := workflow.On[event].Paths
			for _, src := range inputs {
				if !slices.ContainsFunc(paths, func(pattern string) bool {
					dir, all := strings.CutSuffix(pattern, "/**")
					return pattern == src || all && strings.HasPrefix(src, dir+"/")
				}) {
					t.Errorf("image input %s absent from %s paths", src, event)
				}
			}
		})
	}
}
func TestCoolifyForwardsTrustedProxiesToApp(t *testing.T) {
	data, err := os.ReadFile("../../../docker-compose.coolify.yml")
	if err != nil {
		t.Fatal(err)
	}
	var compose struct {
		Services map[string]struct {
			Environment map[string]string
			Ports       []any
		}
	}
	if err = yaml.Unmarshal(data, &compose); err != nil {
		t.Fatal(err)
	}
	for name, service := range compose.Services {
		if len(service.Ports) > 0 {
			t.Errorf("%s exposes a direct host port", name)
		}
		if _, ok := service.Environment["TRUSTED_PROXIES"]; ok && name != "app" {
			t.Errorf("unexpected proxy setting on %s", name)
		}
	}
	if compose.Services["app"].Environment["TRUSTED_PROXIES"] != "${TRUSTED_PROXIES:-}" {
		t.Fatal("app must receive the runtime proxy list with an empty default")
	}
}
