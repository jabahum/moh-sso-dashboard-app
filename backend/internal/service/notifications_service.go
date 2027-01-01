package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sqlc-dev/pqtype"

	"github.com/moh-sso-dashboard/internal/cache"
	"github.com/moh-sso-dashboard/internal/config"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	emailutil "github.com/moh-sso-dashboard/internal/email"
	"github.com/moh-sso-dashboard/internal/model"
	notificationAdmin "github.com/moh-sso-dashboard/internal/repository/notification_admin"
	notificationDeliveryRepository "github.com/moh-sso-dashboard/internal/repository/notification_delivery"
	notificationPreferencesRepository "github.com/moh-sso-dashboard/internal/repository/notification_preferences"
	repository "github.com/moh-sso-dashboard/internal/repository/notifications"
	"github.com/moh-sso-dashboard/internal/utils"
)

const (
	defaultNotificationTargetRole = "admin"

	fallbackPlatformName      = "MOH Integrated Health Portal"
	fallbackAdminDashboardURL = "http://localhost:3000/admin/home"
	fallbackSystemAdminName   = "System Administrator"
	fallbackSystemAdminEmail  = "admin@example.com"
)

type NotificationsService interface {
	Notify(ctx context.Context, notification model.Notification) (*model.Notification, error)
	// RecallAnnouncementNotifications withdraws a deleted announcement's email
	// and SMS that are not sent yet and returns how many it withdrew.
	RecallAnnouncementNotifications(ctx context.Context, announcementID uuid.UUID) (int, error)
	NotifyLoginFailed(ctx context.Context, clientID, ip, userAgent string, err error)
	NotifySuspiciousLogin(ctx context.Context, ip, userAgent string)
	NotifyTokenRefreshFailed(ctx context.Context, ip, userAgent string)
	NotifyAccountLocked(ctx context.Context, userID uuid.UUID)
	NotifySystemStartup(ctx context.Context, version string)
	NotifySystemShutdown(ctx context.Context, reason string)
	NotifyConfigChanged(ctx context.Context, changedBy string, keys []string)
	NotifyBackupCompleted(ctx context.Context, backupID string, durationSeconds int)
	NotifyBackupFailed(ctx context.Context, backupID string, err error)
	DeleteNotification(ctx context.Context, notificationID string) error
	DeleteOldNotifications(ctx context.Context) error
	PruneNotifications(ctx context.Context, cutoff time.Time) (int64, error)
	RunNotificationRetention(ctx context.Context, keep, interval time.Duration, onResult func(deleted int64, err error))
	NotificationReads(ctx context.Context, id uuid.UUID) (int, *time.Time, error)
	// The signed-in person's feed. Each person has their own read and
	// dismissed state, and sees only notifications addressed to them, a
	// realm role they hold, or a permission they hold.
	ListInbox(ctx context.Context, viewer model.NotificationViewer, unreadOnly bool, limit, offset int32) ([]model.Notification, error)
	CountInbox(ctx context.Context, viewer model.NotificationViewer, unreadOnly bool) (int64, error)
	GetInboxNotification(ctx context.Context, viewer model.NotificationViewer, notificationID string) (*model.Notification, error)
	MarkInboxRead(ctx context.Context, viewer model.NotificationViewer, notificationID string) error
	MarkAllInboxRead(ctx context.Context, viewer model.NotificationViewer) (int64, error)
	DismissInboxNotification(ctx context.Context, viewer model.NotificationViewer, notificationID string) error
	ListNotificationDeliveries(ctx context.Context, notificationID uuid.UUID) ([]db.NotificationDelivery, error)
	ListAllNotificationDeliveries(ctx context.Context, filter NotificationDeliveryListFilter) ([]db.NotificationDelivery, int64, error)
	ListNotificationDeliveryMetrics(ctx context.Context) ([]db.ListNotificationDeliveryMetricsRow, error)
	GetNotificationDelivery(ctx context.Context, deliveryID uuid.UUID) (db.NotificationDelivery, error)
	// EmailOutboxForDeliveries returns the newest outbox email of each given
	// email delivery that has one.
	EmailOutboxForDeliveries(ctx context.Context, deliveryIDs []uuid.UUID) ([]db.ListEmailOutboxForDeliveriesRow, error)
	RetryNotificationDelivery(ctx context.Context, deliveryID uuid.UUID) error
	CancelNotificationDelivery(ctx context.Context, deliveryID uuid.UUID) error
	QueueTestSMS(ctx context.Context, to string, message string) (uuid.UUID, error)
	GetNotificationPreferences(ctx context.Context, userID string) (NotificationPreferences, error)
	UpdateNotificationPreferences(ctx context.Context, userID string, input UpdateNotificationPreferencesInput) (NotificationPreferences, error)

	// Admin -> Notifications console.
	SetAdminRepository(repo notificationAdmin.Repository)
	ListNotificationRules(ctx context.Context) ([]NotificationRule, error)
	UpdateNotificationRule(ctx context.Context, notificationType string, input UpdateNotificationRuleInput, updatedBy string) error
	ResetNotificationRules(ctx context.Context, types []string) error
	ListNotificationActivity(ctx context.Context, filter NotificationActivityFilter) (NotificationActivityPage, error)
	ListNotificationChannels(ctx context.Context) ([]NotificationChannelStatus, error)
	QueueTestEmail(ctx context.Context, to string) (uuid.UUID, error)
}

