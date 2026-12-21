package health_context

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestRequireAccessibleSelectionRequiresHeaderForAssignedUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	contextID := uuid.New()
	repository := &fakeRepository{
		nodes: map[uuid.UUID]Node{
			contextID: {
				ID: contextID, Code: "UG", Name: "Uganda",
				ContextType: ContextNational, Enabled: true,
			},
		},
		effective: []EffectiveContext{{
			Node: Node{
				ID: contextID, Code: "UG", Name: "Uganda",
				ContextType: ContextNational, Enabled: true,
			},
			ScopeMode: ScopeNodeOnly,
		}},
		descendants: map[[2]uuid.UUID]bool{},
	}
	handler := NewHandler(NewService(repository), nil)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.GET("/documents", handler.RequireAccessibleSelection(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/documents", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "HEALTH_CONTEXT_REQUIRED") {
		t.Fatalf("expected health context error, got %s", recorder.Body.String())
	}
}

func TestRequireAccessibleSelectionAllowsUnassignedUserWithoutHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler(NewService(&fakeRepository{
		nodes:       map[uuid.UUID]Node{},
		descendants: map[[2]uuid.UUID]bool{},
	}), nil)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.GET("/documents", handler.RequireAccessibleSelection(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/documents", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected %d, got %d: %s", http.StatusNoContent, recorder.Code, recorder.Body.String())
	}
}

func TestRequireAccessibleSelectionStoresValidatedScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	contextID := uuid.New()
	repository := &fakeRepository{
		nodes: map[uuid.UUID]Node{
			contextID: {
				ID: contextID, Code: "KLA", Name: "Kampala",
				ContextType: ContextDistrict, Enabled: true,
			},
		},
		effective: []EffectiveContext{{
			Node: Node{
				ID: contextID, Code: "KLA", Name: "Kampala",
				ContextType: ContextDistrict, Enabled: true,
			},
			ScopeMode: ScopeNodeAndDescendants,
		}},
		descendants: map[[2]uuid.UUID]bool{},
	}
	handler := NewHandler(NewService(repository), nil)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.GET("/documents", handler.RequireAccessibleSelection(), func(c *gin.Context) {
		if c.MustGet("health_context_id") != contextID {
			c.Status(http.StatusInternalServerError)
			return
		}
		if c.MustGet("health_context_scope_mode") != ScopeNodeAndDescendants {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/documents", nil)
	request.Header.Set("X-Health-Context-ID", contextID.String())
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected %d, got %d: %s", http.StatusNoContent, recorder.Code, recorder.Body.String())
	}
}

func TestListAreaUsers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	district := uuid.New()
	repository := &fakeRepository{
		nodes: map[uuid.UUID]Node{
			district: {ID: district, Code: "D-MSK", Name: "Masaka", ContextType: ContextDistrict, Enabled: true},
		},
		withinUserIDs: []string{"user-1", "user-2"},
	}
	router := gin.New()
	router.GET("/health-contexts/:contextId/users", NewHandler(NewService(repository), nil).ListAreaUsers)
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}

	recorder := get("/health-contexts/" + district.String() + "/users")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"userIds":["user-1","user-2"]`) {
		t.Fatalf("got %d %s", recorder.Code, recorder.Body.String())
	}
	if repository.withinContextID != district {
		t.Fatalf("queried %s, want %s", repository.withinContextID, district)
	}

	repository.withinUserIDs = nil
	if body := get("/health-contexts/" + district.String() + "/users").Body.String(); !strings.Contains(body, `"userIds":[]`) {
		t.Fatalf("no one assigned should be an empty list, got %s", body)
	}
	if code := get("/health-contexts/" + uuid.NewString() + "/users").Code; code != http.StatusNotFound {
		t.Fatalf("unknown area: got %d", code)
	}
	if code := get("/health-contexts/not-a-uuid/users").Code; code != http.StatusBadRequest {
		t.Fatalf("bad id: got %d", code)
	}
}
