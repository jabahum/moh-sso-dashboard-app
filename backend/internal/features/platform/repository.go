package platform

import (
	"context"
	"time"
)

type Repository interface {
	Operations(context.Context, string) (ApplicationOperations, error)
	WorkerHealth(context.Context, time.Duration) ([]WorkerHealth, error)
	SubmitNotification(context.Context, Principal, string, NotificationInput) (NotificationStatus, error)
	GetNotification(context.Context, string, string) (NotificationStatus, error)
	RecordAuditEvents(context.Context, Principal, []AuditEventInput) (AuditEventsResult, error)
	UpsertTask(context.Context, Principal, TaskInput) (TaskStatus, error)
	ListUserTasks(context.Context, string, string) ([]UserTask, error)
	ResolveIdentity(context.Context, Token) (Principal, error)
	SaveIdentity(context.Context, string, string, string, IdentityInput) (Identity, error)
	// RemoveIdentity unbinds a machine client: application, client, actor, reason.
	RemoveIdentity(context.Context, string, string, string, string) error
	ListIdentities(context.Context, string) ([]Identity, error)
	UserAccess(context.Context, string, Token) (UserAccess, error)
	FindBroadcast(ctx context.Context, application, key, hash string) (BroadcastResult, error)
	Broadcast(ctx context.Context, p Principal, key string, input BroadcastInput, recipients []BroadcastRecipient, skipped int) (BroadcastResult, error)
	ReportStatus(context.Context, Principal, StatusInput) (ApplicationStatus, error)
	ListApplicationStatuses(context.Context) ([]ApplicationStatus, error)
	PutSubscription(ctx context.Context, p Principal, input SubscriptionInput, secret string) (Subscription, error)
	GetSubscription(ctx context.Context, application string) (Subscription, error)
	DeleteSubscription(context.Context, Principal) error
	ListEventDeliveries(ctx context.Context, application string) ([]EventDelivery, error)
}