type NotificationDeliveryListFilter struct {
	Channel string
	Status  string
	Search  string
	Limit   int32
	Offset  int32
}

type NotificationPreferences struct {
	UserID          string
	EmailEnabled    bool
	SMSEnabled      bool
	PhoneNumber     string
	PhoneVerified   bool
	QuietHoursStart string
	QuietHoursEnd   string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type UpdateNotificationPreferencesInput struct {
	// Email is the signed-in user's address, saved with the preferences so
	// emails to that address respect EmailEnabled.
	Email           string
	EmailEnabled    *bool
	SMSEnabled      *bool
	PhoneNumber     *string
	QuietHoursStart *string
	QuietHoursEnd   *string
}

type notificationsService struct {
	cfg                         *config.Config
	notificationsRepo           repository.NotificationsRepository
	notificationDeliveryRepo    notificationDeliveryRepository.NotificationDeliveryRepository
	notificationPreferencesRepo notificationPreferencesRepository.NotificationPreferencesRepository
	publisher                   *cache.NotificationPublisher
	attachmentBlobs             emailutil.AttachmentBlobs
	loginFailures               *loginFailureTracker
	adminRepo                   notificationAdmin.Repository
	ruleCache                   *notificationRuleCache
}

func NewNotificationsService(
	cfg *config.Config,
	notificationsRepo repository.NotificationsRepository,
	notificationDeliveryRepo notificationDeliveryRepository.NotificationDeliveryRepository,
	notificationPreferencesRepo notificationPreferencesRepository.NotificationPreferencesRepository,
	publisher *cache.NotificationPublisher,
) NotificationsService {
	return &notificationsService{
		cfg:                         cfg,
		notificationsRepo:           notificationsRepo,
		notificationDeliveryRepo:    notificationDeliveryRepo,
		notificationPreferencesRepo: notificationPreferencesRepo,
		publisher:                   publisher,
		loginFailures:               newLoginFailureTracker(repeatedLoginFailureThreshold, repeatedLoginFailureWindow),
	}
}

func (s *notificationsService) Notify(
	ctx context.Context,
	notification model.Notification,
) (*model.Notification, error) {
	if s == nil {
		return nil, errors.New("notifications service is nil")
	}

	if s.notificationsRepo == nil {
		return nil, errors.New("notifications repository is nil")
	}

	notification.CreatedAt = time.Now()
	notification.Read = false
	audience, err := notificationAudience(notification)
	if err != nil {
		return nil, err
	}
	notification.Audience = audience

	// The deliveries are worked out before anything is stored, so the
	// notification and its deliveries can be stored in one transaction.
	deliveries := s.applyEmailPolicy(ctx, notification.Type, normalizeNotificationDeliveries(notification, notification))
	deliveries = s.applyQuietHours(ctx, notification.Severity, deliveries)
	rows, err := s.notificationDeliveryRows(ctx, deliveries)
	if err != nil {
		return nil, err
	}

	n, err := s.notificationsRepo.Notify(ctx, notification, rows)
	if err != nil {
		log.Printf("error creating notification: %v", err)
		return nil, err
	}

	if n == nil {
		return nil, errors.New("created notification is nil")
	}

	if s.publisher != nil {
		go func(saved model.Notification) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("recovered from panic in notification publish goroutine: %v", r)
				}
			}()

			channel := cache.ResolveNotificationChannel(saved)

			if err := s.publisher.Publish(ctx, channel, saved); err != nil {
				log.Printf(
					"notification publish failed (channel=%s, id=%s): %v",
					channel,
					saved.ID,
					err,
				)
			}
		}(*n)
	}

	return n, nil
}

