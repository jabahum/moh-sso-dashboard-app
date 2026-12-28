package client

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Broadcast channels.
const (
	ChannelInApp = "in_app"
	ChannelEmail = "email"
	ChannelSMS   = "sms"
)

// MaxBroadcastRecipients is the most people one broadcast reaches.
const MaxBroadcastRecipients = 500

// Broadcast notifies many people who use the application at once.
type Broadcast struct {
	Title   string `json:"title"`
	Message string `json:"message"`
	// Audience: holders of the application's own roles and/or listed
	// Keycloak user IDs. People without access to the application, or with a
	// disabled account, are skipped.
	Audience BroadcastAudience `json:"audience"`
	// Channels: ChannelInApp (the portal bell), ChannelEmail and ChannelSMS.
	// Email skips people who turned it off; SMS reaches only people who turned
	// it on and gave a phone number.
	Channels []string `json:"channels"`
}

// BroadcastAudience is who a broadcast is for.
type BroadcastAudience struct {
	Roles   []string `json:"roles,omitempty"`
	UserIDs []string `json:"userIds,omitempty"`
}

// BroadcastResult counts who a broadcast reached on each channel.
type BroadcastResult struct {
	ID         string `json:"id"`
	Recipients int    `json:"recipients"`
	InApp      int    `json:"inApp"`
	Email      int    `json:"email"`
	SMS        int    `json:"sms"`
	Skipped    int    `json:"skipped"`
	CreatedAt  string `json:"createdAt"`
	Replayed   bool   `json:"replayed"`
}

func (b Broadcast) validate() error {
	if strings.TrimSpace(b.Title) == "" || len(strings.TrimSpace(b.Title)) > 200 || strings.TrimSpace(b.Message) == "" || len(strings.TrimSpace(b.Message)) > 2000 {
		return invalid("a title (at most 200 characters) and a message (at most 2000) are required")
	}
	if len(b.Channels) == 0 {
		return invalid("at least one channel is required")
	}
	for _, channel := range b.Channels {
		if channel != ChannelInApp && channel != ChannelEmail && channel != ChannelSMS {
			return invalid("unknown channel " + channel)
		}
	}
	if len(b.Audience.Roles) == 0 && len(b.Audience.UserIDs) == 0 {
		return invalid("the audience needs roles or user IDs")
	}
	if len(b.Audience.Roles) > 20 || len(b.Audience.UserIDs) > MaxBroadcastRecipients {
		return invalid("at most 20 roles and 500 user IDs")
	}
	return nil
}

// Broadcast notifies holders of the application's roles and listed people.
// key makes it safe to retry: the same key and body return the first result
// (Replayed), a different body fails with ErrConflict. An unknown role fails
// with ErrInvalid (UNKNOWN_ROLE); more than 500 people with ErrInvalid
// (AUDIENCE_TOO_LARGE). Requires notifications:broadcast.
func (c *Client) Broadcast(ctx context.Context, key string, b Broadcast) (BroadcastResult, error) {
	var out BroadcastResult
	if !idempotencyKeyPattern.MatchString(key) {
		return out, invalid("the idempotency key must be 1-128 characters of letters, digits, '.', '_', ':' or '-', starting with a letter or digit")
	}
	if err := b.validate(); err != nil {
		return out, err
	}
	body, err := json.Marshal(b)
	if err != nil {
		return out, invalid(err.Error())
	}
	_, err = c.do(ctx, call{
		method: http.MethodPost, path: "/api/v1/platform/notifications/broadcast", body: body,
		headers: map[string]string{"Idempotency-Key": key}, retry: true,
	}, &out)
	return out, err
}

