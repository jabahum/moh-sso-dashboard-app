# Health context administration

This page describes how administrators manage the health-context hierarchy, assignments and group mappings, and lists the related admin and user API endpoints. For the underlying model, see [Health context architecture](../architecture/health-context.md).

## Required permissions

Administrators need the corresponding permissions (route guards in
`backend/internal/features/health_context/routes.go`):

- `health_contexts:read`: list and read nodes, children, descendants and aliases,
  and use the `/api/v1/me/health-contexts` endpoints. The seed grants it to the
  `user` realm role.
- `health_contexts:write`: create, update and delete nodes and children.
- `health_contexts:assign`: read and replace user and group assignments.
- `health_contexts:sync`: drift report, sync preview and apply, and alias upsert
  and delete.
- `health_contexts:audit`: defined in `backend/internal/authz/permissions.go` but
  not currently required by any route.

## Administration screen

Open **RBAC → Portal-wide → Governance → Health contexts**. The screen has two parts.

**Hierarchy.** The list on the left shows each context with its type and parent.
Search by name or code, filter by type, and page through 50 at a time. **New
context** creates one. Selecting a context shows its path from national level
(each step opens that context), its type, whether it is enabled, its source and
how many contexts sit inside it, with three tabs:

- **Details:** edit the name, code, type and parent. A parent that would create a
  cycle is refused.
- **External IDs:** the codes other systems use for this context.
- **Who has access:** give a user or group access to this context alone or to
  it and everything inside it, and see what that user or group already has.

Delete asks for confirmation and is refused while the context has children or
assignments.

**Group mapping check.** Below the hierarchy, the check compares every portal
group with its health-context mappings. Tiles count groups in sync and each kind
of problem:

| Problem | Meaning | Where to fix it |
| --- | --- | --- |
| No context | The group has no health context | Here: pick a context |
| Context disabled | The group maps to a disabled context | Here: pick another context, or enable the old one |
| Not linked to Keycloak | The portal group has no Keycloak group | Groups: sync the group, or create it in Keycloak |
| Group disabled | The group is disabled but may still have a mapping | Groups: enable it, or use **Remove mapping** |

For each group to fix here, pick a context and what it covers (the context and
everything inside it, by default). For a disabled context, **Replace the disabled
context** removes the old mapping when applying; it is off by default when the
group also has contexts in use, and the row says which ones would be removed.
**Preview** shows the totals as they will be after applying, and **Apply**
confirms first. Applying requires `health_contexts:sync`; changes report through
toasts.

Announcement and email audience editors can select one or more authorized
health contexts. Announcement authors can preview the recipient count before
publishing. The preview returns a count only and does not expose recipient
personal data.

## Default national context and assignments

Every authenticated portal user receives the enabled Uganda (`UG`) National
context automatically, with `NODE_AND_DESCENDANTS` scope. This is a built-in
`DEFAULT` entitlement; it needs no Keycloak role or per-user database assignment
and applies to existing users and first-time logins. It appears once even when
National is also assigned directly or through groups. Editing assignments cannot
remove this baseline. National becomes the default when no other enabled, valid
direct default exists; a saved active selection is preserved when still available.
Application roles and permissions continue to govern access to each feature.
National access also includes users in geographic notification audiences beneath
Uganda; disabled cached users are not added through this baseline.

Use direct assignments for exceptional individual scope. Prefer explicit
Keycloak group mappings for managed teams. Select one direct assignment as the
default where appropriate.

## Admin API

Current hierarchy endpoints:

```text
GET    /api/v1/admin/health-contexts
GET    /api/v1/admin/health-contexts/drift
POST   /api/v1/admin/health-contexts/sync/preview
POST   /api/v1/admin/health-contexts/sync/apply
POST   /api/v1/admin/health-contexts
GET    /api/v1/admin/health-contexts/:contextId
PUT    /api/v1/admin/health-contexts/:contextId
DELETE /api/v1/admin/health-contexts/:contextId
GET    /api/v1/admin/health-contexts/:contextId/children
POST   /api/v1/admin/health-contexts/:contextId/children
GET    /api/v1/admin/health-contexts/:contextId/descendants
GET    /api/v1/admin/health-contexts/:contextId/aliases
PUT    /api/v1/admin/health-contexts/:contextId/aliases
DELETE /api/v1/admin/health-contexts/:contextId/aliases/:aliasId
```

Assignment endpoints:

```text
GET /api/v1/admin/users/:id/health-contexts
PUT /api/v1/admin/users/:id/health-contexts
GET /api/v1/admin/rbac/groups/:groupId/health-contexts
PUT /api/v1/admin/rbac/groups/:groupId/health-contexts
```

Updates require the current `version`; stale updates return `409`. Reparenting
maintains the closure table and rejects cycles. Deletion returns `409` while a
node has children or direct/group assignments.

## User endpoints

```text
GET  /api/v1/me/health-contexts
GET  /api/v1/me/health-contexts/:contextId
GET  /api/v1/me/health-contexts/:contextId/explanation
POST /api/v1/me/health-contexts/select
```
