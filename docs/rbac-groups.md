# RBAC groups

This page explains how Keycloak groups feed portal RBAC: who owns group data, how administrators manage groups, how group access affects app visibility and message targeting, and how group sync works. It is for administrators and developers working with group-based access. For the wider sync model, see [RBAC And Keycloak Sync](./rbac-keycloak-sync.md).

Keycloak groups are access containers for many users. The portal treats groups as a first-class RBAC source while keeping Keycloak as the identity source for group identity, group membership, realm roles, and client roles.

Effective access is resolved from:

- direct user realm roles
- direct user system/client roles
- direct user platform permissions, where supported
- group direct permissions
- group realm roles mapped to portal permissions
- group system/client roles mapped to portal permissions and app access

## Seeded groups

The seed (`backend/config/system-rbac.seed.yaml`) creates one root group,
`/MOH`, with three groups, one per access tier. The tiers build on each other:
every person is in **Portal Users**, and a manager or an administrator is also in
their own tier's group.

| Group | Who is in it | Realm role | dashboard-web | data-statistics | settings |
| --- | --- | --- | --- | --- | --- |
| `/MOH/Portal Users` | Every human account | `user` | `dashboard-web_access`, `portal_user` | `data-statistics_access`, `report-scheduler_access`, `report_viewer`, `issue_tracker_viewer`, `document_viewer` | `settings_access` |
| `/MOH/Platform Managers` | Holders of `manager` | `manager` | `portal_manager` | `report_manager`, `surveillance_manager`, `issue_tracker_manager`, `document_manager` | — |
| `/MOH/Platform Administrators` | Holders of `admin` | `admin` (every permission) | `dashboard-web_access`, `portal_admin` | `data-statistics_access`, `report_admin`, `report_manager`, `surveillance_manager`, `issue_tracker_manager`, `document_manager` | `settings_access` |

Platform Managers lists only what the manager tier adds: its members get the
baseline roles from Portal Users.

One definition drives all of it. `authz.DefaultUserClientRoles`,
`DefaultManagerClientRoles` and `DefaultAdminClientRoles` define the tiers, and
`system_rbac.PlatformGroups` turns them into the three groups. The `user` and
`manager` realm roles carry the same defaults. Backend tests fail if the YAML seed
or `infra/keycloak/realm-export.json` drift from it.

Finer access, such as a surveillance officer or a document editor
(`surveillance_officer`, `document_editor`, the template roles and the other
Data & Statistics roles), is assigned to a person directly, on top of their
group, or through a group an administrator creates in **Admin → Groups**. The
seed no longer creates the `/MOH/Data and Statistics/*` role groups. The seed only
adds rows, so environments that already have those groups keep them, with their
members, until an administrator deletes them.

### Aligning an existing realm

Keycloak owns group role mappings and membership, so an existing realm is
aligned in Keycloak with `infra/scripts/reconcile-keycloak-platform-groups.py`.
It uses the same `KEYCLOAK_*` environment and service account as the
[user-defaults reconciliation](./standard-user-defaults.md), which also needs to
manage groups and group membership. Run the user-defaults reconciliation first,
so every person already holds `user`.

```sh
cd backend
go run ./cmd/cli system-rbac platform-groups > /tmp/platform-groups.json
cd ..
# Dry run: prints counts only and changes nothing.
python3 infra/scripts/reconcile-keycloak-platform-groups.py --policy /tmp/platform-groups.json
# Apply after reviewing the dry run.
python3 infra/scripts/reconcile-keycloak-platform-groups.py --policy /tmp/platform-groups.json \
  --apply --backup /secure/new-platform-groups-before.json
```

The tool:

1. creates any of the three groups (and `/MOH`) that is missing;
2. sets each group's realm and client role mappings to exactly its tier's roles;
3. adds every human account to Portal Users, holders of `manager` to Platform
   Managers and holders of `admin` to Platform Administrators.

It never removes a member and never changes a person's own role mappings. Roles
a group should not have are removed only after the memberships are added, so
nobody loses a baseline role in between. Service accounts are never added. A
holder of `manager` or `admin` is someone with the role assigned directly;
people who get it only through another group are left as they are.

The backup is a new `0600` file written before the first change. It holds the
plan, including each group's role mappings before the change, and the accounts
added. To roll back, restore the saved `beforeRealmRoles` and `beforeClientRoles`
on each group. Review the snapshot before removing any added memberships. After
applying, run RBAC sync (or restart the backend with startup sync) so the
portal's group cache matches, and have people sign in again to get the new
roles in their tokens.

Migration `000076_align_manager_tier` gives the portal database's `manager`
defaults the same roles.

## Data ownership

Keycloak owns:

- group IDs, names, paths, and nested group structure
- group membership
- group realm-role mappings
- group client-role mappings

The portal database owns:

- group metadata cache for RBAC explanations
- group direct permission mappings
- synced group membership cache
- audit history
- UI-friendly effective access explanations

Do not manually edit Keycloak-owned group membership directly in the portal database. If membership is changed through the portal UI, the portal must write the change to Keycloak first and then refresh the local RBAC membership cache.

## Admin workflow

1. Create or update groups in Keycloak.
2. Assign realm roles and client roles to the group in Keycloak.
3. Run RBAC sync from the portal or allow startup sync to pull groups.
4. Open `Admin > RBAC > Groups`.
5. Review the synced groups.
6. Use the group members panel to add or remove users when portal-managed membership changes are needed. These changes call Keycloak first, then sync the portal cache.
7. Add direct portal permissions to the group only when permissions are not already represented by realm/client roles.
8. Inspect a user from `Admin > Users > Manage roles` to confirm inherited access.

The users access panel separates:

- direct editable roles
- inherited read-only group access
- final effective permissions

Inherited access should not be removed from the direct user-role controls. Change the Keycloak group, group membership, or group RBAC mappings instead.

## App visibility

The app launcher, side navigation, and microfrontend route guards use the current user's final authorization payload:

- `permissions`
- `systems`
- `accessibleSystems`

Keycloak group realm/client roles are normally included in the token/userinfo role mappings and are therefore available to guards after login/refresh. `/auth/me` resolves permissions only from those realm and client roles (`authz.ResolveAccess` in `backend/internal/authz/resolver.go`), so portal-only group permission mappings (`POST /api/v1/admin/rbac/groups/:groupId/permissions`) appear in the RBAC effective-access endpoint but not in the auth payload that drives guards.

Manual QA:

- A user with group-derived `data_quality:read` can see and open Data Validation.
- A user with group-derived `documents:read` can see and open Document Management.
- A user with group-derived `data-statistics` system access can see Data & Statistics navigation.
- Direct navigation without direct or group-derived access shows Access Denied, not a blank page.
- After Keycloak group changes, refresh login/session or run sync before testing visibility.

## Announcement and email targeting

Groups can also be used as message audiences after they have been synced into portal RBAC.

Announcements support a `SPECIFIC_GROUPS` audience type. Admins select one or more synced RBAC groups, and the backend resolves the current group members when the announcement is published. The resolver:

- reads members from the synced RBAC group membership cache
- looks up users through the users repository where possible
- skips disabled users
- treats the audience as people: email goes once per email address to members who have one, and SMS (when enabled) goes to every member with SMS turned on and a phone number, including members without an email address, once per person and phone number
- sends email or SMS only when the announcement's email or SMS flag is enabled

Role audiences (`SPECIFIC_ROLES`, and `ADMINS_ONLY`, which means `admin` or `super_admin`) reach the same people by email and SMS as see the announcement in the portal: everyone whose token carries the role, whether it is assigned directly, through a group or any of its subgroups, or through a composite role that includes it. Role names match regardless of capitalisation, and a role that no longer exists in Keycloak simply has nobody in it. Role lookups reuse one listing of users for 30 seconds.

Deleting an announcement withdraws its email and SMS that have not been sent yet, including emails still waiting in the email outbox (shown as `CANCELLED`). Messages already sent, or being sent at that moment, cannot be recalled.

Direct admin email also supports group recipients. Admins can select groups instead of manually entering every address. The backend expands selected group IDs or group paths into people and queues one copy for each person, addressed to them alone, so nobody sees the other recipients. The console shows how many people the email will reach and asks for confirmation before queueing it.

Operational notes:

- Keycloak remains the source of truth for group membership.
- Run RBAC sync after group membership changes before sending group-targeted announcements or email. Portal group member add/remove actions perform a group-level sync automatically after Keycloak accepts the change.
- Group targeting uses a point-in-time snapshot at publish/send time; later group changes do not rewrite already queued delivery records.
- If a group has no enabled users with email addresses, the email request is rejected with a validation error rather than sending an empty message.

## Startup sync notes

### Sync sources

Group sync can come from two sources:

- realm export sync reads `groups`, nested `subGroups`, group `realmRoles`, group `clientRoles`, and user `groups` memberships from `infra/keycloak/realm-export.json`
- live Keycloak sync reads groups, members, realm-role mappings, and client-role mappings through the Keycloak Admin API

Realm export sync is useful for local bootstrap and repeatable seed environments. Live Keycloak sync is the production source for an already deployed realm.

### Required realm export shape

```json
{
  "groups": [
    {
      "name": "MOH",
      "subGroups": [
        {
          "name": "Document Viewers",
          "realmRoles": ["user"],
          "clientRoles": {
            "data-statistics": ["document_viewer"]
          }
        }
      ]
    }
  ],
  "users": [
    {
      "username": "document.viewer",
      "email": "document.viewer@example.org",
      "groups": ["/MOH/Document Viewers"]
    }
  ]
}
```

Startup sync applies group records after system/client roles have been discovered so group role references can resolve against the system registry.

### Recommended production posture

- keep Keycloak as source of truth for membership
- use the portal group members panel only for Keycloak-backed membership changes, not local DB overrides
- keep push-to-Keycloak (`RBAC_STARTUP_SYNC_PUSH_TO_KEYCLOAK`) disabled unless intentionally provisioning systems/roles. The compiled default is `true`, so set it to `false` explicitly, as `infra/env/prod.env.example` does
- do not delete Keycloak groups automatically
- treat sync warnings as operational signals unless fail-on-error is explicitly enabled

## Audit events

Group RBAC mutations write audit events with safe metadata:

- `group.upserted`
- `group.member_added`
- `group.member_removed`
- `group.members_synced`
- `group.members_replaced`
- `group.permission_assigned`
- `group.permission_removed`
- `group.realm_role_assigned`
- `group.realm_role_removed`
- `group.system_role_assigned`
- `group.system_role_removed`
- `rbac.groups_synced`

Audit details include group ID/path/name and counts where useful. Full Keycloak payloads, tokens, and secrets are not logged.

## Troubleshooting

If a user does not see an app expected from group access:

1. Confirm the user is a member of the Keycloak group.
2. Confirm the group has the expected realm/client role in Keycloak.
3. Confirm the client/system exists in the portal system registry.
4. Run RBAC sync and check warnings.
5. Inspect `Admin > Users > Manage roles` and review the Groups section.
6. Confirm the permission appears in effective permissions.
7. Refresh the user's session or log out/in.

If inherited access appears as removable direct access, verify the users access panel is using `directAccess` for editable controls and `effectiveAccess` only for read-only explanation.
