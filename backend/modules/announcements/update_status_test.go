package announcements

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// updateRepo stores one announcement; audience listings fail so the
// response skips them, and any unexpected repository call panics.
type updateRepo struct {
	Repository
	item      Announcement
	updates   int
	published int
	archived  int
}

func (r *updateRepo) GetByID(context.Context, uuid.UUID) (Announcement, error) { return r.item, nil }
func (r *updateRepo) Update(_ context.Context, params UpdateAnnouncementParams) (Announcement, error) {
	r.updates++
	r.item.Title = params.Title
	return r.item, nil
}
func (r *updateRepo) ReplaceClientAudience(context.Context, uuid.UUID, []uuid.UUID) error { return nil }
func (r *updateRepo) ReplaceRoleAudience(context.Context, uuid.UUID, []string) error      { return nil }
func (r *updateRepo) ReplaceUserAudience(context.Context, uuid.UUID, []uuid.UUID) error   { return nil }
func (r *updateRepo) ReplaceGroupAudience(context.Context, uuid.UUID, []uuid.UUID) error  { return nil }
func (r *updateRepo) ReplaceHealthContextAudience(context.Context, uuid.UUID, []uuid.UUID, bool) error {
	return nil
}
func (r *updateRepo) SetEmailAttachmentsExcluded(context.Context, uuid.UUID, bool) error { return nil }

func (r *updateRepo) PublishNow(context.Context, uuid.UUID, uuid.UUID) (Announcement, error) {
	r.published++
	r.item.Status = AnnouncementStatusPUBLISHED
	return r.item, nil
}
func (r *updateRepo) Archive(context.Context, uuid.UUID, uuid.UUID) (Announcement, error) {
	r.archived++
	r.item.Status = AnnouncementStatusARCHIVED
	return r.item, nil
}
func (r *updateRepo) ListClientAudience(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return nil, errors.New("not stored in this fixture")
}

