package users

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	models "github.com/moh-sso-dashboard/internal/model"
	"github.com/moh-sso-dashboard/internal/utils"
)

// Someone without an account asks for one on the public request form. Nothing
// is created in Keycloak until an administrator approves the request; approval
// creates the account, gives the applications and work area, and emails the
// link to set a password.

const (
	// AccountRequestUnconfirmed: waiting for the person to open the link
	// emailed to the address they gave; reviewers do not see it yet.
	AccountRequestUnconfirmed = "unconfirmed"
	AccountRequestPending     = "pending"
	AccountRequestApproved    = "approved"
	AccountRequestRejected    = "rejected"

	maxAccountRequestApplications = 20
	maxAccountRequestNote         = 500
)

var (
	ErrAccountRequestNotFound = errors.New("account request not found")
	// ErrAccountRequestLinkInvalid: the confirmation link is unknown, used or expired.
	ErrAccountRequestLinkInvalid = errors.New("this link has expired or was already used; send the request again")
	// ErrAccountRequestDecided: the request was already approved or rejected.
	ErrAccountRequestDecided = errors.New("this request has already been decided")
	// ErrAccountRequestBusy: another reviewer is approving or rejecting it now.
	ErrAccountRequestBusy = errors.New("another reviewer is deciding this request; refresh in a moment")
	// ErrAccountRequestPending: a request for this email is already waiting.
	ErrAccountRequestPending = errors.New("a request for this email is already waiting for review")
	// ErrAccountRequestInvalid wraps a message the requester or reviewer can act on.
	ErrAccountRequestInvalid = errors.New("invalid account request")
)

