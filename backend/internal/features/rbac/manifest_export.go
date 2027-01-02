package rbac

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/module"
	"go.yaml.in/yaml/v3"
)

// ExportedManifest is an application written out as a manifest, with what an
// administrator must still fill in or check before it imports.
type ExportedManifest struct {
	FileName string              `json:"fileName"`
	Document string              `json:"document"`
	Manifest ApplicationManifest `json:"manifest"`
	// FromImport is true when the application was imported from a manifest,
	// whose version and launch details are then reused.
	FromImport bool     `json:"fromImport"`
	Warnings   []string `json:"warnings"`
	// Valid reports whether the document imports as it is on this deployment.
	Valid bool `json:"valid"`
}

type storedManifestReader interface {
	StoredApplicationManifest(ctx context.Context, clientID string) (*ApplicationManifest, error)
}

func (r *postgresRepository) StoredApplicationManifest(ctx context.Context, clientID string) (*ApplicationManifest, error) {
	var raw []byte
	err := r.db.QueryRowContext(ctx, `SELECT metadata->'applicationManifest' FROM ihp_systems WHERE client_id = $1`, clientID).Scan(&raw)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var stored ApplicationManifest
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, nil // An unreadable copy is ignored; the registry is the source.
	}
	return &stored, nil
}

// ExportApplicationManifest writes an application's current registration as a
// manifest. Values come from the registry; the version and launch details of a
// manifest it was imported from are kept, since the registry does not hold them.
func (s *Service) ExportApplicationManifest(ctx context.Context, clientID string) (ExportedManifest, error) {
	detail, err := s.repository.GetSystem(ctx, clientID)
	if err != nil {
		return ExportedManifest{}, err
	}
	var stored *ApplicationManifest
	if reader, ok := s.repository.(storedManifestReader); ok {
		if stored, err = reader.StoredApplicationManifest(ctx, clientID); err != nil {
			return ExportedManifest{}, err
		}
	}
	return buildManifestExport(detail, stored, s.manifestEnvironment, s.manifestModules), nil
}

func buildManifestExport(detail SystemDetail, stored *ApplicationManifest, environment string, modules []module.Info) ExportedManifest {
	var warnings []string
	warn := func(message string) { warnings = append(warnings, message) }
	system := detail.System
	manifest := ApplicationManifest{
		APIVersion: ManifestAPIVersion,
		Kind:       "Application",
		Metadata: ManifestMetadata{
			ID:          system.ClientID,
			Name:        system.DisplayName,
			Version:     "1.0.0",
			Description: system.Description,
		},
		Spec: ManifestSpec{
			Environment: environment,
			Owner:       ManifestOwner{Team: system.OwnerTeam, Name: system.OwnerName, Email: system.OwnerEmail},
			SupportURL:  system.SupportURL,
			Icon:        system.Icon,
			Category:    system.Category,
			Access:      ManifestAccess{Roles: append([]string{}, detail.AccessRoles...)},
		},
	}
	sort.Strings(manifest.Spec.Access.Roles)
	if stored != nil {
		manifest.Metadata.Version = stored.Metadata.Version
	} else {
		warn("metadata.version is set to 1.0.0; use the application's real version.")
	}

	switch {
	case system.SystemType == "external" || system.LaunchMode == "new_tab" || system.LaunchMode == "same_tab":
		manifest.Spec.Launch = ManifestLaunch{Mode: "external", URL: system.LaunchURL}
	case stored != nil && stored.Spec.Launch.Mode != "external":
		manifest.Spec.Launch = stored.Spec.Launch
		manifest.Spec.Launch.Route = system.LaunchURL
	default:
		manifest.Spec.Launch = ManifestLaunch{Mode: "internal", Route: system.LaunchURL}
		warn("launch.module is empty: name the compiled backend module that serves this application, or change launch.mode.")
	}
	if manifest.Spec.Launch.Mode != "external" && strings.TrimSpace(system.Navigation) != "" {
		var navigation []ManifestNavigation
		if err := json.Unmarshal([]byte(system.Navigation), &navigation); err != nil {
			warn("The side panel pages could not be read and are left out.")
		} else {
			manifest.Spec.Navigation = navigation
		}
	}
	// Written when the imported manifest stated it, or when the panel is off.
	if manifest.Spec.Launch.Mode != "external" &&
		((stored != nil && stored.Spec.SideNavigation != nil) || (manifest.Spec.Launch.Mode == "microfrontend" && !system.DisplayInSideNav)) {
		shown := system.DisplayInSideNav
		manifest.Spec.SideNavigation = &shown
	}
	// The phone apps' clients exist only in the imported manifest.
	if stored != nil && stored.Spec.Mobile != nil {
		manifest.Spec.Mobile = stored.Spec.Mobile
	}
	if manifest.Spec.Launch.Mode == "external" && strings.TrimSpace(system.Navigation) != "" {
		warn("Side panel pages are left out: an external launch has no portal pages.")
	}

	for _, missing := range []struct{ value, field string }{
		{system.OwnerTeam, "spec.owner.team"}, {system.OwnerName, "spec.owner.name"},
		{system.OwnerEmail, "spec.owner.email"}, {system.SupportURL, "spec.supportUrl"},
	} {
		if strings.TrimSpace(missing.value) == "" {
			warn(missing.field + " is empty; fill it in.")
		}
	}
	if len(manifest.Spec.Access.Roles) == 0 {
		warn("spec.access.roles is empty: the application has no access roles. Add at least one.")
	}
	if environment == "" {
		warn("spec.environment is empty because this deployment does not name its environment.")
	}

	var buffer bytes.Buffer
	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(2)
	_ = encoder.Encode(manifest)
	_ = encoder.Close()
	document := buffer.String()
	valid := true
	if _, _, err := parseApplicationManifest(document, environment, modules); err != nil {
		valid = false
		warn("It does not import as it is: " + strings.TrimPrefix(err.Error(), ErrInvalidInput.Error()+": ") + ".")
	}
	if warnings == nil {
		warnings = []string{}
	}
	return ExportedManifest{
		FileName:   system.ClientID + ".application.yaml",
		Document:   document,
		Manifest:   manifest,
		FromImport: stored != nil,
		Warnings:   warnings,
		Valid:      valid,
	}
}

func (h *Handler) ExportApplicationManifest(c *gin.Context) {
	exported, err := h.service.ExportApplicationManifest(c.Request.Context(), c.Param("clientId"))
	if errors.Is(err, sql.ErrNoRows) {
		response.Fail(c, http.StatusNotFound, "SYSTEM_NOT_FOUND", "Application not found")
		return
	}
	if err != nil {
		writeError(c, err, "MANIFEST_EXPORT_FAILED")
		return
	}
	response.OK(c, http.StatusOK, exported)
}
