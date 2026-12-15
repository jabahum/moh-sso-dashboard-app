package rbac

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The manifests in infra/applications are imported by hand into a running
// portal. Each must be accepted for the environment it names, so an
// administrator never finds a mistake only at import time.
func TestApplicationManifestsInInfraApplicationsParse(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "infra", "applications", "*", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no manifests found under infra/applications")
	}
	environment := regexp.MustCompile(`(?m)^  environment: ([a-z]+)$`)
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		match := environment.FindSubmatch(raw)
		if match == nil {
			t.Errorf("%s: no spec.environment", path)
			continue
		}
		if _, _, err := parseApplicationManifest(string(raw), string(match[1]), nil); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}
