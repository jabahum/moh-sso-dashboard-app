package users

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
	"github.com/mohuganda/moh-sso-dashboard/backend/core"
)

// ImportWorker runs one durable job at a time per backend. Leases fence writes
// from stale workers, while database checkpoints survive process restarts.
type ImportWorker struct {
	Service       *Service
	Status        *core.WorkerStatus
	Heartbeat     func(context.Context)
	LogError      func(...interface{})
	RenewInterval time.Duration
}

func (w *ImportWorker) Start(ctx context.Context) error {
	if w.Service == nil || w.Service.importJobs == nil {
		return errors.New("user import worker is not configured")
	}
	defer w.Status.Stop()
	for {
		worked, err := w.RunOnce(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil && w.LogError != nil {
			w.LogError("user import worker failed", "error", err)
		}
		if worked && err == nil {
			continue
		}
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
func (w *ImportWorker) RunOnce(ctx context.Context) (bool, error) {
	owner := uuid.NewString()
	job, err := w.Service.importJobs.Claim(ctx, owner)
	if errors.Is(err, ErrImportJobNotFound) {
		err = nil
		job = nil
	}
	w.Status.RecordPoll(time.Now(), err)
	if w.Heartbeat != nil {
		w.Heartbeat(ctx)
	}
	if err != nil || job == nil {
		return false, err
	}
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopped := make(chan struct{})
	interval := w.RenewInterval
	if interval <= 0 {
		interval = 20 * time.Second
	}
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-workCtx.Done():
				return
			case <-ticker.C:
				renewCtx, stop := context.WithTimeout(workCtx, 10*time.Second)
				err := w.Service.importJobs.Renew(renewCtx, job.ID, owner)
				stop()
				w.Status.RecordPoll(time.Now(), err)
				if w.Heartbeat != nil {
					w.Heartbeat(workCtx)
				}
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()
	err = w.process(workCtx, job, owner)
	cancel()
	<-stopped
	if err != nil {
		return true, err
	}
	return true, nil
}
func (w *ImportWorker) process(ctx context.Context, job *UserImportJob, owner string) error {
	store := w.Service.importJobs
	data, err := store.Get(ctx, job.ActorID, job.ID, 0, maxImportRows)
	if err != nil {
		return err
	}
	var existing []models.User
	if repo, ok := w.Service.repo.(interface {
		ListUsersWithContext(context.Context) ([]models.User, error)
	}); ok {
		existing, err = repo.ListUsersWithContext(ctx)
	} else {
		existing, err = w.Service.repo.ListUsers()
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return w.finish(ctx, job, owner, "failed", "Unable to check existing users. Retry failed rows when the identity service is available.")
	}
	usernames, emails := map[string]bool{}, map[string]bool{}
	byUsername := map[string]models.User{}
	for _, user := range existing {
		usernames[strings.ToLower(user.Username)] = true
		byUsername[strings.ToLower(user.Username)] = user
		if user.Email != "" {
			emails[strings.ToLower(user.Email)] = true
		}
	}
	failures := 0
	for _, row := range data.Rows {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if row.Status != "ready" && row.Status != "processing" {
			continue
		}
		if err = store.Renew(ctx, job.ID, owner); err != nil {
			return err
		}
		if usernames[strings.ToLower(row.Username)] || emails[strings.ToLower(row.Email)] {
			if user, ok := interruptedCreate(row, byUsername); ok {
				// A previous run created this account and stopped (restart,
				// deploy, lost lease) before saving the result: finish it.
				row.Status, row.Message, row.UserID = "created", createdImportMessage(w.inviteImported(ctx, job, user.ID)), user.ID
				if err = store.SaveRow(ctx, job.ID, owner, row); err != nil {
					return err
				}
				if w.Service.importObserver != nil {
					w.Service.importObserver(ctx, job, &row)
				}
				continue
			}
			row.Status, row.Message = "exists", "Account already exists; no changes or additional onboarding emails were requested"
			if err = store.SaveRow(ctx, job.ID, owner, row); err != nil {
				return err
			}
			continue
		}
		row.Status, row.Message = "processing", "Creating account"
		if err = store.SaveRow(ctx, job.ID, owner, row); err != nil {
			return err
		}
		user := &models.User{Username: row.Username, Email: row.Email, FirstName: row.FirstName, LastName: row.LastName, FullName: fullName(row.FirstName, row.LastName), Enabled: job.Enabled, EmailVerified: job.EmailVerified}
		createCtx, stop := context.WithTimeout(ctx, time.Minute)
		var id string
		if repo, ok := w.Service.repo.(interface {
			CreateUserWithContext(context.Context, *models.User) (string, error)
		}); ok {
			id, err = repo.CreateUserWithContext(createCtx, user)
		} else {
			id, err = w.Service.repo.CreateUser(user)
		}
		stop()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, keycloak.ErrUserConflict) {
			// Created elsewhere since the preview: the identity service refused a duplicate.
			row.Status, row.Message = "exists", "Account already exists; no changes or additional onboarding emails were requested"
			usernames[strings.ToLower(row.Username)], emails[strings.ToLower(row.Email)] = true, true
			failures = 0
		} else if err != nil {
			row.Status, row.Message = "failed", "Creation could not be confirmed. Retry failed rows to check whether the account already exists."
			failures++
		} else {
			row.Status, row.Message, row.UserID = "created", createdImportMessage(w.inviteImported(ctx, job, id)), id
			usernames[strings.ToLower(row.Username)], emails[strings.ToLower(row.Email)] = true, true
			failures = 0
		}
		if err = store.SaveRow(ctx, job.ID, owner, row); err != nil {
			return err
		}
		if w.Service.importObserver != nil {
			w.Service.importObserver(ctx, job, &row)
		}
		if failures >= 5 {
			return w.finish(ctx, job, owner, "failed", "Stopped after five consecutive creation failures. Check the identity service, then retry failed rows.")
		}
	}
	return w.finish(ctx, job, owner, "completed", "")
}

// interruptedCreate finds the account a previous run created for a row it
// left "processing": same username and email, and no password set yet. An
// account someone has already set up, or one that matches only partly, is
// reported as existing.
func interruptedCreate(row ImportUserRow, byUsername map[string]models.User) (models.User, bool) {
	if row.Status != "processing" {
		return models.User{}, false
	}
	user, ok := byUsername[strings.ToLower(row.Username)]
	if !ok || user.ID == "" || !user.RequirePwdChange || !strings.EqualFold(user.Email, row.Email) {
		return models.User{}, false
	}
	return user, true
}

// inviteImported emails a new account its link to set a password. Keycloak
// refuses to email a disabled account; enabling it later sends the link
// (inviteOnEnable).
func (w *ImportWorker) inviteImported(ctx context.Context, job *UserImportJob, userID string) string {
	if !job.Enabled {
		return InviteDeferred
	}
	inviteCtx, stop := context.WithTimeout(ctx, time.Minute)
	defer stop()
	return w.Service.sendNewUserInvite(inviteCtx, userID)
}

func (w *ImportWorker) finish(ctx context.Context, job *UserImportJob, owner, status, message string) error {
	if err := w.Service.importJobs.Finish(ctx, job.ID, owner, status, message); err != nil {
		return err
	}
	final, err := w.Service.importJobs.Get(ctx, job.ActorID, job.ID, 0, 1)
	if err != nil {
		return err
	}
	if w.Service.importObserver != nil {
		w.Service.importObserver(ctx, final, nil)
	}
	nt := models.UserCreated
	w.Service.notify(ctx, models.Notification{Type: string(nt), Title: "User import " + status, Severity: nt.Severity(), Message: fmt.Sprintf("%d created, %d skipped, %d failed", final.Created, final.Skipped, final.Failed), TargetRole: "admin", Metadata: []byte(fmt.Sprintf(`{"job_id":%q}`, job.ID))})
	return nil
}
