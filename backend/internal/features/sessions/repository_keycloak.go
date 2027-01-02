package sessions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/keycloak"
	logger "github.com/moh-sso-dashboard/internal/log"
)

// endUserSessionsTimeout keeps ending a user's sessions inside the backend's
// 15-second write timeout.
const endUserSessionsTimeout = 10 * time.Second

type sessionRepository struct {
	keycloakClient *keycloak.KeyAdminClient
}

func NewSessionRepository(
	keycloakClient *keycloak.KeyAdminClient,
	config *config.Config,
	log logger.Logger,
) SessionRepository {

	return &sessionRepository{
		keycloakClient: keycloakClient,
	}
}

func (r *sessionRepository) GetUserSessions(userId string) ([]keycloak.Session, error) {
	if userId == "" {
		return nil, errors.New("userId not provided")
	}
	sessions, err := r.keycloakClient.GetUserSessions(userId)
	if err != nil {
		return nil, fmt.Errorf("keycloak exchange failed: %w", err)
	}
	return sessions, nil
}

func (r *sessionRepository) LogoutUser(userID string) error {
	if userID == "" {
		return errors.New("userId not provided")
	}
	// Offline sessions (a phone app's refresh token) outlive a plain logout, so
	// they are revoked too. One user holds few, well inside the write timeout.
	ctx, cancel := context.WithTimeout(context.Background(), endUserSessionsTimeout)
	defer cancel()
	return r.keycloakClient.EndUserSessions(ctx, userID)
}

func (r *sessionRepository) LogoutSession(sessionId string) error {
	if sessionId == "" {
		return errors.New("userId not provided")
	}

	err := r.keycloakClient.LogoutSession(sessionId)
	if err != nil {
		return err
	}
	return nil
}
