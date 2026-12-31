package users

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
)

// errorRepository fails reads and writes with the given errors.
type errorRepository struct {
	Repository
	getErr, updateErr, deleteErr error
}

func (r *errorRepository) GetUserByID(id uuid.UUID) (*models.User, error) {
	if r.getErr != nil {
		return nil, fmt.Errorf("keycloak user not found: %w", r.getErr)
	}
	return &models.User{ID: id.String(), Username: "ada", Email: "ada@example.invalid", Enabled: true}, nil
}
func (r *errorRepository) UpdateUser(*models.User) error { return r.updateErr }
func (r *errorRepository) DeleteUser(string) error       { return r.deleteErr }

// The user endpoints say what went wrong: 400 for a missing field, 404 for an
// unknown account, 409 for an email another account has, and 500, not 404,
// when the identity service fails.
func TestUserEndpointsAnswerWithTheRightStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	outage := errors.New("connection refused")
	id := uuid.NewString()
	for _, c := range []struct {
		name         string
		repo         *errorRepository
		method, path string
		body         string
		status       int
		code         string
	}{
		{"create without username", &errorRepository{}, http.MethodPost, "/users", `{"email":"ada@example.invalid"}`, http.StatusBadRequest, "VALIDATION_FAILED"},
		{"create without email", &errorRepository{}, http.MethodPost, "/users", `{"username":"ada"}`, http.StatusBadRequest, "VALIDATION_FAILED"},
		{"get unknown", &errorRepository{getErr: keycloak.ErrUserNotFound}, http.MethodGet, "/users/" + id, "", http.StatusNotFound, "USER_NOT_FOUND"},
		{"get during outage", &errorRepository{getErr: outage}, http.MethodGet, "/users/" + id, "", http.StatusInternalServerError, "INTERNAL_ERROR"},
		{"update to a taken email", &errorRepository{updateErr: fmt.Errorf("keycloak update failed: %w", keycloak.ErrUserConflict)}, http.MethodPut, "/users/" + id, `{"email":"taken@example.invalid"}`, http.StatusConflict, "USER_EXISTS"},
		{"update unknown", &errorRepository{getErr: keycloak.ErrUserNotFound}, http.MethodPut, "/users/" + id, `{"first_name":"Ada"}`, http.StatusNotFound, "USER_NOT_FOUND"},
		{"delete unknown", &errorRepository{getErr: keycloak.ErrUserNotFound}, http.MethodDelete, "/users/" + id, "", http.StatusNotFound, "USER_NOT_FOUND"},
		{"delete during outage", &errorRepository{deleteErr: outage}, http.MethodDelete, "/users/" + id, "", http.StatusInternalServerError, "INTERNAL_ERROR"},
	} {
		t.Run(c.name, func(t *testing.T) {
			handler := NewHandler(NewService(c.repo, nil), nil, nil)
			router := gin.New()
			router.Use(func(ctx *gin.Context) {
				ctx.Set("user_id", uuid.NewString())
				ctx.Set("is_admin", true)
			})
			router.POST("/users", handler.CreateUser)
			router.GET("/users/:id", handler.GetUser)
			router.PUT("/users/:id", handler.UpdateUser)
			router.DELETE("/users/:id", handler.DeleteUser)
			r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != c.status || !strings.Contains(w.Body.String(), c.code) {
				t.Fatalf("status %d, want %d %s: %s", w.Code, c.status, c.code, w.Body.String())
			}
		})
	}
}