type AccountRequest struct {
	ID                   string     `json:"id"`
	FirstName            string     `json:"firstName"`
	LastName             string     `json:"lastName"`
	Email                string     `json:"email"`
	PhoneNumber          string     `json:"phoneNumber"`
	JobTitle             string     `json:"jobTitle"`
	District             string     `json:"district"`
	OrganisationCategory string     `json:"organisationCategory"`
	Organisation         string     `json:"organisation"`
	Applications         []string   `json:"applications"`
	Status               string     `json:"status"`
	DecisionNote         string     `json:"decisionNote,omitempty"`
	ReviewedBy           string     `json:"reviewedBy,omitempty"`
	ReviewedAt           *time.Time `json:"reviewedAt,omitempty"`
	UserID               string     `json:"userId,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
	UpdatedAt            time.Time  `json:"updatedAt"`

	// ConfirmTokenHash is the SHA-256 of the emailed link's token, while unconfirmed.
	ConfirmTokenHash string     `json:"-"`
	ConfirmExpiresAt *time.Time `json:"-"`
}

// AccountRequestInput: the public form's answers.
type AccountRequestInput struct {
	FirstName            string   `json:"firstName"`
	LastName             string   `json:"lastName"`
	Email                string   `json:"email"`
	PhoneNumber          string   `json:"phoneNumber"`
	JobTitle             string   `json:"jobTitle"`
	District             string   `json:"district"`
	OrganisationCategory string   `json:"organisationCategory"`
	Organisation         string   `json:"organisation"`
	Applications         []string `json:"applications"`
	// Website is never shown to people; a value means a bot filled the form.
	Website string `json:"website,omitempty"`
}

// AccountApplication: an application a new account can be given, with the
// roles an administrator may grant in it. AccessRoles open the application.
type AccountApplication struct {
	ClientID    string                   `json:"clientId"`
	DisplayName string                   `json:"displayName"`
	AccessRoles []string                 `json:"accessRoles"`
	Roles       []AccountApplicationRole `json:"roles"`
}

type AccountApplicationRole struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
}

// PublicApplication: what the public form shows about an application.
type PublicApplication struct {
	ClientID    string `json:"clientId"`
	DisplayName string `json:"displayName"`
}

type AccountRequestForm struct {
	Districts              []string            `json:"districts"`
	OrganisationCategories []string            `json:"organisationCategories"`
	Partners               []string            `json:"partners"`
	Applications           []PublicApplication `json:"applications"`
}

// WorkAreaNode: a district or city in the health-context hierarchy.
type WorkAreaNode struct {
	ID   string `json:"contextId"`
	Name string `json:"name"`
}

// AccountRequestReview: a request with what the reviewer needs to approve it.
type AccountRequestReview struct {
	AccountRequest
	SuggestedUsername string        `json:"suggestedUsername,omitempty"`
	SuggestedWorkArea *WorkAreaNode `json:"suggestedWorkArea,omitempty"`
}

type ApproveAccountRequestInput struct {
	Username string `json:"username"`
	// Applications: client ID to the roles to give in it.
	Applications map[string][]string `json:"applications"`
	WorkArea     *struct {
		ContextID    string `json:"contextId"`
		IncludeBelow bool   `json:"includeBelow"`
	} `json:"workArea,omitempty"`
	Note string `json:"note"`
}

type ApproveAccountRequestResult struct {
	Request         AccountRequest `json:"request"`
	UserID          string         `json:"userId"`
	Username        string         `json:"username"`
	OnboardingEmail string         `json:"onboardingEmail"`
	// Unfinished lists what could not be done after the account was created.
	Unfinished []string `json:"unfinished,omitempty"`
}

type AccountRequestStore interface {
	// Create returns ErrAccountRequestPending when one for the email is waiting.
	Create(ctx context.Context, request *AccountRequest) error
	Get(ctx context.Context, id string) (*AccountRequest, error)
	List(ctx context.Context, status string, limit int) ([]AccountRequest, error)
	// Decide returns ErrAccountRequestDecided unless the request is pending.
	Decide(ctx context.Context, id, status, note, reviewer, userID string) (*AccountRequest, error)
	// Lock holds the request for one reviewer until unlock is called, across
	// every portal instance; it returns ErrAccountRequestBusy when held.
	Lock(ctx context.Context, id string) (unlock func(), err error)
	// PendingSince counts pending requests created after since, other than exceptID.
	PendingSince(ctx context.Context, since time.Time, exceptID string) (int, error)
	// DeleteDecidedBefore removes approved and rejected requests decided before
	// the time, and unconfirmed ones whose link has expired.
	DeleteDecidedBefore(ctx context.Context, before time.Time) error
	// DeleteUnconfirmed removes the unconfirmed requests for an email, so only
	// the newest link works.
	DeleteUnconfirmed(ctx context.Context, email string) error
	// Confirm makes the unconfirmed request with this token hash pending, if
	// its link has not expired; ErrAccountRequestLinkInvalid otherwise. When a
	// request for the email is already pending it removes this one and returns
	// ErrAccountRequestPending.
	Confirm(ctx context.Context, tokenHash string) (*AccountRequest, error)
}

// AccountRequestMailer sends the email that confirms a request's address. It
// is a plain email, not a notification: nobody in the portal is told yet.
type AccountRequestMailer interface {
	Queue(ctx context.Context, msg models.Message) error
}

// accountRequestConfirmTTL: how long the link to confirm an address works.
const accountRequestConfirmTTL = 24 * time.Hour

// SetAccountRequestMailer makes requests from the public form wait until the
// person confirms their email address, when ACCOUNT_REQUEST_EMAIL_CONFIRMATION
// is on. Without a mailer (or a portal URL for the link) requests go straight
// to reviewers.
func (s *Service) SetAccountRequestMailer(mailer AccountRequestMailer) {
	s.accountRequestMailer = mailer
}

func (s *Service) confirmsAccountRequests() bool {
	return s.accountRequestMailer != nil && s.cfg != nil && s.cfg.AccountRequestEmailConfirmation &&
		strings.TrimSpace(s.cfg.FrontendBaseURL) != ""
}

// accountRequestEmailGap: admins get at most one "new account request" email
// in this time; the in-app notification still goes out for every request.
const accountRequestEmailGap = time.Hour

// accountRequestRetention: decided requests are kept this long, then deleted.
const accountRequestRetention = 180 * 24 * time.Hour

type AccountApplicationCatalog interface {
	AccountApplications(ctx context.Context) ([]AccountApplication, error)
}

type AccountWorkAreas interface {
	// Districts: district and city nodes a request's district can match.
	Districts(ctx context.Context) ([]WorkAreaNode, error)
	Assign(ctx context.Context, userID, actorID, contextID string, includeBelow bool) error
}

// SetAccountRequests turns on the account request form and its review.
func (s *Service) SetAccountRequests(store AccountRequestStore, catalog AccountApplicationCatalog, areas AccountWorkAreas) {
	s.accountRequests = store
	s.accountApplications = catalog
	s.accountWorkAreas = areas
}

func (s *Service) accountRequestsReady() error {
	if s == nil || s.accountRequests == nil || s.accountApplications == nil {
		return errors.New("account requests are not configured")
	}
	return nil
}

func invalidAccountRequest(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrAccountRequestInvalid, fmt.Sprintf(format, args...))
}

// AccountRequestForm: the choices the public form offers.
func (s *Service) AccountRequestForm(ctx context.Context) (AccountRequestForm, error) {
	if err := s.accountRequestsReady(); err != nil {
		return AccountRequestForm{}, err
	}
	apps, err := s.accountApplications.AccountApplications(ctx)
	if err != nil {
		return AccountRequestForm{}, err
	}
	public := make([]PublicApplication, 0, len(apps))
	for _, app := range apps {
		public = append(public, PublicApplication{ClientID: app.ClientID, DisplayName: app.DisplayName})
	}
	return AccountRequestForm{
		Districts:              AccountRequestDistricts,
		OrganisationCategories: AccountRequestOrganisationCategories,
		Partners:               AccountRequestPartners,
		Applications:           public,
	}, nil
}

// SubmitAccountRequest files a request from the public form. A second request
// for an email already waiting, and a form filled by a bot, are accepted
// without being stored, so the form never says whether someone already asked.
//
// With a mailer set, the request waits unconfirmed and the address is emailed
// a link; reviewers hear of it only when the link is opened (ConfirmAccountRequest).
// Anyone can type any address into the form, so this is what proves the
// person asking owns it.
func (s *Service) SubmitAccountRequest(ctx context.Context, input AccountRequestInput) error {
	if err := s.accountRequestsReady(); err != nil {
		return err
	}
	if strings.TrimSpace(input.Website) != "" {
		return nil
	}
	request, err := s.validateAccountRequest(ctx, input)
	if err != nil {
		return err
	}
	defer s.deleteOldAccountRequests(ctx)
	if s.confirmsAccountRequests() {
		return s.askToConfirmAccountRequest(ctx, request)
	}
	if err := s.accountRequests.Create(ctx, request); err != nil {
		if errors.Is(err, ErrAccountRequestPending) {
			return nil
		}
		return err
	}
	s.announceAccountRequest(ctx, request)
	return nil
}

// askToConfirmAccountRequest stores the request unconfirmed and emails the
// address a link to confirm it. Only the newest link for an address works.
func (s *Service) askToConfirmAccountRequest(ctx context.Context, request *AccountRequest) error {
	token, err := newConfirmToken()
	if err != nil {
		return err
	}
	expires := time.Now().Add(accountRequestConfirmTTL)
	request.Status = AccountRequestUnconfirmed
	request.ConfirmTokenHash = hashConfirmToken(token)
	request.ConfirmExpiresAt = &expires
	if err := s.accountRequests.DeleteUnconfirmed(ctx, request.Email); err != nil {
		return err
	}
	if err := s.accountRequests.Create(ctx, request); err != nil {
		return err
	}
	link := strings.TrimRight(strings.TrimSpace(s.cfg.FrontendBaseURL), "/") + "/request-account/confirm?token=" + url.QueryEscape(token)
	subject := fmt.Sprintf("Confirm your %s account request", s.platformName())
	// Nothing the requester typed but the address: the form is public.
	message := fmt.Sprintf("Someone asked for a %s account with this email address. If it was you, confirm the request within 24 hours; it is not sent to the administrators until you do.", s.platformName())
	ignore := "If you did not ask, ignore this email: nothing will happen."
	if err := s.accountRequestMailer.Queue(ctx, models.Message{
		To:           []models.Address{{Email: request.Email}},
		Subject:      subject,
		TemplateName: "notification",
		TemplateData: models.TemplateData{
			"Name":        "there",
			"Platform":    s.platformName(),
			"Subject":     subject,
			"Heading":     "Confirm your account request",
			"Message":     message,
			"ActionLabel": "Confirm my request",
			"ActionURL":   link,
			"Details":     ignore,
		},
		TextBody: message + "\n\n" + link + "\n\n" + ignore,
		// The link confirms the request: outbox readers must not see it.
		Metadata: map[string]string{models.MessagePrivateKey: "true"},
	}); err != nil {
		return fmt.Errorf("email the confirmation link: %w", err)
	}
	return nil
}

// ConfirmAccountRequest is the emailed link opened: the request goes to the
// reviewers, who are told as for any new request. A request for an address
// already waiting confirms silently, as a repeat request does.
func (s *Service) ConfirmAccountRequest(ctx context.Context, token string) error {
	if err := s.accountRequestsReady(); err != nil {
		return err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return ErrAccountRequestLinkInvalid
	}
	request, err := s.accountRequests.Confirm(ctx, hashConfirmToken(token))
	if errors.Is(err, ErrAccountRequestPending) {
		return nil
	}
	if err != nil {
		return err
	}
	s.announceAccountRequest(ctx, request)
	return nil
}

func newConfirmToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func hashConfirmToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Service) deleteOldAccountRequests(ctx context.Context) {
	if err := s.accountRequests.DeleteDecidedBefore(ctx, time.Now().Add(-accountRequestRetention)); err != nil {
		log.Printf("WARN: old account requests were not deleted: %v", err)
	}
}

// announceAccountRequest tells the user administrators about a request now
// waiting for review.
func (s *Service) announceAccountRequest(ctx context.Context, request *AccountRequest) {
	nt := models.AccountRequested
	message := fmt.Sprintf("%s %s (%s) asked for a portal account", request.FirstName, request.LastName, request.Organisation)
	notification := models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    message,
		TargetRole: "admin",
		Metadata: utils.MustJSON(map[string]any{
			"account_request_id": request.ID,
			"organisation":       request.Organisation,
			"district":           request.District,
			"applications":       request.Applications,
		}),
	}
	// Admins hear about the first request in an hour, in the portal and by
	// email, so a burst of requests (or a script) does not bury them. Later
	// ones wait in Users → Account requests, whose count shows them.
	recent, err := s.accountRequests.PendingSince(ctx, time.Now().Add(-accountRequestEmailGap), request.ID)
	if err == nil && recent == 0 {
		s.attachAdminEmailDelivery(
			&notification,
			"notification",
			"New account request",
			message+". Review it in Users → Account requests.",
			map[string]any{
				"Subject":     "New account request",
				"Heading":     "New account request",
				"Message":     message + ".",
				"ActionLabel": "Review request",
				"Details": fmt.Sprintf(
					"Name: %s %s\nEmail: %s\nJob title: %s\nDistrict: %s\nOrganisation: %s\nApplications: %s\n\nReview it in Users → Account requests.",
					request.FirstName,
					request.LastName,
					request.Email,
					request.JobTitle,
					request.District,
					request.Organisation,
					strings.Join(request.Applications, ", "),
				),
			},
		)
		s.notify(ctx, notification)
	}
}

func (s *Service) validateAccountRequest(ctx context.Context, input AccountRequestInput) (*AccountRequest, error) {
	clean := func(value string) string { return strings.Join(strings.Fields(value), " ") }
	request := &AccountRequest{
		FirstName:            clean(input.FirstName),
		LastName:             clean(input.LastName),
		Email:                strings.ToLower(strings.TrimSpace(input.Email)),
		PhoneNumber:          clean(input.PhoneNumber),
		JobTitle:             clean(input.JobTitle),
		District:             clean(input.District),
		OrganisationCategory: clean(input.OrganisationCategory),
		Organisation:         clean(input.Organisation),
		Status:               AccountRequestPending,
	}
	for _, field := range []struct {
		label, value string
		max          int
	}{
		{"first name", request.FirstName, 100},
		{"last name", request.LastName, 100},
		{"email", request.Email, 254},
		{"phone number", request.PhoneNumber, 30},
		{"job title", request.JobTitle, maxProfileText},
		{"district", request.District, 100},
		{"organisation category", request.OrganisationCategory, 100},
		{"organisation", request.Organisation, maxProfileText},
	} {
		if field.value == "" {
			return nil, invalidAccountRequest("%s is required", field.label)
		}
		if utf8.RuneCountInString(field.value) > field.max {
			return nil, invalidAccountRequest("%s is too long (at most %d characters)", field.label, field.max)
		}
	}
	if address, err := mail.ParseAddress(request.Email); err != nil || address.Address != request.Email || !strings.Contains(request.Email[strings.LastIndex(request.Email, "@"):], ".") {
		return nil, invalidAccountRequest("enter a valid email address")
	}
	// The same rules approval applies when it creates the account, so a
	// request that is accepted here can be approved as sent.
	phone, err := s.normalizePhone(request.PhoneNumber)
	if err != nil {
		return nil, invalidAccountRequest("enter a phone number of 8 to 15 digits, such as 0772 123456 or +256 772 123456")
	}
	request.PhoneNumber = phone
	if _, err := normalizeProfileText("Job title", request.JobTitle); err != nil {
		return nil, err
	}
	if _, err := normalizeProfileText("Organisation", request.Organisation); err != nil {
		return nil, err
	}
	if !slices.Contains(AccountRequestDistricts, request.District) {
		return nil, invalidAccountRequest("choose a district from the list")
	}
	if !slices.Contains(AccountRequestOrganisationCategories, request.OrganisationCategory) {
		return nil, invalidAccountRequest("choose an organisation category from the list")
	}

	apps, err := s.accountApplications.AccountApplications(ctx)
	if err != nil {
		return nil, err
	}
	offered := map[string]bool{}
	for _, app := range apps {
		offered[app.ClientID] = true
	}
	seen := map[string]bool{}
	for _, clientID := range input.Applications {
		clientID = strings.TrimSpace(clientID)
		if clientID == "" || seen[clientID] {
			continue
		}
		if !offered[clientID] {
			return nil, invalidAccountRequest("choose applications from the list")
		}
		seen[clientID] = true
		request.Applications = append(request.Applications, clientID)
	}
	if len(request.Applications) == 0 {
		return nil, invalidAccountRequest("choose at least one application")
	}
	if len(request.Applications) > maxAccountRequestApplications {
		return nil, invalidAccountRequest("choose at most %d applications", maxAccountRequestApplications)
	}
	return request, nil
}

// validPhone: 9 to 15 digits, with an optional leading + and spaces or dashes.
// ListAccountRequests: requests with the given status (all when empty), each
// with a suggested username and work area for the reviewer. Pending requests
// come oldest first, so those waiting longest are never pushed off the list;
// others newest first.
func (s *Service) ListAccountRequests(ctx context.Context, status string) ([]AccountRequestReview, error) {
	if err := s.accountRequestsReady(); err != nil {
		return nil, err
	}
	status = strings.TrimSpace(status)
	if status != "" && status != AccountRequestPending && status != AccountRequestApproved && status != AccountRequestRejected {
		return nil, invalidAccountRequest("unknown status %q", status)
	}
	requests, err := s.accountRequests.List(ctx, status, 200)
	if err != nil {
		return nil, err
	}
	var districts []WorkAreaNode
	if s.accountWorkAreas != nil {
		// Without the hierarchy the reviewer picks the work area by hand.
		districts, _ = s.accountWorkAreas.Districts(ctx)
	}
	reviews := make([]AccountRequestReview, 0, len(requests))
	for _, request := range requests {
		review := AccountRequestReview{AccountRequest: request}
		if request.Status == AccountRequestPending {
			review.SuggestedUsername = suggestUsername(request)
			review.SuggestedWorkArea = matchDistrict(districts, request.District)
		}
		reviews = append(reviews, review)
	}
	return reviews, nil
}

// suggestUsername: the email address's name part, in the portal's username form.
func suggestUsername(request AccountRequest) string {
	local, _, _ := strings.Cut(request.Email, "@")
	var b strings.Builder
	for _, r := range strings.ToLower(local) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// matchDistrict finds the form's district among the hierarchy's districts and
// cities: the same name first, then the name without "District" or "City".
func matchDistrict(nodes []WorkAreaNode, district string) *WorkAreaNode {
	want := strings.ToLower(strings.TrimSpace(district))
	if want == "" {
		return nil
	}
	for i := range nodes {
		if strings.ToLower(strings.TrimSpace(nodes[i].Name)) == want {
			return &nodes[i]
		}
	}
	bare := func(name string) string {
		name = strings.ToLower(strings.TrimSpace(name))
		name = strings.TrimSuffix(name, " district")
		return strings.TrimSpace(name)
	}
	if strings.HasSuffix(want, " city") {
		return nil
	}
	var found *WorkAreaNode
	for i := range nodes {
		if bare(nodes[i].Name) == bare(want) {
			if found != nil {
				return nil
			}
			found = &nodes[i]
		}
	}
	return found
}

// ApproveAccountRequest creates the account, gives the chosen applications and
// work area, and emails the link to set a password. The request stays pending
// when the account cannot be created; once it exists, the request is approved
// and anything left undone is reported.
func (s *Service) ApproveAccountRequest(ctx context.Context, id string, input ApproveAccountRequestInput, actorID uuid.UUID) (*ApproveAccountRequestResult, error) {
	if err := s.accountRequestsReady(); err != nil {
		return nil, err
	}
	// Held from the check to the decision, so a second approval or a
	// rejection can't land while the account is being created.
	unlock, err := s.accountRequests.Lock(ctx, id)
	if err != nil {
		return nil, err
	}
	defer unlock()
	request, err := s.accountRequests.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if request.Status != AccountRequestPending {
		return nil, ErrAccountRequestDecided
	}
	input.Note = strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(input.Note) > maxAccountRequestNote {
		return nil, invalidAccountRequest("keep the note to %d characters", maxAccountRequestNote)
	}
	username := strings.ToLower(strings.TrimSpace(input.Username))
	if username == "" {
		username = suggestUsername(*request)
	}
	if username == "" {
		return nil, invalidAccountRequest("username is required")
	}
	grants, err := s.accountGrants(ctx, input.Applications)
	if err != nil {
		return nil, err
	}
	var workArea string
	var includeBelow bool
	if input.WorkArea != nil && strings.TrimSpace(input.WorkArea.ContextID) != "" {
		if s.accountWorkAreas == nil {
			return nil, invalidAccountRequest("work areas are not available")
		}
		workArea, includeBelow = strings.TrimSpace(input.WorkArea.ContextID), input.WorkArea.IncludeBelow
	}

	enabled := true
	user, invite, err := s.CreateUserAndInvite(ctx, CreateUserRequest{
		Username:     username,
		Email:        request.Email,
		FirstName:    request.FirstName,
		LastName:     request.LastName,
		Enabled:      &enabled,
		PhoneNumber:  request.PhoneNumber,
		JobTitle:     request.JobTitle,
		Organisation: request.Organisation,
	}, actorID)
	if err != nil {
		return nil, err
	}

	var unfinished []string
	userID, err := uuid.Parse(user.ID)
	if err != nil {
		return nil, fmt.Errorf("account %s was created with an unexpected id %q: %w", user.Username, user.ID, err)
	}
	for _, grant := range grants {
		// Through the service, as any other grant: the applications hear of
		// the new access and the identity-sync hooks run.
		if err := s.AddUserClientRoles(ctx, userID, grant.clientID, "", grant.roles, actorID); err != nil {
			unfinished = append(unfinished, fmt.Sprintf("%s was not given (%v); give it from Roles and access", grant.displayName, err))
		}
	}
	if workArea != "" {
		if err := s.accountWorkAreas.Assign(ctx, user.ID, actorID.String(), workArea, includeBelow); err != nil {
			unfinished = append(unfinished, fmt.Sprintf("the work area was not set (%v); set it from Roles and access", err))
		}
	}
	if invite == InviteFailed {
		unfinished = append(unfinished, "the email to set a password was not sent; resend it from the user's actions")
	}

	decided, err := s.accountRequests.Decide(ctx, request.ID, AccountRequestApproved, input.Note, actorID.String(), user.ID)
	if err != nil {
		// The account exists; say so rather than leave the reviewer guessing.
		return nil, fmt.Errorf("account %s was created, but the request could not be marked approved: %w", user.Username, err)
	}
	return &ApproveAccountRequestResult{
		Request:         *decided,
		UserID:          user.ID,
		Username:        user.Username,
		OnboardingEmail: invite,
		Unfinished:      unfinished,
	}, nil
}

type accountGrant struct {
	clientID, displayName string
	roles                 []string
}

// accountGrants checks the chosen roles against the applications on offer.
func (s *Service) accountGrants(ctx context.Context, chosen map[string][]string) ([]accountGrant, error) {
	if len(chosen) == 0 {
		return nil, nil
	}
	apps, err := s.accountApplications.AccountApplications(ctx)
	if err != nil {
		return nil, err
	}
	grants := make([]accountGrant, 0, len(chosen))
	for _, app := range apps {
		roles, ok := chosen[app.ClientID]
		if !ok {
			continue
		}
		allowed := map[string]bool{}
		for _, role := range app.AccessRoles {
			allowed[role] = true
		}
		for _, role := range app.Roles {
			allowed[role.Name] = true
		}
		var picked []string
		for _, role := range roles {
			role = strings.TrimSpace(role)
			if role == "" || slices.Contains(picked, role) {
				continue
			}
			if !allowed[role] {
				return nil, invalidAccountRequest("%s cannot be given in %s", role, app.DisplayName)
			}
			picked = append(picked, role)
		}
		if len(picked) > 0 {
			grants = append(grants, accountGrant{clientID: app.ClientID, displayName: app.DisplayName, roles: picked})
		}
	}
	for clientID := range chosen {
		if !slices.ContainsFunc(apps, func(app AccountApplication) bool { return app.ClientID == clientID }) {
			return nil, invalidAccountRequest("%s cannot be given to a new account", clientID)
		}
	}
	slices.SortFunc(grants, func(a, b accountGrant) int { return strings.Compare(a.clientID, b.clientID) })
	return grants, nil
}

// RejectAccountRequest records the decision and emails the person who asked;
// no account is created.
// RejectAccountRequest records the decision. emailApplicant tells the address
// on the request; a reviewer turns it off for a request that looks made up,
// since anyone can type someone else's email into the public form.
func (s *Service) RejectAccountRequest(ctx context.Context, id, note string, emailApplicant bool, actorID uuid.UUID) (*AccountRequest, error) {
	if err := s.accountRequestsReady(); err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxAccountRequestNote {
		return nil, invalidAccountRequest("keep the note to %d characters", maxAccountRequestNote)
	}
	unlock, err := s.accountRequests.Lock(ctx, id)
	if err != nil {
		return nil, err
	}
	defer unlock()
	decided, err := s.accountRequests.Decide(ctx, id, AccountRequestRejected, note, actorID.String(), "")
	if err != nil {
		return nil, err
	}
	s.notifyAccountRequestRejected(ctx, *decided, emailApplicant)
	return decided, nil
}

// notifyAccountRequestRejected tells the user administrators who review
// requests and, unless the reviewer chose not to, emails the address on the
// request with the reviewer's note so the person is not left waiting.
//
// The email uses nothing the requester typed but the address: the form is
// public, so the name could be anyone's words sent under the portal's name.
func (s *Service) notifyAccountRequestRejected(ctx context.Context, request AccountRequest, emailApplicant bool) {
	email := strings.TrimSpace(request.Email)
	emailApplicant = emailApplicant && email != ""
	name := strings.TrimSpace(request.FirstName + " " + request.LastName)
	t := models.AccountRequestRejected
	told := fmt.Sprintf("A request for a %s account was made with this email address, and it was not approved.", s.platformName())
	if request.DecisionNote != "" {
		told += " Note from the reviewer: " + request.DecisionNote
	}
	told += " If you asked for it, you can send a new request from the portal's sign-in page. If you did not, you can ignore this email: no account was created."
	admins := fmt.Sprintf("%s's account request was not approved; they were told by email", name)
	if !emailApplicant {
		admins = fmt.Sprintf("%s's account request was not approved; they were not emailed", name)
	}
	portal := ""
	if s.cfg != nil {
		portal = strings.TrimSpace(s.cfg.FrontendBaseURL)
	}
	notification := models.Notification{
		Type:       string(t),
		Title:      t.Title(),
		Severity:   t.Severity(),
		Message:    admins,
		TargetRole: "admin",
		Metadata: utils.MustJSON(map[string]any{
			"account_request_id": request.ID,
			"organisation":       request.Organisation,
			"applicant_emailed":  emailApplicant,
		}),
	}
	if emailApplicant {
		notification.Deliveries = []models.NotificationDeliveryRequest{{
			Channel:      models.NotificationChannelEmail,
			Recipient:    map[string]any{"email": email},
			TemplateName: "notification",
			TemplateData: map[string]any{
				// Not the name on the request; see above.
				"Name":        "there",
				"Platform":    s.platformName(),
				"Subject":     t.Title(),
				"Heading":     t.Title(),
				"Message":     told,
				"ActionLabel": "Open the portal",
				"ActionURL":   portal,
			},
			Payload:     map[string]any{"subject": t.Title(), "text_body": told},
			MaxAttempts: 5,
		}}
	}
	s.notify(ctx, notification)
}
