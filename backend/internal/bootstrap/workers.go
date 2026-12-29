package bootstrap

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/moh-sso-dashboard/internal/identityreconcile"
	"time"

	"github.com/moh-sso-dashboard/internal/config"
	dataqualityfeature "github.com/moh-sso-dashboard/internal/features/data_quality"
	platformfeature "github.com/moh-sso-dashboard/internal/features/platform"
	surveillancefeature "github.com/moh-sso-dashboard/internal/features/surveillance"
	userfeature "github.com/moh-sso-dashboard/internal/features/users"
	logger "github.com/moh-sso-dashboard/internal/log"
	emailRepo "github.com/moh-sso-dashboard/internal/repository/email"
	notificationDeliveryRepo "github.com/moh-sso-dashboard/internal/repository/notification_delivery"
	processRepo "github.com/moh-sso-dashboard/internal/repository/processes"
	"github.com/moh-sso-dashboard/internal/service"
	importSvc "github.com/moh-sso-dashboard/internal/service/import"
	"github.com/moh-sso-dashboard/internal/storage"
	"github.com/moh-sso-dashboard/internal/worker"
	"github.com/mohuganda/moh-sso-dashboard/backend/core"
	announcementsfeature "github.com/mohuganda/moh-sso-dashboard/backend/modules/announcements"
	reportschedulerfeature "github.com/mohuganda/moh-sso-dashboard/backend/modules/report-scheduler"
)

type workerDependencies struct {
	UserImports                    *userfeature.Service
	Statuses                       map[string]*core.WorkerStatus
	PrimaryDB                      *sql.DB
	Config                         *config.Config
	ProcessRepository              processRepo.ProcessRepository
	ImportService                  *importSvc.Service
	FileStorage                    storage.Storage
	EmailRepository                emailRepo.EmailRepository
	SMTPService                    worker.EmailSender
	NotificationDeliveryRepository notificationDeliveryRepo.NotificationDeliveryRepository
	EmailService                   service.EmailService
	// Notifications prunes old notifications; nil skips the retention task.
	Notifications service.NotificationsService
	SMSService    service.SMSService
	AuditService  *service.AuditService
	Logger        *logger.Logger
	DQADB         *sql.DB
	DWHDB         *sql.DB
	// Announcements is nil when the module is disabled.
	Announcements *announcementsfeature.Module
	// ObservatoryDB and ObservatoryReady are nil in the core-only profile.
	ObservatoryDB    *sql.DB
	ObservatoryReady func() bool
	// ClientIDs turns Keycloak client UUIDs into application ids, for
	// announcement events to specific systems; nil sends those to none.
	ClientIDs func(ctx context.Context, clientUUIDs []string) ([]string, error)
}

// announcementSchedulerInterval is how often due scheduled announcements are
// published; a scheduled announcement goes live at most this late.
const announcementSchedulerInterval = time.Minute

// notificationRetentionInterval is how often notifications past
// NOTIFICATION_RETENTION_DAYS are deleted.
const notificationRetentionInterval = 6 * time.Hour

// auditRetentionInterval is how often audit log rows past
// AUDIT_LOG_RETENTION_DAYS are deleted.
const auditRetentionInterval = 6 * time.Hour

func enabledDeliveryWorkers(cfg *config.Config) []string {
	if cfg.CoreOnly() {
		return []string{}
	}
	names := []string{"email-outbox", "user-import"}
	if cfg == nil || cfg.NotificationDelivery.WorkerEnabled {
		names = append(names, "notification-email")
	}
	return names
}
func schedulerWorker(cfg *config.Config, services services, log *logger.Logger) *reportschedulerfeature.Worker {
	if !cfg.ModuleEnabled("report-scheduler") {
		return nil
	}
	return reportschedulerfeature.NewWorker(services.ReportScheduler, cfg.ReportSchedulerWorkerInterval, log.Error)
}