// notificationDeliveryRows prepares a notification's deliveries for storing.
// Each attachment file is stored once first and the deliveries refer to it;
// a file stored for a notification that then fails to save is harmless.
func (s *notificationsService) notificationDeliveryRows(
	ctx context.Context,
	deliveries []model.NotificationDeliveryRequest,
) ([]notificationDeliveryRepository.NewDelivery, error) {
	if s.notificationDeliveryRepo == nil || len(deliveries) == 0 {
		return nil, nil
	}
	deliveries, err := emailutil.StoreDeliveryAttachments(ctx, s.attachmentBlobs, deliveries)
	if err != nil {
		return nil, fmt.Errorf("store notification attachments: %w", err)
	}
	rows := make([]notificationDeliveryRepository.NewDelivery, 0, len(deliveries))
	for _, delivery := range deliveries {
		row, err := newDeliveryRow(delivery)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (s *notificationsService) RecallAnnouncementNotifications(ctx context.Context, announcementID uuid.UUID) (int, error) {
	if s.notificationDeliveryRepo == nil {
		return 0, nil
	}
	withdrawn, err := s.notificationDeliveryRepo.RecallAnnouncement(ctx, announcementID)
	return int(withdrawn), err
}

// SetAttachmentBlobs makes deliveries refer to stored attachment files
// instead of each carrying a copy; nil keeps the copies.
func (s *notificationsService) SetAttachmentBlobs(blobs emailutil.AttachmentBlobs) {
	s.attachmentBlobs = blobs
}

func (s *notificationsService) ListNotificationDeliveries(
	ctx context.Context,
	notificationID uuid.UUID,
) ([]db.NotificationDelivery, error) {
	if s == nil {
		return nil, errors.New("notifications service is nil")
	}

	if s.notificationDeliveryRepo == nil {
		return nil, errors.New("notification delivery repository is nil")
	}

	return s.notificationDeliveryRepo.ListByNotificationID(ctx, notificationID)
}

func (s *notificationsService) ListAllNotificationDeliveries(
	ctx context.Context,
	filter NotificationDeliveryListFilter,
) ([]db.NotificationDelivery, int64, error) {
	if s == nil {
		return nil, 0, errors.New("notifications service is nil")
	}
	if s.notificationDeliveryRepo == nil {
		return nil, 0, errors.New("notification delivery repository is nil")
	}

	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	channel := sql.NullString{String: strings.TrimSpace(filter.Channel), Valid: strings.TrimSpace(filter.Channel) != ""}
	status := sql.NullString{String: strings.ToUpper(strings.TrimSpace(filter.Status)), Valid: strings.TrimSpace(filter.Status) != ""}
	search := sql.NullString{String: strings.TrimSpace(filter.Search), Valid: strings.TrimSpace(filter.Search) != ""}
	params := db.ListNotificationDeliveriesParams{
		Limit:         filter.Limit,
		Offset:        filter.Offset,
		FilterChannel: channel,
		FilterStatus:  status,
		FilterSearch:  search,
	}
	countParams := db.CountNotificationDeliveriesParams{
		FilterChannel: channel,
		FilterStatus:  status,
		FilterSearch:  search,
	}

	items, err := s.notificationDeliveryRepo.List(ctx, params)
	if err != nil {
		return nil, 0, err
	}

	total, err := s.notificationDeliveryRepo.Count(ctx, countParams)
	if err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func (s *notificationsService) ListNotificationDeliveryMetrics(
	ctx context.Context,
) ([]db.ListNotificationDeliveryMetricsRow, error) {
	if s == nil {
		return nil, errors.New("notifications service is nil")
	}
	if s.notificationDeliveryRepo == nil {
		return nil, errors.New("notification delivery repository is nil")
	}

	return s.notificationDeliveryRepo.ListMetrics(ctx)
}

func (s *notificationsService) GetNotificationDelivery(
	ctx context.Context,
	deliveryID uuid.UUID,
) (db.NotificationDelivery, error) {
	if s == nil {
		return db.NotificationDelivery{}, errors.New("notifications service is nil")
	}
	if s.notificationDeliveryRepo == nil {
		return db.NotificationDelivery{}, errors.New("notification delivery repository is nil")
	}

	return s.notificationDeliveryRepo.GetByID(ctx, deliveryID)
}

// ErrDeliveryNotFound is returned for a retry or cancel of an unknown delivery.
var ErrDeliveryNotFound = errors.New("notification delivery not found")

// DeliveryStateError is returned when a delivery's state does not allow the
// retry or cancel asked for.
type DeliveryStateError struct {
	Status string
	Action string
}

func (e *DeliveryStateError) Error() string {
	return fmt.Sprintf("a %s delivery cannot be %s", strings.ToLower(e.Status), e.Action)
}

// RetryNotificationDelivery sends a waiting delivery now, or queues a FAILED
// one again. One being sent, already sent or cancelled is refused, so a retry
// never sends a message twice or sends one that was withdrawn.
func (s *notificationsService) RetryNotificationDelivery(
	ctx context.Context,
	deliveryID uuid.UUID,
) error {
	if s == nil {
		return errors.New("notifications service is nil")
	}
	if s.notificationDeliveryRepo == nil {
		return errors.New("notification delivery repository is nil")
	}
	requeued, err := s.notificationDeliveryRepo.Requeue(ctx, deliveryID)
	if err != nil || requeued {
		return err
	}
	return s.deliveryStateError(ctx, deliveryID, "retried")
}

// CancelNotificationDelivery withdraws a delivery that is still waiting. One
// a worker is already sending cannot be stopped, so it is refused rather than
// reported as cancelled.
func (s *notificationsService) CancelNotificationDelivery(
	ctx context.Context,
	deliveryID uuid.UUID,
) error {
	if s == nil {
		return errors.New("notifications service is nil")
	}
	if s.notificationDeliveryRepo == nil {
		return errors.New("notification delivery repository is nil")
	}
	cancelled, err := s.notificationDeliveryRepo.Cancel(ctx, deliveryID)
	if err != nil || cancelled {
		return err
	}
	return s.deliveryStateError(ctx, deliveryID, "cancelled")
}

// deliveryStateError explains why a retry or cancel changed nothing.
func (s *notificationsService) deliveryStateError(ctx context.Context, deliveryID uuid.UUID, action string) error {
	delivery, err := s.notificationDeliveryRepo.GetByID(ctx, deliveryID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrDeliveryNotFound
	}
	if err != nil {
		return err
	}
	return &DeliveryStateError{Status: delivery.Status, Action: action}
}

func (s *notificationsService) QueueTestSMS(ctx context.Context, to string, message string) (uuid.UUID, error) {
	to = strings.TrimSpace(to)
	message = strings.TrimSpace(message)
	if to == "" {
		return uuid.Nil, errors.New("sms recipient is required")
	}
	if message == "" {
		return uuid.Nil, errors.New("sms message is required")
	}
	if s == nil || s.cfg == nil || !s.cfg.SMS.Enabled {
		return uuid.Nil, errors.New("sms delivery is disabled")
	}

	notification, err := s.Notify(ctx, model.Notification{
		Type:       "SMS_TEST",
		Title:      "Test SMS",
		Message:    "A test SMS was queued from the notification admin console.",
		Severity:   "info",
		TargetRole: defaultNotificationTargetRole,
		Metadata: utils.MustJSON(map[string]any{
			"channel": "sms",
			"to":      to,
		}),
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, "SMS_TEST", "Test SMS", message, "info"),
			{
				Channel: model.NotificationChannelSMS,
				Recipient: map[string]any{
					"phone": to,
				},
				Payload: map[string]any{
					"body": message,
				},
				MaxAttempts: 3,
			},
		},
	})
	if err != nil {
		return uuid.Nil, err
	}

	return notification.ID, nil
}

func (s *notificationsService) GetNotificationPreferences(
	ctx context.Context,
	userID string,
) (NotificationPreferences, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return NotificationPreferences{}, errors.New("user id is required")
	}
	if s == nil {
		return NotificationPreferences{}, errors.New("notifications service is nil")
	}
	if s.notificationPreferencesRepo == nil {
		return defaultNotificationPreferences(userID), nil
	}

	preference, err := s.notificationPreferencesRepo.GetByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return defaultNotificationPreferences(userID), nil
		}

		return NotificationPreferences{}, err
	}

	return toNotificationPreferences(preference), nil
}

