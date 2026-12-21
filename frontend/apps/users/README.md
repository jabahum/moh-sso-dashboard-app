# Users App

The users app manages platform user accounts and access assignments.

It is a standalone React microfrontend exposed as `@moh-sso/users` and mounted by the shell at `/admin/users`. The shell route requires `users:read`
(`apps/shell/src/app/microfrontends/registry.ts`).

## Responsibilities

- List and filter users.
- Filter the Users page by organisation, and by work area (`health_contexts:read`; uses `GET /admin/health-contexts/:contextId/users`, which also needs `users:read`).
- Create user accounts from the Users page (`users:write`): checked username; phone number, job title and organisation (Keycloak attributes `phone_number`, `job_title`, `organisation`; the phone is copied into the person's SMS settings unless they set their own); optional work area (`health_contexts:assign`), applications and portal roles (`rbac:roles:write`, granted through the access endpoint on top of the standard role); and an optional email to set a password.
- Update user account details; roles change in the user access panel.
- Import standard user accounts from CSV up to 2,000 users with review, background processing, paginated progress, downloadable results, and retry recovery (`users:write`). See [bulk import](../../../docs/user-bulk-import.md).
- Enable, disable, and reset passwords for users.
- Manage dynamic RBAC-based user access through the user access panel.
- Use shared table, modal, panel, and toast UI patterns.

## Entry Points

- `src/index.ts`
- `src/routes.tsx`
- `src/single-spa.tsx`

## Development

Run from `frontend/`. `npm run dev:mf:users` starts the Vite dev server on port 4101;
`npm run preview:mf:users` serves the built bundle on the same port.

```bash
npm run dev:mf:users
npm run build -w @moh-sso/users
npm run preview:mf:users
```
