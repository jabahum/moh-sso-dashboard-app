package conformance_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mohuganda/moh-sso-dashboard/backend/core/appauth/bearer"
	"github.com/mohuganda/moh-sso-dashboard/backend/core/appauth/bearer/bearertest"
	"github.com/mohuganda/moh-sso-dashboard/backend/core/appauth/bearer/conformance"
	"github.com/mohuganda/moh-sso-dashboard/backend/core/appauth/signin"
	"github.com/mohuganda/moh-sso-dashboard/backend/core/platform/client"
)

const (
	app      = "clims"
	mobile   = "clims-mobile"
	audience = "clims-api"
)

func tokens(iss *bearertest.Issuer) (conformance.Tokens, map[string]string) {
	mk := func(sub, azp string, edit func(map[string]any), aud ...string) string {
		c := iss.Claims(sub, azp, aud...)
		if edit != nil {
			edit(c)
		}
		return iss.Token(c)
	}
	outcomes := map[string]string{} // token -> portal answer
	valid := mk("sub-valid", mobile, nil, audience)
	ended := mk("sub-ended", mobile, nil, audience)
	unassigned := mk("sub-unassigned", mobile, nil, audience)
	suspended := mk("sub-suspended", mobile, nil, audience)
	outcomes[ended], outcomes[unassigned] = "ended", "unassigned"
	return conformance.Tokens{
		Valid:         conformance.StaticToken(valid),
		Expired:       conformance.StaticToken(mk("sub-valid", mobile, func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }, audience)),
		WrongAudience: conformance.StaticToken(mk("sub-valid", mobile, nil, "other-api")),
		OtherClient:   conformance.StaticToken(mk("sub-valid", app, nil, audience)),
		IDToken:       conformance.StaticToken(mk("sub-valid", mobile, func(c map[string]any) { c["typ"] = "ID" }, audience)),
		SessionEnded:  conformance.StaticToken(ended),
		NotAssigned:   conformance.StaticToken(unassigned),
		Suspended:     conformance.StaticToken(suspended),
	}, outcomes
}

func newApp(t *testing.T, iss *bearertest.Issuer, outcomes map[string]string) *httptest.Server {
	t.Helper()
	v, err := bearer.New(bearer.Config{
		Issuer: iss.URL, Audience: audience, AuthorizedParties: []string{mobile},
		ApplicationID: app, HTTPClient: iss.Client,
		Portal: subjectPortal(outcomes),
		Accounts: signin.AccountsFunc(func(_ context.Context, _, sub string, _ time.Time) (string, error) {
			if sub == "sub-suspended" {
				return "", signin.ErrIneligible
			}
			return "7", nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /api/mobile/me", v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, _ := bearer.FromContext(r.Context())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subject":"` + res.Subject + `"}`))
	})))
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// subjectPortal answers from the outcome recorded for each token.
type subjectPortal map[string]string

func (p subjectPortal) Access(_ context.Context, token, _ string) (client.UserAccess, error) {
	switch p[token] {
	case "ended":
		return client.UserAccess{}, client.ErrUnauthorized
	case "unassigned":
		return client.UserAccess{}, client.ErrForbidden
	}
	return client.UserAccess{ApplicationID: app, Subject: subjectOf(token), Roles: []string{"clims_access"}}, nil
}

func subjectOf(token string) string {
	parts := strings.Split(token, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct {
		Sub string `json:"sub"`
	}
	_ = json.Unmarshal(payload, &c)
	return c.Sub
}

func TestConformingAPIPassesEveryCheck(t *testing.T) {
	iss := bearertest.NewIssuer(t)
	toks, outcomes := tokens(iss)
	srv := newApp(t, iss, outcomes)
	report, err := conformance.Run(context.Background(), conformance.Config{URL: srv.URL + "/api/mobile/me", Client: srv.Client(), Tokens: toks})
	if err != nil {
		t.Fatal(err)
	}
	pass, fail, skip := report.Counts()
	if fail != 0 || skip != 0 || pass != 16 {
		for _, r := range report.Results {
			t.Logf("%s %s %s", r.Status, r.ID, r.Detail)
		}
		t.Fatalf("pass %d fail %d skip %d", pass, fail, skip)
	}
}

func TestLaxAPIFails(t *testing.T) {
	iss := bearertest.NewIssuer(t)
	toks, _ := tokens(iss)
	// Accepts any bearer header, never checks the token.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	report, err := conformance.Run(context.Background(), conformance.Config{URL: srv.URL, Client: srv.Client(), Tokens: toks})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Failed() {
		t.Fatal("a lax API passed")
	}
	for _, id := range []string{conformance.IDTampered, conformance.IDAlgNone, conformance.IDExpired, conformance.IDOtherClient, conformance.IDMissing} {
		if r, _ := report.Result(id); r.Status != conformance.Fail {
			t.Errorf("%s: %s", id, r.Status)
		}
	}
}

func TestMissingInputsAreSkipped(t *testing.T) {
	iss := bearertest.NewIssuer(t)
	toks, outcomes := tokens(iss)
	srv := newApp(t, iss, outcomes)
	report, err := conformance.Run(context.Background(), conformance.Config{URL: srv.URL + "/api/mobile/me", Client: srv.Client(), Tokens: conformance.Tokens{Valid: toks.Valid}})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{conformance.IDExpired, conformance.IDSuspended, conformance.IDSessionEnded} {
		if r, _ := report.Result(id); r.Status != conformance.Skip {
			t.Errorf("%s: %s", id, r.Status)
		}
	}
	if report.Failed() {
		t.Fatalf("%+v", report.Results)
	}
	if _, err := conformance.Run(context.Background(), conformance.Config{URL: srv.URL}); err == nil {
		t.Fatal("ran without a valid token")
	}
}

func TestPlainHTTPFails(t *testing.T) {
	iss := bearertest.NewIssuer(t)
	toks, _ := tokens(iss)
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	report, _ := conformance.Run(context.Background(), conformance.Config{URL: srv.URL, Tokens: toks})
	if r, _ := report.Result(conformance.IDHTTPS); r.Status != conformance.Fail {
		t.Fatalf("http: %s", r.Status)
	}
}
