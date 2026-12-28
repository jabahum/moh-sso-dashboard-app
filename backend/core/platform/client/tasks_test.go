package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPutTask(t *testing.T) {
	f := newFakePortal(t)
	status := http.StatusCreated
	f.handler = func(w http.ResponseWriter, r *http.Request) {
		writeData(w, status, map[string]any{"id": "req-42:approve", "applicationId": "clims", "assigneeUserId": "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60",
			"status": "open", "created": status == http.StatusCreated})
	}
	c := f.client(t)
	due := time.Date(2026, 12, 30, 17, 0, 0, 0, time.UTC)
	task := Task{ID: "req-42:approve", AssigneeUserID: "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60", Title: "Approve requisition REQ-42",
		URL: "https://clims.health.go.ug/requisitions/42", Priority: TaskHigh, Status: TaskOpen, DueAt: &due,
		UpdatedAt: time.Date(2026, 12, 28, 9, 30, 0, 0, time.UTC)}
	got, err := c.PutTask(context.Background(), task)
	if err != nil || !got.Created || got.Status != "open" {
		t.Fatalf("PutTask = %+v, %v", got, err)
	}
	req, body := f.last()
	var sent map[string]any
	if req.Method != http.MethodPut || req.URL.Path != "/api/v1/platform/tasks/req-42:approve" || json.Unmarshal([]byte(body), &sent) != nil {
		t.Fatalf("request = %s %s %s", req.Method, req.URL.Path, body)
	}
	if sent["assignee"].(map[string]any)["userId"] != task.AssigneeUserID || sent["dueAt"] != "2026-12-30T17:00:00Z" ||
		sent["updatedAt"] != "2026-12-28T09:30:00Z" || sent["priority"] != "high" || sent["id"] != nil {
		t.Fatalf("sent %v", sent)
	}
	status = http.StatusOK
	task.Status = TaskDone
	if got, err := c.PutTask(context.Background(), task); err != nil || got.Created {
		t.Fatalf("close = %+v, %v", got, err)
	}
}

func TestPutTaskValidatesBeforeSending(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) { t.Error("an invalid task was sent") }
	c := f.client(t)
	good := Task{ID: "t1", AssigneeUserID: "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60", Title: "Review", URL: "https://app.example/t/1", Status: TaskOpen, UpdatedAt: time.Now()}
	for name, mutate := range map[string]func(*Task){
		"bad id":           func(t *Task) { t.ID = "bad id" },
		"no assignee":      func(t *Task) { t.AssigneeUserID = "" },
		"no title":         func(t *Task) { t.Title = "" },
		"long title":       func(t *Task) { t.Title = strings.Repeat("t", 201) },
		"long description": func(t *Task) { t.Description = strings.Repeat("d", 1001) },
		"bad priority":     func(t *Task) { t.Priority = "urgent" },
		"bad status":       func(t *Task) { t.Status = "closed" },
		"no time":          func(t *Task) { t.UpdatedAt = time.Time{} },
		"relative URL":     func(t *Task) { t.URL = "/t/1" },
		"javascript URL":   func(t *Task) { t.URL = "javascript:alert(1)" },
	} {
		task := good
		mutate(&task)
		if _, err := c.PutTask(context.Background(), task); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