func (s *notificationsService) UpdateNotificationPreferences(
	ctx context.Context,
	userID string,
	input UpdateNotificationPreferencesInput,
) (NotificationPreferences, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return NotificationPreferences{}, errors.New("user id is required")
	}
	if s == nil {
		return NotificationPreferences{}, errors.New("notifications service is nil")
	}
	if s.notificationPreferencesRepo == nil {
		return NotificationPreferences{}, errors.New("notification preferences repository is nil")
	}

	current, err := s.GetNotificationPreferences(ctx, userID)
	if err != nil {
		return NotificationPreferences{}, err
	}

	emailEnabled := current.EmailEnabled
	if input.EmailEnabled != nil {
		emailEnabled = *input.EmailEnabled
	}

	smsEnabled := current.SMSEnabled
	if input.SMSEnabled != nil {
		smsEnabled = *input.SMSEnabled
	}

	phoneNumber := strings.TrimSpace(current.PhoneNumber)
	if input.PhoneNumber != nil {
		phoneNumber = strings.TrimSpace(*input.PhoneNumber)
	}

	if phoneNumber != "" {
		defaultCountryCode := "+256"
		if s.cfg != nil {
			defaultCountryCode = s.cfg.SMS.DefaultCountryCode
		}

		normalized, err := NormalizePhoneNumber(phoneNumber, defaultCountryCode)
		if err != nil {
			return NotificationPreferences{}, err
		}
		phoneNumber = normalized
	}

	if smsEnabled && phoneNumber == "" {
		return NotificationPreferences{}, errors.New("phone number is required when SMS notifications are enabled")
	}

	quietHoursStart := strings.TrimSpace(current.QuietHoursStart)
	if input.QuietHoursStart != nil {
		quietHoursStart = strings.TrimSpace(*input.QuietHoursStart)
	}
	if err := validateQuietHour("quiet_hours_start", quietHoursStart); err != nil {
		return NotificationPreferences{}, err
	}

	quietHoursEnd := strings.TrimSpace(current.QuietHoursEnd)
	if input.QuietHoursEnd != nil {
		quietHoursEnd = strings.TrimSpace(*input.QuietHoursEnd)
	}
	if err := validateQuietHour("quiet_hours_end", quietHoursEnd); err != nil {
		return NotificationPreferences{}, err
	}

	preference, err := s.notificationPreferencesRepo.Upsert(
		ctx,
		notificationPreferencesRepository.UpsertNotificationPreferencesParams{
			UserID:          userID,
			Email:           strings.ToLower(strings.TrimSpace(input.Email)),
			EmailEnabled:    emailEnabled,
			SMSEnabled:      smsEnabled,
			PhoneNumber:     sqlNullString(phoneNumber),
			PhoneVerified:   current.PhoneVerified,
			QuietHoursStart: sqlNullString(quietHoursStart),
			QuietHoursEnd:   sqlNullString(quietHoursEnd),
		},
	)
	if err != nil {
		return NotificationPreferences{}, err
	}

	return toNotificationPreferences(preference), nil
}

