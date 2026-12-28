package platform

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
)

// Limits for application audit events.
const (
	MaxAuditEventsPerRequest = 100
	// AuditEventsPerMinute is each application's quota of new events.
	AuditEventsPerMinute  = 600
	maxAuditEventsBody    = 1 << 20
	maxAuditMetadataBytes = 4096
	maxAuditEventAge      = 7 * 24 * time.Hour
	maxAuditClockSkew     = 5 * time.Minute
)

var ErrAuditQuota = errors.New("application audit event quota exceeded")

var (
	auditActionPattern       = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){1,5}$`)
	auditResourceTypePattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
)

// AuditEventsInput is a batch of audit events from one application.
type AuditEventsInput struct {
	Events []AuditEventInput `json:"events" binding:"required"`
}

// AuditEventInput is one thing that happened in the calling application.
// The portal records it under the calling application, never under a name
// the request gives.
type AuditEventInput struct {
	// ID is the application's own unique ID for the event. Resending an event
	// with the same ID and content is safe.
	ID string `json:"id" binding:"required"`
	// Action names what happened, as dot-separated lowercase words, such as
	// requisition.approved. The portal stores it as <application>.<action>.
	Action string `json:"action" binding:"required"`
	// OccurredAt is when it happened (RFC 3339), at most 7 days ago.
	OccurredAt string `json:"occurredAt" binding:"required"`
	// Outcome is success or failure.
	Outcome  string              `json:"outcome" binding:"required"`
	Actor    *AuditEventActor    `json:"actor,omitempty"`
	Resource *AuditEventResource `json:"resource,omitempty"`
	// Metadata holds event details: a JSON object of at most 4 KB. Don't put
	// passwords, tokens or patient-identifiable data in it.
	Metadata json.RawMessage `json:"metadata,omitempty" swaggertype:"object"`
}

// AuditEventActor is the person who acted. Leave it out for actions the
// application took by itself.
type AuditEventActor struct {
	// UserID is the person's Keycloak user ID.
	UserID   string `json:"userId,omitempty"`
	Username string `json:"username,omitempty"`
	// IP is the address the person used, when the application knows it.
	IP string `json:"ip,omitempty"`
}

// AuditEventResource is what the action was done to.
type AuditEventResource struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
}

// AuditEventsResult reports what happened to each event in a batch.
type AuditEventsResult struct {
	Recorded int                `json:"recorded"`
	Replayed int                `json:"replayed"`
	Events   []AuditEventStatus `json:"events"`
}

// AuditEventStatus is recorded for a new event and replayed for one the
// portal already had with the same ID and content.
type AuditEventStatus struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

const (
	AuditEventRecorded = "recorded"
	AuditEventReplayed = "replayed"
)

func hasControl(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0
}

// normalizeAuditEvent checks one event and puts it in canonical form, so the
// same event always gives the same hash. now bounds OccurredAt.
func normalizeAuditEvent(event *AuditEventInput, now time.Time) error {
	event.ID, event.Action, event.Outcome = strings.TrimSpace(event.ID), strings.TrimSpace(event.Action), strings.TrimSpace(event.Outcome)
	if !idempotencyPattern.MatchString(event.ID) || len(event.Action) > 120 || !auditActionPattern.MatchString(event.Action) {
		return ErrInvalid
	}
	if event.Outcome != "success" && event.Outcome != "failure" {
		return ErrInvalid
	}
	occurred, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(event.OccurredAt))
	if err != nil || occurred.Before(now.Add(-maxAuditEventAge)) || occurred.After(now.Add(maxAuditClockSkew)) {
		return ErrInvalid
	}
	event.OccurredAt = occurred.UTC().Format(time.RFC3339Nano)
	if a := event.Actor; a != nil {
		a.UserID, a.Username, a.IP = strings.TrimSpace(a.UserID), strings.TrimSpace(a.Username), strings.TrimSpace(a.IP)
		if a.UserID != "" {
			id, err := uuid.Parse(a.UserID)
			if err != nil || id == uuid.Nil {
				return ErrInvalid
			}
			a.UserID = id.String()
		}
		if len(a.Username) > 100 || hasControl(a.Username) {
			return ErrInvalid
		}
		if a.IP != "" {
			ip := net.ParseIP(a.IP)
			if ip == nil {
				return ErrInvalid
			}
			a.IP = ip.String()
		}
		if a.UserID == "" && a.Username == "" {
			return ErrInvalid
		}
	}
	if r := event.Resource; r != nil {
		r.Type, r.ID = strings.TrimSpace(r.Type), strings.TrimSpace(r.ID)
		if !auditResourceTypePattern.MatchString(r.Type) || len(r.ID) > 200 || hasControl(r.ID) {
			return ErrInvalid
		}
	}
	metadata, err := canonicalAuditMetadata(event.Metadata)
	if err != nil {
		return err
	}
	event.Metadata = metadata
	return nil
}

// canonicalAuditMetadata accepts a JSON object (or nothing) and returns it
// with sorted keys and its numbers unchanged.
func canonicalAuditMetadata(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil || value == nil || decoder.More() {
		return nil, ErrInvalid
	}
	canonical, err := json.Marshal(value)
	if err != nil || len(canonical) > maxAuditMetadataBytes {
		return nil, ErrInvalid
	}
	return canonical, nil
}

func auditEventHash(event AuditEventInput) string {
	data, _ := json.Marshal(event)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// RecordAuditEvents stores a batch of the calling application's audit events.
// All events are stored or none: an invalid event, or an ID already used for
// different content, refuses the whole batch.
func (h *Handler) RecordAuditEvents(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAuditEventsBody)
	var input AuditEventsInput
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Events) == 0 || len(input.Events) > MaxAuditEventsPerRequest {
		fail(c, ErrInvalid)
		return
	}
	now, seen := time.Now(), map[string]bool{}
	for i := range input.Events {
		if err := normalizeAuditEvent(&input.Events[i], now); err != nil || seen[input.Events[i].ID] {
			fail(c, ErrInvalid)
			return
		}
		seen[input.Events[i].ID] = true
	}
	p := c.MustGet("platform_principal").(Principal)
	result, err := h.Repository.RecordAuditEvents(c.Request.Context(), p, input.Events)
	if err != nil {
		fail(c, err)
		return
	}
	if result.Recorded == 0 {
		// Every event was already recorded with the same content.
		response.OK(c, http.StatusOK, result)
		return
	}
	response.OK(c, http.StatusAccepted, result)
}
