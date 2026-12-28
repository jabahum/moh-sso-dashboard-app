package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestRequestRole(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeData(w, http.StatusOK, map[string]any{"id": "req-42", "status": "approved", "decidedAt": "2026-12-28T12:00:00Z"})
			return
		}
		writeData(w, http.StatusCreated, map[string]any{"id": "req-42", "status": "pending", "created": true,
			"portalUrl": "https://portals.health.go.ug/apps/settings/access-requests"})
	}
	c := f.client(t)
	got, err := c.RequestRole(context.Background(), RoleRequest{ID: "req-42", UserID: "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60", Role: "clims_lab", Reason: "Runs the lab bench"})
	if err != nil || !got.Created || got.Status != RoleRequestPending || got.PortalURL == "" {
		t.Fatalf("RequestRole = %+v, %v", got, err)
	}
	req, body := f.last()
	var sent map[string]any
	if req.Method != http.MethodPut || req.URL.Path != "/api/v1/platform/access-requests/req-42" || json.Unmarshal([]byte(body), &sent) != nil ||
		sent["userId"] != "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60" || sent["role"] != "clims_lab" || sent["id"] != nil {
		t.Fatalf("request = %s %s %s", req.Method, req.URL.Path, body)
	}
	status, err := c.RoleRequest(context.Background(), "req-42")
	if err != nil || status.Status != RoleRequestApproved || status.DecidedAt == "" {
		t.Fatalf("RoleRequest = %+v, %v", status, err)
	}
	if req, _ := f.last(); req.Method != http.MethodGet || req.URL.Path != "/api/v1/platform/access-requests/req-42" {
		t.Fatalf("status request = %s %s", req.Method, req.URL.Path)
	}
}

func TestRequestRoleReportsWhyItWasRefused(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"ROLE_ALREADY_HELD","message":"the person already has this role"}}`))
	}
	_, err := f.client(t).RequestRole(context.Background(), RoleRequest{ID: "r1", UserID: "u", Role: "clims_lab"})
	var apiErr *Error
	if !errors.Is(err, ErrConflict) || !errors.As(err, &apiErr) || apiErr.Code != "ROLE_ALREADY_HELD" {
		t.Fatalf("err = %v", err)
	}
}

func TestRequestRoleValidatesBeforeSending(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) { t.Error("an invalid request was sent") }
	c := f.client(t)
	for name, r := range map[string]RoleRequest{
		"bad id":      {ID: "bad id", UserID: "u", Role: "r"},
		"no user":     {ID: "r1", Role: "r"},
		"no role":     {ID: "r1", UserID: "u"},
		"long reason": {ID: "r1", UserID: "u", Role: "r", Reason: strings.Repeat("x", 501)},
	} {
		if _, err := c.RequestRole(context.Background(), r); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := c.RoleRequest(context.Background(), "a/b"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad status ID: %v", err)
	}
}
