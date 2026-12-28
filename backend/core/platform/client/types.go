package client

import (
	"encoding/json"
	"net"
	"net/mail"
	"net/url"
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
	// HealthContexts are the user's work areas, for scoping their data.
	HealthContexts []HealthContext `json:"healthContexts"`
	// ActiveContextID is the work area the user chose to work in now.
	ActiveContextID string `json:"activeContextId,omitempty"`
}

// Health context scope modes.
const (
	// ContextNodeOnly covers the area itself only.
	ContextNodeOnly = "NODE_ONLY"
	// ContextNodeAndDescendants covers the area and everything within it.
	ContextNodeAndDescendants = "NODE_AND_DESCENDANTS"
)

// HealthContext is one of a user's work areas: a place (a district, a
// facility) or a unit (a programme, a team).
type HealthContext struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	// Type is NATIONAL, REGION, DISTRICT, …, FACILITY, PROGRAM, DEPARTMENT,
	// TEAM or CUSTOM.
	Type string `json:"type"`
	// ScopeMode is ContextNodeOnly or ContextNodeAndDescendants.
	ScopeMode string `json:"scopeMode"`
	IsDefault bool   `json:"isDefault"`
	IsActive  bool   `json:"isActive"`
	// Aliases are the area's IDs in other systems, such as DHIS2 org units.
	Aliases []ContextAlias `json:"aliases"`
}

// ContextAlias is a health context's ID in another system.
type ContextAlias struct {
	Namespace  string `json:"namespace"`
	ExternalID string `json:"externalId"`
}

// Alias returns the context's ID in namespace, if it has one.
func (c HealthContext) Alias(namespace string) (string, bool) {
	for _, alias := range c.Aliases {
		if strings.EqualFold(alias.Namespace, namespace) {
			return alias.ExternalID, true
		}
	}
	return "", false
}

// ActiveContext returns the work area the user chose to work in, if any.
func (a UserAccess) ActiveContext() (HealthContext, bool) {
	for _, c := range a.HealthContexts {
		if c.ID == a.ActiveContextID {
			return c, true
		}
	}
	return HealthContext{}, false
}

// ContextQuery names the health context to check: by ID, or by Namespace and
// ExternalID (for example "dhis2" and an org unit ID).
type ContextQuery struct {
	ID         string
	Namespace  string
	ExternalID string
}

