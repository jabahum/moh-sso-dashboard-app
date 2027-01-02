package bearer_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mohuganda/moh-sso-dashboard/backend/core/appauth/bearer"
	"github.com/mohuganda/moh-sso-dashboard/backend/core/appauth/bearer/bearertest"
	"github.com/mohuganda/moh-sso-dashboard/backend/core/appauth/signin"
	"github.com/mohuganda/moh-sso-dashboard/backend/core/platform/client"
)

const (
	app      = "poesgo"
	mobile   = "poesgo-mobile"
	audience = "poesgo-api"
	portal   = "moh-platform-api"
)

// clock is a settable time source.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *clock { return &clock{now: time.Now()} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// fakePortal answers access decisions for sub-1 unless told otherwise.
type fakePortal struct {
	mu     sync.Mutex
	calls  int
	err    error
	access client.UserAccess
	block  chan struct{}
}

func (p *fakePortal) Access(_ context.Context, token, clientID string) (client.UserAccess, error) {
	if p.block != nil {
		<-p.block
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if token == "" || clientID != app {
		return client.UserAccess{}, client.ErrInvalid
	}
	return p.access, p.err
}

func (p *fakePortal) set(access client.UserAccess, err error) {
	p.mu.Lock()
	p.access, p.err = access, err
	p.mu.Unlock()
}

func (p *fakePortal) Calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func granted(sub string) client.UserAccess {
	return client.UserAccess{ApplicationID: app, Subject: sub, Roles: []string{"poesgo_access", "screener"}, Permissions: []string{"screening.create"}}
}

type setup struct {
	iss    *bearertest.Issuer
	clock  *clock
	portal *fakePortal
	errors atomic.Int64
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	return &setup{iss: bearertest.NewIssuer(t), clock: newClock(), portal: &fakePortal{access: granted("sub-1")}}
}

func (s *setup) config() bearer.Config {
	return bearer.Config{
		Issuer: s.iss.URL, Audience: audience, AuthorizedParties: []string{mobile},
		ApplicationID: app, HTTPClient: s.iss.Client, Now: s.clock.Now,
		OnError: func(error) { s.errors.Add(1) },
	}
}

func (s *setup) verifier(t *testing.T, edit func(*bearer.Config)) *bearer.Verifier {
	t.Helper()
	cfg := s.config()
	if edit != nil {
		edit(&cfg)
	}
	v, err := bearer.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (s *setup) token(edit func(map[string]any)) string {
	c := s.iss.Claims("sub-1", mobile, audience, portal)
	c["resource_access"] = map[string]any{app: map[string]any{"roles": []string{"poesgo_access"}}}
	if edit != nil {
		edit(c)
	}
	return s.iss.Token(c)
}

func wantCode(t *testing.T, err error, want bearer.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("accepted; want %s", want)
	}
	if got := bearer.CodeOf(err); got != want {
		t.Fatalf("code %s (%v), want %s", got, err, want)
	}
}

func TestAcceptsAValidToken(t *testing.T) {
	s := newSetup(t)
	v := s.verifier(t, nil)
	res, err := v.Authenticate(context.Background(), "Bearer "+s.token(nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.Subject != "sub-1" || res.Issuer != s.iss.URL || res.Username != "user-sub-1" || res.Email != "sub-1@example.org" ||
		!res.EmailVerified || res.AuthorizedParty != mobile || res.SessionID != "session-sub-1" ||
		len(res.Scopes) != 3 || res.ExpiresAt.IsZero() || res.IssuedAt.IsZero() {
		t.Fatalf("result %+v", res)
	}
	if !res.HasRole("poesgo_access") || res.Access != nil || len(res.Permissions) != 0 {
		t.Fatalf("token roles only without a portal: %+v", res)
	}
	// The scheme is case-insensitive.
	if _, err := v.Authenticate(context.Background(), "bearer "+s.token(nil)); err != nil {
		t.Fatal(err)
	}
}

func TestRefusesBadTokens(t *testing.T) {
	s := newSetup(t)
	v := s.verifier(t, nil)
	good := s.token(nil)
	parts := strings.Split(good, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(payload), "sub-1", "sub-2", 1))) + "." + parts[2]
	none := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`)) + "." + parts[1] + "."
	hs := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT","kid":"test-key-0"}`)) + "." + parts[1] + "." + parts[2]
	claims := s.iss.Claims("sub-1", mobile, audience)
	untrusted := bearertest.Sign(bearertest.UntrustedKey(), map[string]any{"alg": "RS256", "kid": "test-key-0"}, claims)
	unknownKid := bearertest.Sign(bearertest.UntrustedKey(), map[string]any{"alg": "RS256", "kid": "made-up"}, claims)
	crit := bearertest.Sign(bearertest.UntrustedKey(), map[string]any{"alg": "RS256", "kid": "test-key-0", "crit": []string{"exp"}}, claims)

	cases := map[string]string{
		"missing":           "",
		"wrong scheme":      "Basic " + good,
		"no token":          "Bearer ",
		"two tokens":        "Bearer " + good + " " + good,
		"not a JWT":         "Bearer not-a-jwt",
		"tampered payload":  "Bearer " + tampered,
		"alg none":          "Bearer " + none,
		"alg HS256":         "Bearer " + hs,
		"untrusted key":     "Bearer " + untrusted,
		"unknown kid":       "Bearer " + unknownKid,
		"critical header":   "Bearer " + crit,
		"oversized":         "Bearer " + strings.Repeat("a", 17<<10) + ".b.c",
		"wrong issuer":      "Bearer " + s.token(func(c map[string]any) { c["iss"] = "https://other.example.org/realms/moh" }),
		"no subject":        "Bearer " + s.token(func(c map[string]any) { delete(c, "sub") }),
		"wrong audience":    "Bearer " + s.token(func(c map[string]any) { c["aud"] = []string{portal} }),
		"no audience":       "Bearer " + s.token(func(c map[string]any) { delete(c, "aud") }),
		"other client":      "Bearer " + s.token(func(c map[string]any) { c["azp"] = "poesgo" }),
		"no azp":            "Bearer " + s.token(func(c map[string]any) { delete(c, "azp") }),
		"ID token":          "Bearer " + s.token(func(c map[string]any) { c["typ"] = "ID" }),
		"refresh token":     "Bearer " + s.token(func(c map[string]any) { c["typ"] = "Refresh" }),
		"no typ":            "Bearer " + s.token(func(c map[string]any) { delete(c, "typ") }),
		"no exp":            "Bearer " + s.token(func(c map[string]any) { delete(c, "exp") }),
		"bad exp":           "Bearer " + s.token(func(c map[string]any) { c["exp"] = "tomorrow" }),
		"not yet valid":     "Bearer " + s.token(func(c map[string]any) { c["nbf"] = time.Now().Add(5 * time.Minute).Unix() }),
		"issued in future":  "Bearer " + s.token(func(c map[string]any) { c["iat"] = time.Now().Add(5 * time.Minute).Unix() }),
		"aud of wrong type": "Bearer " + s.token(func(c map[string]any) { c["aud"] = 42 }),
	}
	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := v.Authenticate(context.Background(), header)
			wantCode(t, err, bearer.CodeInvalidToken)
			if !errors.Is(err, bearer.ErrInvalidToken) || errors.Is(err, bearer.ErrTokenExpired) {
				t.Fatalf("errors.Is mismatch: %v", err)
			}
			if strings.Contains(err.Error(), good) {
				t.Fatal("token in error message")
			}
		})
	}
}

