package users

import (
	"context"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/http/response"
	models "github.com/moh-sso-dashboard/internal/model"
)

const (
	directoryDefaultPageSize = 10
	directoryMaxPageSize     = 100
)

// DirectoryApplication names a launcher application for the Users table.
type DirectoryApplication struct {
	ClientID    string `json:"clientId"`
	DisplayName string `json:"displayName"`
}

// DirectoryWorkArea is one of a person's work areas as the Users table shows it.
type DirectoryWorkArea struct {
	ContextID   string `json:"contextId"`
	Name        string `json:"name"`
	ContextType string `json:"contextType"`
	ScopeMode   string `json:"scopeMode"`
	IsDefault   bool   `json:"isDefault"`
	ViaGroup    bool   `json:"viaGroup"`
}

// DirectorySources is what the directory joins from other features. Each is
// optional; a missing or failing source leaves its column and filter out.
type DirectorySources struct {
	// Applications lists the launcher applications and, per user id, the
	// client ids of those the user can open.
	Applications func(ctx context.Context) ([]DirectoryApplication, map[string][]string, error)
	// WorkAreas lists each user's work areas, default first.
	WorkAreas func(ctx context.Context) (map[string][]DirectoryWorkArea, error)
	// UsersWithin lists the users whose work area is the context or one within it.
	UsersWithin func(ctx context.Context, contextID string) ([]string, error)
}

// WithDirectorySources sets what GET /admin/users/directory joins.
func (h *Handler) WithDirectorySources(sources DirectorySources) *Handler {
	h.directory = sources
	return h
}

// DirectoryQuery is one request for a page of the Users table.
type DirectoryQuery struct {
	Search        string
	Status        string // all, active, disabled, invite-pending
	NeverLoggedIn bool
	Organisation  string
	Application   string // a client id
	Sort          string // name, lastLogin
	Order         string // asc, desc
	Page          int
	PageSize      int
}

// DirectoryUser is a user row with what the caller may see of its access.
type DirectoryUser struct {
	UserResponse
	Applications []string            `json:"applications,omitempty"`
	WorkAreas    []DirectoryWorkArea `json:"workAreas,omitempty"`
}

// DirectoryPage is one page of the Users table.
type DirectoryPage struct {
	Users []DirectoryUser `json:"users"`
	// Total is how many users match the filters; AllUsers how many there are.
	Total    int `json:"total"`
	AllUsers int `json:"allUsers"`
	// Page is the page returned: the last one when the asked page is past it.
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
	// Organisations on all users, spelled as first seen, A–Z, for the filter.
	Organisations []string `json:"organisations"`
	// Applications names the launcher applications, for the column and filter.
	Applications            []DirectoryApplication `json:"applications,omitempty"`
	ApplicationsUnavailable bool                   `json:"applicationsUnavailable,omitempty"`
	WorkAreasUnavailable    bool                   `json:"workAreasUnavailable,omitempty"`
}

// ListUserDirectory returns one page of users, searched, filtered and sorted
// on the server, with each row's applications (rbac:read) and work areas
// (health_contexts:read). Only that page goes to the browser.
func (h *Handler) ListUserDirectory(c *gin.Context) {
	h.audit(c, "user.list", nil)
	ctx := c.Request.Context()
	query := DirectoryQuery{
		Search:        c.Query("q"),
		Status:        c.DefaultQuery("status", "all"),
		NeverLoggedIn: c.Query("never_logged_in") == "true",
		Organisation:  c.Query("organisation"),
		Application:   c.Query("application"),
		Sort:          c.Query("sort"),
		Order:         c.DefaultQuery("order", "asc"),
		Page:          atoiOr(c.Query("page"), 1),
		PageSize:      atoiOr(c.Query("page_size"), directoryDefaultPageSize),
	}
	workArea := strings.TrimSpace(c.Query("work_area"))
	switch query.Status {
	case "all", "active", "disabled", "invite-pending":
	default:
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "status must be all, active, disabled or invite-pending")
		return
	}
	switch query.Sort {
	case "", "name", "lastLogin":
	default:
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "sort must be name or lastLogin")
		return
	}
	if query.Order != "asc" && query.Order != "desc" {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "order must be asc or desc")
		return
	}

	auth, ok := authz.FromGin(c)
	seeApplications := ok && auth.HasPermission(authz.PermissionRBACRead) && h.directory.Applications != nil
	seeWorkAreas := ok && auth.HasPermission(authz.PermissionHealthContextsRead)
	if (query.Application != "" && !seeApplications) || (workArea != "" && (!seeWorkAreas || h.directory.UsersWithin == nil)) {
		response.Fail(c, http.StatusForbidden, "FORBIDDEN", "you cannot filter by that")
		return
	}

	users, err := h.cachedUsers(ctx)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list users")
		return
	}

	join := directoryJoin{}
	page := DirectoryPage{}
	if seeApplications {
		apps, byUser, err := h.directory.Applications(ctx)
		if err != nil {
			log.Printf("WARN: user directory: applications: %v", err)
			page.ApplicationsUnavailable = true
			if query.Application != "" {
				response.Fail(c, http.StatusServiceUnavailable, "APPLICATIONS_UNAVAILABLE", "Application access cannot be listed right now.")
				return
			}
		} else {
			page.Applications, join.applications = apps, byUser
		}
	}
	if seeWorkAreas && h.directory.WorkAreas != nil {
		areas, err := h.directory.WorkAreas(ctx)
		if err != nil {
			log.Printf("WARN: user directory: work areas: %v", err)
			page.WorkAreasUnavailable = true
		} else {
			join.workAreas = areas
		}
	}
	if workArea != "" {
		ids, err := h.directory.UsersWithin(ctx, workArea)
		if err != nil {
			response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Unknown work area.")
			return
		}
		join.within = make(map[string]bool, len(ids))
		for _, id := range ids {
			join.within[id] = true
		}
	}

	built := buildDirectoryPage(users, query, join)
	built.Applications = page.Applications
	built.ApplicationsUnavailable = page.ApplicationsUnavailable
	built.WorkAreasUnavailable = page.WorkAreasUnavailable
	response.OK(c, http.StatusOK, built)
}

