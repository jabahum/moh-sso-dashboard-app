package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func validAuditEvent(now time.Time) AuditEventInput {
	return AuditEventInput{
		ID: "evt-1", Action: "requisition.approved", OccurredAt: now.Add(-time.Minute).Format(time.RFC3339), Outcome: "success",
		Actor:    &AuditEventActor{UserID: "6F1C2A4E-8B3D-4C5E-9F7A-1B2C3D4E5F60", Username: "jdoe", IP: "10.0.0.7"},
		Resource: &AuditEventResource{Type: "requisition", ID: "REQ-42"},
		Metadata: json.RawMessage(`{"b": 2, "a": {"amount": 12345678901234567890}}`),
	}
}

func TestAuditEventValidation(t *testing.T) {
	now := time.Now()
	for name, mutate := range map[string]func(*AuditEventInput){
		"bad id":                 func(e *AuditEventInput) { e.ID = "has space" },
		"one-word action":        func(e *AuditEventInput) { e.Action = "approved" },
		"uppercase action":       func(e *AuditEventInput) { e.Action = "Requisition.Approved" },
		"long action":            func(e *AuditEventInput) { e.Action = "a." + strings.Repeat("b", 120) },
		"unknown outcome":        func(e *AuditEventInput) { e.Outcome = "ok" },
		"not RFC 3339":           func(e *AuditEventInput) { e.OccurredAt = "2026-12-28 10:00" },
		"too old":                func(e *AuditEventInput) { e.OccurredAt = now.Add(-8 * 24 * time.Hour).Format(time.RFC3339) },
		"in the future":          func(e *AuditEventInput) { e.OccurredAt = now.Add(time.Hour).Format(time.RFC3339) },
		"actor id not a UUID":    func(e *AuditEventInput) { e.Actor.UserID = "jdoe" },
		"empty actor":            func(e *AuditEventInput) { e.Actor = &AuditEventActor{} },
		"username line break":    func(e *AuditEventInput) { e.Actor.Username = "j\ndoe" },
		"bad IP":                 func(e *AuditEventInput) { e.Actor.IP = "10.0.0" },
		"bad resource type":      func(e *AuditEventInput) { e.Resource.Type = "Requisition" },
		"metadata not an object": func(e *AuditEventInput) { e.Metadata = json.RawMessage(`[1,2]`) },
		"metadata too large":     func(e *AuditEventInput) { e.Metadata = json.RawMessage(`{"x":"` + strings.Repeat("y", 4100) + `"}`) },
	} {
		event := validAuditEvent(now)
		mutate(&event)
		if !errors.Is(normalizeAuditEvent(&event, now), ErrInvalid) {
			t.Errorf("%s: accepted", name)
		}
	}
	event := validAuditEvent(now)
	event.Actor, event.Resource, event.Metadata = nil, nil, nil
	if err := normalizeAuditEvent(&event, now); err != nil {
		t.Fatalf("an event without actor, resource or metadata: %v", err)
	}
}

func TestAuditEventCanonicalHash(t *testing.T) {
	now := time.Now()
	original := validAuditEvent(now)
	if err := normalizeAuditEvent(&original, now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(original.Metadata), "12345678901234567890") {
		t.Fatalf("metadata numbers changed: %s", original.Metadata)
	}
	respaced := validAuditEvent(now)
	respaced.ID, respaced.Action = " evt-1 ", " requisition.approved "
	respaced.Actor.UserID = strings.ToLower(respaced.Actor.UserID)
	respaced.OccurredAt = now.Add(-time.Minute).In(time.FixedZone("EAT", 3*3600)).Format(time.RFC3339)
	respaced.Metadata = json.RawMessage(`{ "a": {"amount": 12345678901234567890}, "b": 2 }`)
	if err := normalizeAuditEvent(&respaced, now); err != nil {
		t.Fatal(err)
	}
	if auditEventHash(original) != auditEventHash(respaced) {
		t.Fatalf("the same event hashed differently:\n%+v\n%+v", original, respaced)
	}
	changed := original
	changed.Outcome = "failure"
	if auditEventHash(changed) == auditEventHash(original) {
		t.Fatal("a changed event kept its hash")
	}
}

type auditTestRepository struct {
	testRepository
	calls  int
	events []AuditEventInput
	result AuditEventsResult
	err    error
}

func (r *auditTestRepository) RecordAuditEvents(_ context.Context, _ Principal, events []AuditEventInput) (AuditEventsResult, error) {
	r.calls++
	r.events = events
	return r.result, r.err
}

func TestAuditEventsEndpoint(t *testing.T) {
	repo := &auditTestRepository{testRepository: testRepository{principal: Principal{ApplicationID: "pilot", Scopes: []string{AuditWrite}}}}
	h := &Handler{Repository: repo, Verifier: testVerifier{token: validToken()}}
	router := gin.New()
	RegisterRoutes(router.Group("/api/v1"), router.Group("/api/v1"), h, nil)
	send := func(body string) int {
		req := httptest.NewRequest("POST", "/api/v1/platform/audit-events", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer token")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code
	}
	event := func(id string) string {
		return fmt.Sprintf(`{"id":%q,"action":"requisition.approved","occurredAt":%q,"outcome":"success"}`, id, time.Now().UTC().Format(time.RFC3339))
	}
	repo.result = AuditEventsResult{Recorded: 1, Events: []AuditEventStatus{{ID: "a", Status: AuditEventRecorded}}}
	if code := send(`{"events":[` + event("a") + `]}`); code != 202 || repo.calls != 1 || repo.events[0].ID != "a" {
		t.Fatalf("new event: %d, %d calls", code, repo.calls)
	}
	repo.result = AuditEventsResult{Replayed: 1, Events: []AuditEventStatus{{ID: "a", Status: AuditEventReplayed}}}
	if code := send(`{"events":[` + event("a") + `]}`); code != 200 {
		t.Fatalf("replayed event: %d", code)
	}

	calls := repo.calls
	many := make([]string, MaxAuditEventsPerRequest+1)
	for i := range many {
		many[i] = event(fmt.Sprintf("e%d", i))
	}
	for name, body := range map[string]string{
		"no events":      `{"events":[]}`,
		"too many":       `{"events":[` + strings.Join(many, ",") + `]}`,
		"duplicate id":   `{"events":[` + event("a") + "," + event("a") + `]}`,
		"one bad event":  `{"events":[` + event("a") + `,{"id":"b","action":"x","occurredAt":"now","outcome":"success"}]}`,
		"not JSON":       `events`,
		"unknown fields": `{"events":[` + event("a") + `],"application":"other"}`,
	} {
		code := send(body)
		if name == "unknown fields" {
			// Extra fields are ignored: the application always comes from the token.
			if code != 200 {
				t.Errorf("%s: %d", name, code)
			}
			calls++
			continue
		}
		if code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if repo.calls != calls {
		t.Fatalf("invalid batches reached the repository: %d calls, want %d", repo.calls, calls)
	}

	repo.err = ErrIdempotencyConflict
	if code := send(`{"events":[` + event("a") + `]}`); code != 409 {
		t.Fatalf("conflict: %d", code)
	}
	repo.err = ErrAuditQuota
	if code := send(`{"events":[` + event("a") + `]}`); code != 429 {
		t.Fatalf("quota: %d", code)
	}
	repo.err = nil
	repo.principal.Scopes = []string{NotificationsWrite}
	before := repo.calls
	if code := send(`{"events":[` + event("a") + `]}`); code != 403 || repo.calls != before {
		t.Fatalf("without audit:write: %d", code)
	}
}
