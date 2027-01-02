package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

func TestPlatformPostgres(t *testing.T) {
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
	defer admin.Close()
	schema := "platform_test_" + uuid.NewString()[:8]
	ctx := context.Background()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, name := range []string{"000002_create_notifications_schema.up.sql", "000020_create_email_outbox_schema.up.sql", "000024_create_schema_notification_deliveries.up.sql", "000026_create_system_rbac_schema.up.sql", "000027_extend_rbac_governance.up.sql", "000030_add_realm_role_system_roles.up.sql", "000033_extend_system_launch_behavior.up.sql", "000034_create_notification_preferences.up.sql", "000048_application_registry_lifecycle.up.sql", "000049_application_identities.up.sql", "000050_application_notifications.up.sql", "000051_platform_worker_health.up.sql", "000071_notification_preferences_email.up.sql", "000073_notification_audience.up.sql"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	repo := &PostgresRepository{DB: db}
	for _, app := range []string{"pilot", "other", "blocked"} {
		if _, err := db.ExecContext(ctx, `INSERT INTO ihp_systems (client_id,display_name,lifecycle_status,enabled) VALUES ($1,$1,'active',true)`, app); err != nil {
			t.Fatal(err)
		}
	}
	token := validToken()
	token.Subject = uuid.NewString()
	token.Scope = "identity:read notifications:write notifications:read"
	input := IdentityInput{Subject: token.Subject, Scopes: []string{IdentityRead, NotificationsWrite, NotificationsRead}, Enabled: true, Reason: "Integration test"}
	if _, err := repo.SaveIdentity(ctx, "pilot", token.ClientID, "operator", input); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveIdentity(ctx, "other", token.ClientID, "operator", input); !errors.Is(err, ErrForbidden) {
		t.Fatalf("binding reassigned: %v", err)
	}
	listed, err := repo.ListIdentities(ctx, "pilot")
	if err != nil || len(listed) != 1 || listed[0].ClientID != token.ClientID || listed[0].Subject != token.Subject ||
		!listed[0].Enabled || len(listed[0].Scopes) != 3 {
		t.Fatalf("ListIdentities(pilot) = %+v, %v", listed, err)
	}
	if other, err := repo.ListIdentities(ctx, "other"); err != nil || len(other) != 0 || other == nil {
		t.Fatalf("ListIdentities(other) = %#v, %v (want an empty, non-nil list)", other, err)
	}
	p, err := repo.ResolveIdentity(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	wrong := token
	wrong.Subject = uuid.NewString()
	if _, err := repo.ResolveIdentity(ctx, wrong); !errors.Is(err, ErrForbidden) {
		t.Fatalf("wrong subject: %v", err)
	}
	if _, err := repo.UserAccess(ctx, "pilot", token); !errors.Is(err, ErrForbidden) {
		t.Fatalf("machine used as interactive user: %v", err)
	}
	// Concurrent retries create one notification, delivery, application request and audit.
	var wg sync.WaitGroup
	ids := make(chan string, 10)
	errs := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := repo.SubmitNotification(ctx, p, "same-key", validNotification())
			if err != nil {
				errs <- err
				return
			}
			ids <- result.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	var id string
	for value := range ids {
		if id != "" && id != value {
			t.Fatal("duplicate queue records")
		}
		id = value
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM notifications WHERE target_role='application:pilot'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("queue count=%d err=%v", count, err)
	}
	// Without a matching portal account the notification is email only.
	var audience string
	if err := db.QueryRowContext(ctx, `SELECT audience FROM notifications WHERE target_role='application:pilot'`).Scan(&audience); err != nil || audience != "" {
		t.Fatalf("audience without an account=%q err=%v", audience, err)
	}
	// With one it also reaches that person's bell.
	known := validNotification()
	known.RecipientUserID = "11111111-1111-4111-8111-111111111111"
	if _, err := repo.SubmitNotification(ctx, p, "known-recipient", known); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT n.audience FROM notifications n JOIN ihp_application_notifications a ON a.notification_id=n.id WHERE a.idempotency_key='known-recipient'`).Scan(&audience); err != nil || audience != "user:11111111-1111-4111-8111-111111111111" {
		t.Fatalf("audience with an account=%q err=%v", audience, err)
	}
	// Remove it again so the quota and metrics checks below count as before.
	if _, err := db.ExecContext(ctx, `WITH gone AS (DELETE FROM ihp_application_notifications WHERE idempotency_key='known-recipient' RETURNING notification_id)
 DELETE FROM notifications WHERE id IN (SELECT notification_id FROM gone)`); err != nil {
		t.Fatal(err)
	}
	changed := validNotification()
	changed.Message = "different"
	if _, err := repo.SubmitNotification(ctx, p, "same-key", changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatal(err)
	}
	if _, err := repo.GetNotification(ctx, "other", id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("cross-app read: %v", err)
	}
	// Track the existing email outbox's actual status rather than the worker handoff.
	var deliveryID, notificationID string
	if err := db.QueryRowContext(ctx, `SELECT delivery_id::text,notification_id::text FROM ihp_application_notifications WHERE id=$1`, id).Scan(&deliveryID, &notificationID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE notification_deliveries SET status='SENT' WHERE id=$1`, deliveryID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO email_outbox(to_addresses,subject,status,metadata) VALUES ('[]','Pilot','RETRY',jsonb_build_object('delivery_id',$1::text))`, deliveryID); err != nil {
		t.Fatal(err)
	}
	status, err := repo.GetNotification(ctx, "pilot", id)
	if err != nil || status.Status != "RETRY" {
		t.Fatalf("handoff mistaken for delivery: %+v %v", status, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE email_outbox SET status='SENT'`); err != nil {
		t.Fatal(err)
	}
	status, err = repo.GetNotification(ctx, "pilot", id)
	if err != nil || status.Status != "SENT" {
		t.Fatal(status, err)
	}
	// Suspension gates both authentication and already-authenticated submissions.
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET lifecycle_status='suspended' WHERE client_id='pilot'`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ResolveIdentity(ctx, token); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := repo.SubmitNotification(ctx, p, "suspended", validNotification()); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET lifecycle_status='active',enabled=true WHERE client_id='pilot'`); err != nil {
		t.Fatal(err)
	}
	input.Enabled = false
	if _, err := repo.SaveIdentity(ctx, "pilot", token.ClientID, "operator", input); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ResolveIdentity(ctx, token); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	input.Enabled = true
	if _, err := repo.SaveIdentity(ctx, "pilot", token.ClientID, "operator", input); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO ihp_application_notifications(application_client_id,idempotency_key,request_hash,created_by) SELECT 'pilot','quota-'||i,'hash','test' FROM generate_series(1,59) i`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SubmitNotification(ctx, p, "over-quota", validNotification()); !errors.Is(err, ErrQuota) {
		t.Fatal(err)
	}
	replay, err := repo.SubmitNotification(ctx, p, "same-key", validNotification())
	if err != nil || !replay.Replayed {
		t.Fatalf("quota blocked safe replay: %+v %v", replay, err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM notifications WHERE id=$1`, notificationID); err != nil {
		t.Fatal(err)
	}
	replay, err = repo.SubmitNotification(ctx, p, "same-key", validNotification())
	if err != nil || replay.Status != "EXPIRED" || !replay.Replayed {
		t.Fatalf("cleanup recreated delivery: %+v %v", replay, err)
	}
	// Operational metrics and worker health are real database projections, not synthetic uptime.
	health, err := repo.WorkerHealth(ctx, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(health) != 2 || health[0].Healthy || health[1].Healthy {
		t.Fatal("missing workers reported healthy")
	}
	for _, name := range []string{"notification-email", "email-outbox"} {
		if err := repo.RecordWorkerHeartbeat(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	health, err = repo.WorkerHealth(ctx, 2*time.Minute)
	if err != nil || !health[0].Healthy || !health[1].Healthy {
		t.Fatal(health, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_platform_worker_heartbeats SET last_seen=now()-interval '1 hour' WHERE worker_name='email-outbox'`); err != nil {
		t.Fatal(err)
	}
	health, err = repo.WorkerHealth(ctx, 2*time.Minute)
	if err != nil || health[0].Healthy {
		t.Fatal("stalled worker reported healthy", err)
	}
	metrics, err := repo.Operations(ctx, "pilot")
	if err != nil || metrics.Requests24Hours != 60 || metrics.StatusCounts24Hours["EXPIRED"] != 60 {
		t.Fatal(metrics, err)
	}
	otherMetrics, err := repo.Operations(ctx, "other")
	if err != nil || otherMetrics.Requests24Hours != 0 {
		t.Fatal("operations leaked another application", err)
	}
	// External users receive only their application's roles/permissions, and lose access on suspension.
	if _, err := db.ExecContext(ctx, `INSERT INTO ihp_system_roles(system_id,role_name) SELECT id,'viewer' FROM ihp_systems WHERE client_id='pilot'; INSERT INTO ihp_system_access_roles(system_id,role_name) SELECT id,'viewer' FROM ihp_systems WHERE client_id='pilot'; INSERT INTO ihp_permissions(permission_key) VALUES ('pilot:read'); INSERT INTO ihp_system_role_permissions(system_role_id,permission_id) SELECT r.id,p.id FROM ihp_system_roles r CROSS JOIN ihp_permissions p WHERE r.role_name='viewer' AND p.permission_key='pilot:read'`); err != nil {
		t.Fatal(err)
	}
	user := Token{ClientID: "pilot", Subject: uuid.NewString()}
	if err := json.Unmarshal([]byte(`{"resource_access":{"pilot":{"roles":["viewer"]}}}`), &user); err != nil {
		t.Fatal(err)
	}
	access, err := repo.UserAccess(ctx, "pilot", user)
	if err != nil || len(access.Permissions) != 1 || access.Permissions[0] != "pilot:read" {
		t.Fatal(access, err)
	}
	if _, err := repo.UserAccess(ctx, "other", user); !errors.Is(err, ErrForbidden) {
		t.Fatal("cross-application user decision accepted", err)
	}
	// A hosted module's browser client counts only when the active manifest declares it,
	// and never when it is another registered application's client.
	module := user
	module.ClientID = "pilot-portal"
	if _, err := repo.UserAccess(ctx, "pilot", module); !errors.Is(err, ErrForbidden) {
		t.Fatal("undeclared module client accepted", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET metadata = jsonb_build_object('applicationManifest', '{"spec":{"launch":{"mode":"microfrontend","config":{"keycloakClientId":"pilot-portal"}}}}'::jsonb) WHERE client_id='pilot'; UPDATE ihp_systems SET lifecycle_status='active', enabled=true WHERE client_id='pilot'`); err != nil {
		t.Fatal(err)
	}
	if access, err := repo.UserAccess(ctx, "pilot", module); err != nil || access.Subject != module.Subject || len(access.Roles) != 1 {
		t.Fatal("declared module client refused", access, err)
	}
	if _, err := repo.UserAccess(ctx, "other", module); !errors.Is(err, ErrForbidden) {
		t.Fatal("module client accepted for another application", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET metadata = jsonb_set(metadata, '{applicationManifest,spec,launch,config,keycloakClientId}', '"other"') WHERE client_id='pilot'; UPDATE ihp_systems SET lifecycle_status='active', enabled=true WHERE client_id='pilot'`); err != nil {
		t.Fatal(err)
	}
	impostor := user
	impostor.ClientID = "other"
	if _, err := repo.UserAccess(ctx, "pilot", impostor); !errors.Is(err, ErrForbidden) {
		t.Fatal("another application's client accepted as a module client", err)
	}
	// A phone app's public client counts only when the active manifest lists it
	// under spec.mobile.clients, and never when it is another registered
	// application's client or another application lists it too.
	phone := user
	phone.ClientID = "pilot-mobile"
	if _, err := repo.UserAccess(ctx, "pilot", phone); !errors.Is(err, ErrForbidden) {
		t.Fatal("undeclared mobile client accepted", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET metadata = jsonb_set(metadata, '{applicationManifest,spec,mobile}', '{"clients":[{"keycloakClientId":"pilot-mobile","platforms":["android","ios"]},{"keycloakClientId":"other","platforms":["android"]}]}') WHERE client_id='pilot'; UPDATE ihp_systems SET lifecycle_status='active', enabled=true WHERE client_id='pilot'`); err != nil {
		t.Fatal(err)
	}
	if access, err := repo.UserAccess(ctx, "pilot", phone); err != nil || access.Subject != phone.Subject || len(access.Roles) != 1 {
		t.Fatal("declared mobile client refused", access, err)
	}
	if _, err := repo.UserAccess(ctx, "other", phone); !errors.Is(err, ErrForbidden) {
		t.Fatal("mobile client accepted for another application", err)
	}
	unrelated := user
	unrelated.ClientID = "unrelated-mobile"
	if _, err := repo.UserAccess(ctx, "pilot", unrelated); !errors.Is(err, ErrForbidden) {
		t.Fatal("unrelated client accepted", err)
	}
	if _, err := repo.UserAccess(ctx, "pilot", impostor); !errors.Is(err, ErrForbidden) {
		t.Fatal("another application's client accepted as a mobile client", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET metadata = metadata || '{"applicationManifest":{"spec":{"mobile":{"clients":[{"keycloakClientId":"pilot-mobile","platforms":["ios"]}]}}}}'::jsonb WHERE client_id='other'`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UserAccess(ctx, "pilot", phone); !errors.Is(err, ErrForbidden) {
		t.Fatal("mobile client listed by two applications accepted", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET metadata = metadata - 'applicationManifest' WHERE client_id='other'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET lifecycle_status='suspended' WHERE client_id='pilot'`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UserAccess(ctx, "pilot", phone); !errors.Is(err, ErrForbidden) {
		t.Fatal("suspended application's mobile access persisted", err)
	}
	if _, err := repo.UserAccess(ctx, "pilot", user); !errors.Is(err, ErrForbidden) {
		t.Fatal("suspended application's user access persisted", err)
	}
	// Queue inserts roll back if their required audit cannot be written.
	blocked := token
	blocked.ClientID = "blocked-service"
	blocked.Username = "service-account-blocked-service"
	if _, err := repo.SaveIdentity(ctx, "blocked", blocked.ClientID, "operator", input); err != nil {
		t.Fatal(err)
	}
	bp, err := repo.ResolveIdentity(ctx, blocked)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE ihp_rbac_audit_events ADD CONSTRAINT reject_blocked_queue_audit CHECK (action <> 'application.notification.queued' OR system_client_id <> 'blocked')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SubmitNotification(ctx, bp, "audit-failure", validNotification()); err == nil {
		t.Fatal("audit failure ignored")
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM notifications WHERE target_role='application:blocked'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial queue mutation: %d %v", count, err)
	}
}
