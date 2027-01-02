package bearer

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mohuganda/moh-sso-dashboard/backend/core/appauth/signin"
	"github.com/mohuganda/moh-sso-dashboard/backend/core/platform/client"
)

// Defaults and limits.
const (
	DefaultLeeway      = 30 * time.Second
	MaxLeeway          = 2 * time.Minute
	DefaultDecisionTTL = time.Minute
	MaxDecisionTTL     = 5 * time.Minute
	DefaultKeysTTL     = 15 * time.Minute
	DefaultKeysRefresh = 30 * time.Second
	DefaultCacheSize   = 10000
	defaultHTTPTimeout = 10 * time.Second
)

// KeycloakJWKSPath is where a Keycloak realm publishes its signing keys,
// relative to the issuer.
const KeycloakJWKSPath = "/protocol/openid-connect/certs"

// Config configures a Verifier.
type Config struct {
	// Issuer is the realm's public issuer, exactly as in the tokens. It must
	// be an absolute https URL.
	Issuer string
	// JWKSURL is where the issuer publishes its keys. Default:
	// Issuer + KeycloakJWKSPath. It must be https.
	JWKSURL string
	// Audience is the application API's audience; a token's aud must contain
	// it. Keycloak adds it through an audience mapper on the phone client.
	Audience string
	// AuthorizedParties are the Keycloak clients whose tokens the API
	// accepts (the token's azp), for example "poesgo-mobile".
	AuthorizedParties []string

	// ApplicationID is the application's registry ID and interactive client
	// ID, for example "poesgo". The portal decision is asked for it, and
	// token roles are read from resource_access[ApplicationID]. Required
	// with Portal or AccessRole.
	ApplicationID string
	// Portal, when set, is asked for the person's current access decision
	// (GET /api/v1/platform/applications/{ApplicationID}/access) with the
	// phone's own token. *client.Client implements it. The token then needs
	// the portal's audience and the identity:read scope too.
	Portal signin.PortalAccess
	// DecisionTTL is how long a portal decision is reused for the same
	// token, refusals included: the longest a portal suspension can take to
	// reach the API. Default DefaultDecisionTTL; at most MaxDecisionTTL.
	DecisionTTL time.Duration
	// Grace, when positive, lets a person whose last positive decision is at
	// most Grace old keep working while the portal cannot be reached. Zero
	// (the default) fails closed: no decision, no access.
	Grace time.Duration
	// AccessRole, when set, must be among the person's roles: the decision's
	// roles when Portal is set, otherwise the token's roles for
	// ApplicationID. Typically signin.AccessRole(ApplicationID).
	AccessRole string

	// Accounts, when set, maps the subject to the linked local account the
	// same way web sign-in does (signin.Accounts). The revocation check gets
	// the token's auth_time (the original sign-in, unchanged by refreshes),
	// or its iat when the token has no auth_time.
	Accounts signin.Accounts

	// Leeway is the clock skew allowed on exp, nbf and iat. Default
	// DefaultLeeway; at most MaxLeeway.
	Leeway time.Duration
	// HTTPClient fetches the issuer's keys. Nil uses a client with a 10
	// second timeout. Redirects are never followed.
	HTTPClient *http.Client
	// KeysTTL is how long fetched keys are used before they are refetched.
	// Default DefaultKeysTTL.
	KeysTTL time.Duration
	// KeysRefresh is the least time between two key fetches, so tokens
	// naming unknown keys can't flood the issuer. Default
	// DefaultKeysRefresh.
	KeysRefresh time.Duration
	// CacheSize bounds the cached decisions. Default DefaultCacheSize.
	CacheSize int
	// OnError receives failures to reach the issuer, the portal or the
	// account store, and each use of Grace. Never tokens.
	OnError func(error)
	// Now defaults to time.Now.
	Now func() time.Time
}

// Result is the person a token was accepted for.
type Result struct {
	Issuer  string
	Subject string
	// Username is preferred_username.
	Username      string
	Email         string
	EmailVerified bool
	Name          string
	// AuthorizedParty is the client the token was issued to (azp).
	AuthorizedParty string
	// SessionID is the Keycloak session (sid, or session_state).
	SessionID string
	Scopes    []string
	IssuedAt  time.Time
	ExpiresAt time.Time
	// AuthTime is when the person signed in (auth_time). Keycloak keeps it
	// across token refreshes, while iat changes on every refresh, so it is
	// the time the revocation check uses. It is IssuedAt when the token has
	// no auth_time.
	AuthTime time.Time
	// TokenRoles are resource_access[ApplicationID].roles: what the person
	// held when the token was issued.
	TokenRoles []string
	// Roles are the portal decision's roles when Portal is set, otherwise
	// TokenRoles.
	Roles []string
	// Permissions are the portal decision's permissions; empty without
	// Portal.
	Permissions []string
	// Access is the full portal decision, including health contexts; nil
	// without Portal.
	Access *client.UserAccess
	// AccountID is the linked local account; empty without Accounts.
	AccountID string
	// Grace is true when the portal could not be reached and the person's
	// last positive decision was used.
	Grace bool
}

