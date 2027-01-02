// Package conformance checks, over real HTTP, that an application's API
// accepts portal access tokens from its phone app the way package bearer
// does and answers refusals with the mobile contract's codes.
//
// Run takes one protected URL of the API (a read-only GET, for example the
// signed-in person's profile) and token sources for differently configured
// people and clients, and returns one Result per check. A check whose input
// is missing (a token source left nil) is skipped with the reason, never
// passed. The suite only sends GET requests. The package uses only the Go
// standard library.
package conformance

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Status is the outcome of one check.
type Status string

const (
	Pass Status = "pass"
	Fail Status = "fail"
	Skip Status = "skip"
)

// Check IDs. They are stable across releases.
const (
	IDHTTPS         = "transport.https"
	IDValid         = "tokens.valid"
	IDMissing       = "tokens.missing"
	IDWrongScheme   = "tokens.wrong-scheme"
	IDQueryToken    = "tokens.query-parameter"
	IDMalformed     = "tokens.malformed"
	IDTampered      = "tokens.tampered"
	IDAlgNone       = "tokens.alg-none"
	IDExpired       = "tokens.expired"
	IDWrongAudience = "tokens.wrong-audience"
	IDOtherClient   = "tokens.other-client"
	IDIDToken       = "tokens.id-token"
	IDSessionEnded  = "access.session-ended"
	IDNotAssigned   = "access.not-assigned"
	IDSuspended     = "access.suspended"
	IDNoStore       = "response.no-store"
)

