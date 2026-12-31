package users

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	models "github.com/moh-sso-dashboard/internal/model"
)

type memoryImportJobs struct {
	mu         sync.Mutex
	jobs       map[string]*UserImportJob
	owners     map[string]string
	renewError error
}

func newMemoryImportJobs() *memoryImportJobs {
	return &memoryImportJobs{jobs: map[string]*UserImportJob{}, owners: map[string]string{}}
}
func copyImportJob(job *UserImportJob) *UserImportJob {
	out := *job
	out.Rows = append([]ImportUserRow{}, job.Rows...)
	return &out
}
func (s *memoryImportJobs) Enqueue(_ context.Context, job *UserImportJob, rows []ImportUserRow) (*UserImportJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, current := range s.jobs {
		if current.ActorID == job.ActorID && current.RequestID == job.RequestID {
			if current.ReviewToken != job.ReviewToken {
				return nil, errors.New("request reused")
			}
			return copyImportJob(current), nil
		}
	}
	job = copyImportJob(job)
	job.Rows = append([]ImportUserRow{}, rows...)
	job.Processed = job.Skipped
	s.jobs[job.ID] = job
	return copyImportJob(job), nil
}
func (s *memoryImportJobs) Get(_ context.Context, actor, id string, offset, limit int) (*UserImportJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.jobs[id]
	if job == nil || job.ActorID != actor {
		return nil, ErrImportJobNotFound
	}
	out := copyImportJob(job)
	end := min(len(out.Rows), offset+limit)
	if offset > end {
		offset = end
	}
	out.Rows = out.Rows[offset:end]
	return out, nil
}
func (s *memoryImportJobs) List(_ context.Context, actor string) ([]UserImportJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []UserImportJob{}
	for _, job := range s.jobs {
		if job.ActorID == actor {
			out = append(out, *copyImportJob(job))
		}
	}
	return out, nil
}
func (s *memoryImportJobs) Claim(_ context.Context, owner string) (*UserImportJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, job := range s.jobs {
		if job.Status == "queued" || (job.Status == "running" && s.owners[job.ID] == "") {
			job.Status = "running"
			s.owners[job.ID] = owner
			return copyImportJob(job), nil
		}
	}
	return nil, ErrImportJobNotFound
}
func (s *memoryImportJobs) Renew(_ context.Context, id, owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.renewError != nil {
		return s.renewError
	}
	if s.owners[id] != owner {
		return ErrImportLeaseLost
	}
	return nil
}
func (s *memoryImportJobs) SaveRow(_ context.Context, id, owner string, row ImportUserRow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.owners[id] != owner {
		return ErrImportLeaseLost
	}
	job := s.jobs[id]
	for i, old := range job.Rows {
		if old.Row == row.Row {
			c, k, f := countedImportStatus(row.Status)
			oc, ok, of := countedImportStatus(old.Status)
			job.Created += c - oc
			job.Skipped += k - ok
			job.Failed += f - of
			job.Rows[i] = row
		}
	}
	job.Processed = job.Created + job.Skipped + job.Failed
	return nil
}
func (s *memoryImportJobs) Finish(_ context.Context, id, owner, status, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.owners[id] != owner {
		return ErrImportLeaseLost
	}
	job := s.jobs[id]
	job.Status = status
	job.Error = message
	if status == "failed" {
		for i, row := range job.Rows {
			if row.Status == "ready" || row.Status == "processing" {
				job.Rows[i].Status = "not_processed"
				job.Failed++
			}
		}
	}
	job.Processed = job.Created + job.Skipped + job.Failed
	delete(s.owners, id)
	return nil
}
func queueTestImport(t *testing.T, repo *importRepository, store *memoryImportJobs, csv string) (*Service, *UserImportJob, ImportUsersRequest) {
	t.Helper()
	service := NewService(repo, nil)
	service.SetImportJobStore(store)
	actor := uuid.New()
	req := ImportUsersRequest{CSV: csv, RequestID: uuid.NewString(), Filename: "fixture.csv"}
	preview, err := service.PreviewUserImport(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.ReviewToken = preview.ReviewToken
	job, err := service.QueueUserImport(context.Background(), req, actor)
	if err != nil {
		t.Fatal(err)
	}
	return service, job, req
}
func TestBackgroundImportAccepts2000AndChecksReview(t *testing.T) {
	csv := "username,email,first_name,last_name\n"
	for i := 0; i < 2000; i++ {
		csv += fmt.Sprintf("person%d,person%d@example.org,First,Last\n", i, i)
	}
	repo := &importRepository{}
	store := newMemoryImportJobs()
	service, job, req := queueTestImport(t, repo, store, csv)
	if job.Total != 2000 || job.Status != "queued" || len(repo.writes) != 0 {
		t.Fatalf("enqueue performed account creation: %+v", job)
	}
	actor, _ := uuid.Parse(job.ActorID)
	again, err := service.QueueUserImport(context.Background(), req, actor)
	if err != nil || again.ID != job.ID {
		t.Fatalf("submission replay: %+v %v", again, err)
	}
	lookups := repo.listCalls
	if _, err := (&ImportWorker{Service: service}).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	result, _ := store.Get(context.Background(), job.ActorID, job.ID, 0, 50)
	if result.Created != 2000 || result.Status != "completed" || result.Processed != 2000 || len(repo.writes) != 2000 {
		t.Fatalf("2000-account worker result: %+v writes=%d", result, len(repo.writes))
	}
	if repo.listCalls != lookups+1 {
		t.Fatalf("worker rescanned users per row: %d lookups", repo.listCalls-lookups)
	}
	req.ReviewToken = ""
	if _, err := service.QueueUserImport(context.Background(), req, actor); err == nil {
		t.Fatal("queue accepted missing review")
	}
	req.CSV += "overflow,overflow@example.org,First,Last\n"
	if _, err := service.PreviewUserImport(context.Background(), req); err == nil {
		t.Fatal("accepted more than 2000 rows")
	}
}
func TestBackgroundWorkerPersistsResultsAndResumesAfterRestart(t *testing.T) {
	repo := &importRepository{}
	store := newMemoryImportJobs()
	service, job, _ := queueTestImport(t, repo, store, validImport)
	// Simulate a process dying after creating the first account but before saving
	// its result. A new process must discover it and avoid another onboarding call.
	first := store.jobs[job.ID].Rows[0]
	first.Status = "processing"
	store.jobs[job.ID].Rows[0] = first
	store.jobs[job.ID].Status = "running"
	repo.users = append(repo.users, models.User{ID: uuid.NewString(), Username: first.Username, Email: first.Email})
	worker := &ImportWorker{Service: service}
	worked, err := worker.RunOnce(context.Background())
	if err != nil || !worked {
		t.Fatalf("worker: %v %v", worked, err)
	}
	result, _ := store.Get(context.Background(), job.ActorID, job.ID, 0, 2000)
	if result.Status != "completed" || result.Created != 1 || result.Skipped != 1 || result.Processed != 2 || len(repo.writes) != 1 || repo.writes[0].Username != "john" {
		t.Fatalf("resume: %+v writes=%+v", result, repo.writes)
	}
	if worked, err = worker.RunOnce(context.Background()); err != nil || worked {
		t.Fatal("completed job was processed twice")
	}
	if _, err = store.Get(context.Background(), uuid.NewString(), job.ID, 0, 50); !errors.Is(err, ErrImportJobNotFound) {
		t.Fatal("another actor could read the job")
	}
}
func TestWorkerDefersInvitesForDisabledAccounts(t *testing.T) {
	repo := &importRepository{}
	store := newMemoryImportJobs()
	service, job, _ := queueTestImport(t, repo, store, validImport)
	store.jobs[job.ID].Enabled = false
	if worked, err := (&ImportWorker{Service: service}).RunOnce(context.Background()); err != nil || !worked {
		t.Fatalf("worker: %v %v", worked, err)
	}
	result, _ := store.Get(context.Background(), job.ActorID, job.ID, 0, 2000)
	if result.Status != "completed" || result.Created == 0 || result.Failed != 0 || len(repo.invites) != 0 {
		t.Fatalf("disabled import: %+v invites=%v", result, repo.invites)
	}
	for _, row := range result.Rows {
		if row.Status == "created" && row.Message != createdImportMessage(InviteDeferred) {
			t.Fatalf("row %d says %q", row.Row, row.Message)
		}
	}
	for _, user := range repo.writes {
		if user.Enabled {
			t.Fatalf("%s was created enabled", user.Username)
		}
	}
}

// A restart between creating an account and saving the row: the next run
// finds the account it made (same username and email, password never set)
// and finishes the row as created, with the email, instead of "already
// existed" and no email.
func TestWorkerFinishesARowARestartInterrupted(t *testing.T) {
	for _, c := range []struct {
		name    string
		enabled bool
		pending bool
		email   string
		status  string
		invites int
	}{
		{"created by the interrupted run", true, true, "", "created", 1},
		{"created disabled by the interrupted run", false, true, "", "created", 0},
		{"already set up by its owner", true, false, "", "exists", 0},
		{"another account with that username", true, true, "someone.else@example.org", "exists", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := &importRepository{}
			store := newMemoryImportJobs()
			service, job, _ := queueTestImport(t, repo, store, validImport)
			store.jobs[job.ID].Enabled = c.enabled
			first := store.jobs[job.ID].Rows[0]
			first.Status = "processing"
			store.jobs[job.ID].Rows[0] = first
			store.jobs[job.ID].Status = "running"
			email := first.Email
			if c.email != "" {
				email = c.email
			}
			made := models.User{ID: uuid.NewString(), Username: first.Username, Email: email, RequirePwdChange: c.pending}
			repo.users = append(repo.users, made)
			if worked, err := (&ImportWorker{Service: service}).RunOnce(context.Background()); err != nil || !worked {
				t.Fatalf("worker: %v %v", worked, err)
			}
			result, _ := store.Get(context.Background(), job.ActorID, job.ID, 0, 2000)
			row := result.Rows[0]
			if result.Status != "completed" || row.Status != c.status || len(repo.writes) != 1 || repo.writes[0].Username == first.Username {
				t.Fatalf("row %+v writes=%+v", row, repo.writes)
			}
			sentTo := 0
			for _, id := range repo.invites {
				if id == made.ID {
					sentTo++
				}
			}
			if sentTo != c.invites {
				t.Fatalf("emailed the account %d times, want %d", sentTo, c.invites)
			}
			if c.status == "created" && row.UserID != made.ID {
				t.Fatalf("row user %q, want %q", row.UserID, made.ID)
			}
		})
	}
}