// NotifyLoginFailed counts a failed sign-in. One failure is only audited;
// when one address fails repeatedLoginFailureThreshold times within
// repeatedLoginFailureWindow, admins get a single notification and email.
func (s *notificationsService) NotifyLoginFailed(
	ctx context.Context,
	clientID, ip, userAgent string,
	err error,
) {
	if s == nil {
		return
	}

	key := strings.TrimSpace(ip)
	if key == "" {
		key = "unknown"
	}

	count, reached := s.loginFailures.Record(key)
	if !reached {
		return
	}

	nt := model.LoginFailedRepeated

	errorMessage := ""
	if err != nil {
		errorMessage = err.Error()
	}

	title := nt.Title()
	message := fmt.Sprintf(
		"%d failed sign-ins from %s in the last %d minutes",
		count,
		key,
		int(repeatedLoginFailureWindow.Minutes()),
	)

	_, _ = s.Notify(ctx, model.Notification{
		Type:       string(nt),
		Title:      title,
		Severity:   nt.Severity(),
		Message:    message,
		TargetRole: defaultNotificationTargetRole,
		Metadata: utils.MustJSON(map[string]interface{}{
			"client_id":  clientID,
			"ip":         ip,
			"user_agent": userAgent,
			"failures":   count,
			"last_error": errorMessage,
		}),
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, string(nt), title, message, nt.Severity()),
			s.buildAdminAlertEmailDelivery(
				title,
				message,
				fmt.Sprintf(
					"Client ID: %s\nIP: %s\nUser Agent: %s\nLast error: %s",
					clientID,
					ip,
					userAgent,
					errorMessage,
				),
			),
		},
	})
}

func (s *notificationsService) NotifySuspiciousLogin(
	ctx context.Context,
	ip, userAgent string,
) {
	nt := model.SuspiciousLogin

	title := nt.Title()
	message := "Suspicious login attempt detected"

	_, _ = s.Notify(ctx, model.Notification{
		Type:       string(nt),
		Title:      title,
		Severity:   nt.Severity(),
		Message:    message,
		TargetRole: defaultNotificationTargetRole,
		Metadata: utils.MustJSON(map[string]interface{}{
			"ip":         ip,
			"user_agent": userAgent,
		}),
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, string(nt), title, message, nt.Severity()),
			s.buildAdminAlertEmailDelivery(
				title,
				message,
				fmt.Sprintf("IP: %s\nUser Agent: %s", ip, userAgent),
			),
		},
	})
}

func (s *notificationsService) NotifyTokenRefreshFailed(
	ctx context.Context,
	ip, userAgent string,
) {
	nt := model.TokenRefreshFailed

	title := nt.Title()
	message := "Token refresh failed"

	_, _ = s.Notify(ctx, model.Notification{
		Type:       string(nt),
		Title:      title,
		Severity:   nt.Severity(),
		Message:    message,
		TargetRole: defaultNotificationTargetRole,
		Metadata: utils.MustJSON(map[string]interface{}{
			"ip":         ip,
			"user_agent": userAgent,
		}),
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, string(nt), title, message, nt.Severity()),
			s.buildAdminAlertEmailDelivery(
				title,
				message,
				fmt.Sprintf("IP: %s\nUser Agent: %s", ip, userAgent),
			),
		},
	})
}

