package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/moh-sso-dashboard/internal/model"
	notificationAdmin "github.com/moh-sso-dashboard/internal/repository/notification_admin"
)

type fakeNotificationAdminRepo struct {
	rules      map[string]notificationAdmin.Rule
	stats      []notificationAdmin.TypeStat
	countSince int64
	listCalls  int
	deleted    []string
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

func (f *fakeNotificationAdminRepo) TypeStats(context.Context, time.Time) ([]notificationAdmin.TypeStat, error) {
	return f.stats, nil
}

func (f *fakeNotificationAdminRepo) CountSince(context.Context, string, time.Time) (int64, error) {
	return f.countSince, nil
}

func (f *fakeNotificationAdminRepo) Activity(context.Context, notificationAdmin.ActivityFilter) ([]notificationAdmin.ActivityRow, int64, error) {
	return nil, 0, nil
}

func (f *fakeNotificationAdminRepo) ChannelTotals(context.Context, time.Time) ([]notificationAdmin.ChannelTotal, error) {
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

	for seen, want := range map[int64]bool{1: false, 2: false, 3: true, 4: false} {
		repo.countSince = seen
		if got := svc.adminEmailAllowed(ctx, "TOKEN_REFRESH_FAILED"); got != want {
			t.Fatalf("after %d in the window: email=%v, want %v", seen, got, want)
		}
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