// HasRole reports whether role is among Roles.
func (r Result) HasRole(role string) bool { return slices.Contains(r.Roles, role) }

// HasPermission reports whether permission is among Permissions.
func (r Result) HasPermission(permission string) bool {
	return slices.Contains(r.Permissions, permission)
}

// Verifier accepts portal access tokens sent by an application's phone app.
// It is safe for concurrent use; create one per process and reuse it, so
// its key and decision caches are shared.
type Verifier struct {
	cfg       Config
	keys      *keySet
	decisions *decisions
}

// New checks cfg and returns a Verifier. It does not contact the issuer.
func New(cfg Config) (*Verifier, error) {
	cfg.Issuer = strings.TrimSpace(cfg.Issuer)
	if !httpsURL(cfg.Issuer) {
		return nil, errors.New("bearer: Issuer must be an absolute https URL")
	}
	if cfg.JWKSURL == "" {
		cfg.JWKSURL = strings.TrimRight(cfg.Issuer, "/") + KeycloakJWKSPath
	}
	if !httpsURL(cfg.JWKSURL) {
		return nil, errors.New("bearer: JWKSURL must be an absolute https URL")
	}
	if strings.TrimSpace(cfg.Audience) == "" {
		return nil, errors.New("bearer: Audience is required")
	}
	if len(cfg.AuthorizedParties) == 0 || slices.Contains(cfg.AuthorizedParties, "") {
		return nil, errors.New("bearer: AuthorizedParties needs at least one client ID, and no empty one")
	}
	if (cfg.Portal != nil || cfg.AccessRole != "") && cfg.ApplicationID == "" {
		return nil, errors.New("bearer: ApplicationID is required with Portal or AccessRole")
	}
	switch {
	case cfg.DecisionTTL < 0, cfg.DecisionTTL > MaxDecisionTTL:
		return nil, fmt.Errorf("bearer: DecisionTTL must be between 0 and %s", MaxDecisionTTL)
	case cfg.Leeway < 0, cfg.Leeway > MaxLeeway:
		return nil, fmt.Errorf("bearer: Leeway must be between 0 and %s", MaxLeeway)
	case cfg.Grace < 0, cfg.KeysTTL < 0, cfg.KeysRefresh < 0, cfg.CacheSize < 0:
		return nil, errors.New("bearer: Grace, KeysTTL, KeysRefresh and CacheSize can't be negative")
	}
	if cfg.DecisionTTL == 0 {
		cfg.DecisionTTL = DefaultDecisionTTL
	}
	if cfg.Leeway == 0 {
		cfg.Leeway = DefaultLeeway
	}
	if cfg.KeysTTL == 0 {
		cfg.KeysTTL = DefaultKeysTTL
	}
	if cfg.KeysRefresh == 0 {
		cfg.KeysRefresh = DefaultKeysRefresh
	}
	if cfg.CacheSize == 0 {
		cfg.CacheSize = DefaultCacheSize
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	httpClient := &http.Client{Timeout: defaultHTTPTimeout}
	if cfg.HTTPClient != nil {
		copied := *cfg.HTTPClient
		httpClient = &copied
	}
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	cfg.AuthorizedParties = slices.Clone(cfg.AuthorizedParties)
	v := &Verifier{
		cfg:  cfg,
		keys: &keySet{url: cfg.JWKSURL, client: httpClient, now: cfg.Now, ttl: cfg.KeysTTL, minRefresh: cfg.KeysRefresh},
	}
	v.keys.onError = v.report
	if cfg.Portal != nil {
		v.decisions = newDecisions(cfg.Portal, cfg.ApplicationID, cfg.DecisionTTL, cfg.Grace, cfg.CacheSize, cfg.Now)
	}
	return v, nil
}

// TokenFromHeader returns the token in an Authorization header value
// ("Bearer <token>", scheme case-insensitive), or false.
func TokenFromHeader(authorization string) (string, bool) {
	scheme, token, ok := strings.Cut(strings.TrimSpace(authorization), " ")
	token = strings.TrimSpace(token)
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t") {
		return "", false
	}
	return token, true
}

// Authenticate checks the Authorization header value of one request: the
// token's signature, issuer, times, audience, authorized party and type;
// then, as configured, the portal's access decision, the access role and
// the linked local account. It returns the person, or an *Error whose Code
// is one of the mobile contract's codes.
func (v *Verifier) Authenticate(ctx context.Context, authorization string) (Result, error) {
	raw, ok := TokenFromHeader(authorization)
	if !ok {
		return Result{}, refuse(CodeInvalidToken, errors.New("no bearer token"))
	}
	return v.AuthenticateToken(ctx, raw)
}