func TestTimesAllowLeeway(t *testing.T) {
	s := newSetup(t)
	v := s.verifier(t, func(c *bearer.Config) { c.Leeway = 30 * time.Second })
	ctx := context.Background()
	justExpired := s.token(func(c map[string]any) { c["exp"] = time.Now().Add(-10 * time.Second).Unix() })
	if _, err := v.Authenticate(ctx, "Bearer "+justExpired); err != nil {
		t.Fatalf("within leeway: %v", err)
	}
	expired := s.token(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() })
	_, err := v.Authenticate(ctx, "Bearer "+expired)
	wantCode(t, err, bearer.CodeTokenExpired)
	if status, _, _ := bearer.ErrorResponse(err); status != http.StatusUnauthorized {
		t.Fatalf("status %d", status)
	}
	soon := s.token(func(c map[string]any) { c["nbf"] = time.Now().Add(10 * time.Second).Unix() })
	if _, err := v.Authenticate(ctx, "Bearer "+soon); err != nil {
		t.Fatalf("nbf within leeway: %v", err)
	}
	// A single string aud is accepted.
	single := s.token(func(c map[string]any) { c["aud"] = audience })
	if _, err := v.Authenticate(ctx, "Bearer "+single); err != nil {
		t.Fatal(err)
	}
}