func (s *notificationsService) NotifyAccountLocked(
	ctx context.Context,
	userID uuid.UUID,
) {
	nt := model.AccountLocked

	title := nt.Title()
	message := "User account locked due to repeated login failures"

	_, _ = s.Notify(ctx, model.Notification{
		Type:       string(nt),
		Title:      title,
		Severity:   nt.Severity(),
		Message:    message,
		TargetRole: defaultNotificationTargetRole,
		Metadata: utils.MustJSON(map[string]interface{}{
			"user_id": userID.String(),
		}),
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, string(nt), title, message, nt.Severity()),
			s.buildAdminAlertEmailDelivery(
				title,
				message,
				fmt.Sprintf("User ID: %s", userID.String()),
			),
		},
	})
}

func (s *notificationsService) NotifySystemStartup(
	ctx context.Context,
	version string,
) {
	if s == nil || s.notificationsRepo == nil {
		return
	}

	nt := model.SystemStartup

	title := nt.Title()
	message := "SSO service started successfully"

	_, _ = s.Notify(ctx, model.Notification{
		Type:       string(nt),
		Title:      title,
		Severity:   nt.Severity(),
		Message:    message,
		TargetRole: defaultNotificationTargetRole,
		Metadata: utils.MustJSON(map[string]interface{}{
			"version": version,
			"time":    time.Now().UTC(),
		}),
		// In-app only: a restart is routine and needs no email.
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, string(nt), title, message, nt.Severity()),
		},
	})
}

// NotifySystemShutdown only logs. Each restart already leaves one
// "System started" notification; a second one per restart was noise.
func (s *notificationsService) NotifySystemShutdown(
	_ context.Context,
	reason string,
) {
	log.Printf("SSO service shutting down: %s", reason)
}

func (s *notificationsService) NotifyConfigChanged(
	ctx context.Context,
	changedBy string,
	keys []string,
) {
	nt := model.ConfigChanged

	title := nt.Title()
	message := "System configuration updated"

	_, _ = s.Notify(ctx, model.Notification{
		Type:       string(nt),
		Title:      title,
		Severity:   nt.Severity(),
		Message:    message,
		TargetRole: defaultNotificationTargetRole,
		Metadata: utils.MustJSON(map[string]interface{}{
			"changed_by": changedBy,
			"keys":       keys,
		}),
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, string(nt), title, message, nt.Severity()),
			s.buildNotificationEmailDelivery(
				title,
				title,
				message,
				fmt.Sprintf("Changed by: %s\nKeys: %s", changedBy, strings.Join(keys, ", ")),
			),
		},
	})
}

func (s *notificationsService) NotifyBackupCompleted(
	ctx context.Context,
	backupID string,
	durationSeconds int,
) {
	nt := model.BackupCompleted

	title := nt.Title()
	message := "Database backup completed successfully"

	_, _ = s.Notify(ctx, model.Notification{
		Type:       string(nt),
		Title:      title,
		Severity:   nt.Severity(),
		Message:    message,
		TargetRole: defaultNotificationTargetRole,
		Metadata: utils.MustJSON(map[string]interface{}{
			"backup_id": backupID,
			"duration":  durationSeconds,
		}),
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, string(nt), title, message, nt.Severity()),
			s.buildNotificationEmailDelivery(
				title,
				title,
				message,
				fmt.Sprintf("Backup ID: %s\nDuration: %d seconds", backupID, durationSeconds),
			),
		},
	})
}

func (s *notificationsService) NotifyBackupFailed(
	ctx context.Context,
	backupID string,
	err error,
) {
	nt := model.BackupFailed

	title := nt.Title()
	message := "Database backup failed"

	errorMessage := ""
	if err != nil {
		errorMessage = err.Error()
	}

	_, _ = s.Notify(ctx, model.Notification{
		Type:       string(nt),
		Title:      title,
		Severity:   nt.Severity(),
		Message:    message,
		TargetRole: defaultNotificationTargetRole,
		Metadata: utils.MustJSON(map[string]interface{}{
			"backup_id": backupID,
			"error":     errorMessage,
		}),
		Deliveries: []model.NotificationDeliveryRequest{
			buildInAppDelivery(defaultNotificationTargetRole, string(nt), title, message, nt.Severity()),
			s.buildAdminAlertEmailDelivery(
				title,
				message,
				fmt.Sprintf("Backup ID: %s\nError: %s", backupID, errorMessage),
			),
		},
	})
}