// directoryJoin is the other features' data for one directory request; a nil
// map means the caller may not see it (or it could not be read).
type directoryJoin struct {
	applications map[string][]string
	workAreas    map[string][]DirectoryWorkArea
	within       map[string]bool // nil: no work-area filter
}

func buildDirectoryPage(users []models.User, query DirectoryQuery, join directoryJoin) DirectoryPage {
	pageSize := query.PageSize
	if pageSize < 1 {
		pageSize = directoryDefaultPageSize
	}
	if pageSize > directoryMaxPageSize {
		pageSize = directoryMaxPageSize
	}

	organisations := map[string]string{}
	search := strings.ToLower(strings.TrimSpace(query.Search))
	searchDigits := digitsOf(search)
	organisation := strings.ToLower(strings.TrimSpace(query.Organisation))
	matched := make([]*models.User, 0, len(users))
	for i := range users {
		u := &users[i]
		if name := strings.TrimSpace(u.Organisation); name != "" {
			if _, seen := organisations[strings.ToLower(name)]; !seen {
				organisations[strings.ToLower(name)] = name
			}
		}
		if search != "" && !userMatches(u, search, searchDigits) {
			continue
		}
		switch query.Status {
		case "active":
			if !u.Enabled {
				continue
			}
		case "disabled":
			if u.Enabled {
				continue
			}
		case "invite-pending":
			// Never signed in and still to set a password, enabled or not.
			if !u.RequirePwdChange || u.LastLoginAt != nil {
				continue
			}
		}
		if query.NeverLoggedIn && u.LastLoginAt != nil {
			continue
		}
		if organisation != "" && strings.ToLower(strings.TrimSpace(u.Organisation)) != organisation {
			continue
		}
		if join.within != nil && !join.within[u.ID] {
			continue
		}
		if query.Application != "" && !contains(join.applications[u.ID], query.Application) {
			continue
		}
		matched = append(matched, u)
	}

	sortDirectory(matched, query.Sort, query.Order == "desc")

	total := len(matched)
	lastPage := max(1, (total+pageSize-1)/pageSize)
	page := min(max(query.Page, 1), lastPage)
	start := min((page-1)*pageSize, total)
	end := min(start+pageSize, total)

	rows := make([]DirectoryUser, 0, end-start)
	for _, u := range matched[start:end] {
		row := DirectoryUser{UserResponse: toUserResponse(u)}
		if join.applications != nil {
			row.Applications = join.applications[u.ID]
		}
		if join.workAreas != nil {
			row.WorkAreas = join.workAreas[u.ID]
		}
		rows = append(rows, row)
	}

	names := make([]string, 0, len(organisations))
	for _, name := range organisations {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })

	return DirectoryPage{
		Users:         rows,
		Total:         total,
		AllUsers:      len(users),
		Page:          page,
		PageSize:      pageSize,
		Organisations: names,
	}
}

func userMatches(u *models.User, search, searchDigits string) bool {
	for _, value := range []string{u.Username, u.Email, u.FirstName, u.LastName, u.JobTitle, u.Organisation} {
		if strings.Contains(strings.ToLower(value), search) {
			return true
		}
	}
	// A phone number matches on its digits, once three are typed.
	return len(searchDigits) >= 3 && u.PhoneNumber != "" && strings.Contains(digitsOf(u.PhoneNumber), searchDigits)
}

func displayNameOf(u *models.User) string {
	if name := strings.TrimSpace(u.FirstName + " " + u.LastName); name != "" {
		return name
	}
	return u.Username
}

// sortDirectory orders by name (A–Z, case ignored) or last sign-in (oldest
// first ascending); people who never signed in come last either way. No sort
// keeps the order Keycloak returned.
func sortDirectory(users []*models.User, key string, desc bool) {
	switch key {
	case "name":
		sort.SliceStable(users, func(i, j int) bool {
			a, b := strings.ToLower(displayNameOf(users[i])), strings.ToLower(displayNameOf(users[j]))
			if desc {
				return a > b
			}
			return a < b
		})
	case "lastLogin":
		sort.SliceStable(users, func(i, j int) bool {
			a, b := users[i].LastLoginAt, users[j].LastLoginAt
			if a == nil || b == nil {
				return a != nil && b == nil
			}
			if desc {
				return a.After(*b)
			}
			return a.Before(*b)
		})
	}
}

// digitsOf keeps a phone number's digits without a leading 0, so the local
// 0772 123456 matches +256 772 123456.
func digitsOf(value string) string {
	var out strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			out.WriteRune(r)
		}
	}
	return strings.TrimPrefix(out.String(), "0")
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func atoiOr(value string, fallback int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
		return n
	}
	return fallback
}

// cachedUsers is the realm's users, read from Keycloak at most every 45
// seconds; changes made here clear the cache.
func (h *Handler) cachedUsers(ctx context.Context) ([]models.User, error) {
	var users []models.User
	if h.cache != nil {
		if ok, _ := h.cache.Get(ctx, listUsersCacheKey(), &users); ok {
			return users, nil
		}
	}
	users, err := h.service.ListUsers()
	if err != nil {
		return nil, err
	}
	if h.cache != nil {
		_ = h.cache.Set(ctx, listUsersCacheKey(), users, 45*time.Second)
	}
	return users, nil
}
