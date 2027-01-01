package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/model"
	notificationAdmin "github.com/moh-sso-dashboard/internal/repository/notification_admin"
)

type fakeNotificationAdminRepo struct {
	rules       map[string]notificationAdmin.Rule
	stats       []notificationAdmin.TypeStat
	countSince  int64
	countedType string
	emailQueued bool
	listCalls   int
	deleted     []string
	activity    []notificationAdmin.ActivityRow
}

func (f *fakeNotificationAdminRepo) ListRules(context.Context) ([]notificationAdmin.Rule, error) {
	f.listCalls++
	out := []notificationAdmin.Rule{}
	for _, rule := range f.rules {
		out = append(out, rule)
	}
	return out, nil
}

func (f *fakeNotificationAdminRepo) UpsertRule(_ context.Context, rule notificationAdmin.Rule) (notificationAdmin.Rule, error) {
	if f.rules == nil {
		f.rules = map[string]notificationAdmin.Rule{}
	}
	rule.UpdatedAt = time.Now()
	f.rules[rule.Type] = rule
	return rule, nil
}

func (f *fakeNotificationAdminRepo) DeleteRule(_ context.Context, notificationType string) error {
	f.deleted = append(f.deleted, notificationType)
	delete(f.rules, notificationType)
	return nil
}

func (f *fakeNotificationAdminRepo) TypeStats(context.Context, time.Time, time.Time) ([]notificationAdmin.TypeStat, error) {
	return f.stats, nil
}

func (f *fakeNotificationAdminRepo) CountSince(_ context.Context, notificationType string, _ time.Time) (int64, error) {
	f.countedType = notificationType
	return f.countSince, nil
}

func (f *fakeNotificationAdminRepo) AdminEmailQueuedSince(context.Context, string, string, time.Time) (bool, error) {
	return f.emailQueued, nil
}

func (f *fakeNotificationAdminRepo) Activity(context.Context, notificationAdmin.ActivityFilter) ([]notificationAdmin.ActivityRow, bool, error) {
	return f.activity, false, nil
}

func (f *fakeNotificationAdminRepo) ChannelTotals(context.Context, time.Time, time.Time) ([]notificationAdmin.ChannelTotal, error) {
	return []notificationAdmin.ChannelTotal{{Channel: "in_app", Total: 4, Sent: 1, Pending: 3, Stuck: 2}}, nil
}

func newRulesTestService(repo *fakeNotificationAdminRepo) *notificationsService {
	svc, _ := newPolicyTestService(nil)
	svc.SetAdminRepository(repo)
	return svc
}

func TestAdminRuleOverridesTheBuiltInEmailList(t *testing.T) {
	repo := &fakeNotificationAdminRepo{}
	svc := newRulesTestService(repo)
	ctx := context.Background()

	if svc.adminEmailAllowed(ctx, "SYSTEM_STARTUP") || !svc.adminEmailAllowed(ctx, string(model.BackupFailed)) {
		t.Fatal("without rules the built-in list applies")
	}

	if err := svc.UpdateNotificationRule(ctx, "system_startup", UpdateNotificationRuleInput{AdminEmail: "always"}, "admin"); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateNotificationRule(ctx, string(model.BackupFailed), UpdateNotificationRuleInput{AdminEmail: "off"}, "admin"); err != nil {
		t.Fatal(err)
	}
	if !svc.adminEmailAllowed(ctx, "SYSTEM_STARTUP") || svc.adminEmailAllowed(ctx, string(model.BackupFailed)) {
		t.Fatal("a saved rule takes effect at once")
	}
	if repo.rules["SYSTEM_STARTUP"].UpdatedBy != "admin" {
		t.Fatalf("who changed it is kept: %+v", repo.rules["SYSTEM_STARTUP"])
	}

	// Choosing the built-in rule again removes the override.
	if err := svc.UpdateNotificationRule(ctx, "SYSTEM_STARTUP", UpdateNotificationRuleInput{AdminEmail: "off"}, "admin"); err != nil {
		t.Fatal(err)
	}
	if _, ok := repo.rules["SYSTEM_STARTUP"]; ok {
		t.Fatal("the override should be gone")
	}

	// Tests are always sent.
	if !svc.adminEmailAllowed(ctx, "EMAIL_TEST") {
		t.Fatal("a test email must go out")
	}
}

