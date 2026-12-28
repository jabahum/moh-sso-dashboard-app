package platform

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
)

// TasksPerMinute is each application's quota of task writes.
const TasksPerMinute = 600

var (
	ErrTaskQuota = errors.New("application task quota exceeded")
	// ErrTaskURL refuses a task link outside the application's registered address.
	ErrTaskURL = errors.New("task link outside the application's address")
)

// Task statuses and priorities.
const (
	TaskOpen      = "open"
	TaskDone      = "done"
	TaskCancelled = "cancelled"

	TaskNormal = "normal"
	TaskHigh   = "high"
)

// TaskInput is a piece of work an application assigns to one person. The
// application creates the task and later updates or closes it with the same
// ID. The portal records it under the calling application.
type TaskInput struct {
	// ID is the application's own ID for the task (from the path).
	ID       string            `json:"-"`
	Assignee TaskAssigneeInput `json:"assignee" binding:"required"`
	// Title says what is waiting, for example "Approve requisition REQ-42".
	Title       string `json:"title" binding:"required"`
	Description string `json:"description,omitempty"`
	// URL opens the task in the application. It must be on the application's
	// registered address.
	URL string `json:"url" binding:"required"`
	// Priority is normal (the default) or high.
	Priority string `json:"priority,omitempty"`
	// Status is open, done or cancelled.
	Status string `json:"status" binding:"required"`
	// DueAt is when it should be done (RFC 3339), if there is a deadline.
	DueAt string `json:"dueAt,omitempty"`
	// UpdatedAt is when the application last changed the task (RFC 3339).
	// An update older than the one the portal has is ignored.
	UpdatedAt string `json:"updatedAt" binding:"required"`
}

// TaskAssigneeInput is the person the task waits for.
type TaskAssigneeInput struct {
	// UserID is the person's Keycloak user ID.
	UserID string `json:"userId" binding:"required"`
}

// TaskStatus is the task as the portal holds it after a write.
type TaskStatus struct {
	ID             string `json:"id"`
	ApplicationID  string `json:"applicationId"`
	AssigneeUserID string `json:"assigneeUserId"`
	Status         string `json:"status"`
	UpdatedAt      string `json:"updatedAt"`
	// Created is true when this request created the task.
	Created bool `json:"created"`
	// Stale is true when the portal already had a newer update, so this one
	// was ignored.
	Stale bool `json:"stale"`
}

// UserTask is a task on the signed-in person's list.
type UserTask struct {
	ID          string          `json:"id"`
	Application TaskApplication `json:"application"`
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	URL         string          `json:"url"`
	Priority    string          `json:"priority"`
	Status      string          `json:"status"`
	DueAt       string          `json:"dueAt,omitempty"`
	UpdatedAt   string          `json:"updatedAt"`
}

// TaskApplication names the application a task comes from.
type TaskApplication struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// UserTasksResponse is the signed-in person's task list.
type UserTasksResponse struct {
	Items []UserTask `json:"items"`
}

func parseTaskTime(value string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
	return t, err == nil
}

// normalizeTask checks a task and puts it in canonical form. now bounds
// UpdatedAt.
func normalizeTask(task *TaskInput, now time.Time) error {
	task.ID = strings.TrimSpace(task.ID)
	task.Title, task.Description = strings.TrimSpace(task.Title), strings.TrimSpace(task.Description)
	task.URL, task.Priority, task.Status = strings.TrimSpace(task.URL), strings.TrimSpace(task.Priority), strings.TrimSpace(task.Status)
	if !idempotencyPattern.MatchString(task.ID) {
		return ErrInvalid
	}
	id, err := uuid.Parse(strings.TrimSpace(task.Assignee.UserID))
	if err != nil || id == uuid.Nil {
		return ErrInvalid
	}
	task.Assignee.UserID = id.String()
	if task.Title == "" || len(task.Title) > 200 || hasControl(task.Title) || len(task.Description) > 1000 {
		return ErrInvalid
	}
	if task.Priority == "" {
		task.Priority = TaskNormal
	}
	if task.Priority != TaskNormal && task.Priority != TaskHigh {
		return ErrInvalid
	}
	if task.Status != TaskOpen && task.Status != TaskDone && task.Status != TaskCancelled {
		return ErrInvalid
	}
	if task.DueAt != "" {
		due, ok := parseTaskTime(task.DueAt)
		if !ok {
			return ErrInvalid
		}
		task.DueAt = due.UTC().Format(time.RFC3339Nano)
	}
	updated, ok := parseTaskTime(task.UpdatedAt)
	if !ok || updated.After(now.Add(maxAuditClockSkew)) {
		return ErrInvalid
	}
	task.UpdatedAt = updated.UTC().Format(time.RFC3339Nano)
	if _, err := taskURL(task.URL); err != nil {
		return err
	}
	return nil
}

// taskURL accepts an absolute HTTPS link without credentials, at most 2,000
// characters. Plain HTTP is allowed to loopback addresses, for development.
func taskURL(raw string) (*url.URL, error) {
	if len(raw) > 2000 || hasControl(raw) {
		return nil, ErrInvalid
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Opaque != "" {
		return nil, ErrInvalid
	}
	switch u.Scheme {
	case "https":
	case "http":
		host := u.Hostname()
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return nil, ErrInvalid
		}
	default:
		return nil, ErrInvalid
	}
	return u, nil
}

// taskURLAllowed reports whether link is on the application's registered
// launch address (same scheme and host). With no registered address, any
// valid link is allowed.
func taskURLAllowed(link, launch string) bool {
	launch = strings.TrimSpace(launch)
	if launch == "" {
		return true
	}
	registered, err := url.Parse(launch)
	if err != nil || registered.Host == "" {
		return true
	}
	u, err := taskURL(link)
	return err == nil && strings.EqualFold(u.Scheme, registered.Scheme) && strings.EqualFold(u.Host, registered.Host)
}

// PutTask creates or updates one of the calling application's tasks.
func (h *Handler) PutTask(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var input TaskInput
	if err := c.ShouldBindJSON(&input); err != nil {
		fail(c, ErrInvalid)
		return
	}
	input.ID = c.Param("id")
	if err := normalizeTask(&input, time.Now()); err != nil {
		fail(c, err)
		return
	}
	p := c.MustGet("platform_principal").(Principal)
	result, err := h.Repository.UpsertTask(c.Request.Context(), p, input)
	if err != nil {
		fail(c, err)
		return
	}
	if result.Created {
		response.OK(c, http.StatusCreated, result)
		return
	}
	response.OK(c, http.StatusOK, result)
}

// ListMyTasks returns the signed-in person's tasks from active applications:
// open ones by default, or status=done for those closed in the last 30 days.
func (h *Handler) ListMyTasks(c *gin.Context) {
	userID := strings.TrimSpace(c.GetString("user_id"))
	if id, err := uuid.Parse(userID); err != nil || id == uuid.Nil {
		fail(c, ErrUnauthorized)
		return
	}
	status := c.DefaultQuery("status", TaskOpen)
	if status != TaskOpen && status != TaskDone {
		fail(c, ErrInvalid)
		return
	}
	if h == nil || h.Repository == nil {
		fail(c, ErrUnavailable)
		return
	}
	items, err := h.Repository.ListUserTasks(c.Request.Context(), userID, status)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, http.StatusOK, UserTasksResponse{Items: items})
}
