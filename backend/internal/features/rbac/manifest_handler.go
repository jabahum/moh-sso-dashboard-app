package rbac

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/module"
)

// skipManifestManaged reports whether a system was imported from an
// application manifest. The manifest owns it, its roles and access, so no
// sync (at startup, from Keycloak or from an uploaded export) changes it:
// overwriting its stored settings would also take a live one offline.
func (s *Service) skipManifestManaged(ctx context.Context, clientID string) (bool, error) {
	repository, ok := s.repository.(manifestRepository)
	if !ok {
		return false, nil
	}
	return repository.HasApplicationManifest(ctx, clientID)
}

func (s *Service) ConfigureManifests(environment string, modules []module.Info) {
	s.manifestEnvironment = environment
	s.manifestModules = append([]module.Info(nil), modules...)
}

func bindManifestRequest(c *gin.Context) (ManifestRequest, bool) {
	var input ManifestRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8*maxManifestBytes)
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_MANIFEST", "Provide a manifest document of at most 128 KiB")
		return input, false
	}
	return input, true
}

func (h *Handler) ValidateApplicationManifest(c *gin.Context) {
	input, ok := bindManifestRequest(c)
	if !ok {
		return
	}
	manifest, _, err := parseApplicationManifest(input.Document, h.service.manifestEnvironment, h.service.manifestModules)
	if err != nil {
		writeError(c, err, "MANIFEST_VALIDATION_FAILED")
		return
	}
	response.OK(c, http.StatusOK, manifest)
}

func (h *Handler) PreviewApplicationManifest(c *gin.Context) { h.reviewApplicationManifest(c, false) }
func (h *Handler) ImportApplicationManifest(c *gin.Context)  { h.reviewApplicationManifest(c, true) }

func (h *Handler) reviewApplicationManifest(c *gin.Context, apply bool) {
	input, ok := bindManifestRequest(c)
	if !ok {
		return
	}
	manifest, configuration, err := parseApplicationManifest(input.Document, h.service.manifestEnvironment, h.service.manifestModules)
	if err != nil {
		writeError(c, err, "MANIFEST_VALIDATION_FAILED")
		return
	}
	repository, ok := h.service.repository.(manifestRepository)
	if !ok {
		response.Fail(c, http.StatusServiceUnavailable, "MANIFESTS_UNAVAILABLE", "Application manifest storage is unavailable")
		return
	}
	preview, err := repository.ReviewManifest(c.Request.Context(), manifest, configuration, input.ReviewToken, apply, c.GetString("user_id"))
	if errors.Is(err, ErrManifestReview) {
		response.Fail(c, http.StatusConflict, "MANIFEST_REVIEW_REQUIRED", "Registry configuration changed. Preview and review the manifest again.")
		return
	}
	if err != nil {
		writeError(c, err, "MANIFEST_IMPORT_FAILED")
		return
	}
	h.reviewManifestKeycloakRoles(c, &preview, apply)
	response.OK(c, http.StatusOK, preview)
}

// reviewManifestKeycloakRoles reports, on preview, which access roles the
// Keycloak client lacks, and on import creates them when the client exists.
// The registry import has already committed, so a Keycloak failure here is a
// warning: Create in Keycloak on the application, or importing again, retries.
func (h *Handler) reviewManifestKeycloakRoles(c *gin.Context, preview *ManifestPreview, apply bool) {
	if h.service.keycloakRoles == nil {
		return
	}
	ctx := c.Request.Context()
	clientID, roles := preview.Manifest.Metadata.ID, preview.Manifest.Spec.Access.Roles
	status := h.service.keycloakRoleStatus(ctx, clientID, roles)
	actor, _ := authz.FromGin(c)
	canCreate := actor.HasPermission(authz.PermissionClientsWrite)
	if apply && status.ClientExists && len(status.MissingRoles) > 0 && canCreate {
		created, err := h.service.createMissingKeycloakRoles(ctx, clientID, roles, c.GetString("user_id"))
		status = created
		if err != nil {
			status = h.service.keycloakRoleStatus(ctx, clientID, roles)
			status.CreatedRoles = created.CreatedRoles
			preview.Warnings = append(preview.Warnings, "The application was imported, but Keycloak client roles could not all be created. Use Create in Keycloak on the application, or import again.")
		}
	}
	preview.Keycloak = &status
	switch {
	case !status.Checked:
		preview.Warnings = append(preview.Warnings, "Keycloak could not be reached to check the client roles. Validation will check them again.")
	case !status.ClientExists:
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("Keycloak has no client %q yet. Onboard it on Admin → Clients; the application cannot be validated until the client and its access roles exist.", clientID))
	case len(status.MissingRoles) > 0 && !apply && canCreate:
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("Importing creates the missing Keycloak client roles: %s.", strings.Join(status.MissingRoles, ", ")))
	case len(status.MissingRoles) > 0:
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("Keycloak client %q lacks the access roles %s. Create them before validating the application.", clientID, strings.Join(status.MissingRoles, ", ")))
	}
}

type ManifestRuntime struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Version string         `json:"version"`
	Launch  ManifestLaunch `json:"launch"`
}

func (h *Handler) GetApplicationManifestRuntime(c *gin.Context) {
	actor, ok := authz.FromGin(c)
	clientID := c.Param("clientId")
	allowed := false
	if ok {
		for _, system := range actor.AccessibleSystems {
			if system == clientID {
				allowed = true
			}
		}
		allowed = actor.HasPermission(authz.PermissionSystemsLaunch) && (allowed || actor.IsAdmin)
	}
	if !allowed {
		response.Fail(c, http.StatusForbidden, "FORBIDDEN", "Application access is required")
		return
	}
	repository, ok := h.service.repository.(manifestRepository)
	if !ok {
		response.Fail(c, http.StatusServiceUnavailable, "MANIFESTS_UNAVAILABLE", "Application manifest storage is unavailable")
		return
	}
	manifest, err := repository.LoadApplicationManifest(c.Request.Context(), clientID)
	if err != nil {
		writeError(c, err, "APPLICATION_UNAVAILABLE")
		return
	}
	response.OK(c, http.StatusOK, ManifestRuntime{ID: manifest.Metadata.ID, Name: manifest.Metadata.Name, Version: manifest.Metadata.Version, Launch: manifest.Spec.Launch})
}
