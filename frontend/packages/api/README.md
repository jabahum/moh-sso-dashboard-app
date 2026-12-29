# API Package

`@moh-sso/api` contains the shared RTK Query base API used by frontend apps.

## Responsibilities

- Provide the shared `baseApi`.
- Centralize request credentials, refresh handling, and backend base URL behavior.
- Keep feature endpoint definitions out of the shared package.
- Let each app inject its own endpoints into `baseApi` from its local `src/api` folder.

## Sessions

A request that gets 401 triggers one shared `POST /auth/refresh`, then is retried. The user is
signed out only when the server says the session ended: the refresh itself gets 401, or the retry
still does. A refresh that fails with a server error, a rate limit or a dropped connection leaves
the user signed in; the request returns its 401 and can be tried again. The session check
(`/auth/me`, in `@moh-sso/auth`) follows the same rule, so people on weak connections keep their
unsaved work. Tests: `scripts/test-api-reauth.mjs` (`npm run test:auth`).

## Usage

Feature modules should import `baseApi`, inject endpoints locally, and export their hooks from
their own app package.

```ts
import { baseApi } from "@moh-sso/api";

export const usersApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    // feature-owned endpoints
  }),
});
```

Consumers should import hooks from the owning module, for example `@moh-sso/users`,
`@moh-sso/clients`, or a local `src/api` barrel inside that module.

## Development

```bash
npm run build -w @moh-sso/api
```