func (s *notificationsService) DeleteNotification(
	ctx context.Context,
	notificationID string,
) error {
	if s == nil || s.notificationsRepo == nil {
		return errors.New("notifications service or repository is nil")
	}

	id, err := uuid.Parse(notificationID)
	if err != nil {
		return err
	}

	return s.notificationsRepo.DeleteNotification(ctx, id)
}

func (s *notificationsService) DeleteOldNotifications(ctx context.Context) error {
	if s == nil || s.notificationsRepo == nil {
		return errors.New("notifications service or repository is nil")
	}

	return s.notificationsRepo.DeleteOldNotifications(ctx)
}

func normalizeNotificationDeliveries(
	input model.Notification,
	saved model.Notification,
) []model.NotificationDeliveryRequest {
	if len(input.Deliveries) > 0 {
		return input.Deliveries
	}

	return []model.NotificationDeliveryRequest{
		buildInAppDelivery(
			saved.TargetRole,
			saved.Type,
			saved.Title,
			saved.Message,
			saved.Severity,
		),
	}
}

func newDeliveryRow(delivery model.NotificationDeliveryRequest) (notificationDeliveryRepository.NewDelivery, error) {
	if delivery.Channel == "" {
		return notificationDeliveryRepository.NewDelivery{}, errors.New("notification delivery channel is required")
	}

	recipient, err := marshalMapToNullRawMessage(delivery.Recipient)
	if err != nil {
		return notificationDeliveryRepository.NewDelivery{}, fmt.Errorf("marshal delivery recipient: %w", err)
	}

	templateData, err := marshalMapToNullRawMessage(delivery.TemplateData)
	if err != nil {
		return notificationDeliveryRepository.NewDelivery{}, fmt.Errorf("marshal delivery template data: %w", err)
	}

	payloadMap := delivery.Payload
	if len(delivery.Attachments) > 0 {
		copied := make(map[string]any, len(payloadMap)+1)
		for key, value := range payloadMap {
			copied[key] = value
		}
		copied["attachments"] = delivery.Attachments
		payloadMap = copied
	}

	payload, err := marshalMapToNullRawMessage(payloadMap)
	if err != nil {
		return notificationDeliveryRepository.NewDelivery{}, fmt.Errorf("marshal delivery payload: %w", err)
	}

	maxAttempts := delivery.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 5
	}

	row := notificationDeliveryRepository.NewDelivery{
		Channel:      string(delivery.Channel),
		Status:       string(model.NotificationDeliveryPending),
		Recipient:    recipient,
		TemplateName: strings.TrimSpace(delivery.TemplateName),
		TemplateData: templateData,
		Payload:      payload,
		ScheduledAt:  sql.NullTime{Time: derefTime(delivery.ScheduledAt), Valid: delivery.ScheduledAt != nil},
		MaxAttempts:  maxAttempts,
	}
	// An in-app notification is delivered once it is stored: the bell reads
	// it from the notifications table. No worker claims in_app deliveries, so
	// store the delivery as sent instead of leaving it pending forever.
	if delivery.Channel == model.NotificationChannelInApp {
		row.Status = string(model.NotificationDeliverySent)
		row.Provider = InAppDeliveryProvider
		row.ProviderStatus = "STORED"
	}
	return row, nil
}

// InAppDeliveryProvider names the provider of in-app deliveries: the portal's
// own notification inbox.
const InAppDeliveryProvider = "portal_inbox"

func buildInAppDelivery(
	targetRole string,
	notificationType string,
	title string,
	message string,
	severity string,
) model.NotificationDeliveryRequest {
	return model.NotificationDeliveryRequest{
		Channel: model.NotificationChannelInApp,
		Recipient: map[string]any{
			"target_role": targetRole,
		},
		Payload: map[string]any{
			"type":      notificationType,
			"title":     title,
			"message":   message,
			"severity":  severity,
			"createdAt": time.Now().UTC(),
		},
		MaxAttempts: 1,
	}
}

func (s *notificationsService) buildNotificationEmailDelivery(
	subject string,
	heading string,
	message string,
	details string,
) model.NotificationDeliveryRequest {
	templateData := map[string]any{
		"Subject":     subject,
		"Heading":     heading,
		"Message":     message,
		"ActionURL":   s.adminDashboardURL(),
		"ActionLabel": "Open Dashboard",
		"Platform":    s.platformName(),
	}

	if strings.TrimSpace(details) != "" {
		templateData["Message"] = fmt.Sprintf("%s\n\n%s", message, details)
	}

	return model.NotificationDeliveryRequest{
		Channel: model.NotificationChannelEmail,
		Recipient: map[string]any{
			"name":  s.systemAdminName(),
			"email": s.systemAdminEmail(),
		},
		TemplateName: "notification",
		TemplateData: templateData,
		Payload: map[string]any{
			"subject":   subject,
			"text_body": plainTextWithDetails(message, details),
		},
		MaxAttempts: 5,
	}
}

