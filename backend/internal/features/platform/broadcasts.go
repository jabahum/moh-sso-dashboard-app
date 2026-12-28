package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
)

// Limits for notifications to an audience.
const (
	MaxBroadcastRecipients = 500
	BroadcastsPerHour      = 20
	maxSMSBody             = 459 // three SMS segments
)

var (
	ErrBroadcastQuota = errors.New("application broadcast quota exceeded")
	// ErrAudienceTooLarge: the audience resolves to more people than allowed.
	ErrAudienceTooLarge = errors.New("audience too large")
	// ErrChannelUnavailable: a requested channel is switched off in this portal.
	ErrChannelUnavailable = errors.New("notification channel unavailable")
)

// Broadcast channels.
const (
	ChannelInApp = "in_app"
	ChannelEmail = "email"
	ChannelSMS   = "sms"
)

// BroadcastInput notifies many people at once: holders of the application's
// own roles and listed users, only among those who have access to it.
type BroadcastInput struct {
	Title    string            `json:"title" binding:"required"`
	Message  string            `json:"message" binding:"required"`
	Audience BroadcastAudience `json:"audience" binding:"required"`
	// Channels: in_app (the portal bell), email and sms. SMS reaches only
	// people who turned SMS on and gave a phone number in their notification
	// settings; email skips people who turned email off.
	Channels []string `json:"channels" binding:"required"`
}

// BroadcastAudience is who to notify.
type BroadcastAudience struct {
	// Roles are the application's own roles; their holders are notified.
	Roles []string `json:"roles,omitempty"`
	// UserIDs are Keycloak user IDs; people without access to the
	// application are skipped.
	UserIDs []string `json:"userIds,omitempty"`
}

// BroadcastRecipient is one person a broadcast reaches.
type BroadcastRecipient struct {
	UserID string
	Name   string
	Email  string
}

// BroadcastResult counts what a broadcast queued.
type BroadcastResult struct {
	ID string `json:"id"`
	// Recipients is how many people it reached on at least one channel.
	Recipients int `json:"recipients"`
	InApp      int `json:"inApp"`
	Email      int `json:"email"`
	SMS        int `json:"sms"`
	// Skipped counts listed users without access to the application, or
	// with a disabled account.
	Skipped   int    `json:"skipped"`
	CreatedAt string `json:"createdAt"`
	Replayed  bool   `json:"replayed"`
}

func normalizeBroadcast(input *BroadcastInput) error {
	input.Title, input.Message = strings.TrimSpace(input.Title), strings.TrimSpace(input.Message)
	if input.Title == "" || len(input.Title) > 200 || hasControl(input.Title) || input.Message == "" || len(input.Message) > 2000 {
		return ErrInvalid
	}
	channels := []string{}
	for _, channel := range input.Channels {
		channel = strings.TrimSpace(channel)
		if channel != ChannelInApp && channel != ChannelEmail && channel != ChannelSMS {
			return ErrInvalid
		}
		if !slices.Contains(channels, channel) {
			channels = append(channels, channel)
		}
	}
	sort.Strings(channels)
	input.Channels = channels
	if len(channels) == 0 || len(input.Audience.Roles) > 20 || len(input.Audience.UserIDs) > MaxBroadcastRecipients ||
		(len(input.Audience.Roles) == 0 && len(input.Audience.UserIDs) == 0) {
		return ErrInvalid
	}
	roles := []string{}
	for _, role := range input.Audience.Roles {
		role = strings.ToLower(strings.TrimSpace(role))
		if role == "" || len(role) > 100 || hasControl(role) {
			return ErrInvalid
		}
		if !slices.Contains(roles, role) {
			roles = append(roles, role)
		}
	}
	sort.Strings(roles)
	users := []string{}
	for _, raw := range input.Audience.UserIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil || id == uuid.Nil {
			return ErrInvalid
		}
		if !slices.Contains(users, id.String()) {
			users = append(users, id.String())
		}
	}
	sort.Strings(users)
	input.Audience.Roles, input.Audience.UserIDs = roles, users
	return nil
}

func broadcastHash(input BroadcastInput) string {
	data, _ := json.Marshal(input)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// smsBody is the SMS text: the title and message, cut to three segments.
func smsBody(title, message string) string {
	body := []rune(title + ": " + message)
	if len(body) > maxSMSBody {
		body = append(body[:maxSMSBody-1], '…')
	}
	return string(body)
}

// resolveBroadcast turns the audience into people: role holders and listed
// users, all among those with access to the application, enabled accounts
// only. skipped counts listed users left out.
func (h *Handler) resolveBroadcast(ctx context.Context, application string, audience BroadcastAudience) ([]BroadcastRecipient, int, error) {
	everyone, err := h.People.UserIDs(ctx, application, nil)
	if err != nil {
		return nil, 0, ErrUnavailable
	}
	chosen := map[string]bool{}
	if len(audience.Roles) > 0 {
		holders, err := h.People.UserIDs(ctx, application, audience.Roles)
		if errors.Is(err, ErrUnknownRole) {
			return nil, 0, ErrUnknownRole
		}
		if err != nil {
			return nil, 0, ErrUnavailable
		}
		for id := range holders {
			chosen[id] = true
		}
	}
	skipped := 0
	for _, id := range audience.UserIDs {
		if everyone[id] {
			chosen[id] = true
		} else {
			skipped++
		}
	}
	if len(chosen) > MaxBroadcastRecipients {
		return nil, 0, ErrAudienceTooLarge
	}
	ids := make([]string, 0, len(chosen))
	for id := range chosen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	people, err := h.People.People(ctx, ids)
	if err != nil {
		return nil, 0, ErrUnavailable
	}
	recipients := make([]BroadcastRecipient, 0, len(ids))
	for _, id := range ids {
		person, ok := people[id]
		if !ok || !person.Enabled {
			if slices.Contains(audience.UserIDs, id) {
				skipped++
			}
			continue
		}
		recipients = append(recipients, BroadcastRecipient{UserID: id, Name: person.DisplayName, Email: person.Email})
	}
	return recipients, skipped, nil
}

// Broadcast notifies many people at once.
func (h *Handler) Broadcast(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 65536)
	var input BroadcastInput
	if err := c.ShouldBindJSON(&input); err != nil {
		fail(c, ErrInvalid)
		return
	}
	key := c.GetHeader("Idempotency-Key")
	if !idempotencyPattern.MatchString(key) || normalizeBroadcast(&input) != nil {
		fail(c, ErrInvalid)
		return
	}
	if slices.Contains(input.Channels, ChannelSMS) && !h.SMSEnabled {
		fail(c, ErrChannelUnavailable)
		return
	}
	if h.People == nil {
		fail(c, ErrUnavailable)
		return
	}
	p := c.MustGet("platform_principal").(Principal)
	if replay, err := h.Repository.FindBroadcast(c.Request.Context(), p.ApplicationID, key, broadcastHash(input)); err == nil {
		replay.Replayed = true
		response.OK(c, http.StatusOK, replay)
		return
	} else if !errors.Is(err, errNoBroadcast) {
		fail(c, err)
		return
	}
	recipients, skipped, err := h.resolveBroadcast(c.Request.Context(), p.ApplicationID, input.Audience)
	if err != nil {
		fail(c, err)
		return
	}
	result, err := h.Repository.Broadcast(c.Request.Context(), p, key, input, recipients, skipped)
	if err != nil {
		fail(c, err)
		return
	}
	if result.Replayed {
		response.OK(c, http.StatusOK, result)
		return
	}
	response.OK(c, http.StatusAccepted, result)
}
