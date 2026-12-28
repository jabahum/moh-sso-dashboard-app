package client

import (
	"encoding/json"
	"net"
	"net/mail"
	"regexp"
	"strings"
	"time"
)

// Identity is the calling machine client as the portal sees it.
type Identity struct {
	ApplicationID string `json:"applicationId"`
	ClientID      string `json:"clientId"`
	Subject       string `json:"subject"`
	// Scopes are the effective scopes: in the token and granted by the binding.
	Scopes []string `json:"scopes"`
}

// HasScope reports whether scope is effective.
func (i Identity) HasScope(scope string) bool {
	for _, s := range i.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// Readiness is the portal's readiness report.
type Readiness struct {
	Ready   bool           `json:"ready"`
	Workers []WorkerHealth `json:"workers"`
}

// WorkerHealth is one background worker's health.
type WorkerHealth struct {
	Name     string `json:"name"`
	Healthy  bool   `json:"healthy"`
	LastSeen string `json:"lastSeen,omitempty"`
}

// Recipient is a notification's single recipient.
type Recipient struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

// Notification is an email notification to queue. Don't put
// patient-identifiable or other sensitive content in it.
type Notification struct {
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	Recipient Recipient `json:"recipient"`
}

func (n Notification) validate() error {
	title, message := strings.TrimSpace(n.Title), strings.TrimSpace(n.Message)
	switch {
	case title == "" || len(title) > 200 || strings.ContainsAny(n.Title, "\r\n"):
		return invalid("the title is required, at most 200 characters, without line breaks")
	case message == "" || len(message) > 10000:
		return invalid("the message is required, at most 10,000 characters")
	case len(n.Recipient.Name) > 200 || strings.ContainsAny(n.Recipient.Name, "\r\n"):
		return invalid("the recipient name is at most 200 characters, without line breaks")
	}
	email := strings.TrimSpace(n.Recipient.Email)
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 || strings.ContainsAny(n.Recipient.Email, "\r\n") {
		return invalid("the recipient email must be one plain address")
	}
	return nil
}

// NotificationStatus is a notification's delivery status.
type NotificationStatus struct {
	ID            string `json:"id"`
	ApplicationID string `json:"applicationId"`
	Channel       string `json:"channel"`
	// Status is the overall status: DispatchStatus until it is SENT, then the
	// email outbox's status. EXPIRED when the delivery record no longer exists.
	Status string `json:"status"`
	// DispatchStatus is the portal's delivery queue status: PENDING,
	// PROCESSING, RETRY, SENT, FAILED or CANCELLED.
	DispatchStatus   string `json:"dispatchStatus"`
	DispatchAttempts int    `json:"dispatchAttempts"`
	DeliveryAttempts int    `json:"deliveryAttempts"`
	CreatedAt        string `json:"createdAt"`
	// Replayed is true when an earlier request with the same idempotency key
	// already created this notification.
	Replayed bool `json:"replayed"`
}

// UserAccess is a user's current access to one application.
type UserAccess struct {
	ApplicationID string   `json:"applicationId"`
	Subject       string   `json:"subject"`
	Roles         []string `json:"roles"`
	Permissions   []string `json:"permissions"`
}

// HasPermission reports whether the user holds permission in the application.
func (a UserAccess) HasPermission(permission string) bool {
	for _, p := range a.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}

// Audit event outcomes.
const (
	AuditSuccess = "success"
	AuditFailure = "failure"
)

// MaxAuditEvents is the most events one RecordAudit call sends.
const MaxAuditEvents = 100

var auditActionPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){1,5}$`)
var auditResourceTypePattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)

// AuditEvent is something that happened in the application, for the portal's
// audit log. The portal records it under the calling application. Don't put
// passwords, tokens or patient-identifiable data in it.
type AuditEvent struct {
	// ID is the application's own unique ID for the event (1–128 characters:
	// letters, digits, '.', '_', ':' and '-', starting with a letter or
	// digit). Sending the same event again is safe.
	ID string `json:"id"`
	// Action names what happened as dot-separated lowercase words, for example
	// requisition.approved. The portal stores it as <application>.<action>.
	Action string `json:"action"`
	// OccurredAt is when it happened: at most 7 days ago.
	OccurredAt time.Time `json:"occurredAt"`
	// Outcome is AuditSuccess or AuditFailure.
	Outcome string `json:"outcome"`
	// Actor is the person who acted; nil for actions the application took by itself.
	Actor *AuditActor `json:"actor,omitempty"`
	// Resource is what the action was done to, if anything.
	Resource *AuditResource `json:"resource,omitempty"`
	// Metadata holds details; it must encode to at most 4 KB of JSON.
	Metadata map[string]any `json:"metadata,omitempty"`
}

// AuditActor is the person behind an audit event.
type AuditActor struct {
	// UserID is the person's Keycloak user ID (the sub claim).
	UserID   string `json:"userId,omitempty"`
	Username string `json:"username,omitempty"`
	// IP is the address the person used, when known.
	IP string `json:"ip,omitempty"`
}

// AuditResource is what an audit event's action was done to.
type AuditResource struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
}

// AuditResult reports what happened to each event in a RecordAudit call.
type AuditResult struct {
	Recorded int                `json:"recorded"`
	Replayed int                `json:"replayed"`
	Events   []AuditEventStatus `json:"events"`
}

// AuditEventStatus is "recorded" for a new event and "replayed" for one the
// portal already had.
type AuditEventStatus struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (e AuditEvent) validate() error {
	switch {
	case !idempotencyKeyPattern.MatchString(e.ID):
		return invalid("each audit event needs an ID of 1-128 characters of letters, digits, '.', '_', ':' or '-', starting with a letter or digit")
	case len(e.Action) > 120 || !auditActionPattern.MatchString(e.Action):
		return invalid("audit event " + e.ID + ": the action must be dot-separated lowercase words, such as requisition.approved")
	case e.Outcome != AuditSuccess && e.Outcome != AuditFailure:
		return invalid("audit event " + e.ID + ": the outcome must be success or failure")
	case e.OccurredAt.IsZero():
		return invalid("audit event " + e.ID + ": OccurredAt is required")
	}
	if a := e.Actor; a != nil {
		if strings.TrimSpace(a.UserID) == "" && strings.TrimSpace(a.Username) == "" {
			return invalid("audit event " + e.ID + ": an actor needs a user ID or username")
		}
		if len(a.Username) > 100 || strings.ContainsAny(a.Username, "\r\n\t") {
			return invalid("audit event " + e.ID + ": the username is at most 100 characters, without line breaks")
		}
		if a.IP != "" && net.ParseIP(strings.TrimSpace(a.IP)) == nil {
			return invalid("audit event " + e.ID + ": the actor IP is not an IP address")
		}
	}
	if r := e.Resource; r != nil {
		if !auditResourceTypePattern.MatchString(r.Type) || len(r.ID) > 200 || strings.ContainsAny(r.ID, "\r\n\t") {
			return invalid("audit event " + e.ID + ": the resource needs a lowercase type and an ID of at most 200 characters")
		}
	}
	if len(e.Metadata) > 0 {
		data, err := json.Marshal(e.Metadata)
		if err != nil || len(data) > 4096 {
			return invalid("audit event " + e.ID + ": the metadata must encode to at most 4 KB of JSON")
		}
	}
	return nil
}