func TestWorkerStopsOnIdentityOutageAndKeepsRowsRetryable(t *testing.T) {
	repo := &importRepository{}
	store := newMemoryImportJobs()
	service, job, _ := queueTestImport(t, repo, store, validImport)
	repo.listErr = errors.New("Keycloak down")
	_, err := (&ImportWorker{Service: service}).RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	result, _ := store.Get(context.Background(), job.ActorID, job.ID, 0, 50)
	if result.Status != "failed" || result.Failed != 2 || len(repo.writes) != 0 || result.Rows[0].Status != "not_processed" {
		t.Fatalf("outage: %+v", result)
	}
}
func TestWorkerLeaseLossPreventsFurtherWrites(t *testing.T) {
	repo := &importRepository{}
	store := newMemoryImportJobs()
	service, job, _ := queueTestImport(t, repo, store, validImport)
	store.renewError = ErrImportLeaseLost
	_, err := (&ImportWorker{Service: service}).RunOnce(context.Background())
	if !errors.Is(err, ErrImportLeaseLost) || len(repo.writes) != 0 || store.jobs[job.ID].Status != "running" {
		t.Fatalf("lease loss: %v writes=%d", err, len(repo.writes))
	}
}
func TestWorkerShutdownStopsBeforeCreatingUsers(t *testing.T) {
	repo := &importRepository{}
	store := newMemoryImportJobs()
	service, _, _ := queueTestImport(t, repo, store, validImport)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (&ImportWorker{Service: service}).Start(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("shutdown: %v", err)
	}
	if len(repo.writes) != 0 {
		t.Fatal("shutdown created accounts")
	}
}
func TestWorkerRenewsLeaseWhileIdentityRequestIsPending(t *testing.T) {
	store := newMemoryImportJobs()
	repo := &blockingImportRepository{importRepository: importRepository{}, started: make(chan struct{})}
	service := NewService(repo, nil)
	service.SetImportJobStore(store)
	req := ImportUsersRequest{CSV: validImport, RequestID: uuid.NewString()}
	preview, _ := service.PreviewUserImport(context.Background(), req)
	req.ReviewToken = preview.ReviewToken
	_, err := service.QueueUserImport(context.Background(), req, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := (&ImportWorker{Service: service, RenewInterval: time.Millisecond}).RunOnce(ctx)
		done <- err
	}()
	<-repo.started
	store.mu.Lock()
	store.renewError = ErrImportLeaseLost
	store.mu.Unlock()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("lost lease was ignored")
		}
	case <-time.After(time.Second):
		t.Fatal("lost lease did not cancel identity request")
	}
}

type blockingImportRepository struct {
	importRepository
	started chan struct{}
}

func (r *blockingImportRepository) CreateUserWithContext(ctx context.Context, _ *models.User) (string, error) {
	close(r.started)
	<-ctx.Done()
	return "", ctx.Err()
}