// ContextRef names a health context.
type ContextRef struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// ContextCheck says whether a user may work with records of a health context.
type ContextCheck struct {
	Allowed bool       `json:"allowed"`
	Context ContextRef `json:"context"`
	// GrantedBy is the user's work area that covers it, when allowed.
	GrantedBy *ContextRef `json:"grantedBy,omitempty"`
	ScopeMode string      `json:"scopeMode,omitempty"`
	Reason    string      `json:"reason,omitempty"`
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

// Task statuses and priorities.
const (
	TaskOpen      = "open"
	TaskDone      = "done"
	TaskCancelled = "cancelled"

	TaskNormal = "normal"
	TaskHigh   = "high"
)

// Task is work waiting for one person, shown on their portal Home. Send it
// again with the same ID to update it, and with Status TaskDone or
// TaskCancelled to close it. Don't put patient-identifiable data in it.
type Task struct {
	// ID is the application's own task ID (1–128 characters: letters, digits,
	// '.', '_', ':' and '-', starting with a letter or digit).
	ID string `json:"-"`
	// AssigneeUserID is the person's Keycloak user ID (the sub claim).
	AssigneeUserID string `json:"-"`
	// Title says what is waiting, at most 200 characters.
	Title string `json:"title"`
	// Description adds detail, at most 1,000 characters.
	Description string `json:"description,omitempty"`
	// URL opens the task in the application: an HTTPS link on the
	// application's registered address.
	URL string `json:"url"`
	// Priority is TaskNormal (the default) or TaskHigh.
	Priority string `json:"priority,omitempty"`
	// Status is TaskOpen, TaskDone or TaskCancelled.
	Status string `json:"status"`
	// DueAt is the deadline, if there is one.
	DueAt *time.Time `json:"dueAt,omitempty"`
	// UpdatedAt is when the application last changed the task. The portal
	// ignores an update older than the one it has.
	UpdatedAt time.Time `json:"updatedAt"`
}

// TaskStatus is the task as the portal holds it after PutTask.
type TaskStatus struct {
	ID             string `json:"id"`
	ApplicationID  string `json:"applicationId"`
	AssigneeUserID string `json:"assigneeUserId"`
	Status         string `json:"status"`
	UpdatedAt      string `json:"updatedAt"`
	// Created is true when this call created the task.
	Created bool `json:"created"`
	// Stale is true when the portal already had a newer update, so this one
	// was ignored.
	Stale bool `json:"stale"`
}

func (t Task) validate() error {
	title := strings.TrimSpace(t.Title)
	switch {
	case !idempotencyKeyPattern.MatchString(t.ID):
		return invalid("the task ID must be 1-128 characters of letters, digits, '.', '_', ':' or '-', starting with a letter or digit")
	case strings.TrimSpace(t.AssigneeUserID) == "":
		return invalid("task " + t.ID + ": the assignee's Keycloak user ID is required")
	case title == "" || len(title) > 200 || strings.ContainsAny(t.Title, "\r\n\t"):
		return invalid("task " + t.ID + ": the title is required, at most 200 characters, without line breaks")
	case len(strings.TrimSpace(t.Description)) > 1000:
		return invalid("task " + t.ID + ": the description is at most 1,000 characters")
	case t.Priority != "" && t.Priority != TaskNormal && t.Priority != TaskHigh:
		return invalid("task " + t.ID + ": the priority must be normal or high")
	case t.Status != TaskOpen && t.Status != TaskDone && t.Status != TaskCancelled:
		return invalid("task " + t.ID + ": the status must be open, done or cancelled")
	case t.UpdatedAt.IsZero():
		return invalid("task " + t.ID + ": UpdatedAt is required")
	}
	if u, err := url.Parse(strings.TrimSpace(t.URL)); err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || len(t.URL) > 2000 {
		return invalid("task " + t.ID + ": the URL must be an absolute HTTPS link of at most 2,000 characters")
	}
	return nil
}

// Role request statuses.
const (
	RoleRequestPending   = "pending"
	RoleRequestApproved  = "approved"
	RoleRequestRejected  = "rejected"
	RoleRequestCancelled = "cancelled"
)

// RoleRequest asks for one of the application's own roles for a person, from
// inside the application. Portal reviewers decide it with the requests made in
// the portal; approving gives the person the role.
type RoleRequest struct {
	// ID is the application's own request ID (1–128 characters: letters,
	// digits, '.', '_', ':' and '-', starting with a letter or digit).
	ID string `json:"-"`
	// UserID is the person's Keycloak user ID (the sub claim).
	UserID string `json:"userId"`
	// Role is one of the application's roles.
	Role string `json:"role"`
	// Reason tells reviewers why, at most 500 characters.
	Reason string `json:"reason,omitempty"`
}

// RoleRequestStatus is a role request as the portal holds it.
type RoleRequestStatus struct {
	ID     string `json:"id"`
	UserID string `json:"userId"`
	Role   string `json:"role"`
	// Status is RoleRequestPending, RoleRequestApproved, RoleRequestRejected
	// or RoleRequestCancelled.
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
	DecidedAt string `json:"decidedAt,omitempty"`
	// PortalURL is where the person can follow their requests in the portal.
	PortalURL string `json:"portalUrl,omitempty"`
	// Created is true when this call filed the request.
	Created bool `json:"created"`
}

func (r RoleRequest) validate() error {
	switch {
	case !idempotencyKeyPattern.MatchString(r.ID):
		return invalid("the request ID must be 1-128 characters of letters, digits, '.', '_', ':' or '-', starting with a letter or digit")
	case strings.TrimSpace(r.UserID) == "":
		return invalid("request " + r.ID + ": the person's Keycloak user ID is required")
	case strings.TrimSpace(r.Role) == "":
		return invalid("request " + r.ID + ": the role is required")
	case len([]rune(strings.TrimSpace(r.Reason))) > 500:
		return invalid("request " + r.ID + ": the reason is at most 500 characters")
	}
	return nil
}
