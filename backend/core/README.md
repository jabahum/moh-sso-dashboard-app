# Portable platform core

This host-integrated package owns the standard-library-only inventory,
dependency validation and lifecycle contracts used by compiled modules.
See [the platform core boundaries](../../docs/platform-core.md) for required
capabilities, host adapters and the remaining minimal-boot work.

The existing `backend/module` Gin adapter delegates to this runtime.
Core capabilities are composed by the host and are not optional module IDs.

Run `python3 infra/scripts/test-platform-core.py` from the repository root
to verify the whole core outside the host tree with an empty dependency cache
and workspaces/downloads disabled. The check builds, vets and runs uncached
race tests. `backend/core/v0.1.0` is published; see `CHANGELOG.md` for later
versions and the release steps and `make -C infra core-release-check` in
[the identity-sync adapter guide](../../docs/integrations/identity-sync-adapter.md#releasing-backendcore).


Phase 2 adds verified-claim identity, generic host session-store and
authorization-resolver/access contracts. Permission/role/system predicates are
shared without relocating application policy catalogues. Host authentication,
cookie/token parsing, Redis payload types, provider selection and static
defaults remain outside this package. `ResolveAuthorization` discards partial
grants on provider error; it never authenticates credentials or invents grants.

Phase 3 adds a governed application descriptor/read-only registry port,
lifecycle transition and review-authority predicates, and metadata validation.
Host adapters retain reviewed manifests, provisioning, launch-behavior checks,
HTTP DTOs, transactional audit and access-role persistence.

Generic contextual-authorization, scope-assignment and hierarchy contracts
preserve exact functional/system checks, ordered direct/descendant selection
and failure propagation. Host ID/explanation types remain type parameters;
core imports no UUID, geographic provider or database packages. Effective
assignment loading, alias resolution and selected-context middleware remain
host responsibilities. Core-only startup is deferred.

## Module platform capabilities

`Platform` is the one value a host hands every compiled module: verified
request access, permission/admin/system checks, per-user rate limits, request
IDs, error reporting and audit recording. A module calls
`platform.Require(...)` with the capabilities it uses while it is constructed,
so a host that omits one fails at startup. The dashboard builds it once in
`internal/modulehttp.NewPlatform`; new modules should accept a `core.Platform`
instead of declaring their own callbacks.

## External Go consumers

The module path is `github.com/mohuganda/moh-sso-dashboard/backend/core`.
Release tags for this nested module use the `backend/core/vX.Y.Z` prefix.
The dashboard currently uses a local replacement so it builds against the
same source tree as the module.

The `identitysync.AccountStore` contract lets a host expose eligible accounts
and persist OIDC identity links keyed by issuer and subject. The host owns
authorization, storage, and roles. Repeating an existing link is safe, and
conflicting links must fail atomically.

The platform API client lives in `platform/client`. An application backend
calls the portal's `/api/v1/platform/*` endpoints (caller identity, readiness,
notifications and per-user access decisions) by configuring the portal URL and
its machine client's credentials; the client handles tokens, timeouts, safe
retries and typed errors. See
[the platform API guide](../../docs/integrations/platform-api.md#10-go-client).

Identity sync (contract 1.1) lives in `identitysync`:

- `identitysync/adapter` is a `net/http` handler that implements the whole
  application side of the contract on top of an application `Store` and a
  `TokenVerifier` backed by the application's own OIDC library.
  `identitysync/adapter/memory` is an in-memory reference store.
- `identitysync/conformance` runs the contract's checks against any
  application's base URL and returns pass, fail or skip per check.

See [the adapter guide](../../docs/integrations/identity-sync-adapter.md).

Application sign-in lives in `appauth`:

- `appauth/signin` builds the code flow (state, nonce, PKCE S256) and its
  `Gate` decides whether a verified ID token opens a local account: issuer,
  audience, nonce, the `<client>_access` role, the portal's access decision
  and a linked, eligible account, never matched by email.
- `appauth/backchannel` is a `net/http` handler for Keycloak back-channel
  logout with logout-token checks and replay protection.
- `appauth/bearer` lets the application's API accept portal access tokens
  from its phone app (`Authorization: Bearer`): signature with the issuer's
  keys, issuer, times, audience and the phone clients' `azp`, then the
  portal's access decision (cached briefly), the access role and the linked
  account, with the mobile contract's error codes. `bearer/bearertest` is a
  test issuer; `bearer/conformance` checks a running API over HTTP.

See [the sign-in guide](../../docs/integrations/app-sign-in.md).

Every flow these packages implement, step by step:
[What core does for connected applications](../../docs/integrations/core-flows.md).

Connecting a new application? Follow
[Build a connected application](../../docs/integrations/build-a-connected-application.md),
which uses all of these together.
