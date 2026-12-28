package clients

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

type sessionsRepo struct {
	Repository
	sessions []keycloak.Session
	mu       sync.Mutex
	ended    []string
	failOn   string
	delay    time.Duration
}

func (r *sessionsRepo) GetClientByID(uuid.UUID) (*model.Client, error) {
	return &model.Client{ClientID: "clims"}, nil
}
func (r *sessionsRepo) ClientSessions(context.Context, uuid.UUID) ([]keycloak.Session, error) {
	return r.sessions, nil
}
func (r *sessionsRepo) EndSession(id string) error {
	time.Sleep(r.delay)
	if id == r.failOn {
		return errors.New("keycloak unavailable")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ended = append(r.ended, id)
	return nil
}

func (r *sessionsRepo) endedCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.ended)
}

// Many sessions are ended several at a time, and the request answers in time
// with what is done; the rest finish in the background.
func TestEndingManySessionsAnswersInTime(t *testing.T) {
	saved := endSessionsAnswerAfter
	endSessionsAnswerAfter = 100 * time.Millisecond
	t.Cleanup(func() { endSessionsAnswerAfter = saved })

	repo := &sessionsRepo{delay: 20 * time.Millisecond}
	for i := range 200 {
		repo.sessions = append(repo.sessions, keycloak.Session{ID: fmt.Sprintf("s%d", i)})
	}
	service := &Service{repo: repo}
	start := time.Now()
	result, err := service.EndClientSessions(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("answered after %v", elapsed)
	}
	if result.Pending == 0 || result.Ended == 0 || result.Ended+result.Failed+result.Pending != 200 {
		t.Fatalf("result %+v", result)
	}
	// One at a time this would take 4s; eight at a time it takes about 0.5s.
	deadline := time.Now().Add(3 * time.Second)
	for repo.endedCount() < 200 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if repo.endedCount() != 200 {
		t.Fatalf("only %d of 200 sessions ended", repo.endedCount())
	}
}

func TestClientSessionsAreListedAndEnded(t *testing.T) {
	repo := &sessionsRepo{failOn: "s3", sessions: []keycloak.Session{
		{ID: "s1", Username: "akello", IP: "10.0.0.5", Clients: map[string]string{"u2": "moh-portal", "u1": "clims"}},
		{ID: "s2", Username: "okello"},
		{ID: "s3", Username: "auma"},
	}}
	service := &Service{repo: repo}
	listed, err := service.ListClientSessions(context.Background(), uuid.New())
	if err != nil || len(listed) != 3 || listed[0].Username != "akello" || listed[0].IPAddress != "10.0.0.5" {
		t.Fatalf("listed %+v, err %v", listed, err)
	}
	if got := listed[0].Clients; len(got) != 2 || got[0] != "clims" || got[1] != "moh-portal" {
		t.Fatalf("applications not sorted: %v", got)
	}
	result, err := service.EndClientSessions(context.Background(), uuid.New())
	if err != nil || result.Ended != 2 || result.Failed != 1 || result.Pending != 0 || len(repo.ended) != 2 {
		t.Fatalf("result %+v, ended %v, err %v", result, repo.ended, err)
	}
}
