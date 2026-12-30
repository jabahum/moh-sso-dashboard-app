package clients

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

// sessionsRepo pages sessions like Keycloak, and an ended session drops out.
type sessionsRepo struct {
	Repository
	mu       sync.Mutex
	sessions []keycloak.Session
	ended    []string
	failOn   map[string]bool
	delay    time.Duration
	lists    int
}

func (r *sessionsRepo) GetClientByID(uuid.UUID) (*model.Client, error) {
	return &model.Client{ClientID: "clims"}, nil
}

func (r *sessionsRepo) ClientSessions(_ context.Context, _ uuid.UUID, first, max int) ([]keycloak.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lists++
	if first >= len(r.sessions) {
		return nil, nil
	}
	return append([]keycloak.Session(nil), r.sessions[first:min(first+max, len(r.sessions))]...), nil
}

func (r *sessionsRepo) EndSession(id string) error {
	time.Sleep(r.delay)
	if r.failOn[id] {
		return errors.New("keycloak unavailable")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ended = append(r.ended, id)
	for i, session := range r.sessions {
		if session.ID == id {
			r.sessions = append(r.sessions[:i], r.sessions[i+1:]...)
			break
		}
	}
	return nil
}

func (r *sessionsRepo) endedCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.ended)
}

func newSessionsRepo(n int) *sessionsRepo {
	repo := &sessionsRepo{failOn: map[string]bool{}}
	for i := range n {
		repo.sessions = append(repo.sessions, keycloak.Session{ID: fmt.Sprintf("s%04d", i)})
	}
	return repo
}

func withSessionPageSize(t *testing.T, size int) {
	saved := sessionPageSize
	sessionPageSize = size
	t.Cleanup(func() { sessionPageSize = saved })
}

// Many sessions are ended several at a time, and the request answers in time
// with what is done; the rest finish in the background.
func TestEndingManySessionsAnswersInTime(t *testing.T) {
	saved := endSessionsAnswerAfter
	endSessionsAnswerAfter = 100 * time.Millisecond
	t.Cleanup(func() { endSessionsAnswerAfter = saved })

	repo := newSessionsRepo(200)
	repo.delay = 20 * time.Millisecond
	service := &Service{repo: repo}
	start := time.Now()
	result, err := service.EndClientSessions(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("answered after %v", elapsed)
	}
	if result.Complete || result.Remaining != nil || result.Pending == 0 || result.Ended == 0 ||
		result.Ended+result.Failed+result.Pending != 200 {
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

// Keycloak lists sessions a page at a time; signing everyone out keeps going
// until none are left and says so.
func TestSigningEveryoneOutGoesPastOnePageOfSessions(t *testing.T) {
	withSessionPageSize(t, 10)
	repo := newSessionsRepo(35)
	result, err := (&Service{repo: repo}).EndClientSessions(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if result.Ended != 35 || result.Failed != 0 || result.Pending != 0 || !result.Complete ||
		result.Remaining == nil || *result.Remaining != 0 {
		t.Fatalf("result %+v", result)
	}
	if len(repo.sessions) != 0 {
		t.Fatalf("%d sessions still signed in", len(repo.sessions))
	}
}

// Sessions that cannot be ended are tried once, do not hide the others, and
// are reported as still signed in.
func TestSessionsThatCannotBeEndedAreReportedAsRemaining(t *testing.T) {
	withSessionPageSize(t, 3)
	repo := newSessionsRepo(8)
	repo.failOn = map[string]bool{"s0000": true, "s0001": true, "s0002": true}
	result, err := (&Service{repo: repo}).EndClientSessions(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if result.Ended != 5 || result.Failed != 3 || !result.Complete || result.Remaining == nil || *result.Remaining != 3 {
		t.Fatalf("result %+v", result)
	}
	if repo.lists > 5 {
		t.Fatalf("listed sessions %d times", repo.lists)
	}
}

func TestClientSessionsAreListedAndEnded(t *testing.T) {
	repo := &sessionsRepo{failOn: map[string]bool{"s3": true}, sessions: []keycloak.Session{
		{ID: "s1", Username: "akello", IP: "10.0.0.5", Clients: map[string]string{"u2": "moh-portal", "u1": "clims"}},
		{ID: "s2", Username: "okello"},
		{ID: "s3", Username: "auma"},
	}}
	service := &Service{repo: repo}
	listed, err := service.ListClientSessions(context.Background(), uuid.New())
	if err != nil || len(listed.Sessions) != 3 || listed.More || listed.Sessions[0].Username != "akello" ||
		listed.Sessions[0].IPAddress != "10.0.0.5" {
		t.Fatalf("listed %+v, err %v", listed, err)
	}
	if got := listed.Sessions[0].Clients; !sort.StringsAreSorted(got) || len(got) != 2 || got[0] != "clims" {
		t.Fatalf("applications not sorted: %v", got)
	}
	result, err := service.EndClientSessions(context.Background(), uuid.New())
	if err != nil || result.Ended != 2 || result.Failed != 1 || result.Pending != 0 || !result.Complete ||
		result.Remaining == nil || *result.Remaining != 1 {
		t.Fatalf("result %+v, ended %v, err %v", result, repo.ended, err)
	}
}

// The list holds one page and says when Keycloak has more.
func TestTheSessionListSaysWhenThereAreMore(t *testing.T) {
	withSessionPageSize(t, 10)
	listed, err := (&Service{repo: newSessionsRepo(35)}).ListClientSessions(context.Background(), uuid.New())
	if err != nil || len(listed.Sessions) != 10 || !listed.More {
		t.Fatalf("35 sessions: %d listed, more %v, err %v", len(listed.Sessions), listed.More, err)
	}
	listed, err = (&Service{repo: newSessionsRepo(10)}).ListClientSessions(context.Background(), uuid.New())
	if err != nil || len(listed.Sessions) != 10 || listed.More {
		t.Fatalf("10 sessions: %d listed, more %v, err %v", len(listed.Sessions), listed.More, err)
	}
}