// Person is someone who has access to the application.
type Person struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	FirstName   string `json:"firstName,omitempty"`
	LastName    string `json:"lastName,omitempty"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// Person returns one person who has access to the application, by Keycloak
// user ID; anyone else fails with ErrNotFound. Requires users:read.
func (c *Client) Person(ctx context.Context, userID string) (Person, error) {
	var out Person
	if !validUUID(userID) {
		return out, invalid("a Keycloak user ID is required")
	}
	_, err := c.do(ctx, call{method: http.MethodGet, path: "/api/v1/platform/users/" + url.PathEscape(strings.TrimSpace(userID)), retry: true}, &out)
	return out, err
}

// SearchPeople finds people with access to the application by username,
// name or email (2-100 characters); limit 1-50, 0 for 20. Requires users:read.
func (c *Client) SearchPeople(ctx context.Context, search string, limit int) ([]Person, error) {
	var out struct {
		Items []Person `json:"items"`
	}
	search = strings.TrimSpace(search)
	if n := utf8.RuneCountInString(search); n < 2 || n > 100 {
		return nil, invalid("search for 2-100 characters")
	}
	if limit < 0 || limit > 50 {
		return nil, invalid("limit is 1-50")
	}
	query := url.Values{"search": {search}}
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	_, err := c.do(ctx, call{method: http.MethodGet, path: "/api/v1/platform/users?" + query.Encode(), retry: true}, &out)
	return out.Items, err
}

// Application statuses.
const (
	StatusOperational = "operational"
	StatusDegraded    = "degraded"
	StatusDown        = "down"
	StatusUnknown     = "unknown"
)

// ApplicationStatus is the status the portal shows on the application's tile.
type ApplicationStatus struct {
	ApplicationID string `json:"applicationId"`
	Status        string `json:"status"`
	Message       string `json:"message,omitempty"`
	ReportedAt    string `json:"reportedAt"`
}

// ReportStatus tells the portal how the application is: StatusOperational,
// StatusDegraded or StatusDown, with a message people see (at most 280
// characters). Report at least every five minutes; after 15 minutes without a
// report the portal shows the application as unknown. Requires status:write.
func (c *Client) ReportStatus(ctx context.Context, status, message string) (ApplicationStatus, error) {
	var out ApplicationStatus
	if status != StatusOperational && status != StatusDegraded && status != StatusDown {
		return out, invalid("status is operational, degraded or down")
	}
	if utf8.RuneCountInString(strings.TrimSpace(message)) > 280 {
		return out, invalid("the message is at most 280 characters")
	}
	body, _ := json.Marshal(map[string]string{"status": status, "message": message})
	_, err := c.do(ctx, call{method: http.MethodPut, path: "/api/v1/platform/status", body: body, retry: true}, &out)
	return out, err
}

// Portal events.
const (
	EventUserDisabled  = "user.disabled"
	EventUserEnabled   = "user.enabled"
	EventUserDeleted   = "user.deleted"
	EventAccessChanged = "user.access_changed"
	// EventAnnouncementPublished is sent for announcements to all users, and
	// to the named systems for announcements to specific systems.
	EventAnnouncementPublished = "announcement.published"
)

// Headers on each event delivery.
const (
	EventIDHeader        = "X-Portal-Event-Id"
	EventTypeHeader      = "X-Portal-Event-Type"
	EventSignatureHeader = "X-Portal-Signature"
)

// Subscription is where the application receives portal events.
type Subscription struct {
	URL    string   `json:"url"`
	Events []string `json:"events"`
	// Secret verifies deliveries (VerifyEvent). Only returned when the
	// subscription is created or the secret rotated: store it then.
	Secret    string `json:"secret,omitempty"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
	Created   bool   `json:"created"`
}

// Subscribe sets the HTTPS callback on the application's registered address
// and the events it receives. rotateSecret issues a new signing secret.
// Requires events:subscribe.
func (c *Client) Subscribe(ctx context.Context, callbackURL string, events []string, rotateSecret bool) (Subscription, error) {
	var out Subscription
	u, err := url.Parse(strings.TrimSpace(callbackURL))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return out, invalid("the callback must be an HTTPS link")
	}
	if len(events) == 0 {
		return out, invalid("at least one event is required")
	}
	body, _ := json.Marshal(map[string]any{"url": u.String(), "events": events, "rotateSecret": rotateSecret})
	_, err = c.do(ctx, call{method: http.MethodPut, path: "/api/v1/platform/events/subscription", body: body, retry: !rotateSecret}, &out)
	return out, err
}

