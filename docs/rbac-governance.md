# RBAC governance

This page describes how portal RBAC is governed: onboarding systems, drift detection, seed import, export and promotion, approvals, auditing and access troubleshooting. It is for administrators and operators who manage system access.

The MOH SSO Dashboard uses Keycloak as the identity manager and keeps portal RBAC as the application authorization layer.

For the practical Keycloak sync and system onboarding runbook, see [RBAC And Keycloak Sync](./rbac-keycloak-sync.md). The commands below are `backend/cmd/cli` subcommands, run from `backend/` as `go run ./cmd/cli system-rbac ...`.

## Ownership

Keycloak owns:
- users
- realm roles
- client roles
- clients/systems
- authentication and tokens

Portal RBAC owns:
- portal permission keys
- system display metadata
- system ownership metadata
- mapping Keycloak realm roles to portal permissions
- mapping Keycloak client roles to portal permissions
- access request and RBAC change request governance
- drift detection, seed import/export, and environment promotion

## Governance tabs

Administrators open the governance tools in **RBAC → Portal-wide → Governance**. The tabs are:

| Tab | What it is for |
| --- | --- |
| Permissions | The permission catalog: a searchable list with a detail pane showing where each permission is used |
| Access requests | Requests people sent from Settings → Access requests; approve or reject with a note |
| Change requests | Stage a sensitive change for review; the form shows a risk check before you send it |
| Templates | Role templates built by picking a system, its roles and the permissions they carry |
| Simulator | Check what a person or a set of roles could do, starting from a user or roles and then trying "what if" changes |
| Health contexts | The context hierarchy, who has access to each node, and the group mapping check (see [Health context administration](./admin/health-context-management.md)) |
| Audit trail | RBAC write events, with filters |
| Import / Export | Download the seed, or upload one and preview it before applying |

Each tab loads its data only when opened, and results are reported with toasts.

## Onboarding a system

1. Create or confirm the Keycloak client.
2. Create client roles in Keycloak.
3. Run drift detection from `/admin/rbac` or the CLI.
4. Preview sync before applying it.
5. Apply sync to create inert system and role records in portal RBAC.
6. Fill system ownership metadata:
   - owner team
   - owner name
   - owner email
   - support URL
   - documentation URL
   - environment
   - criticality
7. Map portal permissions to system roles.
8. Use effective access preview to confirm the access model.

Newly discovered roles do not grant portal permissions until an admin maps them.

### Service-only roles

Mark a system role held only by a Keycloak service account with `serviceOnly: true` in the seed, or set `serviceOnly` through the role API. An example is `data-statistics/report_scheduler_service`; an application's `identity_sync` role, such as `clims/identity_sync` or `poesgo/identity_sync`, is marked the same way in its own import files.

```yaml
      - name: identity_sync
        displayName: CLIMS Identity Sync
        serviceOnly: true
        permissions: []
```

A service-only role is never granted to people:

- It is hidden from the user-access picker.
- Direct user client-role grants reject it with `SERVICE_ONLY_ROLE`.
- It cannot carry portal permissions, be an access role, be a realm-role default, or be granted to an RBAC group.

Seed validation, the RBAC and users services, and database triggers (migration 61) all enforce these rules. Seed apply can mark a role service-only but never clears the flag. To clear it, update the role explicitly. A role can only be marked service-only once its permissions and person-facing grants are removed. Removing a service-only role from a person who already holds it still works.

## Drift detection

Use the admin UI or CLI to compare Keycloak with portal RBAC.

```bash
system-rbac sync-keycloak --realm-export ../infra/keycloak/realm-export.json --draft-file /tmp/rbac-draft.yaml
system-rbac unmapped --realm-export ../infra/keycloak/realm-export.json
```

The UI supports:
- live/current drift check
- pasted realm export drift check
- sync preview
- sync apply

## Import and export

Export the current database state:

```bash
system-rbac export-db --file config/system-rbac.seed.yaml
```

Preview or apply imports from `/admin/rbac`.

Imports support YAML or JSON. Destructive pruning is intentionally disabled unless explicitly implemented and enabled later.

The RBAC console can also:
- download the exported seed as `system-rbac.seed.json`
- upload a JSON/YAML seed for preview
- apply a previewed import after review

Use the CLI for source-controlled promotion and the UI for operational review or emergency inspection.

## Promotion flow

Recommended flow:

1. Export from development:
   ```bash
   system-rbac export-db --file rbac-dev.yaml
   ```
2. Review changes in version control.
3. Compare the approved file with another environment:
   ```bash
   system-rbac diff --left rbac-staging.yaml --right rbac-dev.yaml
   ```
4. Dry-run promotion:
   ```bash
   system-rbac promote --file approved-rbac.yaml
   ```
5. Apply promotion:
   ```bash
   system-rbac promote --file approved-rbac.yaml --apply
   ```

## Permission catalog

The permission catalog (Governance → Permissions) is searchable by key, label, description, category, and status. Selecting a permission opens its details beside the list.

Each permission shows usage counts for:
- mapped system roles
- mapped realm roles

Use these counts before renaming, disabling, or removing a permission. A permission with active role mappings can affect existing users even when the permission itself is not directly visible in Keycloak.

## Approvals and requests

Access requests let people ask for a system role themselves, from **Settings → Access requests** in the portal (`portal:access`). A request is always filed in the signed-in person's name. The server refuses roles that cannot be requested, roles the person already holds (directly or through a group) and a second waiting request for the same role. Administrators get an "Access requested" notification. People follow the decision on the same page and can withdraw a request while it waits.

Admins with `rbac:roles:write` review requests in **RBAC → Portal-wide → Governance → Access requests**, where they see the reason and can add a note for the requester:

- **Approve** gives the role first: it is added to the person's direct client roles in Keycloak. Only then is the request marked approved, with the reviewer recorded. If the grant fails, the request stays waiting and the error is shown.
- **Reject** records the decision and the note.
- A request that has already been decided cannot be decided again (409 `ACCESS_REQUEST_DECIDED`).
- Decisions are audited.

The person sees new access after their next sign-in. The whole flow, from account creation to approval, is in [User onboarding](user-onboarding.md).

RBAC change requests let admins stage sensitive changes for review. High-risk examples include:
- deleting a role
- disabling a system
- removing access roles
- bulk removing permissions
- importing destructive changes

## Auditing

RBAC write operations emit audit events for:
- system metadata updates
- system roles
- access roles
- permission assignments
- realm role permission mappings
- sync apply
- seed import apply
- access request decisions
- RBAC change request decisions

The audit trail is available from `/admin/rbac`.

The audit view supports filtering by:
- actor user ID
- system/client ID
- role name
- permission key
- action
- date range (`from` and `to`)

Use these filters when reviewing sensitive changes, access request decisions, and environment sync/import operations.

## Policy simulation

The policy simulator can evaluate both a raw role set and a real user's current access.

It supports hypothetical changes for:
- adding/removing realm roles
- adding/removing client roles
- adding/removing direct permission overrides

The result includes:
- baseline permissions when a user is supplied
- simulated permissions
- added permissions
- removed permissions
- accessible systems
- grant sources
- warnings for incomplete inputs or unknown mappings

Use this before approving broad role changes or permission remaps.

## Troubleshooting access

Use Effective Access in `/admin/rbac` to explain access for a user.

Check:
- Keycloak realm roles
- Keycloak client roles
- portal permission mappings
- accessible systems
- grant sources for each permission

If a user has a Keycloak role but no portal access, confirm that the role is mapped to portal permissions and that the system is enabled.
