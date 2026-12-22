package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/model"
	notificationAdmin "github.com/moh-sso-dashboard/internal/repository/notification_admin"
	"github.com/moh-sso-dashboard/internal/utils"
)

// How admins are emailed about one notification type.
const (
	AdminEmailOff      = "off"
	AdminEmailAlways   = "always"
	AdminEmailRepeated = "repeated"

	defaultRepeatCount         = 3
	defaultRepeatWindowMinutes = 60

	notificationRulesCacheTTL = 30 * time.Second
	notificationActivityDays  = 90
	stuckDeliveryAge          = 10 * time.Minute

	emailTestNotificationType = "EMAIL_TEST"
)

// ErrInvalidNotificationRule is returned for a rule an admin cannot save.
var ErrInvalidNotificationRule = errors.New("invalid notification rule")

// NotificationRule is the rule for one notification type, with how often the
// type was sent in the last 7 days.
type NotificationRule struct {
	Type                string     `json:"type"`
	Label               string     `json:"label"`
	Category            string     `json:"category"`
	Severity            string     `json:"severity"`
	ActionNeeded        bool       `json:"action_needed"`
	AdminEmail          string     `json:"admin_email"`
	RepeatCount         int        `json:"repeat_count"`
	RepeatWindowMinutes int        `json:"repeat_window_minutes"`
	SuggestedAdminEmail string     `json:"suggested_admin_email"`
	Customized          bool       `json:"customized"`
	LastWeek            int64      `json:"last_week"`
	LastSentAt          *time.Time `json:"last_sent_at,omitempty"`
	UpdatedBy           string     `json:"updated_by,omitempty"`
	UpdatedAt           *time.Time `json:"updated_at,omitempty"`
}

// UpdateNotificationRuleInput changes one type's rule.
type UpdateNotificationRuleInput struct {
	AdminEmail          string
	RepeatCount         int
	RepeatWindowMinutes int
}

// NotificationActivityFilter narrows the activity list.
type NotificationActivityFilter struct {
	Search  string
	Channel string
	Status  string
	Group   bool
	Limit   int32
	Offset  int32
}