func TestRepeatedRuleEmailsOnceWhenTheCountIsReached(t *testing.T) {
	repo := &fakeNotificationAdminRepo{}
	svc := newRulesTestService(repo)
	ctx := context.Background()
	if err := svc.UpdateNotificationRule(ctx, "TOKEN_REFRESH_FAILED", UpdateNotificationRuleInput{AdminEmail: "repeated", RepeatCount: 3, RepeatWindowMinutes: 60}, "admin"); err != nil {
		t.Fatal(err)
	}

	// The notification being sent is not stored yet: with 2 already in the
	// window it is the third.
	for _, step := range []struct {
		stored int64
		queued bool
		want   bool
	}{
		{stored: 0, want: false},
		{stored: 1, want: false},
		{stored: 2, want: true},
		// Two sent at once both see a count past the threshold: the one
		// that finds no admin email queued yet sends it.
		{stored: 4, want: true},
		{stored: 4, queued: true, want: false},
	} {
		repo.countSince, repo.emailQueued = step.stored, step.queued
		if got := svc.adminEmailAllowed(ctx, " token_refresh_failed "); got != step.want {
			t.Fatalf("%d stored, queued=%v: email=%v, want %v", step.stored, step.queued, got, step.want)
		}
		if repo.countedType != "TOKEN_REFRESH_FAILED" {
			t.Fatalf("counted type %q, want the normalized type", repo.countedType)
		}
	}
}

func TestRepeatedRuleEmailsOncePerWindowAcrossReplicas(t *testing.T) {
	counter := newFakeCounter()
	repo := &fakeNotificationAdminRepo{rules: map[string]notificationAdmin.Rule{
		"TOKEN_REFRESH_FAILED": {Type: "TOKEN_REFRESH_FAILED", AdminEmail: AdminEmailRepeated, RepeatCount: 3, RepeatWindowMinutes: 60},
	}}
	// Every replica sees the same stored count and no admin email queued yet,
	// as when they send at the same moment; only one takes the email.
	repo.countSince = 5
	emails := 0
	for i := 0; i < 3; i++ {
		cfg := &config.Config{}
		cfg.Notification.SystemAdminEmail = testAdminEmail
		svc := NewNotificationsService(cfg, &fakeNotificationsRepo{}, &fakeNotificationDeliveryRepo{}, nil, counter).(*notificationsService)
		svc.SetAdminRepository(repo)
		if svc.adminEmailAllowed(context.Background(), "TOKEN_REFRESH_FAILED") {
			emails++
		}
	}
	if emails != 1 {
		t.Fatalf("want one admin email across the replicas, got %d", emails)
	}
}

func TestRulesAreCachedBetweenNotifications(t *testing.T) {
	repo := &fakeNotificationAdminRepo{}
	svc := newRulesTestService(repo)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		svc.adminEmailAllowed(ctx, "SYSTEM_STARTUP")
	}
	if repo.listCalls != 1 {
		t.Fatalf("rules loaded %d times, want 1", repo.listCalls)
	}
}

func TestUpdateNotificationRuleRejectsBadInput(t *testing.T) {
	svc := newRulesTestService(&fakeNotificationAdminRepo{})
	ctx := context.Background()
	for _, input := range []UpdateNotificationRuleInput{
		{AdminEmail: "loudly"},
		{AdminEmail: "repeated", RepeatCount: 1, RepeatWindowMinutes: 60},
		{AdminEmail: "repeated", RepeatCount: 3, RepeatWindowMinutes: 20000},
	} {
		if err := svc.UpdateNotificationRule(ctx, "SYSTEM_STARTUP", input, "admin"); !errors.Is(err, ErrInvalidNotificationRule) {
			t.Fatalf("%+v: want ErrInvalidNotificationRule, got %v", input, err)
		}
	}
	if err := svc.UpdateNotificationRule(ctx, " ", UpdateNotificationRuleInput{AdminEmail: "off"}, "admin"); !errors.Is(err, ErrInvalidNotificationRule) {
		t.Fatalf("blank type: %v", err)
	}
}

func TestListNotificationRulesMergesVolumeDefaultsAndOverrides(t *testing.T) {
	last := time.Now().Add(-time.Hour)
	repo := &fakeNotificationAdminRepo{
		stats: []notificationAdmin.TypeStat{
			{Type: "SYSTEM_STARTUP", Since: 12, LastAt: last, LatestTitle: "System started", LatestSeverity: "INFO"},
			{Type: "DOCUMENT_CREATED", Since: 4, LastAt: last, LatestTitle: "Document uploaded", LatestSeverity: "info"},
			{Type: "USER_CREATED", Since: 2, LastAt: last, LatestTitle: "System notification", LatestSeverity: "info"},
		},
		rules: map[string]notificationAdmin.Rule{
			"DOCUMENT_CREATED": {Type: "DOCUMENT_CREATED", AdminEmail: "always", RepeatCount: 3, RepeatWindowMinutes: 60, UpdatedBy: "jdoe"},
		},
	}
	svc := newRulesTestService(repo)

	rules, err := svc.ListNotificationRules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rules[0].Type != "SYSTEM_STARTUP" || rules[0].LastWeek != 12 || rules[0].AdminEmail != "off" || rules[0].Category != "System event" || rules[0].Severity != "info" {
		t.Fatalf("busiest first, with its built-in rule: %+v", rules[0])
	}
	doc := rules[1]
	if doc.Label != "Document uploaded" || doc.AdminEmail != "always" || doc.SuggestedAdminEmail != "off" || !doc.Customized || doc.UpdatedBy != "jdoe" || doc.Category != "Documents" {
		t.Fatalf("an override shows next to the suggestion: %+v", doc)
	}

	if rules[2].Type != "USER_CREATED" || rules[2].Label != "User created" {
		t.Fatalf("a generic title becomes the type in words: %+v", rules[2])
	}

	var accountRequests *NotificationRule
	for i := range rules {
		if rules[i].Type == string(model.AccountRequested) {
			accountRequests = &rules[i]
		}
	}
	if accountRequests == nil || !accountRequests.ActionNeeded || accountRequests.AdminEmail != "always" || accountRequests.Category != "Access requests" {
		t.Fatalf("types emailed by default are listed even when unseen: %+v", accountRequests)
	}
}