func updateModule(t *testing.T, repo *updateRepo, canPublish bool) *Module {
	t.Helper()
	d := httpDependencies()
	d.Repository = repo
	d.AuthorizeAny = func(_ *http.Request, permissions ...string) error {
		for _, permission := range permissions {
			if permission == PublishPermission && !canPublish {
				return ErrForbidden
			}
		}
		return nil
	}
	m, err := NewModule(d)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func putStatus(id uuid.UUID, status string) *http.Request {
	body := `{"title":"Edited","message":"Body","level":"INFO","audience_type":"ALL_USERS","publish_at":"2099-01-01T08:00:00Z","status":"` + status + `"}`
	req := httptest.NewRequest(http.MethodPut, "/admin/announcements/"+id.String(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestUpdateAppliesStatusChangeThroughLifecycle(t *testing.T) {
	id := uuid.New()
	for status, check := range map[string]func(*updateRepo) bool{
		"PUBLISHED": func(r *updateRepo) bool { return r.published == 1 },
		"archived":  func(r *updateRepo) bool { return r.archived == 1 },
	} {
		repo := &updateRepo{item: Announcement{ID: id, Status: AnnouncementStatusDRAFT}}
		w := httptest.NewRecorder()
		updateModule(t, repo, true).ServeHTTP(w, putStatus(id, status))
		if w.Code != http.StatusOK || repo.updates != 1 || !check(repo) {
			t.Fatalf("%s: got %d %+v: %s", status, w.Code, repo, w.Body.String())
		}
	}
}

func TestUpdateStatusChangeNeedsPublishPermission(t *testing.T) {
	id := uuid.New()
	repo := &updateRepo{item: Announcement{ID: id, Status: AnnouncementStatusDRAFT}}
	w := httptest.NewRecorder()
	updateModule(t, repo, false).ServeHTTP(w, putStatus(id, "PUBLISHED"))
	if w.Code != http.StatusForbidden || repo.updates != 0 || repo.published != 0 {
		t.Fatalf("got %d, updates=%d published=%d", w.Code, repo.updates, repo.published)
	}
}

func TestEditingWhatPeopleReceiveNeedsPublishPermission(t *testing.T) {
	id := uuid.New()
	for status, writerMayEdit := range map[AnnouncementStatus]bool{
		AnnouncementStatusDRAFT:     true,
		AnnouncementStatusARCHIVED:  true,
		AnnouncementStatusSCHEDULED: false,
		AnnouncementStatusPUBLISHED: false,
	} {
		repo := &updateRepo{item: Announcement{ID: id, Status: status}}
		w := httptest.NewRecorder()
		updateModule(t, repo, false).ServeHTTP(w, putStatus(id, string(status)))
		if writerMayEdit && (w.Code != http.StatusOK || repo.updates != 1) {
			t.Fatalf("%s: a writer should edit it, got %d: %s", status, w.Code, w.Body.String())
		}
		if !writerMayEdit && (w.Code != http.StatusForbidden || repo.updates != 0) {
			t.Fatalf("%s: a writer must not edit it, got %d updates=%d", status, w.Code, repo.updates)
		}

		repo = &updateRepo{item: Announcement{ID: id, Status: status}}
		w = httptest.NewRecorder()
		updateModule(t, repo, true).ServeHTTP(w, putStatus(id, string(status)))
		if w.Code != http.StatusOK || repo.updates != 1 || repo.published != 0 {
			t.Fatalf("%s: a publisher should edit it, got %d: %s", status, w.Code, w.Body.String())
		}
	}
}

func TestUpdateRejectsScheduleWithoutPublishAt(t *testing.T) {
	id := uuid.New()
	repo := &updateRepo{item: Announcement{ID: id, Status: AnnouncementStatusDRAFT}}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/admin/announcements/"+id.String(),
		strings.NewReader(`{"title":"T","message":"B","audience_type":"ALL_USERS","status":"SCHEDULED"}`))
	req.Header.Set("Content-Type", "application/json")
	updateModule(t, repo, true).ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || repo.updates != 0 {
		t.Fatalf("got %d, updates=%d", w.Code, repo.updates)
	}
}

// restoreRepo can read the status of a deleted announcement.
type restoreRepo struct {
	Repository
	status   AnnouncementStatus
	missing  bool
	restored int
}

func (r *restoreRepo) StatusIncludingDeleted(context.Context, uuid.UUID) (AnnouncementStatus, error) {
	if r.missing {
		return "", sql.ErrNoRows
	}
	return r.status, nil
}
func (r *restoreRepo) Restore(_ context.Context, id uuid.UUID, _ uuid.UUID) (Announcement, error) {
	r.restored++
	return Announcement{ID: id, Status: r.status}, nil
}

func restoreAs(t *testing.T, repo Repository, canPublish bool, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	d := httpDependencies()
	d.Repository = repo
	d.AuthorizeAny = func(_ *http.Request, permissions ...string) error {
		if slices.Contains(permissions, PublishPermission) && !canPublish {
			return ErrForbidden
		}
		return nil
	}
	m, err := NewModule(d)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/admin/announcements/"+id.String()+"/restore", nil))
	return w
}

func TestRestoringALiveAnnouncementNeedsPublishPermission(t *testing.T) {
	id := uuid.New()
	for status, writerMayRestore := range map[AnnouncementStatus]bool{
		AnnouncementStatusDRAFT:     true,
		AnnouncementStatusARCHIVED:  true,
		AnnouncementStatusSCHEDULED: false,
		AnnouncementStatusPUBLISHED: false,
	} {
		repo := &restoreRepo{status: status}
		w := restoreAs(t, repo, false, id)
		if writerMayRestore != (w.Code == http.StatusOK) || writerMayRestore != (repo.restored == 1) {
			t.Fatalf("%s: writer restore got %d restored=%d", status, w.Code, repo.restored)
		}
		repo = &restoreRepo{status: status}
		if w := restoreAs(t, repo, true, id); w.Code != http.StatusOK || repo.restored != 1 {
			t.Fatalf("%s: publisher restore got %d", status, w.Code)
		}
	}

	if w := restoreAs(t, &restoreRepo{missing: true}, true, id); w.Code != http.StatusNotFound {
		t.Fatalf("unknown announcement: got %d", w.Code)
	}

	// A repository that cannot read deleted announcements is treated as live.
	plain := &updateRepo{}
	if w := restoreAs(t, plain, false, id); w.Code != http.StatusForbidden {
		t.Fatalf("restore without a status reader: got %d", w.Code)
	}
}

// PUT replaces the whole announcement, so it must keep a scheduled one
// schedulable: a publish time, and an expiry after it.
func TestUpdateKeepsScheduledAnnouncementsValid(t *testing.T) {
	id := uuid.New()
	for name, body := range map[string]string{
		"no publish time":           `{"title":"T","message":"B","audience_type":"ALL_USERS"}`,
		"expires before publishing": `{"title":"T","message":"B","audience_type":"ALL_USERS","publish_at":"2099-01-02T08:00:00Z","expires_at":"2099-01-01T08:00:00Z"}`,
	} {
		repo := &updateRepo{item: Announcement{ID: id, Status: AnnouncementStatusSCHEDULED}}
		req := httptest.NewRequest(http.MethodPut, "/admin/announcements/"+id.String(), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		updateModule(t, repo, true).ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest || repo.updates != 0 {
			t.Fatalf("%s: got %d updates=%d", name, w.Code, repo.updates)
		}
	}
}
