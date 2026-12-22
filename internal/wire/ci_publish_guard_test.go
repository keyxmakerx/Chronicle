package wire

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// The published image is what production pulls, so every CI job gates it. A
// gating job with its own `if:` could be skipped, which would silently skip the
// publish too.
func TestEveryCIJobGatesTheImage(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var ci struct {
		Jobs map[string]struct {
			Needs any    `yaml:"needs"`
			If    string `yaml:"if"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(raw, &ci); err != nil {
		t.Fatal(err)
	}
	docker, ok := ci.Jobs["docker"]
	if !ok {
		t.Fatal("ci.yml has no docker job")
	}
	needs, _ := docker.Needs.([]any)
	for name, job := range ci.Jobs {
		if name == "docker" {
			continue
		}
		if !slices.Contains(needs, any(name)) {
			t.Errorf("job %q does not gate the image publish", name)
		}
		if job.If != "" {
			t.Errorf("job %q has if: %q; a skipped need skips the publish", name, job.If)
		}
	}
}
