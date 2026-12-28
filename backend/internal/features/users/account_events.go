package users

import (
	"context"
	"time"
)

// Account events connected applications can subscribe to (the platform API's
// portal events). The names are part of the platform contract.
const (
	AccountEventDisabled      = "user.disabled"
	AccountEventEnabled       = "user.enabled"
	AccountEventDeleted       = "user.deleted"
	AccountEventAccessChanged = "user.access_changed"
)

// AccountEventHook is told, after the fact, about account changes the
// applications a person uses may act on. It never undoes or fails the change;
// it records its own failures.
type AccountEventHook interface {
	// ApplicationsForUser lists the applications the person can open now.
	ApplicationsForUser(ctx context.Context, userID string) []string
	// AccountChanged tells those applications the account was disabled,
	// enabled or deleted.
	AccountChanged(ctx context.Context, event, userID string, applications []string)
	// ClientAccessChanged tells one application the person's roles in it
	// changed.
	ClientAccessChanged(ctx context.Context, userID, clientID string, added, removed []string)
}

// SetAccountEventHook enables portal events on account changes; nil disables
// them.
func (s *Service) SetAccountEventHook(hook AccountEventHook) {
	s.accountEvents = hook
}

// accountEventTimeout bounds the extra work an admin action waits for.
const accountEventTimeout = 5 * time.Second

func (s *Service) eventApplications(ctx context.Context, userID string) []string {
	if s == nil || s.accountEvents == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), accountEventTimeout)
	defer cancel()
	return s.accountEvents.ApplicationsForUser(ctx, userID)
}

func (s *Service) accountChanged(ctx context.Context, event, userID string, applications []string) {
	if s == nil || s.accountEvents == nil || len(applications) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), accountEventTimeout)
	defer cancel()
	s.accountEvents.AccountChanged(ctx, event, userID, applications)
}

func (s *Service) clientAccessChanged(ctx context.Context, userID, clientID string, added, removed []string) {
	if s == nil || s.accountEvents == nil || (len(added) == 0 && len(removed) == 0) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), accountEventTimeout)
	defer cancel()
	s.accountEvents.ClientAccessChanged(ctx, userID, clientID, added, removed)
}