func startBackgroundWorkers(ctx context.Context, deps workerDependencies) (core.Stop, error) {
	if deps.Config.CoreOnly() {
		return core.StartWorkerGroup(ctx, nil, nil), nil
	}
	heartbeat := func(name string) func(context.Context) {
		return func(ctx context.Context) {
			if deps.PrimaryDB == nil {
				return
			}
			timeout, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			if err := (&platformfeature.PostgresRepository{DB: deps.PrimaryDB}).RecordWorkerHeartbeat(timeout, name); err != nil {
				deps.Logger.Error("platform worker heartbeat unavailable", "worker", name)
			}
		}
	}
	// Prepare every worker before launching any goroutine so constructor failures
	// cannot leave partially started workers accessing released resources.
	tasks := []core.WorkerTask{}
	if deps.UserImports != nil {
		imports := &userfeature.ImportWorker{Service: deps.UserImports, Status: deps.Statuses["user-import"], Heartbeat: heartbeat("user-import"), LogError: deps.Logger.Error}
		tasks = append(tasks, core.WorkerTask{Name: "user-import", Run: imports.Start})
	}
	if deps.DQADB != nil && deps.DWHDB != nil {
		dqa := dataqualityfeature.NewScheduleWorker(dataqualityfeature.NewDQAStore(deps.DQADB), deps.DWHDB, time.Minute, deps.Logger.Error)
		tasks = append(tasks, core.WorkerTask{Name: "DQA scheduled run", Run: dqa.Start})
	}
	if deps.Announcements != nil {
		announcements := deps.Announcements
		tasks = append(tasks, core.WorkerTask{Name: "announcement-scheduler", Run: func(ctx context.Context) error {
			announcements.RunScheduledPublisher(ctx, announcementSchedulerInterval, func(err error) {
				deps.Logger.Error("scheduled announcement publishing failed", "error", err)
			})
			return ctx.Err()
		}})
	}
	if deps.ObservatoryDB != nil && deps.Config.SurveillanceTableImportInterval > 0 {
		tables := &surveillancefeature.TableImportWorker{
			Importer:  &surveillancefeature.TableImporter{DB: deps.ObservatoryDB},
			Interval:  deps.Config.SurveillanceTableImportInterval,
			Ready:     deps.ObservatoryReady,
			Heartbeat: heartbeat("surveillance-table-import"),
		}
		tasks = append(tasks, core.WorkerTask{Name: "surveillance-table-import", Run: tables.Start})
	}
	if secrets := platformfeature.NewEventSecrets(deps.Config.PlatformEventSigningKey); deps.PrimaryDB != nil && secrets != nil {
		events := &platformfeature.EventWorker{
			Store:     &platformfeature.PostgresRepository{DB: deps.PrimaryDB},
			Secrets:   secrets,
			Client:    platformfeature.NewEventClient(identityreconcile.PublicOnlyTransport(identityreconcile.AllowedPrivateHostsFromEnv(nil))),
			Interval:  5 * time.Second,
			Heartbeat: heartbeat("platform-events"),
			LogError:  deps.Logger.Error,
		}
		tasks = append(tasks, core.WorkerTask{Name: "platform-events", Run: events.Start})
		announcements := &platformfeature.AnnouncementEventWorker{
			Store:     &platformfeature.PostgresRepository{DB: deps.PrimaryDB},
			Resolve:   deps.ClientIDs,
			Interval:  30 * time.Second,
			Heartbeat: heartbeat("platform-announcement-events"),
			LogError:  deps.Logger.Error,
		}
		tasks = append(tasks, core.WorkerTask{Name: "platform-announcement-events", Run: announcements.Start})
	}
	document, err := worker.NewDocumentWorker(deps.ProcessRepository, deps.ImportService, 3*time.Second, deps.FileStorage, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("document worker: %w", err)
	}
	tasks = append(tasks, core.WorkerTask{Name: "document", Run: document.Start})
	email, err := worker.NewEmailWorker(deps.EmailRepository, deps.SMTPService, 3*time.Second, 20, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("email worker: %w", err)
	}
	email.SetStatus(deps.Statuses["email-outbox"])
	email.SetSentRetention(time.Duration(deps.Config.Email.OutboxSentRetentionDays) * 24 * time.Hour)
	email.SetHeartbeat(heartbeat("email-outbox"))
	tasks = append(tasks, core.WorkerTask{Name: "email-outbox", Run: email.Start})
	if deps.Notifications != nil && deps.Config != nil && deps.Config.Notification.RetentionDays > 0 {
		keep := time.Duration(deps.Config.Notification.RetentionDays) * 24 * time.Hour
		notifications := deps.Notifications
		tasks = append(tasks, core.WorkerTask{Name: "notification-retention", Run: func(ctx context.Context) error {
			notifications.RunNotificationRetention(ctx, keep, notificationRetentionInterval, func(deleted int64, err error) {
				if err != nil {
					deps.Logger.Error(fmt.Sprintf("old notification cleanup failed after deleting %d: %v", deleted, err))
					return
				}
				deps.Logger.Info(fmt.Sprintf("deleted %d notifications older than %d days", deleted, deps.Config.Notification.RetentionDays))
			})
			return ctx.Err()
		}})
	}
	if deps.AuditService != nil && deps.Config != nil && deps.Config.AuditLogRetentionDays > 0 {
		days := deps.Config.AuditLogRetentionDays
		audit := deps.AuditService
		tasks = append(tasks, core.WorkerTask{Name: "audit-retention", Run: func(ctx context.Context) error {
			audit.RunAuditRetention(ctx, time.Duration(days)*24*time.Hour, auditRetentionInterval, func(deleted int64, err error) {
				if err != nil {
					deps.Logger.Error(fmt.Sprintf("old audit log cleanup failed after deleting %d: %v", deleted, err))
					return
				}
				deps.Logger.Info(fmt.Sprintf("deleted %d audit log rows older than %d days", deleted, days))
			})
			return ctx.Err()
		}})
	}
	if deps.Config == nil || deps.Config.NotificationDelivery.WorkerEnabled {
		interval := 3 * time.Second
		batch := int32(20)
		if deps.Config != nil {
			interval = deps.Config.NotificationDelivery.WorkerInterval
			batch = deps.Config.NotificationDelivery.BatchSize
		}
		notification, err := worker.NewNotificationEmailDeliveryWorker(deps.NotificationDeliveryRepository, deps.EmailService, interval, batch, 3, deps.Logger)
		if err != nil {
			return nil, fmt.Errorf("notification email worker: %w", err)
		}
		notification.SetStatus(deps.Statuses["notification-email"])
		notification.SetHeartbeat(heartbeat("notification-email"))
		tasks = append(tasks, core.WorkerTask{Name: "notification-email", Run: notification.Start})
		if deps.SMSService != nil && deps.SMSService.Enabled() {
			sms, err := worker.NewNotificationSMSDeliveryWorker(deps.NotificationDeliveryRepository, deps.SMSService, interval, batch, 3, deps.Logger, deps.AuditService)
			if err != nil {
				return nil, fmt.Errorf("notification SMS worker: %w", err)
			}
			tasks = append(tasks, core.WorkerTask{Name: "notification-sms", Run: sms.Start})
		}
	}
	return core.StartWorkerGroup(ctx, tasks, deps.Logger.Error), nil
}