// AuthenticateToken is Authenticate for a token already taken from its
// header.
func (v *Verifier) AuthenticateToken(ctx context.Context, raw string) (Result, error) {
	c, err := verifySignature(ctx, v.keys, raw)
	if err != nil {
		return Result{}, err // key fetch failures are reported by the key set
	}
	if err := v.checkClaims(c); err != nil {
		return Result{}, err
	}
	res := Result{
		Issuer: c.Issuer, Subject: c.Subject, Username: c.PreferredUsername,
		Email: c.Email, EmailVerified: c.EmailVerified, Name: c.Name,
		AuthorizedParty: c.AuthorizedParty, SessionID: c.SessionID,
		Scopes: strings.Fields(c.Scope), IssuedAt: c.IssuedAt.Time, ExpiresAt: c.Expiry.Time,
		AuthTime: c.IssuedAt.Time,
	}
	if c.AuthTime.set {
		res.AuthTime = c.AuthTime.Time
	}
	if res.SessionID == "" {
		res.SessionID = c.SessionState
	}
	if v.cfg.ApplicationID != "" {
		res.TokenRoles = slices.Clone(c.ResourceAccess[v.cfg.ApplicationID].Roles)
	}
	res.Roles = res.TokenRoles
	if v.decisions != nil {
		// Within the leeway after exp the portal already refuses the token;
		// the phone should refresh it, not sign in again.
		if !v.cfg.Now().Before(c.Expiry.Time) {
			return Result{}, refuse(CodeTokenExpired, errors.New("expired; the portal would refuse it"))
		}
		access, grace, err := v.decisions.decide(ctx, raw, c.Subject, c.Expiry.Time)
		if CodeOf(err) == CodeSessionEnded && !v.cfg.Now().Add(v.cfg.Leeway).Before(c.Expiry.Time) {
			// The portal's clock may be ahead of ours: treat it as expiry.
			return Result{}, refuse(CodeTokenExpired, err)
		}
		if grace {
			v.report(errors.New("bearer: portal unavailable; admitted on the last access decision (grace)"))
		}
		if err != nil {
			if CodeOf(err) == CodeUnavailable {
				v.report(err)
			}
			return Result{}, err
		}
		access.Roles = slices.Clone(access.Roles)
		access.Permissions = slices.Clone(access.Permissions)
		res.Access, res.Roles, res.Permissions, res.Grace = &access, access.Roles, access.Permissions, grace
	}
	if v.cfg.AccessRole != "" && !slices.Contains(res.Roles, v.cfg.AccessRole) {
		return Result{}, refuse(CodeNotAssigned, errors.New("access role missing"))
	}
	if v.cfg.Accounts != nil {
		// auth_time, not iat: a refreshed token has a new iat, and must not
		// outlive a revocation made after the original sign-in.
		accountID, err := v.cfg.Accounts.SignInAccount(ctx, c.Issuer, c.Subject, res.AuthTime)
		switch {
		case errors.Is(err, signin.ErrRevoked):
			return Result{}, refuse(CodeSessionEnded, err)
		case errors.Is(err, signin.ErrIneligible):
			return Result{}, refuse(CodeSuspended, err)
		case errors.Is(err, signin.ErrNotLinked):
			return Result{}, refuse(CodeNotAssigned, err)
		case err != nil:
			err = refuse(CodeUnavailable, err)
			v.report(err)
			return Result{}, err
		case accountID == "":
			return Result{}, refuse(CodeNotAssigned, signin.ErrNotLinked)
		}
		res.AccountID = accountID
	}
	return res, nil
}

func (v *Verifier) checkClaims(c claims) error {
	now, leeway := v.cfg.Now(), v.cfg.Leeway
	invalid := func(reason string) error { return refuse(CodeInvalidToken, errors.New(reason)) }
	switch {
	case c.Issuer != v.cfg.Issuer:
		return invalid("wrong issuer")
	case c.Subject == "":
		return invalid("no subject")
	case !strings.EqualFold(c.Type, "Bearer"):
		return invalid("not an access token")
	case !slices.Contains(c.Audience, v.cfg.Audience):
		return invalid("audience lacks the API")
	case !slices.Contains(v.cfg.AuthorizedParties, c.AuthorizedParty):
		return invalid("authorized party not allowed")
	case !c.Expiry.set:
		return invalid("no expiry")
	case c.NotBefore.set && now.Add(leeway).Before(c.NotBefore.Time):
		return invalid("not yet valid")
	case c.IssuedAt.set && now.Add(leeway).Before(c.IssuedAt.Time):
		return invalid("issued in the future")
	case c.AuthTime.set && now.Add(leeway).Before(c.AuthTime.Time):
		return invalid("signed in in the future")
	case !now.Add(-leeway).Before(c.Expiry.Time):
		return refuse(CodeTokenExpired, errors.New("expired"))
	}
	return nil
}

func (v *Verifier) report(err error) {
	if v.cfg.OnError != nil {
		v.cfg.OnError(err)
	}
}

func httpsURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

type contextKey struct{}

// WithResult returns ctx carrying res.
func WithResult(ctx context.Context, res Result) context.Context {
	return context.WithValue(ctx, contextKey{}, res)
}

// FromContext returns the Result Middleware stored in ctx.
func FromContext(ctx context.Context) (Result, bool) {
	res, ok := ctx.Value(contextKey{}).(Result)
	return res, ok
}

// Middleware admits requests whose Authorization header Authenticate
// accepts, with the Result in the request context (FromContext), and
// answers every other request with WriteError.
func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := v.Authenticate(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			WriteError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithResult(r.Context(), res)))
	})
}
