package bootstrap

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

// Two replicas starting together: the first runs the sync, the second waits
// for it and then skips its own.
func TestStartupSyncLockLetsOneReplicaRunIt(t *testing.T) {
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run PostgreSQL tests")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	releaseFirst, ranElsewhere, err := takeStartupSyncLock(ctx, db)
	if err != nil || ranElsewhere {
		t.Fatalf("first replica: ranElsewhere=%v err=%v", ranElsewhere, err)
	}
	second := make(chan bool, 1)
	go func() {
		release, ranElsewhere, err := takeStartupSyncLock(ctx, db)
		if err != nil {
			t.Error(err)
		}
		release()
		second <- ranElsewhere
	}()
	select {
	case <-second:
		t.Fatal("the second replica did not wait for the first")
	case <-time.After(300 * time.Millisecond):
	}
	releaseFirst()
	if !<-second {
		t.Fatal("the second replica ran the sync again")
	}

	// A replica that waits past the limit gives up with an error.
	releaseFirst, _, _ = takeStartupSyncLock(ctx, db)
	defer releaseFirst()
	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if _, _, err := takeStartupSyncLock(short, db); err == nil {
		t.Fatal("waiting past the limit did not fail")
	}
}