func TestResetNotificationRulesRemovesOverrides(t *testing.T) {
	repo := &fakeNotificationAdminRepo{rules: map[string]notificationAdmin.Rule{
		"SYSTEM_STARTUP": {Type: "SYSTEM_STARTUP", AdminEmail: "always"},
	}}
	svc := newRulesTestService(repo)
	if err := svc.ResetNotificationRules(context.Background(), []string{"system_startup", ""}); err != nil {
		t.Fatal(err)
	}
	if len(repo.rules) != 0 || len(repo.deleted) != 1 {
		t.Fatalf("rules %+v deleted %v", repo.rules, repo.deleted)
	}
}

func TestListNotificationChannelsReportsSetupWithoutSecrets(t *testing.T) {
	svc := newRulesTestService(&fakeNotificationAdminRepo{})
	svc.cfg.SMTP.Host = "smtp.example.org"
	svc.cfg.SMTP.Password = "secret-value"
	svc.cfg.SMTP.FromEmail = "noreply@example.org"

	channels, err := svc.ListNotificationChannels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byChannel := map[string]NotificationChannelStatus{}
	for _, channel := range channels {
		byChannel[channel.Channel] = channel
		for _, value := range channel.Details {
			if value == "secret-value" {
				t.Fatal("a secret leaked into channel details")
			}
		}
	}
	if !byChannel["email"].Configured || byChannel["email"].Details["Sent from"] != "noreply@example.org" {
		t.Fatalf("email %+v", byChannel["email"])
	}
	if byChannel["sms"].Configured || byChannel["webhook"].Configured {
		t.Fatal("SMS is off and webhooks are not set up")
	}
	if byChannel["in_app"].Stuck != 2 || byChannel["in_app"].Pending != 3 {
		t.Fatalf("in-app totals %+v", byChannel["in_app"])
	}
}

func TestQueueTestEmailSendsToTheGivenAddress(t *testing.T) {
	svc, deliveries := newPolicyTestService(nil)
	if _, err := svc.QueueTestEmail(context.Background(), "not-an-address"); err == nil {
		t.Fatal("an address is required")
	}
	if _, err := svc.QueueTestEmail(context.Background(), testAdminEmail); err != nil {
		t.Fatal(err)
	}
	var emails int
	for _, d := range deliveries.created {
		if d.Channel == string(model.NotificationChannelEmail) {
			emails++
		}
	}
	if emails != 1 {
		t.Fatalf("want one test email even to the admin address, got %d", emails)
	}
}

func TestActivityGivesChannelCountsAndSingleDeliveries(t *testing.T) {
	single := uuid.New()
	repo := &fakeNotificationAdminRepo{activity: []notificationAdmin.ActivityRow{{
		NotificationID: uuid.New(), Type: "ANNOUNCEMENT_PUBLISHED", Title: "News", Recipient: "role:admin", Count: 1,
		Channels: []notificationAdmin.ActivityChannel{
			{Channel: "email", Total: 1200, Sent: 1100, Failed: 3, Waiting: 97},
			{Channel: "sms", Total: 40, Sent: 38, Waiting: 2},
			{Channel: "in_app", Total: 1, Sent: 1, DeliveryID: uuid.NullUUID{UUID: single, Valid: true}, Status: "SENT", Outcome: "SENT", Attempts: 0, MaxAttempts: 1},
		},
	}}}
	svc := newRulesTestService(repo)
	page, err := svc.ListNotificationActivity(context.Background(), NotificationActivityFilter{Limit: 50})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("%+v %v", page, err)
	}
	item := page.Items[0]
	if item.Recipient != "" || item.RecipientRole != "admin" {
		t.Fatalf("recipient %+v", item)
	}
	byChannel := map[string]NotificationActivityDelivery{}
	for _, d := range item.Deliveries {
		byChannel[d.Channel] = d
	}
	if d := byChannel["email"]; d.ID != nil || d.Outcome != "FAILED" || d.Count != 1200 || d.Failed != 3 || d.Status != "" {
		t.Fatalf("email summary %+v", d)
	}
	if d := byChannel["sms"]; d.Outcome != "PENDING" || d.Waiting != 2 {
		t.Fatalf("sms summary %+v", d)
	}
	if d := byChannel["in_app"]; d.ID == nil || *d.ID != single || d.Status != "SENT" || d.Outcome != "SENT" || d.MaxAttempts != 1 {
		t.Fatalf("single in-app delivery %+v", d)
	}
}
