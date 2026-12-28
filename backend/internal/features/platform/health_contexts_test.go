package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type accessRepository struct {
	Repository
	access UserAccess
	err    error
	calls  int
}

func (r *accessRepository) UserAccess(context.Context, string, Token) (UserAccess, error) {
	r.calls++
	return r.access, r.err
}

type fakeHealthContexts struct {
	contexts []HealthContext
	err      error
	asked    []string
	check    ContextCheck
	checkErr error
}

func (f *fakeHealthContexts) UserContexts(_ context.Context, userID string) ([]HealthContext, error) {
	f.asked = append(f.asked, userID)
	return f.contexts, f.err
}

func (f *fakeHealthContexts) CheckContext(_ context.Context, userID, id, namespace, externalID string) (ContextCheck, error) {
	f.asked = append(f.asked, userID+"|"+id+"|"+namespace+"|"+externalID)
	return f.check, f.checkErr
}

func userToken() Token {
	token := validToken()
	token.Username, token.ClientID, token.Subject, token.Scope = "grace", "clims", "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60", "openid identity:read"
	return token
}

func contextRouter(h *Handler) *gin.Engine {
	router := gin.New()
	RegisterRoutes(router.Group("/api/v1"), router.Group("/api/v1"), h, nil)
	return router
}

func getAs(router *gin.Engine, path string) (int, string) {
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer user-token")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func TestTheAccessDecisionCarriesThePersonsWorkAreas(t *testing.T) {
	repo := &accessRepository{access: UserAccess{ApplicationID: "clims", Subject: userToken().Subject, Roles: []string{"clims_lab"}, Permissions: []string{}}}
	contexts := &fakeHealthContexts{contexts: []HealthContext{
		{ID: "n1", Code: "UG", Name: "Uganda", Type: "NATIONAL", ScopeMode: "NODE_ONLY"},
		{ID: "d1", Code: "KLA", Name: "Kampala", Type: "DISTRICT", ScopeMode: "NODE_AND_DESCENDANTS", IsDefault: true, IsActive: true,
			Aliases: []ContextAlias{{Namespace: "dhis2", ExternalID: "aXmBzv61LbM"}}},
	}}
	h := &Handler{Repository: repo, Verifier: testVerifier{token: userToken()}, HealthContexts: contexts}
	code, body := getAs(contextRouter(h), "/api/v1/platform/applications/clims/access")
	var out struct {
		Data UserAccess `json:"data"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &out) != nil {
		t.Fatalf("access: %d %s", code, body)
	}
	got := out.Data
	if len(got.HealthContexts) != 2 || got.ActiveContextID != "d1" || got.HealthContexts[0].Aliases == nil ||
		got.HealthContexts[1].Aliases[0].ExternalID != "aXmBzv61LbM" || contexts.asked[0] != userToken().Subject {
		t.Fatalf("work areas: %+v (asked %v)", got, contexts.asked)
	}

	// Without a resolver the decision still answers, with no work areas.
	h.HealthContexts = nil
	if code, body := getAs(contextRouter(h), "/api/v1/platform/applications/clims/access"); code != 200 || !strings.Contains(body, `"healthContexts":[]`) {
		t.Fatalf("no resolver: %d %s", code, body)
	}
	// If work areas can't be read, the decision fails closed rather than
	// looking like a person with none.
	h.HealthContexts = &fakeHealthContexts{err: errors.New("database down")}
	if code, _ := getAs(contextRouter(h), "/api/v1/platform/applications/clims/access"); code != 503 {
		t.Fatalf("unreadable work areas: %d", code)
	}
}

func TestAnApplicationAsksWhetherAContextIsWithinThePersonsWorkAreas(t *testing.T) {
	repo := &accessRepository{access: UserAccess{ApplicationID: "clims", Subject: userToken().Subject, Roles: []string{"clims_lab"}}}
	contexts := &fakeHealthContexts{check: ContextCheck{Allowed: true, Context: ContextRef{ID: "f1", Name: "Mulago NRH", Type: "FACILITY"},
		GrantedBy: &ContextRef{ID: "d1", Name: "Kampala"}, ScopeMode: "NODE_AND_DESCENDANTS"}}
	h := &Handler{Repository: repo, Verifier: testVerifier{token: userToken()}, HealthContexts: contexts}
	router := contextRouter(h)
	base := "/api/v1/platform/applications/clims/access/context"

	if code, body := getAs(router, base+"?namespace=dhis2&externalId=XYZ123"); code != 200 || !strings.Contains(body, `"allowed":true`) ||
		!strings.Contains(body, `"grantedBy":{"id":"d1"`) || contexts.asked[0] != userToken().Subject+"||dhis2|XYZ123" {
		t.Fatalf("by alias: %d %s %v", code, body, contexts.asked)
	}
	if code, _ := getAs(router, base+"?contextId=0b8f0c1e-5d2a-4f3b-9c7d-2e1f0a9b8c7d"); code != 200 || !strings.HasSuffix(contexts.asked[1], "|0b8f0c1e-5d2a-4f3b-9c7d-2e1f0a9b8c7d||") {
		t.Fatalf("by ID: %d %v", code, contexts.asked)
	}
	calls := repo.calls
	for name, query := range map[string]string{
		"nothing":            "",
		"both":               "?contextId=0b8f0c1e-5d2a-4f3b-9c7d-2e1f0a9b8c7d&namespace=dhis2&externalId=X",
		"namespace only":     "?namespace=dhis2",
		"external ID only":   "?externalId=X",
		"ID is not a UUID":   "?contextId=kampala",
		"very long external": "?namespace=dhis2&externalId=" + strings.Repeat("x", 256),
	} {
		if code, _ := getAs(router, base+query); code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if repo.calls != calls {
		t.Fatal("an invalid question reached the access check")
	}

	contexts.checkErr = ErrContextNotFound
	if code, body := getAs(router, base+"?namespace=dhis2&externalId=nope"); code != 404 || !strings.Contains(body, "CONTEXT_NOT_FOUND") {
		t.Fatalf("unknown context: %d %s", code, body)
	}
	contexts.checkErr = nil

	// Someone without access to the application gets no answer.
	repo.err = ErrForbidden
	if code, _ := getAs(router, base+"?namespace=dhis2&externalId=XYZ123"); code != 403 {
		t.Fatalf("no access to the application: %d", code)
	}
	repo.err = nil

	// A machine token can't ask on a person's behalf.
	machine := &Handler{Repository: repo, Verifier: testVerifier{token: validToken()}, HealthContexts: contexts}
	if code, _ := getAs(contextRouter(machine), base+"?namespace=dhis2&externalId=XYZ123"); code != 403 {
		t.Fatalf("machine token: %d", code)
	}
	h.HealthContexts = nil
	if code, _ := getAs(router, base+"?namespace=dhis2&externalId=XYZ123"); code != 503 {
		t.Fatalf("not configured: %d", code)
	}
}
