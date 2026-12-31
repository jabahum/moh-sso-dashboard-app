package notification_preferences

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// A phone number is verified only while it is still the saved one, and
// changing the number clears the mark.
func TestPhoneVerificationMarksOnlyTheSavedNumber(t *testing.T) {
	conn := migratedPreferencesDatabase(t)
	ctx := context.Background()
	preferences := &repository{db: conn}
	codes := NewPhoneVerificationRepositoryForDB(conn)
	user := uuid.NewString()

	save := func(phone string) NotificationPreference {
		t.Helper()
		row, err := preferences.Upsert(ctx, UpsertNotificationPreferencesParams{UserID: user, SMSEnabled: true,
			PhoneNumber: sql.NullString{String: phone, Valid: true}})
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	save("+256700000001")

	if _, err := codes.Get(ctx, user); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("no code yet: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	code := PhoneVerificationCode{UserID: user, PhoneNumber: "+256700000001", CodeHash: "hash",
		ExpiresAt: now.Add(10 * time.Minute), SentAt: now, SendCount: 2, WindowStartedAt: now.Add(-time.Minute)}
	if err := codes.Save(ctx, code); err != nil {
		t.Fatal(err)
	}
	if err := codes.RecordFailedAttempt(ctx, user); err != nil {
		t.Fatal(err)
	}
	got, err := codes.Get(ctx, user)
	if err != nil || got.Attempts != 1 || got.SendCount != 2 || got.CodeHash != "hash" || !got.ExpiresAt.Equal(code.ExpiresAt) {
		t.Fatalf("stored code %+v %v", got, err)
	}
	// A new code starts its attempts again.
	if err := codes.Save(ctx, code); err != nil {
		t.Fatal(err)
	}
	if got, _ := codes.Get(ctx, user); got.Attempts != 0 {
		t.Fatalf("attempts not reset: %+v", got)
	}

	if ok, err := codes.MarkVerified(ctx, user, "+256700000999"); err != nil || ok {
		t.Fatalf("another number marked: %v %v", ok, err)
	}
	if ok, err := codes.MarkVerified(ctx, user, "+256700000001"); err != nil || !ok {
		t.Fatalf("saved number not marked: %v %v", ok, err)
	}
	if row, _ := preferences.GetByUserID(ctx, user); !row.PhoneVerified {
		t.Fatal("not verified")
	}
	if row := save("+256700000001"); !row.PhoneVerified {
		t.Fatal("saving the same number cleared verification")
	}
	if row := save("+256700000002"); row.PhoneVerified {
		t.Fatal("a new number kept the old verification")
	}
	if err := codes.Delete(ctx, user); err != nil {
		t.Fatal(err)
	}
	if _, err := codes.Get(ctx, user); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("code not deleted: %v", err)
	}
}

func migratedPreferencesDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run PostgreSQL notification preference tests")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatal("MOH_REGISTRY_TEST_DATABASE_URL must be a PostgreSQL URL")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	schema := "preferences_test_" + uuid.NewString()[:8]
	if _, err := admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	conn, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	files, err := filepath.Glob(filepath.Join("..", "..", "db", "migrations", "*.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", filepath.Base(file), err)
		}
	}
	return conn
}
