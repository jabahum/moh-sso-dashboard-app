package keycloak

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The onboarding drafts in infra/applications are imported by hand through
// Admin → Clients → Onboard application. Each must build a client for the
// environment it names.
func TestOnboardingDraftsInInfraApplicationsBuild(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "infra", "applications", "*", "onboarding-draft*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no onboarding drafts found under infra/applications")
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var spec OnboardingSpec
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&spec); err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if _, err := BuildOnboardingClient(spec, spec.Environment); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}
