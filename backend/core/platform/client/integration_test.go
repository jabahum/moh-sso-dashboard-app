package client

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

const personID = "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60"

func TestBroadcast(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) {
		writeData(w, http.StatusAccepted, map[string]any{"id": "b1", "recipients": 2, "inApp": 2, "email": 1, "skipped": 1})
	}
	c := f.client(t)
	got, err := c.Broadcast(context.Background(), "outbreak-1", Broadcast{Title: "Lab closed", Message: "Use the regional lab.", Channels: []string{ChannelInApp, ChannelEmail}, Audience: BroadcastAudience{Roles: []string{"clims_lab"}}})
	if err != nil || got.Recipients != 2 || got.Email != 1 || got.Skipped != 1 {
		t.Fatalf("Broadcast = %+v, %v", got, err)
	}
	req, body := f.last()
	var sent map[string]any
	if req.Method != http.MethodPost || req.URL.Path != "/api/v1/platform/notifications/broadcast" || req.Header.Get("Idempotency-Key") != "outbreak-1" || json.Unmarshal([]byte(body), &sent) != nil || sent["audience"] == nil {
		t.Fatalf("request = %s %s %s", req.Method, req.URL.Path, body)
	}
	f.handler = func(w http.ResponseWriter, r *http.Request) { t.Error("an invalid broadcast was sent") }
	for name, b := range map[string]Broadcast{
		"no audience": {Title: "t", Message: "m", Channels: []string{ChannelInApp}},
		"no channel":  {Title: "t", Message: "m", Audience: BroadcastAudience{Roles: []string{"r"}}},
		"bad channel": {Title: "t", Message: "m", Channels: []string{"fax"}, Audience: BroadcastAudience{Roles: []string{"r"}}},
		"no title":    {Message: "m", Channels: []string{ChannelInApp}, Audience: BroadcastAudience{Roles: []string{"r"}}},
	} {
		if _, err := c.Broadcast(context.Background(), "k", b); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := c.Broadcast(context.Background(), "bad key", Broadcast{}); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestPeople(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/users") {
			writeData(w, http.StatusOK, map[string]any{"items": []map[string]any{{"id": personID, "displayName": "Grace Nakato"}}})
			return
		}
		writeData(w, http.StatusOK, map[string]any{"id": personID, "username": "grace", "displayName": "Grace Nakato", "enabled": true})
	}
	c := f.client(t)
	person, err := c.Person(context.Background(), personID)
	if err != nil || person.DisplayName != "Grace Nakato" || !person.Enabled {
		t.Fatalf("Person = %+v, %v", person, err)
	}
	if req, _ := f.last(); req.URL.Path != "/api/v1/platform/users/"+personID {
		t.Fatal(req.URL.Path)
	}
	found, err := c.SearchPeople(context.Background(), " grace ", 5)
	if err != nil || len(found) != 1 {
		t.Fatalf("SearchPeople = %+v, %v", found, err)
	}
	if req, _ := f.last(); req.URL.Query().Get("search") != "grace" || req.URL.Query().Get("limit") != "5" {
		t.Fatal(req.URL.RawQuery)
	}
	if _, err := c.Person(context.Background(), "grace"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := c.SearchPeople(context.Background(), "g", 0); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestReportStatusAndSubscription(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/platform/status":
			writeData(w, http.StatusOK, map[string]any{"applicationId": "clims", "status": "degraded"})
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/v1/platform/events/deliveries":
			writeData(w, http.StatusOK, map[string]any{"items": []map[string]any{{"id": "d1", "event": "user.disabled", "status": "delivered"}}})
		default:
			writeData(w, http.StatusCreated, map[string]any{"url": "https://clims.example/e", "events": []string{"user.disabled"}, "secret": "whsec_x", "created": true})
		}
	}
	c := f.client(t)
	if got, err := c.ReportStatus(context.Background(), StatusDegraded, "Results delayed"); err != nil || got.Status != StatusDegraded {
		t.Fatalf("ReportStatus = %+v, %v", got, err)
	}
	if _, err := c.ReportStatus(context.Background(), "broken", ""); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	sub, err := c.Subscribe(context.Background(), "https://clims.example/e", []string{EventUserDisabled}, false)
	if err != nil || sub.Secret != "whsec_x" || !sub.Created {
		t.Fatalf("Subscribe = %+v, %v", sub, err)
	}
	if _, err := c.Subscribe(context.Background(), "http://clims.example/e", []string{EventUserDisabled}, false); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if items, err := c.EventDeliveries(context.Background()); err != nil || len(items) != 1 {
		t.Fatalf("EventDeliveries = %+v, %v", items, err)
	}
	if err := c.Unsubscribe(context.Background()); err != nil {
		t.Fatalf("Unsubscribe: %v", err)
	}
}

func TestVerifyEvent(t *testing.T) {
	now := time.Unix(1767000000, 0)
	body := []byte(`{"id":"d1","type":"user.access_changed","occurredAt":"2026-12-28T12:00:00Z","data":{"userId":"` + personID + `","addedRoles":[],"removedRoles":["clims_lab"]}}`)
	sign := func(secret string, ts int64) http.Header {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(strconv.FormatInt(ts, 10) + "."))
		mac.Write(body)
		h := http.Header{}
		h.Set(EventSignatureHeader, "t="+strconv.FormatInt(ts, 10)+",v1="+hex.EncodeToString(mac.Sum(nil)))
		return h
	}
	event, err := VerifyEvent("whsec_x", sign("whsec_x", now.Unix()), body, now)
	if err != nil || event.Type != EventAccessChanged || event.Data.UserID != personID || event.Data.RemovedRoles[0] != "clims_lab" {
		t.Fatalf("VerifyEvent = %+v, %v", event, err)
	}
	for name, h := range map[string]http.Header{
		"wrong secret": sign("whsec_y", now.Unix()),
		"too old":      sign("whsec_x", now.Add(-6*time.Minute).Unix()),
		"missing":      {},
	} {
		if _, err := VerifyEvent("whsec_x", h, body, now); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := VerifyEvent("whsec_x", sign("whsec_x", now.Unix()), append(body, ' '), now); !errors.Is(err, ErrInvalid) {
		t.Fatal("a changed body must not verify")
	}
}