func (s *notificationsService) buildAdminAlertEmailDelivery(
	subject string,
	message string,
	details string,
) model.NotificationDeliveryRequest {
	return model.NotificationDeliveryRequest{
		Channel: model.NotificationChannelEmail,
		Recipient: map[string]any{
			"name":  s.systemAdminName(),
			"email": s.systemAdminEmail(),
		},
		TemplateName: "admin-alert",
		TemplateData: map[string]any{
			"Platform":  s.platformName(),
			"Message":   message,
			"Details":   details,
			"ActionURL": s.adminDashboardURL(),
		},
		Payload: map[string]any{
			"subject":   subject,
			"text_body": plainTextWithDetails(message, details),
		},
		MaxAttempts: 5,
	}
}

func (s *notificationsService) platformName() string {
	if s != nil && s.cfg != nil {
		value := strings.TrimSpace(s.cfg.Notification.PlatformName)
		if value != "" {
			return value
		}
	}

	return fallbackPlatformName
}

func (s *notificationsService) systemAdminName() string {
	if s != nil && s.cfg != nil {
		value := strings.TrimSpace(s.cfg.Notification.SystemAdminName)
		if value != "" {
			return value
		}
	}

	return fallbackSystemAdminName
}

func (s *notificationsService) systemAdminEmail() string {
	if s != nil && s.cfg != nil {
		value := strings.TrimSpace(s.cfg.Notification.SystemAdminEmail)
		if value != "" {
			return value
		}
	}

	return fallbackSystemAdminEmail
}

func (s *notificationsService) adminDashboardURL() string {
	if s != nil && s.cfg != nil {
		value := strings.TrimSpace(s.cfg.Notification.AdminDashboardURL)
		if value != "" {
			return value
		}
	}

	return fallbackAdminDashboardURL
}

func plainTextWithDetails(message string, details string) string {
	message = strings.TrimSpace(message)
	details = strings.TrimSpace(details)

	if details == "" {
		return message
	}

	return fmt.Sprintf("%s\n\n%s", message, details)
}

func marshalMapToNullRawMessage(value map[string]any) (pqtype.NullRawMessage, error) {
	if value == nil {
		return pqtype.NullRawMessage{
			Valid: false,
		}, nil
	}

	b, err := json.Marshal(value)
	if err != nil {
		return pqtype.NullRawMessage{}, err
	}

	return pqtype.NullRawMessage{
		RawMessage: b,
		Valid:      true,
	}, nil
}

func derefTime(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}

	return *value
}

func defaultNotificationPreferences(userID string) NotificationPreferences {
	now := time.Now().UTC()

	return NotificationPreferences{
		UserID:       userID,
		EmailEnabled: true,
		SMSEnabled:   false,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func toNotificationPreferences(
	preference notificationPreferencesRepository.NotificationPreference,
) NotificationPreferences {
	return NotificationPreferences{
		UserID:          preference.UserID,
		EmailEnabled:    preference.EmailEnabled,
		SMSEnabled:      preference.SMSEnabled,
		PhoneNumber:     nullStringToString(preference.PhoneNumber),
		PhoneVerified:   preference.PhoneVerified,
		QuietHoursStart: nullStringToString(preference.QuietHoursStart),
		QuietHoursEnd:   nullStringToString(preference.QuietHoursEnd),
		CreatedAt:       preference.CreatedAt,
		UpdatedAt:       preference.UpdatedAt,
	}
}

func validateQuietHour(name string, value string) error {
	if value == "" {
		return nil
	}

	if _, err := time.Parse("15:04", value); err != nil {
		return fmt.Errorf("%s must use HH:MM format", name)
	}

	return nil
}

func sqlNullString(value string) sql.NullString {
	value = strings.TrimSpace(value)

	return sql.NullString{
		String: value,
		Valid:  value != "",
	}
}

func nullStringToString(value sql.NullString) string {
	if !value.Valid {
		return ""
	}

	return value.String
}

func (s *notificationsService) EmailOutboxForDeliveries(
	ctx context.Context,
	deliveryIDs []uuid.UUID,
) ([]db.ListEmailOutboxForDeliveriesRow, error) {
	if s == nil || s.notificationDeliveryRepo == nil {
		return nil, errors.New("notification delivery repository is nil")
	}
	return s.notificationDeliveryRepo.EmailOutboxForDeliveries(ctx, deliveryIDs)
}