// NotificationActivityDelivery is one channel's delivery state.
type NotificationActivityDelivery struct {
	ID          uuid.UUID `json:"id"`
	Channel     string    `json:"channel"`
	Status      string    `json:"status"`
	LastError   string    `json:"last_error,omitempty"`
	Attempts    int32     `json:"attempts"`
	MaxAttempts int32     `json:"max_attempts"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// NotificationActivityItem is one notification, or one group of repeats.
type NotificationActivityItem struct {
	NotificationID uuid.UUID                      `json:"notification_id"`
	Type           string                         `json:"type"`
	Title          string                         `json:"title"`
	Message        string                         `json:"message"`
	Severity       string                         `json:"severity"`
	Category       string                         `json:"category"`
	ActionNeeded   bool                           `json:"action_needed"`
	Recipient      string                         `json:"recipient"`
	RecipientRole  string                         `json:"recipient_role,omitempty"`
	Count          int64                          `json:"count"`
	FirstAt        time.Time                      `json:"first_at"`
	LastAt         time.Time                      `json:"last_at"`
	Deliveries     []NotificationActivityDelivery `json:"deliveries"`
}

// NotificationActivityPage is one page of activity.
type NotificationActivityPage struct {
	Items []NotificationActivityItem `json:"items"`
	Total int64                      `json:"total"`
	Since time.Time                  `json:"since"`
}

// NotificationChannelStatus describes one delivery channel.
type NotificationChannelStatus struct {
	Channel    string            `json:"channel"`
	Configured bool              `json:"configured"`
	Summary    string            `json:"summary"`
	Details    map[string]string `json:"details"`
	Total      int64             `json:"total"`
	Sent       int64             `json:"sent"`
	Failed     int64             `json:"failed"`
	Pending    int64             `json:"pending"`
	Stuck      int64             `json:"stuck"`
	LastSentAt *time.Time        `json:"last_sent_at,omitempty"`
}

type notificationRuleCache struct {
	mu       sync.Mutex
	loadedAt time.Time
	rules    map[string]notificationAdmin.Rule
}

// SetAdminRepository connects the queries behind Admin -> Notifications.
// Without it, built-in rules apply and the console endpoints report errors.
func (s *notificationsService) SetAdminRepository(repo notificationAdmin.Repository) {
	if s == nil {
		return
	}
	s.adminRepo = repo
	s.ruleCache = &notificationRuleCache{}
}

func normalizeNotificationType(notificationType string) string {
	return strings.ToUpper(strings.TrimSpace(notificationType))
}

func builtInAdminEmail(notificationType string) string {
	if IsAdminAlertEmailType(notificationType) {
		return AdminEmailAlways
	}
	return AdminEmailOff
}

// notificationCategory groups types for the console.
func notificationCategory(notificationType string) string {
	t := normalizeNotificationType(notificationType)
	prefixes := []struct{ prefix, category string }{
		{"ACCESS_REQUEST", "Access requests"},
		{"ACCOUNT_REQUEST", "Access requests"},
		{"CLIENT_ROLE", "Access requests"},
		{"CLIENT_TOLE", "Access requests"},
		{"USER_", "Users"},
		{"ACCOUNT_", "Sign-in and security"},
		{"AUTH_", "Sign-in and security"},
		{"LOGIN_", "Sign-in and security"},
		{"SUSPICIOUS_", "Sign-in and security"},
		{"PASSWORD_", "Sign-in and security"},
		{"TOKEN_", "Sign-in and security"},
		{"POLICY_", "Sign-in and security"},
		{"CLIENT_", "Applications"},
		{"IDENTITY_SYNC", "Applications"},
		{"DOCUMENT", "Documents"},
		{"STORAGE_", "Documents"},
		{"SURVEILLANCE_", "Surveillance"},
		{"ANNOUNCEMENT_", "Announcements"},
		{"REPORT", "Reports"},
		{"ADMIN_", "Admin activity"},
		{"SMS_TEST", "Tests"},
		{"EMAIL_TEST", "Tests"},
	}
	for _, p := range prefixes {
		if strings.HasPrefix(t, p.prefix) {
			return p.category
		}
	}
	return "System event"
}

func humanizeNotificationType(notificationType string) string {
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(notificationType, "_", " ")))
	if len(words) == 0 {
		return notificationType
	}
	words[0] = strings.ToUpper(words[0][:1]) + words[0][1:]
	return strings.Join(words, " ")
}

// genericNotificationTitle is the title NotificationType.Title gives types it
// has no name for. Several features save it as the notification's title.
const genericNotificationTitle = "System notification"

func notificationRuleLabel(notificationType, latestTitle string) string {
	if title := model.NotificationType(notificationType).Title(); title != genericNotificationTitle {
		return title
	}
	return notificationDisplayTitle(notificationType, latestTitle)
}

// notificationDisplayTitle replaces the generic title with the type in words.
func notificationDisplayTitle(notificationType, title string) string {
	if t := strings.TrimSpace(title); t != "" && t != genericNotificationTitle {
		return t
	}
	return humanizeNotificationType(notificationType)
}

// cachedRules returns admins' rule overrides, reloaded at most every 30 s.
func (s *notificationsService) cachedRules(ctx context.Context) map[string]notificationAdmin.Rule {
	if s.adminRepo == nil || s.ruleCache == nil {
		return nil
	}
	cache := s.ruleCache
	cache.mu.Lock()
	defer cache.mu.Unlock()

	if cache.rules != nil && time.Since(cache.loadedAt) < notificationRulesCacheTTL {
		return cache.rules
	}
	rules, err := s.adminRepo.ListRules(ctx)
	if err != nil {
		log.Printf("notification rules could not be loaded; using the last ones: %v", err)
		return cache.rules
	}
	loaded := make(map[string]notificationAdmin.Rule, len(rules))
	for _, rule := range rules {
		loaded[normalizeNotificationType(rule.Type)] = rule
	}
	cache.rules = loaded
	cache.loadedAt = time.Now()
	return loaded
}

func (s *notificationsService) forgetCachedRules() {
	if s.ruleCache == nil {
		return
	}
	s.ruleCache.mu.Lock()
	s.ruleCache.rules = nil
	s.ruleCache.mu.Unlock()
}

// adminEmailAllowed applies the type's rule to an email for the admin address.
func (s *notificationsService) adminEmailAllowed(ctx context.Context, notificationType string) bool {
	t := normalizeNotificationType(notificationType)
	if t == emailTestNotificationType || t == "SMS_TEST" {
		return true
	}

	mode, count, window := builtInAdminEmail(t), defaultRepeatCount, defaultRepeatWindowMinutes
	if rule, ok := s.cachedRules(ctx)[t]; ok {
		mode, count, window = rule.AdminEmail, rule.RepeatCount, rule.RepeatWindowMinutes
	}

	switch mode {
	case AdminEmailAlways:
		return true
	case AdminEmailRepeated:
		if s.adminRepo == nil {
			return false
		}
		// The notification itself is already saved, so it is counted. Email
		// once, when the window reaches the count.
		seen, err := s.adminRepo.CountSince(ctx, notificationType, time.Now().Add(-time.Duration(window)*time.Minute))
		if err != nil {
			log.Printf("notification repeat count failed (type=%s): %v", t, err)
			return true
		}
		return seen == int64(count)
	default:
		return false
	}
}

func (s *notificationsService) requireAdminRepo() error {
	if s == nil || s.adminRepo == nil {
		return errors.New("notification console is not available")
	}
	return nil
}

// ListNotificationRules lists every type seen or emailed by default, with its
// rule and last week's volume, busiest first.
func (s *notificationsService) ListNotificationRules(ctx context.Context) ([]NotificationRule, error) {
	if err := s.requireAdminRepo(); err != nil {
		return nil, err
	}
	stats, err := s.adminRepo.TypeStats(ctx, time.Now().AddDate(0, 0, -7))
	if err != nil {
		return nil, err
	}
	overrides, err := s.adminRepo.ListRules(ctx)
	if err != nil {
		return nil, err
	}

	byType := map[string]*NotificationRule{}
	ensure := func(t string) *NotificationRule {
		t = normalizeNotificationType(t)
		if rule, ok := byType[t]; ok {
			return rule
		}
		suggested := builtInAdminEmail(t)
		rule := &NotificationRule{
			Type:                t,
			Label:               notificationRuleLabel(t, ""),
			Category:            notificationCategory(t),
			Severity:            model.NotificationType(t).Severity(),
			ActionNeeded:        suggested != AdminEmailOff,
			AdminEmail:          suggested,
			SuggestedAdminEmail: suggested,
			RepeatCount:         defaultRepeatCount,
			RepeatWindowMinutes: defaultRepeatWindowMinutes,
		}
		byType[t] = rule
		return rule
	}

	for t := range adminAlertEmailTypes {
		ensure(t)
	}
	for _, stat := range stats {
		rule := ensure(stat.Type)
		rule.LastWeek = stat.Since
		last := stat.LastAt
		rule.LastSentAt = &last
		rule.Label = notificationRuleLabel(rule.Type, stat.LatestTitle)
		if sev := strings.ToLower(strings.TrimSpace(stat.LatestSeverity)); sev != "" {
			rule.Severity = sev
		}
	}
	for _, override := range overrides {
		rule := ensure(override.Type)
		rule.AdminEmail = override.AdminEmail
		rule.RepeatCount = override.RepeatCount
		rule.RepeatWindowMinutes = override.RepeatWindowMinutes
		rule.Customized = true
		rule.UpdatedBy = override.UpdatedBy
		updated := override.UpdatedAt
		rule.UpdatedAt = &updated
	}

	rules := make([]NotificationRule, 0, len(byType))
	for _, rule := range byType {
		rules = append(rules, *rule)
	}
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].LastWeek != rules[j].LastWeek {
			return rules[i].LastWeek > rules[j].LastWeek
		}
		return rules[i].Label < rules[j].Label
	})
	return rules, nil
}

// UpdateNotificationRule saves an admin's rule for one type. Saving the
// built-in rule removes the override.
func (s *notificationsService) UpdateNotificationRule(
	ctx context.Context,
	notificationType string,
	input UpdateNotificationRuleInput,
	updatedBy string,
) error {
	if err := s.requireAdminRepo(); err != nil {
		return err
	}
	t := normalizeNotificationType(notificationType)
	if t == "" || len(t) > 100 {
		return fmt.Errorf("%w: notification type is required", ErrInvalidNotificationRule)
	}
	mode := strings.ToLower(strings.TrimSpace(input.AdminEmail))
	count, window := input.RepeatCount, input.RepeatWindowMinutes
	if count == 0 {
		count = defaultRepeatCount
	}
	if window == 0 {
		window = defaultRepeatWindowMinutes
	}
	switch mode {
	case AdminEmailOff, AdminEmailAlways:
		count, window = defaultRepeatCount, defaultRepeatWindowMinutes
	case AdminEmailRepeated:
		if count < 2 || count > 1000 {
			return fmt.Errorf("%w: repeat count must be between 2 and 1000", ErrInvalidNotificationRule)
		}
		if window < 1 || window > 10080 {
			return fmt.Errorf("%w: repeat window must be between 1 minute and 7 days", ErrInvalidNotificationRule)
		}
	default:
		return fmt.Errorf("%w: admin email must be off, always or repeated", ErrInvalidNotificationRule)
	}
	defer s.forgetCachedRules()

	if mode == builtInAdminEmail(t) && mode != AdminEmailRepeated {
		return s.adminRepo.DeleteRule(ctx, t)
	}
	_, err := s.adminRepo.UpsertRule(ctx, notificationAdmin.Rule{
		Type:                t,
		AdminEmail:          mode,
		RepeatCount:         count,
		RepeatWindowMinutes: window,
		UpdatedBy:           updatedBy,
	})
	return err
}

// ResetNotificationRules returns the given types to their built-in rule.
func (s *notificationsService) ResetNotificationRules(ctx context.Context, types []string) error {
	if err := s.requireAdminRepo(); err != nil {
		return err
	}
	defer s.forgetCachedRules()
	for _, t := range types {
		t = normalizeNotificationType(t)
		if t == "" {
			continue
		}
		if err := s.adminRepo.DeleteRule(ctx, t); err != nil {
			return err
		}
	}
	return nil
}

// ListNotificationActivity lists the last 90 days of notifications.
func (s *notificationsService) ListNotificationActivity(
	ctx context.Context,
	filter NotificationActivityFilter,
) (NotificationActivityPage, error) {
	if err := s.requireAdminRepo(); err != nil {
		return NotificationActivityPage{}, err
	}
	since := time.Now().AddDate(0, 0, -notificationActivityDays)
	rows, total, err := s.adminRepo.Activity(ctx, notificationAdmin.ActivityFilter{
		Search:  filter.Search,
		Channel: filter.Channel,
		Status:  filter.Status,
		Group:   filter.Group,
		Since:   since,
		Limit:   filter.Limit,
		Offset:  filter.Offset,
	})
	if err != nil {
		return NotificationActivityPage{}, err
	}

	items := make([]NotificationActivityItem, 0, len(rows))
	for _, row := range rows {
		item := NotificationActivityItem{
			NotificationID: row.NotificationID,
			Type:           row.Type,
			Title:          notificationDisplayTitle(row.Type, row.Title),
			Message:        row.Message,
			Severity:       strings.ToLower(row.Severity),
			Category:       notificationCategory(row.Type),
			ActionNeeded:   IsAdminAlertEmailType(row.Type),
			Recipient:      row.Recipient,
			Count:          row.Count,
			FirstAt:        row.FirstAt,
			LastAt:         row.LastAt,
			Deliveries:     make([]NotificationActivityDelivery, 0, len(row.Deliveries)),
		}
		if role, ok := strings.CutPrefix(row.Recipient, "role:"); ok {
			item.Recipient, item.RecipientRole = "", role
		}
		for _, d := range row.Deliveries {
			item.Deliveries = append(item.Deliveries, NotificationActivityDelivery{
				ID:          d.ID,
				Channel:     d.Channel,
				Status:      d.Status,
				LastError:   d.LastError,
				Attempts:    d.Attempts,
				MaxAttempts: d.MaxAttempts,
				UpdatedAt:   d.UpdatedAt,
			})
		}
		items = append(items, item)
	}
	return NotificationActivityPage{Items: items, Total: total, Since: since}, nil
}

// ListNotificationChannels reports each channel's setup and totals. Secrets
// are never included.
func (s *notificationsService) ListNotificationChannels(ctx context.Context) ([]NotificationChannelStatus, error) {
	if err := s.requireAdminRepo(); err != nil {
		return nil, err
	}
	totals, err := s.adminRepo.ChannelTotals(ctx, time.Now().Add(-stuckDeliveryAge))
	if err != nil {
		return nil, err
	}
	byChannel := map[string]notificationAdmin.ChannelTotal{}
	for _, total := range totals {
		byChannel[total.Channel] = total
	}

	channels := []NotificationChannelStatus{
		{Channel: string(model.NotificationChannelEmail)},
		{Channel: string(model.NotificationChannelInApp), Configured: true, Summary: "Always on", Details: map[string]string{
			"Delivered to": "The bell in the portal header",
		}},
		{Channel: string(model.NotificationChannelSMS)},
		{Channel: string(model.NotificationChannelWebhook), Summary: "Not set up", Details: map[string]string{}},
	}

	cfg := s.cfg
	for i := range channels {
		c := &channels[i]
		switch c.Channel {
		case string(model.NotificationChannelEmail):
			c.Details = map[string]string{"Admin alerts go to": s.systemAdminEmail()}
			if cfg != nil {
				account := PlatformSMTPAccount(cfg)
				c.Configured = account.Host != ""
				c.Details["Account"] = map[string]string{"gmail": "Gmail SMTP"}[account.Name]
				if c.Details["Account"] == "" {
					c.Details["Account"] = "Primary SMTP"
				}
				c.Details["Server"] = account.Host
				c.Details["Sent from"] = account.FromEmail
				c.Details["Delivery worker"] = deliveryWorkerSummary(cfg.NotificationDelivery.WorkerEnabled, cfg.NotificationDelivery.WorkerInterval)
			}
			c.Summary = "Not set up"
			if c.Configured {
				c.Summary = "Set up"
			}
		case string(model.NotificationChannelSMS):
			c.Details = map[string]string{}
			if cfg != nil {
				c.Configured = cfg.SMS.Enabled
				c.Details["Provider"] = firstNonEmpty(cfg.SMS.Provider, "None")
				c.Details["Sender name"] = cfg.SMS.FromName
				c.Details["Default country code"] = cfg.SMS.DefaultCountryCode
			}
			c.Summary = "Switched off"
			if c.Configured {
				c.Summary = "Set up"
			}
		}

		total := byChannel[c.Channel]
		c.Total, c.Sent, c.Failed, c.Pending, c.Stuck = total.Total, total.Sent, total.Failed, total.Pending, total.Stuck
		if total.LastSentAt.Valid {
			last := total.LastSentAt.Time
			c.LastSentAt = &last
		}
	}
	return channels, nil
}

func deliveryWorkerSummary(enabled bool, interval time.Duration) string {
	if !enabled {
		return "Off"
	}
	if interval <= 0 {
		return "On"
	}
	return "On, every " + interval.String()
}

// QueueTestEmail queues one email to the given address.
func (s *notificationsService) QueueTestEmail(ctx context.Context, to string) (uuid.UUID, error) {
	to = strings.TrimSpace(to)
	if to == "" || !strings.Contains(to, "@") || len(to) > 254 {
		return uuid.Nil, errors.New("a valid email address is required")
	}
	if s == nil {
		return uuid.Nil, errors.New("notifications service is nil")
	}

	title := "Test email"
	message := "This is a test email from the notification admin console. If you can read it, email delivery works."
	notification, err := s.Notify(ctx, model.Notification{
		Type:       emailTestNotificationType,
		Title:      title,
		Message:    message,
		Severity:   "info",
		TargetRole: defaultNotificationTargetRole,
		Metadata:   utils.MustJSON(map[string]any{"channel": "email", "to": to}),
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, emailTestNotificationType, title, message, "info"),
			{
				Channel:      model.NotificationChannelEmail,
				Recipient:    map[string]any{"email": to},
				TemplateName: "notification",
				TemplateData: map[string]any{
					"Subject":  title,
					"Heading":  title,
					"Message":  message,
					"Platform": s.platformName(),
				},
				Payload:     map[string]any{"subject": title, "text_body": message},
				MaxAttempts: 3,
			},
		},
	})
	if err != nil {
		return uuid.Nil, err
	}
	return notification.ID, nil
}
