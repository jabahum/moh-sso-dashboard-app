package notifications

import "github.com/moh-sso-dashboard/internal/service"

type CountResponse struct {
	Count int64 `json:"count"`
}

type DeliveryRetryResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type DeliveryActionResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type NotificationDeliveryListResponse struct {
	Items  []NotificationDeliveryResponse `json:"items"`
	Total  int64                          `json:"total"`
	Limit  int32                          `json:"limit"`
	Offset int32                          `json:"offset"`
}

type NotificationDeliveryMetricsResponse struct {
	Items []NotificationDeliveryMetricResponse `json:"items"`
}

type NotificationDeliveryMetricResponse struct {
	Channel              string  `json:"channel"`
	Provider             string  `json:"provider,omitempty"`
	Total                int64   `json:"total"`
	Pending              int64   `json:"pending"`
	Processing           int64   `json:"processing"`
	Sent                 int64   `json:"sent"`
	Failed               int64   `json:"failed"`
	Retry                int64   `json:"retry"`
	Cancelled            int64   `json:"cancelled"`
	AvgProcessingSeconds float64 `json:"avg_processing_seconds"`
}

type TestSMSRequest struct {
	To      string `json:"to" binding:"required"`
	Message string `json:"message" binding:"required"`
}

type TestSMSResponse struct {
	NotificationID string `json:"notification_id"`
	Status         string `json:"status"`
}

type NotificationPreferencesResponse struct {
	UserID        string `json:"user_id"`
	EmailEnabled  bool   `json:"email_enabled"`
	SMSEnabled    bool   `json:"sms_enabled"`
	PhoneNumber   string `json:"phone_number,omitempty"`
	PhoneVerified bool   `json:"phone_verified"`
	// PhoneVerificationRequired: announcement SMS reaches only verified numbers.
	PhoneVerificationRequired bool   `json:"phone_verification_required"`
	QuietHoursStart           string `json:"quiet_hours_start,omitempty"`
	QuietHoursEnd             string `json:"quiet_hours_end,omitempty"`
	CreatedAt                 string `json:"created_at,omitempty"`
	UpdatedAt                 string `json:"updated_at,omitempty"`
}

type UpdateNotificationPreferencesRequest struct {
	EmailEnabled    *bool   `json:"email_enabled"`
	SMSEnabled      *bool   `json:"sms_enabled"`
	PhoneNumber     *string `json:"phone_number"`
	QuietHoursStart *string `json:"quiet_hours_start"`
	QuietHoursEnd   *string `json:"quiet_hours_end"`
}

type NotificationDeliveryResponse struct {
	ID             string         `json:"id"`
	NotificationID string         `json:"notification_id"`
	Channel        string         `json:"channel"`
	Status         string         `json:"status"`
	Recipient      map[string]any `json:"recipient,omitempty"`
	TemplateName   string         `json:"template_name,omitempty"`
	TemplateData   map[string]any `json:"template_data,omitempty"`
	Payload        map[string]any `json:"payload,omitempty"`
	ScheduledAt    string         `json:"scheduled_at,omitempty"`
	LockedAt       string         `json:"locked_at,omitempty"`
	SentAt         string         `json:"sent_at,omitempty"`
	Attempts       int32          `json:"attempts"`
	MaxAttempts    int32          `json:"max_attempts"`
	LastError      string         `json:"last_error,omitempty"`
	Provider       string         `json:"provider,omitempty"`
	ProviderMsgID  string         `json:"provider_message_id,omitempty"`
	ProviderStatus string         `json:"provider_status,omitempty"`
	ProviderMeta   map[string]any `json:"provider_metadata,omitempty"`
	CreatedAt      string         `json:"created_at"`
	UpdatedAt      string         `json:"updated_at"`
	// ReadCount and FirstReadAt are set on in-app deliveries in a
	// notification's delivery list: how many people have read it, and when
	// the first did.
	ReadCount   *int   `json:"read_count,omitempty"`
	FirstReadAt string `json:"first_read_at,omitempty"`
	// Outcome is the status the delivery reached. It equals Status, except
	// for an email handed to the email outbox (Status SENT): then it follows
	// that email, so an email that failed to send reads FAILED.
	Outcome string `json:"outcome"`
	// Email is the outbox email an email delivery was handed to, if any.
	Email *DeliveryEmailResponse `json:"email,omitempty"`
}

// DeliveryEmailResponse is the outbox email behind an email delivery.
type DeliveryEmailResponse struct {
	OutboxID    string `json:"outbox_id"`
	Status      string `json:"status"`
	Attempts    int32  `json:"attempts"`
	MaxAttempts int32  `json:"max_attempts"`
	LastError   string `json:"last_error,omitempty"`
	SentAt      string `json:"sent_at,omitempty"`
}

type NotificationResponse struct {
	ID         string         `json:"id"`
	Type       string         `json:"type,omitempty"`
	Title      string         `json:"title"`
	Message    string         `json:"message"`
	Severity   string         `json:"severity"`
	TargetRole string         `json:"target_role,omitempty"`
	ClientID   string         `json:"client_id,omitempty"`
	UserID     string         `json:"user_id,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Read       bool           `json:"read"`
	CreatedAt  string         `json:"created_at"`
}

// UpdateNotificationRuleRequest changes how admins are emailed about one
// notification type: off (in-app only), always, or repeated.
type UpdateNotificationRuleRequest struct {
	AdminEmail          string `json:"admin_email" binding:"required"`
	RepeatCount         int    `json:"repeat_count"`
	RepeatWindowMinutes int    `json:"repeat_window_minutes"`
}

// ResetNotificationRulesRequest returns types to their suggested rule.
type ResetNotificationRulesRequest struct {
	Types []string `json:"types" binding:"required"`
}

// NotificationRuleListResponse lists every notification type's rule.
type NotificationRuleListResponse struct {
	Items []service.NotificationRule `json:"items"`
}

// NotificationChannelListResponse lists delivery channels.
type NotificationChannelListResponse struct {
	Items []service.NotificationChannelStatus `json:"items"`
}

// TestEmailRequest queues a test email.
type TestEmailRequest struct {
	To string `json:"to" binding:"required"`
}

// TestEmailResponse identifies the queued test email.
type TestEmailResponse struct {
	NotificationID string `json:"notification_id"`
	Status         string `json:"status"`
}

// MarkAllReadResponse says how many notifications were marked read.
type MarkAllReadResponse struct {
	Marked int64 `json:"marked"`
}