func TestKeyRotationAndCaching(t *testing.T) {
	s := newSetup(t)
	v := s.verifier(t, func(c *bearer.Config) { c.KeysRefresh = time.Second; c.KeysTTL = time.Minute })
	ctx := context.Background()
	for range 3 {
		if _, err := v.Authenticate(ctx, "Bearer "+s.token(nil)); err != nil {
			t.Fatal(err)
		}
	}
	if s.iss.Fetches() != 1 {
		t.Fatalf("keys fetched %d times, want 1", s.iss.Fetches())
	}

	// A token signed with a new key makes the verifier refetch, but only
	// once per KeysRefresh.
	s.iss.Rotate(false)
	s.clock.Advance(2 * time.Second)
	rotated := s.token(nil)
	if _, err := v.Authenticate(ctx, "Bearer "+rotated); err != nil {
		t.Fatalf("after rotation: %v", err)
	}
	if s.iss.Fetches() != 2 {
		t.Fatalf("fetches %d, want 2", s.iss.Fetches())
	}
	s.clock.Advance(2 * time.Second)
	made := bearertest.Sign(bearertest.UntrustedKey(), map[string]any{"alg": "RS256", "kid": "made-up"}, s.iss.Claims("sub-1", mobile, audience))
	for range 5 {
		_, err := v.Authenticate(ctx, "Bearer "+made)
		wantCode(t, err, bearer.CodeInvalidToken)
	}
	if s.iss.Fetches() != 3 {
		t.Fatalf("unknown kids fetched %d times, want one refetch (3)", s.iss.Fetches())
	}

	// When the issuer is down, known keys keep working past their TTL.
	s.iss.SetUnavailable(true)
	s.clock.Advance(2 * time.Minute)
	if _, err := v.Authenticate(ctx, "Bearer "+rotated); err != nil {
		t.Fatalf("stale keys while issuer down: %v", err)
	}
}

func TestIssuerUnreachableIsUnavailable(t *testing.T) {
	s := newSetup(t)
	s.iss.SetUnavailable(true)
	v := s.verifier(t, nil)
	_, err := v.Authenticate(context.Background(), "Bearer "+s.token(nil))
	wantCode(t, err, bearer.CodeUnavailable)
	if status, challenge, _ := bearer.ErrorResponse(err); status != http.StatusServiceUnavailable || challenge != "" {
		t.Fatalf("status %d challenge %q", status, challenge)
	}
	if s.errors.Load() == 0 {
		t.Fatal("issuer failure not reported")
	}
}

