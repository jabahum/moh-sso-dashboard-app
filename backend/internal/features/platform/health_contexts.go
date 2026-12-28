package platform

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
)

// ErrContextNotFound: no health context with the ID or outside ID asked about.
var ErrContextNotFound = errors.New("health context not found")

// HealthContext is one of a person's work areas: a place (a district, a
// facility) or a unit (a programme, a team) they work in.
type HealthContext struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	// Type is NATIONAL, REGION, DISTRICT, …, FACILITY, PROGRAM, DEPARTMENT,
	// TEAM or CUSTOM.
	Type string `json:"type"`
	// ScopeMode is NODE_ONLY (this area only) or NODE_AND_DESCENDANTS (this
	// area and everything within it).
	ScopeMode string `json:"scopeMode"`
	IsDefault bool   `json:"isDefault"`
	// IsActive marks the area the person chose to work in now.
	IsActive bool `json:"isActive"`
	// Aliases are the area's IDs in other systems, such as DHIS2 org units.
	Aliases []ContextAlias `json:"aliases"`
}

// ContextAlias is a health context's ID in another system.
type ContextAlias struct {
	Namespace  string `json:"namespace"`
	ExternalID string `json:"externalId"`
}

// ContextRef names a health context.
type ContextRef struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// ContextCheck answers whether a person may work with records of one health
// context.
type ContextCheck struct {
	Allowed bool       `json:"allowed"`
	Context ContextRef `json:"context"`
	// GrantedBy is the person's work area that covers it, when allowed.
	GrantedBy *ContextRef `json:"grantedBy,omitempty"`
	ScopeMode string      `json:"scopeMode,omitempty"`
	Reason    string      `json:"reason,omitempty"`
}

// HealthContextResolver reads people's health contexts.
type HealthContextResolver interface {
	// UserContexts returns the person's work areas, direct and through groups.
	UserContexts(ctx context.Context, userID string) ([]HealthContext, error)
	// CheckContext answers for a context named by its ID, or by namespace and
	// external ID. ErrContextNotFound when there is no such context.
	CheckContext(ctx context.Context, userID string, contextID string, namespace string, externalID string) (ContextCheck, error)
}

// withHealthContexts adds the person's work areas to an access decision.
func (h *Handler) withHealthContexts(ctx context.Context, access *UserAccess) error {
	access.HealthContexts = []HealthContext{}
	if h.HealthContexts == nil {
		return nil
	}
	contexts, err := h.HealthContexts.UserContexts(ctx, access.Subject)
	if err != nil {
		return ErrUnavailable
	}
	for _, item := range contexts {
		if item.Aliases == nil {
			item.Aliases = []ContextAlias{}
		}
		access.HealthContexts = append(access.HealthContexts, item)
		if item.IsActive {
			access.ActiveContextID = item.ID
		}
	}
	return nil
}

// CheckUserContext answers whether the signed-in person, who must have access
// to the application, may work with records of one health context: named by
// contextId, or by namespace and externalId (for example a DHIS2 org unit).
func (h *Handler) CheckUserContext(c *gin.Context) {
	token := c.MustGet("platform_token").(Token)
	if strings.HasPrefix(token.Username, "service-account-") || !contains(strings.Fields(token.Scope), IdentityRead) {
		fail(c, ErrForbidden)
		return
	}
	contextID := strings.TrimSpace(c.Query("contextId"))
	namespace, externalID := strings.TrimSpace(c.Query("namespace")), strings.TrimSpace(c.Query("externalId"))
	byID, byAlias := contextID != "", namespace != "" || externalID != ""
	if byID == byAlias || (byAlias && (namespace == "" || externalID == "" || len(namespace) > 64 || len(externalID) > 255)) {
		fail(c, ErrInvalid)
		return
	}
	if byID {
		if id, err := uuid.Parse(contextID); err != nil || id == uuid.Nil {
			fail(c, ErrInvalid)
			return
		}
	}
	if h.HealthContexts == nil {
		fail(c, ErrUnavailable)
		return
	}
	access, err := h.Repository.UserAccess(c.Request.Context(), c.Param("clientId"), token)
	if err != nil {
		fail(c, err)
		return
	}
	c.Set("application_id", access.ApplicationID)
	c.Set("user_id", access.Subject)
	result, err := h.HealthContexts.CheckContext(c.Request.Context(), access.Subject, contextID, namespace, externalID)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, http.StatusOK, result)
}
