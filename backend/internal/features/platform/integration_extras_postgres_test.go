package platform

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

func extrasTestDB(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("run make migrations-check for disposable PostgreSQL")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatal("test database must be a PostgreSQL URL")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	schema := "platform_extras_test_" + uuid.NewString()[:8]
	ctx := context.Background()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, name := range []string{
		"000002_create_notifications_schema.up.sql", "000006_create_announcements_schema.up.sql", "000020_create_email_outbox_schema.up.sql", "000024_create_schema_notification_deliveries.up.sql",
		"000026_create_system_rbac_schema.up.sql", "000027_extend_rbac_governance.up.sql", "000030_add_realm_role_system_roles.up.sql",
		"000033_extend_system_launch_behavior.up.sql", "000034_create_notification_preferences.up.sql", "000048_application_registry_lifecycle.up.sql",
		"000049_application_identities.up.sql", "000050_application_notifications.up.sql", "000051_platform_worker_health.up.sql",
		"000071_notification_preferences_email.up.sql", "000073_notification_audience.up.sql", "000081_platform_integration.up.sql", "000082_portal_event_secrets_and_announcements.up.sql",
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO ihp_systems (client_id,display_name,lifecycle_status,enabled,launch_url) VALUES ('clims','CLIMS','active',true,'https://clims.health.go.ug/'), ('other','Other','active',true,NULL), ('retired','Retired','retired',false,NULL)`); err != nil {
		t.Fatal(err)
	}
	return db, ctx
}

func extrasPrincipal(t *testing.T, ctx context.Context, repo *PostgresRepository, scopes ...string) Principal {
	t.Helper()
	token := validToken()
	token.Subject = uuid.NewString()
	token.Scope = strings.Join(append([]string{IdentityRead}, scopes...), " ")
	if _, err := repo.SaveIdentity(ctx, "clims", token.ClientID, "operator", IdentityInput{Subject: token.Subject, Scopes: append([]string{IdentityRead}, scopes...), Enabled: true, Reason: "Integration test"}); err != nil {
		t.Fatal(err)
	}
	p, err := repo.ResolveIdentity(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBroadcastPostgres(t *testing.T) {
	db, ctx := extrasTestDB(t)
	repo := &PostgresRepository{DB: db}
	p := extrasPrincipal(t, ctx, repo, NotificationsBroadcast)
	a, b, c := uuid.NewString(), uuid.NewString(), uuid.NewString()
	// a: defaults (email on, no SMS); b: email off, SMS on with a phone; c: SMS on but no phone.
	if _, err := db.ExecContext(ctx, `INSERT INTO notification_preferences (user_id,email_enabled,sms_enabled,phone_number) VALUES ($1,false,true,'+256700000001'),($2,true,true,NULL)`, b, c); err != nil {
		t.Fatal(err)
	}
	input := BroadcastInput{Title: "Lab closed", Message: "Use the regional lab.", Channels: []string{ChannelEmail, ChannelInApp, ChannelSMS}, Audience: BroadcastAudience{Roles: []string{"clims_lab"}}}
	recipients := []BroadcastRecipient{{UserID: a, Name: "Grace", Email: "grace@example.org"}, {UserID: b, Name: "Sarah", Email: "sarah@example.org"}, {UserID: c, Name: "Ruth"}}
	result, err := repo.Broadcast(ctx, p, "outbreak-1", input, recipients, 1)
	if err != nil {
		t.Fatal(err)
	}
	if result.Recipients != 3 || result.InApp != 3 || result.Email != 1 || result.SMS != 1 || result.Skipped != 1 || result.Replayed {
		t.Fatalf("result: %+v", result)
	}
	var bells, emails, sms int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM notifications WHERE audience LIKE 'user:%' AND target_role='application:clims'`).Scan(&bells); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE channel='email' AND recipient->>'email'='grace@example.org'), count(*) FILTER (WHERE channel='sms' AND recipient->>'phone'='+256700000001' AND payload->>'body'='Lab closed: Use the regional lab.') FROM notification_deliveries`).Scan(&emails, &sms); err != nil {
		t.Fatal(err)
	}
	if bells != 3 || emails != 1 || sms != 1 {
		t.Fatalf("bells %d emails %d sms %d", bells, emails, sms)
	}
	replay, err := repo.FindBroadcast(ctx, "clims", "outbreak-1", broadcastHash(input))
	if err != nil || replay.ID != result.ID || replay.Recipients != 3 {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	again, err := repo.Broadcast(ctx, p, "outbreak-1", input, recipients, 1)
	if err != nil || !again.Replayed || again.ID != result.ID {
		t.Fatalf("replay in transaction: %+v %v", again, err)
	}
	changed := input
	changed.Message = "Different"
	if _, err := repo.FindBroadcast(ctx, "clims", "outbreak-1", broadcastHash(changed)); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflict: %v", err)
	}
	// Email only: people who turned email off and have no in-app copy are not counted.
	emailOnly := BroadcastInput{Title: "t", Message: "m", Channels: []string{ChannelEmail}, Audience: input.Audience}
	r2, err := repo.Broadcast(ctx, p, "email-only", emailOnly, recipients, 0)
	if err != nil || r2.Recipients != 1 || r2.Email != 1 {
		t.Fatalf("email only: %+v %v", r2, err)
	}
	for i := 2; i < BroadcastsPerHour; i++ {
		if _, err := repo.Broadcast(ctx, p, "k-"+uuid.NewString()[:8], input, recipients[:1], 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.Broadcast(ctx, p, "over", input, recipients[:1], 0); !errors.Is(err, ErrBroadcastQuota) {
		t.Fatalf("quota: %v", err)
	}
	p.Scopes = []string{IdentityRead}
	if _, err := repo.Broadcast(ctx, p, "unscoped", input, recipients, 0); !errors.Is(err, ErrForbidden) {
		t.Fatalf("scope: %v", err)
	}
}

func TestStatusAndEventsPostgres(t *testing.T) {
	db, ctx := extrasTestDB(t)
	repo := &PostgresRepository{DB: db}
	p := extrasPrincipal(t, ctx, repo, StatusWrite, EventsSubscribe)

	if _, err := repo.ReportStatus(ctx, p, StatusInput{Status: StatusDegraded, Message: "Results delayed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ReportStatus(ctx, p, StatusInput{Status: StatusDown}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO ihp_application_status (application_client_id,status,reported_by,reported_at) VALUES ('other','operational','x',now()-interval '20 minutes'),('retired','down','x',now())`); err != nil {
		t.Fatal(err)
	}
	statuses, err := repo.ListApplicationStatuses(ctx)
	if err != nil || len(statuses) != 2 || statuses[0].ApplicationID != "clims" || statuses[0].Status != StatusDown || statuses[0].Message != "" || statuses[1].Status != StatusUnknown {
		t.Fatalf("statuses: %+v %v", statuses, err)
	}

	if _, err := repo.GetSubscription(ctx, "clims"); !errors.Is(err, ErrNoSubscription) {
		t.Fatalf("none yet: %v", err)
	}
	if _, err := repo.PutSubscription(ctx, p, SubscriptionInput{URL: "https://elsewhere.example/e", Events: []string{EventUserDisabled}}, "whsec_1"); !errors.Is(err, ErrCallbackURL) {
		t.Fatalf("other host: %v", err)
	}
	created, err := repo.PutSubscription(ctx, p, SubscriptionInput{URL: "https://clims.health.go.ug/portal/events", Events: []string{EventUserDisabled}}, "whsec_1")
	if err != nil || !created.Created || created.issuedSalt != "whsec_1" || created.Secret != "" {
		t.Fatalf("create: %+v %v", created, err)
	}
	changed, err := repo.PutSubscription(ctx, p, SubscriptionInput{URL: "https://clims.health.go.ug/portal/events", Events: []string{EventAccessChanged, EventUserDisabled}}, "whsec_2")
	if err != nil || changed.Created || changed.issuedSalt != "" {
		t.Fatalf("change keeps the secret hidden: %+v %v", changed, err)
	}
	var stored string
	if err := db.QueryRowContext(ctx, `SELECT secret_salt FROM ihp_application_event_subscriptions WHERE application_client_id='clims'`).Scan(&stored); err != nil || stored != "whsec_1" {
		t.Fatalf("secret kept: %s %v", stored, err)
	}
	rotated, err := repo.PutSubscription(ctx, p, SubscriptionInput{URL: "https://clims.health.go.ug/portal/events", Events: []string{EventAccessChanged, EventUserDisabled}, RotateSecret: true}, "whsec_3")
	if err != nil || rotated.issuedSalt != "whsec_3" {
		t.Fatalf("rotate: %+v %v", rotated, err)
	}

	user := uuid.NewString()
	// Only subscribed applications that want the event get a delivery.
	if err := repo.EnqueueEvent(ctx, EventUserDisabled, []string{"clims", "other"}, map[string]any{"userId": user}); err != nil {
		t.Fatal(err)
	}
	if err := repo.EnqueueEvent(ctx, EventUserEnabled, []string{"clims"}, map[string]any{"userId": user}); err != nil {
		t.Fatal(err)
	}
	due, err := repo.LeaseEventDeliveries(ctx, 10)
	if err != nil || len(due) != 1 || due[0].ApplicationID != "clims" || due[0].SecretSalt != "whsec_3" || due[0].Attempts != 1 || !strings.Contains(string(due[0].Payload), user) {
		t.Fatalf("lease: %+v %v", due, err)
	}
	if again, err := repo.LeaseEventDeliveries(ctx, 10); err != nil || len(again) != 0 {
		t.Fatalf("leased twice: %+v %v", again, err)
	}
	if err := repo.FinishEventDelivery(ctx, due[0], errors.New("callback answered 500")); err != nil {
		t.Fatal(err)
	}
	deliveries, err := repo.ListEventDeliveries(ctx, "clims")
	if err != nil || len(deliveries) != 1 || deliveries[0].Status != "pending" || deliveries[0].LastError != "callback answered 500" {
		t.Fatalf("retrying: %+v %v", deliveries, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_application_event_deliveries SET next_attempt_at=now()`); err != nil {
		t.Fatal(err)
	}
	due, err = repo.LeaseEventDeliveries(ctx, 10)
	if err != nil || len(due) != 1 || due[0].Attempts != 2 {
		t.Fatalf("second attempt: %+v %v", due, err)
	}
	if err := repo.FinishEventDelivery(ctx, due[0], nil); err != nil {
		t.Fatal(err)
	}
	deliveries, _ = repo.ListEventDeliveries(ctx, "clims")
	if deliveries[0].Status != "delivered" || deliveries[0].DeliveredAt == "" {
		t.Fatalf("delivered: %+v", deliveries[0])
	}
	failing := DueEventDelivery{ID: deliveries[0].ID, Attempts: MaxEventAttempts}
	if err := repo.FinishEventDelivery(ctx, failing, errors.New("gone")); err != nil {
		t.Fatal(err)
	}
	if deliveries, _ = repo.ListEventDeliveries(ctx, "clims"); deliveries[0].Status != "failed" {
		t.Fatalf("gave up: %+v", deliveries[0])
	}

	if err := repo.EnqueueEvent(ctx, EventAccessChanged, []string{"clims"}, map[string]any{"userId": user}); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteSubscription(ctx, p); err != nil {
		t.Fatal(err)
	}
	var pending int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM ihp_application_event_deliveries WHERE status='pending'`).Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("pending after delete: %d %v", pending, err)
	}
	if err := repo.DeleteSubscription(ctx, p); !errors.Is(err, ErrNoSubscription) {
		t.Fatalf("delete twice: %v", err)
	}
	if err := repo.PruneEventDeliveries(ctx, 0); err != nil {
		t.Fatal(err)
	}
}