func TestPortalDecision(t *testing.T) {
	s := newSetup(t)
	v := s.verifier(t, func(c *bearer.Config) {
		c.Portal = s.portal
		c.DecisionTTL = time.Minute
		c.AccessRole = signin.AccessRole(app)
	})
	ctx := context.Background()
	token := "Bearer " + s.token(nil)
	res, err := v.Authenticate(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if res.Access == nil || !res.HasPermission("screening.create") || !res.HasRole("screener") || res.Grace {
		t.Fatalf("decision not in result: %+v", res)
	}
	res.Roles[0] = "changed" // callers can't corrupt the cache
	if _, err := v.Authenticate(ctx, token); err != nil || s.portal.Calls() != 1 {
		t.Fatalf("cached decision: err %v, calls %d", err, s.portal.Calls())
	}

	// A suspension in the portal reaches the API once the decision expires.
	s.portal.set(client.UserAccess{}, client.ErrUnauthorized)
	if _, err := v.Authenticate(ctx, token); err != nil {
		t.Fatal("decision should still be cached")
	}
	s.clock.Advance(61 * time.Second)
	_, err = v.Authenticate(ctx, token)
	wantCode(t, err, bearer.CodeSessionEnded)
	// The refusal is cached too.
	_, err = v.Authenticate(ctx, token)
	wantCode(t, err, bearer.CodeSessionEnded)
	if s.portal.Calls() != 2 {
		t.Fatalf("calls %d, want 2", s.portal.Calls())
	}
}

func TestPortalRefusals(t *testing.T) {
	cases := []struct {
		name   string
		access client.UserAccess
		err    error
		want   bearer.Code
	}{
		{"401", client.UserAccess{}, client.ErrUnauthorized, bearer.CodeSessionEnded},
		{"403", client.UserAccess{}, client.ErrForbidden, bearer.CodeNotAssigned},
		{"other subject", granted("sub-2"), nil, bearer.CodeNotAssigned},
		{"no access role", client.UserAccess{ApplicationID: app, Subject: "sub-1", Roles: []string{"screener"}}, nil, bearer.CodeNotAssigned},
		{"unreachable", client.UserAccess{}, client.ErrUnavailable, bearer.CodeUnavailable},
		{"rate limited", client.UserAccess{}, client.ErrRateLimited, bearer.CodeUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSetup(t)
			s.portal.set(tc.access, tc.err)
			v := s.verifier(t, func(c *bearer.Config) { c.Portal = s.portal; c.AccessRole = signin.AccessRole(app) })
			_, err := v.Authenticate(context.Background(), "Bearer "+s.token(nil))
			wantCode(t, err, tc.want)
		})
	}
}

func TestDecisionNeverOutlivesTheToken(t *testing.T) {
	s := newSetup(t)
	v := s.verifier(t, func(c *bearer.Config) { c.Portal = s.portal; c.DecisionTTL = 5 * time.Minute; c.Leeway = time.Second })
	token := "Bearer " + s.token(func(c map[string]any) { c["exp"] = time.Now().Add(20 * time.Second).Unix() })
	ctx := context.Background()
	if _, err := v.Authenticate(ctx, token); err != nil {
		t.Fatal(err)
	}
	s.clock.Advance(30 * time.Second)
	_, err := v.Authenticate(ctx, token)
	wantCode(t, err, bearer.CodeTokenExpired)
}

func TestExpiryIsNotReportedAsAnEndedSession(t *testing.T) {
	s := newSetup(t)
	s.portal.set(client.UserAccess{}, client.ErrUnauthorized)
	v := s.verifier(t, func(c *bearer.Config) { c.Portal = s.portal; c.Leeway = 30 * time.Second })
	ctx := context.Background()
	// Past exp but within the leeway: refresh, don't sign in again.
	_, err := v.Authenticate(ctx, "Bearer "+s.token(func(c map[string]any) { c["exp"] = time.Now().Add(-5 * time.Second).Unix() }))
	wantCode(t, err, bearer.CodeTokenExpired)
	// About to expire and the portal (with a faster clock) already refuses it.
	_, err = v.Authenticate(ctx, "Bearer "+s.token(func(c map[string]any) { c["exp"] = time.Now().Add(10 * time.Second).Unix() }))
	wantCode(t, err, bearer.CodeTokenExpired)
	// Well before exp, the portal's 401 is an ended session.
	_, err = v.Authenticate(ctx, "Bearer "+s.token(nil))
	wantCode(t, err, bearer.CodeSessionEnded)
}