// Subscription returns the application's subscription, without its secret;
// ErrNotFound when there is none. Requires events:subscribe.
func (c *Client) Subscription(ctx context.Context) (Subscription, error) {
	var out Subscription
	_, err := c.do(ctx, call{method: http.MethodGet, path: "/api/v1/platform/events/subscription", retry: true}, &out)
	return out, err
}

// Unsubscribe stops portal events. Requires events:subscribe.
func (c *Client) Unsubscribe(ctx context.Context) error {
	_, err := c.do(ctx, call{method: http.MethodDelete, path: "/api/v1/platform/events/subscription", retry: true}, nil)
	return err
}

// EventDelivery is one portal event sent, or to be sent, to the application.
type EventDelivery struct {
	ID          string `json:"id"`
	Event       string `json:"event"`
	Status      string `json:"status"`
	Attempts    int    `json:"attempts"`
	LastError   string `json:"lastError,omitempty"`
	CreatedAt   string `json:"createdAt"`
	DeliveredAt string `json:"deliveredAt,omitempty"`
}

// EventDeliveries lists the 50 latest deliveries to the application.
// Requires events:subscribe.
func (c *Client) EventDeliveries(ctx context.Context) ([]EventDelivery, error) {
	var out struct {
		Items []EventDelivery `json:"items"`
	}
	_, err := c.do(ctx, call{method: http.MethodGet, path: "/api/v1/platform/events/deliveries", retry: true}, &out)
	return out.Items, err
}

// Event is a portal event delivered to the application's callback.
type Event struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	OccurredAt string `json:"occurredAt"`
	Data       struct {
		UserID       string   `json:"userId,omitempty"`
		AddedRoles   []string `json:"addedRoles,omitempty"`
		RemovedRoles []string `json:"removedRoles,omitempty"`
		// GroupID is set when access changed through a portal group.
		GroupID string `json:"groupId,omitempty"`
		// Announcement fields, for announcement.published.
		AnnouncementID string `json:"announcementId,omitempty"`
		Title          string `json:"title,omitempty"`
		Summary        string `json:"summary,omitempty"`
		Level          string `json:"level,omitempty"`
		LinkURL        string `json:"linkUrl,omitempty"`
		PublishedAt    string `json:"publishedAt,omitempty"`
		ExpiresAt      string `json:"expiresAt,omitempty"`
	} `json:"data"`
}

// EventTolerance is how old a signed delivery may be.
const EventTolerance = 5 * time.Minute

// VerifyEvent checks a delivery's X-Portal-Signature against the raw body and
// the subscription secret, refusing signatures older than EventTolerance, and
// returns the event. Answer 2xx only after handling it; deliveries are
// retried, so handle each event ID once.
func VerifyEvent(secret string, header http.Header, body []byte, now time.Time) (Event, error) {
	var event Event
	var ts int64
	var signatures []string
	for _, part := range strings.Split(header.Get(EventSignatureHeader), ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch key {
		case "t":
			ts, _ = strconv.ParseInt(value, 10, 64)
		case "v1":
			signatures = append(signatures, value)
		}
	}
	if secret == "" || ts == 0 || len(signatures) == 0 {
		return event, invalid("missing or malformed event signature")
	}
	if age := now.Sub(time.Unix(ts, 0)); age > EventTolerance || age < -EventTolerance {
		return event, invalid("event signature is too old")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10) + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	ok := false
	for _, signature := range signatures {
		got, err := hex.DecodeString(signature)
		if err == nil && hmac.Equal(got, want) {
			ok = true
		}
	}
	if !ok {
		return event, invalid("event signature does not match")
	}
	if err := json.Unmarshal(body, &event); err != nil || event.ID == "" || event.Type == "" {
		return Event{}, invalid("malformed event")
	}
	return event, nil
}

func validUUID(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return false
			}
		}
	}
	return true
}
