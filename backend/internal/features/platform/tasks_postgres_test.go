package platform

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

func TestTasksPostgres(t *testing.T) {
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
	schema := "platform_tasks_test_" + uuid.NewString()[:8]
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
	for _, name := range []string{"000026_create_system_rbac_schema.up.sql", "000027_extend_rbac_governance.up.sql", "000030_add_realm_role_system_roles.up.sql", "000033_extend_system_launch_behavior.up.sql", "000048_application_registry_lifecycle.up.sql", "000049_application_identities.up.sql", "000079_application_tasks.up.sql"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	repo := &PostgresRepository{DB: db}
	if _, err := db.ExecContext(ctx, `INSERT INTO ihp_systems (client_id,display_name,lifecycle_status,enabled,launch_url) VALUES ('clims','CLIMS','active',true,'https://clims.health.go.ug/'), ('other','Other','active',true,NULL)`); err != nil {
		t.Fatal(err)
	}
	token := validToken()
	token.Subject = uuid.NewString()
	token.Scope = "identity:read tasks:write"
	if _, err := repo.SaveIdentity(ctx, "clims", token.ClientID, "operator", IdentityInput{Subject: token.Subject, Scopes: []string{IdentityRead, TasksWrite}, Enabled: true, Reason: "Integration test"}); err != nil {
		t.Fatal(err)
	}
	p, err := repo.ResolveIdentity(ctx, token)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Second)
	person := uuid.NewString()
	task := func(id string, at time.Time, mutate func(*TaskInput)) TaskInput {
		in := TaskInput{ID: id, Assignee: TaskAssigneeInput{UserID: person}, Title: "Approve " + id,
			URL: "https://clims.health.go.ug/r/" + id, Status: TaskOpen, UpdatedAt: at.Format(time.RFC3339)}
		if mutate != nil {
			mutate(&in)
		}
		if err := normalizeTask(&in, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return in
	}

	created, err := repo.UpsertTask(ctx, p, task("a", now, func(in *TaskInput) { in.DueAt = now.Add(72 * time.Hour).Format(time.RFC3339) }))
	if err != nil || !created.Created || created.Stale || created.Status != TaskOpen || created.AssigneeUserID != person {
		t.Fatalf("create: %+v, %v", created, err)
	}
	if _, err := repo.UpsertTask(ctx, p, task("b", now, func(in *TaskInput) { in.Priority = TaskHigh })); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpsertTask(ctx, p, task("c", now, func(in *TaskInput) { in.DueAt = now.Add(24 * time.Hour).Format(time.RFC3339) })); err != nil {
		t.Fatal(err)
	}
	open, err := repo.ListUserTasks(ctx, person, TaskOpen)
	if err != nil || len(open) != 3 {
		t.Fatalf("open: %+v, %v", open, err)
	}
	// High priority first, then the soonest due date.
	if open[0].ID != "b" || open[1].ID != "c" || open[2].ID != "a" || open[0].Application.Name != "CLIMS" {
		t.Fatalf("order: %s %s %s (%s)", open[0].ID, open[1].ID, open[2].ID, open[0].Application.Name)
	}

	// Done, then an older "open" update arriving late, which must not reopen it.
	done, err := repo.UpsertTask(ctx, p, task("a", now.Add(time.Minute), func(in *TaskInput) { in.Status = TaskDone }))
	if err != nil || done.Created || done.Status != TaskDone {
		t.Fatalf("done: %+v, %v", done, err)
	}
	late, err := repo.UpsertTask(ctx, p, task("a", now, nil))
	if err != nil || !late.Stale || late.Status != TaskDone {
		t.Fatalf("late update: %+v, %v", late, err)
	}
	finished, err := repo.ListUserTasks(ctx, person, TaskDone)
	if err != nil || len(finished) != 1 || finished[0].ID != "a" {
		t.Fatalf("done list: %+v, %v", finished, err)
	}
	if open, _ := repo.ListUserTasks(ctx, person, TaskOpen); len(open) != 2 {
		t.Fatalf("open after done: %d", len(open))
	}

	// Reassigning moves the task to the new person's list.
	other := uuid.NewString()
	if _, err := repo.UpsertTask(ctx, p, task("c", now.Add(2*time.Minute), func(in *TaskInput) { in.Assignee.UserID = other })); err != nil {
		t.Fatal(err)
	}
	if theirs, _ := repo.ListUserTasks(ctx, other, TaskOpen); len(theirs) != 1 || theirs[0].ID != "c" {
		t.Fatalf("reassigned: %+v", theirs)
	}

	// A link off the application's registered address is refused.
	if _, err := repo.UpsertTask(ctx, p, task("d", now, func(in *TaskInput) { in.URL = "https://evil.example/r/d" })); !errors.Is(err, ErrTaskURL) {
		t.Fatalf("foreign link: %v", err)
	}

	// A suspended application's tasks leave the list, and it can't write.
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET lifecycle_status='suspended' WHERE client_id='clims'`); err != nil {
		t.Fatal(err)
	}
	if open, _ := repo.ListUserTasks(ctx, person, TaskOpen); len(open) != 0 {
		t.Fatalf("suspended application's tasks listed: %d", len(open))
	}
	if _, err := repo.UpsertTask(ctx, p, task("e", now, nil)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("suspended application wrote: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET lifecycle_status='active' WHERE client_id='clims'`); err != nil {
		t.Fatal(err)
	}

	// Without tasks:write in the token or the binding, writes are refused.
	narrow := p
	narrow.Scopes = []string{IdentityRead}
	if _, err := repo.UpsertTask(ctx, narrow, task("f", now, nil)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("without scope: %v", err)
	}
}