func TestFailsClosedUnlessGrace(t *testing.T) {
	s := newSetup(t)
	closed := s.verifier(t, func(c *bearer.Config) { c.Portal = s.portal })
	graceful := s.verifier(t, func(c *bearer.Config) { c.Portal = s.portal; c.Grace = 3 * time.Minute })
	ctx := context.Background()
	first := "Bearer " + s.token(nil)
	for _, v := range []*bearer.Verifier{closed, graceful} {
		if _, err := v.Authenticate(ctx, first); err != nil {
			t.Fatal(err)
		}
	}

	s.portal.set(client.UserAccess{}, client.ErrUnavailable)
	s.clock.Advance(2 * time.Minute)
	// A refreshed token for the same person: the portal can't be asked.
	refreshed := "Bearer " + s.token(func(c map[string]any) { c["iat"] = time.Now().Unix() + 1 })
	_, err := closed.Authenticate(ctx, refreshed)
	wantCode(t, err, bearer.CodeUnavailable)
	res, err := graceful.Authenticate(ctx, refreshed)
	if err != nil || !res.Grace || !res.HasPermission("screening.create") {
		t.Fatalf("grace: %v %+v", err, res)
	}
	// Someone the portal never admitted gets no grace.
	other := "Bearer " + s.iss.Token(s.iss.Claims("sub-9", mobile, audience))
	_, err = graceful.Authenticate(ctx, other)
	wantCode(t, err, bearer.CodeUnavailable)
	// Grace ends.
	s.clock.Advance(2 * time.Minute)
	_, err = graceful.Authenticate(ctx, refreshed)
	wantCode(t, err, bearer.CodeUnavailable)
}

func TestRefusalEndsGrace(t *testing.T) {
	s := newSetup(t)
	v := s.verifier(t, func(c *bearer.Config) { c.Portal = s.portal; c.Grace = time.Hour })
	ctx := context.Background()
	if _, err := v.Authenticate(ctx, "Bearer "+s.token(nil)); err != nil {
		t.Fatal(err)
	}
	s.portal.set(client.UserAccess{}, client.ErrForbidden)
	_, err := v.Authenticate(ctx, "Bearer "+s.token(func(c map[string]any) { c["jti"] = "2" }))
	wantCode(t, err, bearer.CodeNotAssigned)
	s.portal.set(client.UserAccess{}, client.ErrUnavailable)
	_, err = v.Authenticate(ctx, "Bearer "+s.token(func(c map[string]any) { c["jti"] = "3" }))
	wantCode(t, err, bearer.CodeUnavailable)
}

func TestConcurrentRequestsShareOnePortalCall(t *testing.T) {
	s := newSetup(t)
	s.portal.block = make(chan struct{})
	v := s.verifier(t, func(c *bearer.Config) { c.Portal = s.portal })
	token := "Bearer " + s.token(nil)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := v.Authenticate(context.Background(), token)
			errs <- err
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(s.portal.block)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if s.portal.Calls() != 1 {
		t.Fatalf("portal called %d times, want 1", s.portal.Calls())
	}
}

