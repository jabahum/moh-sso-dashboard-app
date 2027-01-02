// Package bearer lets a connected application's API accept a portal access
// token that the application's phone app sends as "Authorization: Bearer".
//
// The phone app signs the person in through the portal's Keycloak with its
// own public client (for example "poesgo-mobile") and sends the access token
// on every API call. A [Verifier] checks each token and returns the person:
//
//   - the RS256 signature, with the issuer's keys (JWKS), cached and
//     refetched on key rotation;
//   - the issuer, exp, nbf and iat with a small leeway, typ "Bearer" (an ID
//     or refresh token is refused), an aud containing the API's audience, and
//     an azp in the allowlist of the application's phone clients;
//   - optionally the portal's access decision
//     (GET /api/v1/platform/applications/{clientId}/access) asked with the
//     same token and cached briefly, so a suspension in the portal reaches
//     the API within DecisionTTL; it fails closed when the portal can't be
//     reached unless Grace is set;
//   - optionally the access role, and the linked local account through the
//     same [signin.Accounts] lookup web sign-in uses, given the token's
//     auth_time (iat only when auth_time is absent), so refreshing a token
//     can't outlive a revocation.
//
// Refusals are *[Error] values whose [Code] is one of the mobile contract's
// codes: invalid_token, token_expired, session_ended, suspended,
// not_assigned, or unavailable. [ErrorResponse] gives the status, header and
// JSON body to send for any web framework; [Verifier.Middleware] and
// [WriteError] do it for net/http.
//
// The package uses only the Go standard library, so it depends on no web
// framework: with Fiber or Gin, call [Verifier.Authenticate] with the
// request's Authorization header and answer with [ErrorResponse].
//
//	v, err := bearer.New(bearer.Config{
//		Issuer:            "https://auth.example.org/realms/moh",
//		Audience:          "poesgo-api",
//		AuthorizedParties: []string{"poesgo-mobile"},
//		ApplicationID:     "poesgo",
//		Portal:            platformClient, // *client.Client
//		AccessRole:        signin.AccessRole("poesgo"),
//		Accounts:          accounts, // the same signin.Accounts as web sign-in
//	})
//	...
//	mux.Handle("/api/mobile/", v.Middleware(api))
//	// in a handler:
//	person, _ := bearer.FromContext(r.Context())
//
// Package bearertest provides an in-process issuer for an application's own
// tests, and package conformance checks a running API's answers over HTTP.
package bearer
