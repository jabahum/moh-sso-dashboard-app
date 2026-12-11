---
"@moh-sso/auth": patch
---

`HealthContextProvider` no longer loops when a signed-out tab is open next to a signed-in one: it writes the stored context only when it changes, ignores storage events while signed out, and resets the API cache only when another tab selects a context. `currentPortalReturnTo` drops an OIDC callback hash (`state`, `code`, `error`, `session_state`, `iss`) so it is not replayed after sign-in.