func TestWithThePlatformClient(t *testing.T) {
	s := newSetup(t)
	var status atomic.Int64
	status.Store(200)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/platform/applications/"+app+"/access" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ey") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch status.Load() {
		case 200:
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": granted("sub-1")})
		case 401:
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"success":false,"error":{"code":"INVALID_IDENTITY","message":"valid bearer token required"}}`))
		case 403:
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"success":false,"error":{"code":"APPLICATION_ACCESS_DENIED","message":"application access denied"}}`))
		}
	}))
	defer srv.Close()
	pc, err := client.New(client.Config{PortalURL: srv.URL, HTTPClient: srv.Client(), MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	v := s.verifier(t, func(c *bearer.Config) { c.Portal = pc })
	ctx := context.Background()
	res, err := v.Authenticate(ctx, "Bearer "+s.token(nil))
	if err != nil || !res.HasPermission("screening.create") {
		t.Fatalf("%v %+v", err, res)
	}
	status.Store(401)
	_, err = v.Authenticate(ctx, "Bearer "+s.token(func(c map[string]any) { c["jti"] = "a" }))
	wantCode(t, err, bearer.CodeSessionEnded)
	status.Store(403)
	_, err = v.Authenticate(ctx, "Bearer "+s.token(func(c map[string]any) { c["jti"] = "b" }))
	wantCode(t, err, bearer.CodeNotAssigned)
}

func TestLinkedAccounts(t *testing.T) {
	cases := []struct {
		name string
		id   string
		err  error
		want bearer.Code
	}{
		{"linked", "42", nil, ""},
		{"not linked", "", signin.ErrNotLinked, bearer.CodeNotAssigned},
		{"empty id", "", nil, bearer.CodeNotAssigned},
		{"ineligible", "", signin.ErrIneligible, bearer.CodeSuspended},
		{"revoked", "", signin.ErrRevoked, bearer.CodeSessionEnded},
		{"store down", "", errors.New("db down"), bearer.CodeUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSetup(t)
			var gotIssued time.Time
			v := s.verifier(t, func(c *bearer.Config) {
				c.Accounts = signin.AccountsFunc(func(_ context.Context, iss, sub string, issuedAt time.Time) (string, error) {
					if iss != s.iss.URL || sub != "sub-1" {
						t.Errorf("lookup %s %s", iss, sub)
					}
					gotIssued = issuedAt
					return tc.id, tc.err
				})
			})
			res, err := v.Authenticate(context.Background(), "Bearer "+s.token(nil))
			if tc.want == "" {
				if err != nil || res.AccountID != "42" {
					t.Fatalf("%v %+v", err, res)
				}
				if gotIssued.IsZero() {
					t.Fatal("iat not passed to the account lookup")
				}
				return
			}
			wantCode(t, err, tc.want)
		})
	}
}

func TestRefreshedTokenDoesNotOutliveRevocation(t *testing.T) {
	s := newSetup(t)
	signedIn := time.Now().Add(-time.Hour)
	revokedAt := time.Now().Add(-10 * time.Minute)
	var got []time.Time
	v := s.verifier(t, func(c *bearer.Config) {
		c.Accounts = signin.AccountsFunc(func(_ context.Context, _, _ string, at time.Time) (string, error) {
			got = append(got, at)
			if !at.After(revokedAt) {
				return "", signin.ErrRevoked
			}
			return "42", nil
		})
	})
	ctx := context.Background()
	// Refreshed after the revocation: new iat, auth_time of the old sign-in.
	refreshed := s.token(func(c map[string]any) { c["iat"] = time.Now().Unix(); c["auth_time"] = signedIn.Unix() })
	_, err := v.Authenticate(ctx, "Bearer "+refreshed)
	wantCode(t, err, bearer.CodeSessionEnded)
	if got[0].Unix() != signedIn.Unix() {
		t.Fatalf("lookup got %v, want auth_time %v", got[0], signedIn)
	}
	// A new sign-in after the revocation is admitted, and AuthTime is exposed.
	fresh := s.token(func(c map[string]any) { c["auth_time"] = time.Now().Unix() })
	res, err := v.Authenticate(ctx, "Bearer "+fresh)
	if err != nil || res.AccountID != "42" || !res.AuthTime.After(revokedAt) {
		t.Fatalf("%v %+v", err, res)
	}
	// Without auth_time, iat is used.
	noAuthTime := s.token(func(c map[string]any) { delete(c, "auth_time"); c["iat"] = time.Now().Unix() })
	res, err = v.Authenticate(ctx, "Bearer "+noAuthTime)
	if err != nil || !res.AuthTime.Equal(res.IssuedAt) {
		t.Fatalf("fallback: %v %+v", err, res)
	}
	// auth_time in the future is refused.
	_, err = v.Authenticate(ctx, "Bearer "+s.token(func(c map[string]any) { c["auth_time"] = time.Now().Add(time.Hour).Unix() }))
	wantCode(t, err, bearer.CodeInvalidToken)
}

