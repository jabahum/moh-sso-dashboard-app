package platform

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
)

// ErrUnknownRole: an audience role is not one of the application's roles.
var ErrUnknownRole = errors.New("not one of the application's roles")

// Person is someone with access to an application, as the platform API shows
// them: no roles, groups or contact details beyond email.
type Person struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	FirstName   string `json:"firstName,omitempty"`
	LastName    string `json:"lastName,omitempty"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// PeopleResponse is a list of people.
type PeopleResponse struct {
	Items []Person `json:"items"`
}

// ApplicationPeople finds the people who have access to an application.
type ApplicationPeople interface {
	// UserIDs returns who can open the application; with roles, only the
	// holders of those roles, which must be the application's own
	// (ErrUnknownRole otherwise).
	UserIDs(ctx context.Context, applicationID string, roles []string) (map[string]bool, error)
	// Person returns one account; ErrRequestUserNotFound when there is none.
	Person(ctx context.Context, userID string) (Person, error)
	// Search returns accounts whose username, name or email matches, at
	// most max.
	Search(ctx context.Context, query string, max int) ([]Person, error)
	// People returns the accounts with these IDs that exist, by ID.
	People(ctx context.Context, userIDs []string) (map[string]Person, error)
}

// DisplayNameFor is first and last name, or the username.
func DisplayNameFor(first, last, username string) string {
	if name := strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last)); name != "" {
		return name
	}
	return username
}

// GetPerson returns one person with access to the calling application.
// Anyone else answers 404, as if they did not exist.
func (h *Handler) GetPerson(c *gin.Context) {
	id, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || id == uuid.Nil {
		fail(c, ErrInvalid)
		return
	}
	if h.People == nil {
		fail(c, ErrUnavailable)
		return
	}
	p := c.MustGet("platform_principal").(Principal)
	users, err := h.People.UserIDs(c.Request.Context(), p.ApplicationID, nil)
	if err != nil {
		fail(c, ErrUnavailable)
		return
	}
	if !users[id.String()] {
		fail(c, ErrRequestUserNotFound)
		return
	}
	person, err := h.People.Person(c.Request.Context(), id.String())
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, http.StatusOK, person)
}

// SearchPeople searches the people with access to the calling application by
// username, name or email: search is 2–100 characters, limit 1–50 (20).
func (h *Handler) SearchPeople(c *gin.Context) {
	query := strings.TrimSpace(c.Query("search"))
	limit := 20
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			fail(c, ErrInvalid)
			return
		}
		limit = n
	}
	if n := utf8.RuneCountInString(query); n < 2 || n > 100 || hasControl(query) {
		fail(c, ErrInvalid)
		return
	}
	if h.People == nil {
		fail(c, ErrUnavailable)
		return
	}
	p := c.MustGet("platform_principal").(Principal)
	users, err := h.People.UserIDs(c.Request.Context(), p.ApplicationID, nil)
	if err != nil {
		fail(c, ErrUnavailable)
		return
	}
	found, err := h.People.Search(c.Request.Context(), query, 100)
	if err != nil {
		fail(c, ErrUnavailable)
		return
	}
	items := []Person{}
	for _, person := range found {
		if users[person.ID] {
			items = append(items, person)
			if len(items) == limit {
				break
			}
		}
	}
	c.Header("Cache-Control", "no-store")
	response.OK(c, http.StatusOK, PeopleResponse{Items: items})
}
