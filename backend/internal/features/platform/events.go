package platform

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/http/response"
)

// Portal events an application can subscribe to.
const (
	EventUserDisabled  = "user.disabled"
	EventUserEnabled   = "user.enabled"
	EventUserDeleted   = "user.deleted"
	EventAccessChanged = "user.access_changed"
	// EventAnnouncementPublished goes to every subscribed application for an
	// announcement to all users, and only to the named applications for one
	// to specific systems. Announcements to people, roles or groups send none.
	EventAnnouncementPublished = "announcement.published"
)

// EventTypes lists every portal event, in order.
var EventTypes = []string{EventAnnouncementPublished, EventAccessChanged, EventUserDeleted, EventUserDisabled, EventUserEnabled}

// Headers on each event delivery.
const (
	EventIDHeader        = "X-Portal-Event-Id"
	EventTypeHeader      = "X-Portal-Event-Type"
	EventSignatureHeader = "X-Portal-Signature"
)

var (
	// ErrCallbackURL refuses a callback outside the application's registered
	// address or on a private network.
	ErrCallbackURL = errors.New("callback outside the application's address")
	// ErrEventsUnavailable answers a subscription when the portal has no
	// PLATFORM_EVENT_SIGNING_KEY.
	ErrEventsUnavailable = errors.New("portal events are not configured")
	// ErrNoSubscription: the application has no event subscription.
	ErrNoSubscription = errors.New("no event subscription")
)

// SubscriptionInput sets where and which portal events go.
type SubscriptionInput struct {
	// URL receives each event as a signed POST: an HTTPS link on the
	// application's registered launch address.
	URL string `json:"url" binding:"required"`
	// Events are the event types wanted.
	Events []string `json:"events" binding:"required"`
	// RotateSecret issues a new signing secret; the old one stops working.
	RotateSecret bool `json:"rotateSecret,omitempty"`
}

// Subscription is an application's event subscription.
type Subscription struct {
	URL    string   `json:"url"`
	Events []string `json:"events"`
	// Secret signs deliveries. It is returned only when the subscription is
	// created or the secret rotated; store it then.
	Secret string `json:"secret,omitempty"`
	// issuedSalt is the salt of a secret issued by this call.
	issuedSalt string
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
	Created    bool   `json:"created"`
}

// EventDelivery is one event sent, or to be sent, to the application.
type EventDelivery struct {
	ID    string `json:"id"`
	Event string `json:"event"`
	// Status is pending, delivered or failed (given up after 10 attempts).
	Status      string `json:"status"`
	Attempts    int    `json:"attempts"`
	LastError   string `json:"lastError,omitempty"`
	CreatedAt   string `json:"createdAt"`
	DeliveredAt string `json:"deliveredAt,omitempty"`
}

// EventDeliveriesResponse lists recent deliveries.
type EventDeliveriesResponse struct {
	Items []EventDelivery `json:"items"`
}

// EventSink queues portal events for subscribed applications.
type EventSink interface {
	EnqueueEvent(ctx context.Context, eventType string, applicationIDs []string, data map[string]any) error
	// EnqueueEvents queues one event per item for each application, in one
	// write, for changes that touch many people at once.
	EnqueueEvents(ctx context.Context, eventType string, applicationIDs []string, items []map[string]any) error
}

// EventSecrets derives each subscription's signing secret from the portal's
// PLATFORM_EVENT_SIGNING_KEY and a random salt kept with the subscription.
// The database holds only the salt, so a copy of it cannot sign events.
type EventSecrets struct{ key []byte }

// NewEventSecrets returns nil when key is empty: event subscriptions are off.
func NewEventSecrets(key string) *EventSecrets {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	return &EventSecrets{key: []byte(key)}
}

// For is the signing secret of applicationID's subscription with salt.
func (s *EventSecrets) For(applicationID, salt string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte("portal-event-secret\x00" + applicationID + "\x00" + salt))
	return "whsec_" + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func newEventSalt() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// SignEvent is the X-Portal-Signature value for body sent at unix time ts:
// t=<ts>,v1=<hex HMAC-SHA256 of "<ts>.<body>" with the secret>.
func SignEvent(secret string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10) + "."))
	mac.Write(body)
	return "t=" + strconv.FormatInt(ts, 10) + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func normalizeSubscription(input *SubscriptionInput) error {
	input.URL = strings.TrimSpace(input.URL)
	if _, err := taskURL(input.URL); err != nil {
		return ErrInvalid
	}
	events := []string{}
	for _, event := range input.Events {
		event = strings.TrimSpace(event)
		if !slices.Contains(EventTypes, event) {
			return ErrInvalid
		}
		if !slices.Contains(events, event) {
			events = append(events, event)
		}
	}
	if len(events) == 0 {
		return ErrInvalid
	}
	sort.Strings(events)
	input.Events = events
	return nil
}

// PutSubscription creates or changes the calling application's subscription.
func (h *Handler) PutSubscription(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var input SubscriptionInput
	if err := c.ShouldBindJSON(&input); err != nil || normalizeSubscription(&input) != nil {
		fail(c, ErrInvalid)
		return
	}
	if h.CallbackHostCheck != nil {
		u, _ := taskURL(input.URL)
		if err := h.CallbackHostCheck(c.Request.Context(), u.Hostname()); err != nil {
			fail(c, ErrCallbackURL)
			return
		}
	}
	if h.EventSecrets == nil {
		fail(c, ErrEventsUnavailable)
		return
	}
	salt, err := newEventSalt()
	if err != nil {
		fail(c, err)
		return
	}
	p := c.MustGet("platform_principal").(Principal)
	result, err := h.Repository.PutSubscription(c.Request.Context(), p, input, salt)
	if err != nil {
		fail(c, err)
		return
	}
	if result.issuedSalt != "" {
		result.Secret = h.EventSecrets.For(p.ApplicationID, result.issuedSalt)
	}
	if result.Created {
		response.OK(c, http.StatusCreated, result)
		return
	}
	response.OK(c, http.StatusOK, result)
}

// GetSubscription returns the calling application's subscription, without
// its secret.
func (h *Handler) GetSubscription(c *gin.Context) {
	p := c.MustGet("platform_principal").(Principal)
	result, err := h.Repository.GetSubscription(c.Request.Context(), p.ApplicationID)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, http.StatusOK, result)
}

// DeleteSubscription stops portal events; pending deliveries are dropped.
func (h *Handler) DeleteSubscription(c *gin.Context) {
	p := c.MustGet("platform_principal").(Principal)
	if err := h.Repository.DeleteSubscription(c.Request.Context(), p); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ListEventDeliveries returns the application's 50 latest deliveries.
func (h *Handler) ListEventDeliveries(c *gin.Context) {
	p := c.MustGet("platform_principal").(Principal)
	items, err := h.Repository.ListEventDeliveries(c.Request.Context(), p.ApplicationID)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, http.StatusOK, EventDeliveriesResponse{Items: items})
}
