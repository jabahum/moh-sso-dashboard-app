package client

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestAccessCarriesWorkAreas(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) {
		writeData(w, http.StatusOK, map[string]any{"applicationId": "clims", "subject": "u", "roles": []string{"clims_lab"}, "permissions": []string{},
			"activeContextId": "d1",
			"healthContexts": []map[string]any{
				{"id": "n1", "code": "UG", "name": "Uganda", "type": "NATIONAL", "scopeMode": "NODE_ONLY", "aliases": []any{}},
				{"id": "d1", "code": "KLA", "name": "Kampala", "type": "DISTRICT", "scopeMode": ContextNodeAndDescendants, "isActive": true,
					"aliases": []map[string]any{{"namespace": "dhis2", "externalId": "aXmBzv61LbM"}}},
			}})
	}
	access, err := f.client(t).Access(context.Background(), "user-token", "clims")
	if err != nil || len(access.HealthContexts) != 2 {
		t.Fatalf("Access = %+v, %v", access, err)
	}
	active, ok := access.ActiveContext()
	if !ok || active.Name != "Kampala" || active.ScopeMode != ContextNodeAndDescendants {
		t.Fatalf("active = %+v %v", active, ok)
	}
	if id, ok := active.Alias("DHIS2"); !ok || id != "aXmBzv61LbM" {
		t.Fatalf("alias = %q %v", id, ok)
	}
	if _, ok := access.HealthContexts[0].Alias("dhis2"); ok {
		t.Fatal("a context without the alias reported one")
	}
}

func TestCheckContext(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) {
		writeData(w, http.StatusOK, map[string]any{"allowed": true, "context": map[string]any{"id": "f1", "type": "FACILITY"},
			"grantedBy": map[string]any{"id": "d1", "name": "Kampala"}, "scopeMode": ContextNodeAndDescendants})
	}
	c := f.client(t)
	got, err := c.CheckContext(context.Background(), "user-token", "clims", ContextQuery{Namespace: "dhis2", ExternalID: "XYZ 1"})
	if err != nil || !got.Allowed || got.GrantedBy == nil || got.GrantedBy.Name != "Kampala" {
		t.Fatalf("CheckContext = %+v, %v", got, err)
	}
	req, _ := f.last()
	if req.URL.Path != "/api/v1/platform/applications/clims/access/context" || req.URL.Query().Get("namespace") != "dhis2" ||
		req.URL.Query().Get("externalId") != "XYZ 1" || req.Header.Get("Authorization") != "Bearer user-token" {
		t.Fatalf("request = %s %v %s", req.URL.Path, req.URL.Query(), req.Header.Get("Authorization"))
	}
	if _, err := c.CheckContext(context.Background(), "user-token", "clims", ContextQuery{ID: "0b8f0c1e-5d2a-4f3b-9c7d-2e1f0a9b8c7d"}); err != nil {
		t.Fatal(err)
	}
	if req, _ := f.last(); req.URL.Query().Get("contextId") != "0b8f0c1e-5d2a-4f3b-9c7d-2e1f0a9b8c7d" {
		t.Fatalf("by ID: %v", req.URL.Query())
	}
}

func TestCheckContextValidatesBeforeSending(t *testing.T) {
	f := newFakePortal(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) { t.Error("an invalid question was sent") }
	c := f.client(t)
	for name, q := range map[string]ContextQuery{
		"nothing":        {},
		"both":           {ID: "x", Namespace: "dhis2", ExternalID: "y"},
		"namespace only": {Namespace: "dhis2"},
	} {
		if _, err := c.CheckContext(context.Background(), "t", "clims", q); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := c.CheckContext(context.Background(), "", "clims", ContextQuery{ID: "x"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("no user token: %v", err)
	}
}
