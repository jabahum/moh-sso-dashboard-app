package notification_preferences

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"sync"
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
	limits := SendLimits{ResendAfter: time.Minute, Window: time.Hour, MaxSends: 5}
	code := PhoneVerificationCode{UserID: user, PhoneNumber: "+256700000001", CodeHash: "hash",
		ExpiresAt: now.Add(10 * time.Minute), SentAt: now}
	if ok, err := codes.Reserve(ctx, code, limits); err != nil || !ok {
		t.Fatalf("first code: %v %v", ok, err)
	}
	if got, ok, err := codes.UseAttempt(ctx, user, 5); err != nil || !ok || got.Attempts != 1 || got.CodeHash != "hash" {
		t.Fatalf("attempt: %+v %v %v", got, ok, err)
	}
	got, err := codes.Get(ctx, user)
	if err != nil || got.Attempts != 1 || got.SendCount != 1 || !got.ExpiresAt.Equal(code.ExpiresAt) {
		t.Fatalf("stored code %+v %v", got, err)
	}
	// A new code after the resend wait starts its attempts again.
	code.SentAt = now.Add(2 * time.Minute)
	if ok, err := codes.Reserve(ctx, code, limits); err != nil || !ok {
		t.Fatalf("second code: %v %v", ok, err)
	}
	if got, _ := codes.Get(ctx, user); got.Attempts != 0 || got.SendCount != 2 {
		t.Fatalf("second code stored as %+v", got)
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

// The send limits and the wrong-code limit hold under parallel requests.
func TestPhoneVerificationLimitsHoldUnderParallelRequests(t *testing.T) {
	conn := migratedPreferencesDatabase(t)
	ctx := context.Background()
	codes := NewPhoneVerificationRepositoryForDB(conn)
	user := uuid.NewString()
	now := time.Now().UTC().Truncate(time.Second)
	limits := SendLimits{ResendAfter: time.Minute, Window: time.Hour, MaxSends: 5}
	code := PhoneVerificationCode{UserID: user, PhoneNumber: "+256700000001", CodeHash: "hash",
		ExpiresAt: now.Add(10 * time.Minute), SentAt: now}

	parallel := func(n int, try func() bool) int {
		var wg sync.WaitGroup
		var mu sync.Mutex
		won := 0
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if try() {
					mu.Lock()
					won++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		return won
	}
	sent := parallel(20, func() bool {
		ok, err := codes.Reserve(ctx, code, limits)
		if err != nil {
			t.Error(err)
		}
		return ok
	})
	if sent != 1 {
		t.Fatalf("%d codes sent at once, want 1", sent)
	}
	tries := parallel(20, func() bool {
		_, ok, err := codes.UseAttempt(ctx, user, 5)
		if err != nil {
			t.Error(err)
		}
		return ok
	})
	if tries != 5 {
		t.Fatalf("%d guesses allowed at once, want 5", tries)
	}
	// Past the resend wait, at most MaxSends codes within the window.
	for i := 1; i <= 6; i++ {
		code.SentAt = now.Add(time.Duration(i) * 2 * time.Minute)
		ok, err := codes.Reserve(ctx, code, limits)
		if err != nil {
			t.Fatal(err)
		}
		if want := i < 5; ok != want {
			t.Fatalf("send %d in the window: %v, want %v", i+1, ok, want)
		}
	}
	// A new window allows sends again.
	code.SentAt = now.Add(61 * time.Minute)
	if ok, err := codes.Reserve(ctx, code, limits); err != nil || !ok {
		t.Fatalf("send in a new window: %v %v", ok, err)
	}
	if got, _ := codes.Get(ctx, user); got.SendCount != 1 || !got.WindowStartedAt.Equal(code.SentAt) {
		t.Fatalf("new window stored as %+v", got)
	}
}