func TestAnnouncementAndBatchEventsPostgres(t *testing.T) {
	db, ctx := extrasTestDB(t)
	repo := &PostgresRepository{DB: db}
	if _, err := db.ExecContext(ctx, `INSERT INTO ihp_application_event_subscriptions (application_client_id,url,events,secret_salt,created_by) VALUES
 ('clims','https://clims.health.go.ug/e','{announcement.published,user.access_changed}','s1','x'),
 ('other','https://other.example/e','{announcement.published}','s2','x')`); err != nil {
		t.Fatal(err)
	}
	creator := uuid.NewString()
	ids := map[string]string{}
	for _, row := range []struct{ name, status, audience, expires string }{
		{"everyone", "PUBLISHED", "ALL_USERS", "NULL"},
		{"systems", "PUBLISHED", "SPECIFIC_CLIENTS", "NULL"},
		{"roles", "PUBLISHED", "SPECIFIC_ROLES", "NULL"},
		{"draft", "DRAFT", "ALL_USERS", "NULL"},
		{"expired", "PUBLISHED", "ALL_USERS", "now() - interval '1 hour'"},
	} {
		var id string
		if err := db.QueryRowContext(ctx, `INSERT INTO announcements (title,message,summary,status,audience_type,created_by,published_at,expires_at)
 VALUES ($1,'Body','Short',$2::announcement_status,$3::announcement_audience_type,$4,now(),`+row.expires+`) RETURNING id::text`,
			row.name, row.status, row.audience, creator).Scan(&id); err != nil {
			t.Fatalf("%s: %v", row.name, err)
		}
		ids[row.name] = id
	}
	kcOther := uuid.NewString()
	if _, err := db.ExecContext(ctx, `INSERT INTO announcement_clients (announcement_id, client_id) VALUES ($1,$2)`, ids["systems"], kcOther); err != nil {
		t.Fatal(err)
	}
	resolve := func(_ context.Context, uuids []string) ([]string, error) {
		if len(uuids) == 1 && uuids[0] == kcOther {
			return []string{"other"}, nil
		}
		return nil, errors.New("unexpected clients")
	}
	n, err := repo.SendAnnouncementEvents(ctx, 50, resolve)
	if err != nil || n != 2 {
		t.Fatalf("sent: %d %v", n, err)
	}
	rows, err := db.QueryContext(ctx, `SELECT application_client_id, payload->'data'->>'title' FROM ihp_application_event_deliveries WHERE event_type='announcement.published' ORDER BY 2, 1`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var app, title string
		if err := rows.Scan(&app, &title); err != nil {
			t.Fatal(err)
		}
		got = append(got, title+":"+app)
	}
	rows.Close()
	if strings.Join(got, ",") != "everyone:clims,everyone:other,systems:other" {
		t.Fatalf("deliveries: %v", got)
	}
	if n, err := repo.SendAnnouncementEvents(ctx, 50, resolve); err != nil || n != 0 {
		t.Fatalf("sent twice: %d %v", n, err)
	}

	items := make([]map[string]any, 3)
	for i := range items {
		items[i] = map[string]any{"userId": uuid.NewString(), "groupId": "g1"}
	}
	if err := repo.EnqueueEvents(ctx, EventAccessChanged, []string{"clims", "other"}, items); err != nil {
		t.Fatal(err)
	}
	var batched int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM ihp_application_event_deliveries WHERE event_type='user.access_changed' AND application_client_id='clims'`).Scan(&batched); err != nil || batched != 3 {
		t.Fatalf("batched: %d %v", batched, err)
	}
}

// Connected-application sends follow people's notification preferences: no
// email to someone who turned email off, emails inside quiet hours wait until
// they end, and SMS only to confirmed phone numbers when that is required.
func TestApplicationSendsFollowPreferencesPostgres(t *testing.T) {
	db, ctx := extrasTestDB(t)
	zone := time.FixedZone("EAT", 3*60*60)
	repo := &PostgresRepository{DB: db, RequireVerifiedPhone: true, QuietHoursZone: zone}
	restore := quietHoursNow
	quietHoursNow = func() time.Time { return time.Date(2026, 12, 22, 23, 0, 0, 0, zone) }
	t.Cleanup(func() { quietHoursNow = restore })
	p := extrasPrincipal(t, ctx, repo, NotificationsWrite, NotificationsBroadcast)
	off, quiet, unverified, verified := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := db.ExecContext(ctx, `INSERT INTO notification_preferences (user_id,email,email_enabled,sms_enabled,phone_number,phone_verified,quiet_hours_start,quiet_hours_end) VALUES
 ($1,'off@example.org',false,false,NULL,false,NULL,NULL),
 ($2,'quiet@example.org',true,false,NULL,false,'22:00','06:00'),
 ($3,'unverified@example.org',true,true,'+256700000003',false,NULL,NULL),
 ($4,'verified@example.org',true,true,'+256700000004',true,NULL,NULL)`, off, quiet, unverified, verified); err != nil {
		t.Fatal(err)
	}
	delivery := func(notification string) (status string, scheduled sql.NullTime) {
		t.Helper()
		if err := db.QueryRowContext(ctx, `SELECT d.status, d.scheduled_at FROM ihp_application_notifications n JOIN notification_deliveries d ON d.id=n.delivery_id WHERE n.id=$1`, notification).Scan(&status, &scheduled); err != nil {
			t.Fatal(err)
		}
		return status, scheduled
	}
	submit := func(key, email string) string {
		t.Helper()
		input := NotificationInput{Title: "Result ready", Message: "Open CLIMS."}
		input.Recipient.Email = email
		result, err := repo.SubmitNotification(ctx, p, key, input)
		if err != nil {
			t.Fatal(err)
		}
		return result.ID
	}

	if status, _ := delivery(submit("off", "OFF@example.org")); status != "CANCELLED" {
		t.Fatalf("email to someone who turned email off: %s", status)
	}
	status, scheduled := delivery(submit("quiet", "quiet@example.org"))
	if want := time.Date(2026, 12, 23, 6, 0, 0, 0, zone); status != "PENDING" || !scheduled.Valid || !scheduled.Time.Equal(want) {
		t.Fatalf("email inside quiet hours: %s at %v, want PENDING at %v", status, scheduled, want)
	}
	if status, scheduled := delivery(submit("plain", "someone@example.org")); status != "PENDING" || scheduled.Valid {
		t.Fatalf("email to someone without preferences: %s at %v", status, scheduled)
	}

	input := BroadcastInput{Title: "Lab closed", Message: "Use the regional lab.", Channels: []string{ChannelEmail, ChannelSMS}, Audience: BroadcastAudience{Roles: []string{"clims_lab"}}}
	recipients := []BroadcastRecipient{{UserID: quiet, Email: "quiet@example.org"}, {UserID: unverified, Email: "unverified@example.org"}, {UserID: verified, Email: "verified@example.org"}}
	result, err := repo.Broadcast(ctx, p, "closure", input, recipients, 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.SMS != 1 || result.Email != 3 {
		t.Fatalf("broadcast: %+v, want SMS only to the confirmed number", result)
	}
	var phone string
	var quietHeld bool
	if err := db.QueryRowContext(ctx, `SELECT recipient->>'phone' FROM notification_deliveries WHERE channel='sms'`).Scan(&phone); err != nil || phone != "+256700000004" {
		t.Fatalf("sms went to %q (%v)", phone, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT scheduled_at IS NOT NULL FROM notification_deliveries WHERE channel='email' AND recipient->>'email'='quiet@example.org' AND payload ? 'broadcast_id'`).Scan(&quietHeld); err != nil || !quietHeld {
		t.Fatalf("broadcast email inside quiet hours was not held (%v)", err)
	}
}
