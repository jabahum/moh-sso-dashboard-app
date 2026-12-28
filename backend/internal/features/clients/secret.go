package clients

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
)

// ErrClientHasNoSecret: public and bearer-only clients have no secret to rotate.
var ErrClientHasNoSecret = errors.New("only confidential clients have a secret")

// RotatedSecret is shown to the administrator once; the portal keeps no copy.
type RotatedSecret struct {
	ClientID string `json:"clientId"`
	Secret   string `json:"secret"`
}

// RotateClientSecret replaces a confidential client's secret.
func (s *Service) RotateClientSecret(ctx context.Context, id uuid.UUID) (RotatedSecret, error) {
	client, err := s.writableClient(id)
	if err != nil {
		return RotatedSecret{}, err
	}
	if client.PublicClient || client.BearerOnly {
		return RotatedSecret{}, ErrClientHasNoSecret
	}
	secret, err := s.repo.RegenerateClientSecret(ctx, id)
	if err != nil {
		return RotatedSecret{}, err
	}
	return RotatedSecret{ClientID: client.ClientID, Secret: secret}, nil
}

func (h *Handler) RotateClientSecret(c *gin.Context) {
	id, err := parseClientUUIDParam(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}
	result, err := h.service.RotateClientSecret(c.Request.Context(), id)
	if err != nil {
		h.audit(c, "client.secret_rotation_failed", map[string]any{"client_id": id.String()})
		if failProtected(c, err) {
			return
		}
		if errors.Is(err, ErrClientHasNoSecret) {
			response.Fail(c, http.StatusConflict, "CLIENT_HAS_NO_SECRET", "Only confidential clients have a secret to rotate.")
			return
		}
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to rotate the client secret")
		return
	}
	// The secret itself is never audited or logged.
	h.audit(c, "client.secret_rotated", map[string]any{"client_id": id.String(), "client": result.ClientID})
	c.Header("Cache-Control", "no-store")
	response.OK(c, http.StatusOK, result)
}