// Result is the outcome of one named check.
type Result struct {
	ID     string `json:"id"`
	Area   string `json:"area"`
	Name   string `json:"name"`
	Status Status `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Report holds every check's result in execution order.
type Report struct {
	URL     string   `json:"url"`
	Results []Result `json:"results"`
}

// Failed reports whether any check failed.
func (r Report) Failed() bool {
	for _, res := range r.Results {
		if res.Status == Fail {
			return true
		}
	}
	return false
}

// Counts returns the number of passed, failed and skipped checks.
func (r Report) Counts() (pass, fail, skip int) {
	for _, res := range r.Results {
		switch res.Status {
		case Pass:
			pass++
		case Fail:
			fail++
		case Skip:
			skip++
		}
	}
	return
}

// Result returns the result with the given ID.
func (r Report) Result(id string) (Result, bool) {
	for _, res := range r.Results {
		if res.ID == id {
			return res, true
		}
	}
	return Result{}, false
}

// TokenSource returns an access token.
type TokenSource func(ctx context.Context) (string, error)

// StaticToken returns a TokenSource for a fixed token.
func StaticToken(token string) TokenSource {
	return func(context.Context) (string, error) { return token, nil }
}

// Tokens are the tokens the suite presents. Only Valid is required; a nil
// source skips the checks that need it.
type Tokens struct {
	// Valid is a phone client's access token for an assigned person with a
	// linked, eligible account (expects 2xx).
	Valid TokenSource
	// Expired is a correctly signed token past its exp (401 token_expired).
	Expired TokenSource
	// WrongAudience is a phone client's token whose aud lacks the API (401
	// invalid_token).
	WrongAudience TokenSource
	// OtherClient is a token with the API in aud but issued to a client not
	// in the API's allowlist, such as the web client (401 invalid_token).
	OtherClient TokenSource
	// IDToken is an ID token of the phone client (401 invalid_token).
	IDToken TokenSource
	// SessionEnded is a token whose Keycloak session was ended, or issued
	// before the application revoked the person's sessions (401
	// session_ended).
	SessionEnded TokenSource
	// NotAssigned is a token of a person the portal refuses for the
	// application, or with no linked account (403 not_assigned).
	NotAssigned TokenSource
	// Suspended is a token of a person whose linked account the application
	// has disabled (403 suspended).
	Suspended TokenSource
}

// Config configures Run.
type Config struct {
	// URL is a protected, read-only GET endpoint of the API.
	URL string
	// Client sends requests; nil means a client with a 15 second timeout.
	// The suite uses a copy that never follows redirects.
	Client *http.Client
	Tokens Tokens
}

type exchange struct {
	status int
	header http.Header
	body   []byte
}

type runner struct {
	cfg    Config
	client *http.Client
	report Report
	valid  string
}

// Run runs every check. It returns an error only for an unusable Config.
func Run(ctx context.Context, cfg Config) (Report, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return Report{}, errors.New("conformance: URL must be an absolute http(s) URL")
	}
	if cfg.Tokens.Valid == nil {
		return Report{}, errors.New("conformance: Tokens.Valid is required")
	}
	c := &http.Client{Timeout: 15 * time.Second}
	if cfg.Client != nil {
		copied := *cfg.Client
		c = &copied
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	r := &runner{cfg: cfg, client: c, report: Report{URL: cfg.URL}}

	if u.Scheme == "https" {
		r.add(IDHTTPS, "transport", "the API is served over HTTPS", Pass, "")
	} else {
		r.add(IDHTTPS, "transport", "the API is served over HTTPS", Fail, "plain http sends tokens in the clear")
	}
	r.validToken(ctx)
	r.refusals(ctx)
	return r.report, nil
}

func (r *runner) add(id, area, name string, status Status, detail string) {
	r.report.Results = append(r.report.Results, Result{ID: id, Area: area, Name: name, Status: status, Detail: detail})
}

func (r *runner) get(ctx context.Context, target, authorization string) (exchange, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return exchange{}, err
	}
	req.Header.Set("Accept", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := r.client.Do(req)
	if err != nil {
		return exchange{}, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return exchange{}, err
	}
	return exchange{status: res.StatusCode, header: res.Header, body: body}, nil
}

func (r *runner) validToken(ctx context.Context) {
	const name = "a valid phone token for an assigned person is accepted"
	token, err := r.cfg.Tokens.Valid(ctx)
	if err != nil || token == "" {
		r.add(IDValid, "tokens", name, Fail, fmt.Sprintf("no valid token: %v", err))
		return
	}
	ex, err := r.get(ctx, r.cfg.URL, "Bearer "+token)
	switch {
	case err != nil:
		r.add(IDValid, "tokens", name, Fail, err.Error())
	case ex.status < 200 || ex.status > 299:
		r.add(IDValid, "tokens", name, Fail, fmt.Sprintf("HTTP %d %s", ex.status, snippet(ex.body)))
	default:
		r.valid = token
		r.add(IDValid, "tokens", name, Pass, "")
	}
}

type refusal struct {
	id, area, name string
	// authorization builds the header from the valid token; nil uses source.
	authorization func(valid string) string
	// target overrides the URL.
	target func(valid string) string
	source TokenSource
	status int
	code   string
}

func (r *runner) refusals(ctx context.Context) {
	checks := []refusal{
		{id: IDMissing, area: "tokens", name: "a request without a token is refused", authorization: func(string) string { return "" }, status: 401, code: "invalid_token"},
		{id: IDWrongScheme, area: "tokens", name: "a token under another scheme is refused", authorization: func(v string) string { return "Basic " + v }, status: 401, code: "invalid_token"},
		{id: IDQueryToken, area: "tokens", name: "a token in the query string is refused", authorization: func(string) string { return "" },
			target: func(v string) string { return withQuery(r.cfg.URL, "access_token", v) }, status: 401, code: "invalid_token"},
		{id: IDMalformed, area: "tokens", name: "a malformed token is refused", authorization: func(string) string { return "Bearer not-a-token" }, status: 401, code: "invalid_token"},
		{id: IDTampered, area: "tokens", name: "a token with a changed payload is refused", authorization: func(v string) string { return "Bearer " + tamper(v) }, status: 401, code: "invalid_token"},
		{id: IDAlgNone, area: "tokens", name: "an unsigned (alg none) token is refused", authorization: func(v string) string { return "Bearer " + unsigned(v) }, status: 401, code: "invalid_token"},
		{id: IDExpired, area: "tokens", name: "an expired token is refused as token_expired", source: r.cfg.Tokens.Expired, status: 401, code: "token_expired"},
		{id: IDWrongAudience, area: "tokens", name: "a token without the API's audience is refused", source: r.cfg.Tokens.WrongAudience, status: 401, code: "invalid_token"},
		{id: IDOtherClient, area: "tokens", name: "a token of a client outside the allowlist is refused", source: r.cfg.Tokens.OtherClient, status: 401, code: "invalid_token"},
		{id: IDIDToken, area: "tokens", name: "an ID token is refused", source: r.cfg.Tokens.IDToken, status: 401, code: "invalid_token"},
		{id: IDSessionEnded, area: "access", name: "a token of an ended session is refused as session_ended", source: r.cfg.Tokens.SessionEnded, status: 401, code: "session_ended"},
		{id: IDNotAssigned, area: "access", name: "a person not assigned to the application is refused as not_assigned", source: r.cfg.Tokens.NotAssigned, status: 403, code: "not_assigned"},
		{id: IDSuspended, area: "access", name: "a person whose account is disabled is refused as suspended", source: r.cfg.Tokens.Suspended, status: 403, code: "suspended"},
	}
	var noStore []string
	refused := 0
	for _, c := range checks {
		header, target := "", r.cfg.URL
		switch {
		case c.authorization != nil && r.valid == "" && c.id != IDMissing && c.id != IDMalformed:
			r.add(c.id, c.area, c.name, Skip, "needs "+IDValid+" to pass")
			continue
		case c.authorization != nil:
			header = c.authorization(r.valid)
		case c.source == nil:
			r.add(c.id, c.area, c.name, Skip, "no token supplied")
			continue
		default:
			token, err := c.source(ctx)
			if err != nil || token == "" {
				r.add(c.id, c.area, c.name, Fail, fmt.Sprintf("token source failed: %v", err))
				continue
			}
			header = "Bearer " + token
		}
		if c.target != nil {
			target = c.target(r.valid)
		}
		ex, err := r.get(ctx, target, header)
		if err != nil {
			r.add(c.id, c.area, c.name, Fail, err.Error())
			continue
		}
		if problem := refusalProblem(ex, c.status, c.code); problem != "" {
			r.add(c.id, c.area, c.name, Fail, problem)
			continue
		}
		r.add(c.id, c.area, c.name, Pass, "")
		refused++
		if !hasNoStore(ex.header) || !isJSON(ex.header) {
			noStore = append(noStore, c.id)
		}
	}
	const name = "refusals are JSON and not cacheable"
	switch {
	case refused == 0:
		r.add(IDNoStore, "response", name, Skip, "no refusal check passed")
	case len(noStore) > 0:
		r.add(IDNoStore, "response", name, Fail, "missing Cache-Control: no-store or JSON content type: "+strings.Join(noStore, ", "))
	default:
		r.add(IDNoStore, "response", name, Pass, "")
	}
}

func refusalProblem(ex exchange, status int, code string) string {
	var body struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(ex.body, &body)
	switch {
	case ex.status != status:
		return fmt.Sprintf("HTTP %d, want %d: %s", ex.status, status, snippet(ex.body))
	case body.Error != code:
		return fmt.Sprintf("error %q, want %q: %s", body.Error, code, snippet(ex.body))
	case status == 401 && !strings.HasPrefix(strings.ToLower(ex.header.Get("WWW-Authenticate")), "bearer"):
		return "401 without a Bearer WWW-Authenticate challenge"
	}
	return ""
}

func hasNoStore(h http.Header) bool {
	for _, v := range h.Values("Cache-Control") {
		for _, d := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(d), "no-store") {
				return true
			}
		}
	}
	return false
}

func isJSON(h http.Header) bool {
	mt, _, err := mime.ParseMediaType(h.Get("Content-Type"))
	return err == nil && mt == "application/json"
}

func withQuery(raw, key, value string) string {
	u, _ := url.Parse(raw)
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String()
}

// tamper changes the token's payload and keeps its signature.
func tamper(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return token + "x"
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return token + "x"
	}
	claims["sub"] = fmt.Sprint(claims["sub"]) + "-changed"
	changed, _ := json.Marshal(claims)
	return parts[0] + "." + base64.RawURLEncoding.EncodeToString(changed) + "." + parts[2]
}

// unsigned re-issues the token's payload with alg none and no signature.
func unsigned(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return token
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	return header + "." + parts[1] + "."
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}