func TestTokenRoleCheckWithoutPortal(t *testing.T) {
	s := newSetup(t)
	v := s.verifier(t, func(c *bearer.Config) { c.AccessRole = signin.AccessRole(app) })
	if _, err := v.Authenticate(context.Background(), "Bearer "+s.token(nil)); err != nil {
		t.Fatal(err)
	}
	_, err := v.Authenticate(context.Background(), "Bearer "+s.token(func(c map[string]any) { delete(c, "resource_access") }))
	wantCode(t, err, bearer.CodeNotAssigned)
}

func TestMiddleware(t *testing.T) {
	s := newSetup(t)
	v := s.verifier(t, nil)
	h := v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, ok := bearer.FromContext(r.Context())
		if !ok {
			t.Error("no result in context")
		}
		_, _ = w.Write([]byte(res.Subject))
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/mobile/me", nil)
	req.Header.Set("Authorization", "Bearer "+s.token(nil))
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != "sub-1" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mobile/me", nil))
	if rec.Code != 401 || rec.Body.String() != `{"error":"invalid_token"}` ||
		rec.Header().Get("WWW-Authenticate") != `Bearer error="invalid_token"` ||
		rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%d %s %v", rec.Code, rec.Body, rec.Header())
	}
}

func TestErrorResponse(t *testing.T) {
	for code, want := range map[bearer.Code]int{
		bearer.CodeInvalidToken: 401, bearer.CodeTokenExpired: 401, bearer.CodeSessionEnded: 401,
		bearer.CodeSuspended: 403, bearer.CodeNotAssigned: 403, bearer.CodeUnavailable: 503,
	} {
		status, challenge, body := bearer.ErrorResponse(&bearer.Error{Code: code, Err: errors.New("x")})
		if status != want || string(body) != `{"error":"`+string(code)+`"}` || (status == 401) != (challenge != "") {
			t.Fatalf("%s: %d %q %s", code, status, challenge, body)
		}
	}
	if bearer.CodeOf(errors.New("other")) != bearer.CodeUnavailable {
		t.Fatal("unknown errors must fail closed")
	}
}

func TestConfigIsChecked(t *testing.T) {
	s := newSetup(t)
	bad := map[string]func(*bearer.Config){
		"http issuer":       func(c *bearer.Config) { c.Issuer = "http://auth.example.org/realms/moh" },
		"no issuer":         func(c *bearer.Config) { c.Issuer = "" },
		"http jwks":         func(c *bearer.Config) { c.JWKSURL = "http://auth.example.org/certs" },
		"no audience":       func(c *bearer.Config) { c.Audience = " " },
		"no parties":        func(c *bearer.Config) { c.AuthorizedParties = nil },
		"empty party":       func(c *bearer.Config) { c.AuthorizedParties = []string{mobile, ""} },
		"portal without id": func(c *bearer.Config) { c.Portal = s.portal; c.ApplicationID = "" },
		"role without id":   func(c *bearer.Config) { c.AccessRole = "x"; c.ApplicationID = "" },
		"long ttl":          func(c *bearer.Config) { c.DecisionTTL = time.Hour },
		"negative ttl":      func(c *bearer.Config) { c.DecisionTTL = -1 },
		"long leeway":       func(c *bearer.Config) { c.Leeway = time.Hour },
		"negative grace":    func(c *bearer.Config) { c.Grace = -1 },
	}
	for name, edit := range bad {
		cfg := s.config()
		edit(&cfg)
		if _, err := bearer.New(cfg); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
