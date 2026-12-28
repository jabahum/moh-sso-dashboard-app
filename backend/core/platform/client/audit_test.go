package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRecordAudit(t *testing.T) {
	f := newFakePortal(t)
	conflict := false
	f.handler = func(w http.ResponseWriter, r *http.Request) {
		if conflict {
			writeError(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key already used with a different request")
			return
		}
		writeData(w, http.StatusAccepted, map[string]any{"recorded": 1, "replayed": 0, "events": []map[string]string{{"id": "req-42:approved", "status": "recorded"}}})
	}
	c := f.client(t)
	at := time.Date(2026, 12, 28, 9, 30, 0, 0, time.UTC)
	event := AuditEvent{
		ID: "req-42:approved", Action: "requisition.approved", OccurredAt: at, Outcome: AuditSuccess,
		Actor:    &AuditActor{UserID: "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60", Username: "jdoe"},
		Resource: &AuditResource{Type: "requisition", ID: "REQ-42"},
		Metadata: map[string]any{"facility": "Gulu RRH"},
	}
	got, err := c.RecordAudit(context.Background(), event)
	if err != nil || got.Recorded != 1 || len(got.Events) != 1 || got.Events[0].Status != "recorded" {
		t.Fatalf("RecordAudit = %+v, %v", got, err)
	}
	req, body := f.last()
	var sent struct {
		Events []map[string]any `json:"events"`
	}
	if req.Method != http.MethodPost || req.URL.Path != "/api/v1/platform/audit-events" || json.Unmarshal([]byte(body), &sent) != nil || len(sent.Events) != 1 {
		t.Fatalf("request = %s %s %s", req.Method, req.URL.Path, body)
	}
	if e := sent.Events[0]; e["occurredAt"] != "2026-12-28T09:30:00Z" || e["action"] != "requisition.approved" || e["actor"].(map[string]any)["userId"] != event.Actor.UserID {
		t.Fatalf("sent %v", e)
	}
	conflict = true
	if _, err := c.RecordAudit(context.Background(), event); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflict: %v", err)
	}
}

func TestRecordAuditValidatesBeforeSending(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) { t.Error("an invalid batch was sent") }
	c := f.client(t)
	good := AuditEvent{ID: "e1", Action: "user.signed_in", OccurredAt: time.Now(), Outcome: AuditSuccess}
	with := func(mutate func(*AuditEvent)) []AuditEvent {
		e := good
		mutate(&e)
		return []AuditEvent{e}
	}
	many := make([]AuditEvent, MaxAuditEvents+1)
	for i := range many {
		many[i] = good
		many[i].ID = fmt.Sprintf("e%d", i)
	}
	for name, events := range map[string][]AuditEvent{
		"no events":        nil,
		"too many":         many,
		"duplicate ID":     {good, good},
		"bad ID":           with(func(e *AuditEvent) { e.ID = "bad id" }),
		"one-word action":  with(func(e *AuditEvent) { e.Action = "signin" }),
		"unknown outcome":  with(func(e *AuditEvent) { e.Outcome = "ok" }),
		"no time":          with(func(e *AuditEvent) { e.OccurredAt = time.Time{} }),
		"empty actor":      with(func(e *AuditEvent) { e.Actor = &AuditActor{} }),
		"bad IP":           with(func(e *AuditEvent) { e.Actor = &AuditActor{Username: "jdoe", IP: "nope"} }),
		"bad resource":     with(func(e *AuditEvent) { e.Resource = &AuditResource{Type: "Requisition"} }),
		"metadata too big": with(func(e *AuditEvent) { e.Metadata = map[string]any{"x": strings.Repeat("y", 4100)} }),
	} {
		if _, err := c.RecordAudit(context.Background(), events...); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
