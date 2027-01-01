# Frontend 1.38.0

## @moh-sso/announcements 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/rbac@1.38.0
  - @moh-sso/users@1.38.0
  - @moh-sso/framework@1.39.0
  - @moh-sso/utils@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Remove announcement API hooks nothing uses (`2324b328`)
- Keep the announcement feed working and in order; store announcement times with their time zone (`7372afc8`)
- Show announcement actions only to people who can take them (`9eb5e65a`)

## @moh-sso/audit 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/clients 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/rbac@1.38.0
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- One error-message helper in the clients app; drop unused panels and queries (`cc66cbc8`)
- Drop unused client queries and repository code; one role-holder walk (`3f84463e`)
- Merge pull request #693 from jabahum/remove/legacy-client-create (`5c462468`)
- Remove the old POST /clients endpoint; clients are created through onboarding (`883fdb1c`)
- Page the clients table with the shared usePagedRows (`2ff460de`)
- Merge pull request #685 from jabahum/fix/onboarding-import-keeps-client (`997961f7`)
- Merge pull request #686 from jabahum/fix/clients-bulk-disable-confirm (`4c19aa41`)
- Merge pull request #684 from jabahum/fix/onboarding-url-lines (`9c65fe6f`)
- Merge pull request #682 from jabahum/fix/end-all-client-sessions (`f11f77b0`)
- Confirm bulk client disable and skip clients already in that state (`a4c14137`)
- Keep the client being edited when an onboarding draft is imported (`0ba21749`)
- Let onboarding URL boxes take a URL per line as it is typed (`bcc9cc66`)
- Sign everyone out of a client past the first 1000 sessions (`82621b47`)
- Clear a rotated client secret from the shared store once it is shown (`a421e579`)
- Merge pull request #680 from jabahum/fix/client-edit-adminurl (`ebb35339`)
- Keep a client's admin URL when an edit leaves it out, and show its icon (`ccbedade`)
- Switch a client on or off only through enable/disable, never through edit (`0a92e61e`)

## @moh-sso/data-validation 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/data-visualizer 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/documents 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/users@1.38.0
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Poll a spreadsheet's processing only while it is still running (`e9a5083c`)

## @moh-sso/email 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/rbac@1.38.0
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Follow email permissions in the outbox and show server error messages (`f4e8b175`)
- Admin email: portal-set sender, one copy per person for group emails, private links hidden in the outbox (`6e7b010d`)
- Find role audiences as tokens carry them and recall unsent announcement sends (`9886f4d2`)

## @moh-sso/issue-tracker 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/data-visualizer@1.38.0
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/rbac 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/users@1.38.0
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Edit applications in one place and share one sync path (`49d3e740`)
- Fix live-application saves, bulk enable, permission saves and smaller systems bugs (`74fc93df`)
- Register new applications instead of overwriting, and start without side navigation (`3882fedd`)
- Keep group members and owned applications when applying a sync (`3e4476ba`)
- Keep the portal's own applications in the registry, and tighten registry permissions (`24d020dc`)

## @moh-sso/report-scheduler 0.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/shell 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/announcements@1.38.0
  - @moh-sso/audit@1.38.0
  - @moh-sso/clients@1.38.0
  - @moh-sso/data-validation@1.38.0
  - @moh-sso/data-visualizer@1.38.0
  - @moh-sso/documents@1.38.0
  - @moh-sso/email@1.38.0
  - @moh-sso/issue-tracker@1.38.0
  - @moh-sso/rbac@1.38.0
  - @moh-sso/report-scheduler@0.39.0
  - @moh-sso/surveillance@1.38.0
  - @moh-sso/users@1.38.0
  - @moh-sso/api@1.39.0
  - @moh-sso/auth@1.39.0
  - @moh-sso/config@1.39.0
  - @moh-sso/microfrontend@1.39.0
  - @moh-sso/state@1.39.0
  - @moh-sso/types@1.39.0
  - @moh-sso/ui@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Follow the paged deliveries and activity counts in the shell (`97c509bb`)
- Notifications: connected-app sends follow people's settings, atomic phone code limits, delivery records need write access, unused admin endpoints removed (`15779e27`)
- Keep notification sends from being lost, duplicated or misreported (`b8a41177`)
- Keep the announcement feed working and in order; store announcement times with their time zone (`7372afc8`)
- Make requiring verified phones a setting (`fcb657cc`)
- Let people verify their phone number by SMS code (`cdf9ebca`)
- Show announcement actions only to people who can take them (`9eb5e65a`)
- Edit applications in one place and share one sync path (`49d3e740`)
- Fix live-application saves, bulk enable, permission saves and smaller systems bugs (`74fc93df`)
- Register new applications instead of overwriting, and start without side navigation (`3882fedd`)
- Confirm the email address on an account request before review (`5f9b355f`)
- Require a full subscriber number when the country code is left out (`4158c496`)
- Check account requests with the rules approval applies (`02f6f82a`)

## @moh-sso/surveillance 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/documents@1.38.0
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/users 1.38.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.38.0
  - @moh-sso/rbac@1.38.0
  - @moh-sso/framework@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Merge pull request #718 from jabahum/feat/users-server-paging (`ea416d2b`)
- Page, search and filter the Users table on the server (`564d2aac`)
- Merge pull request #717 from jabahum/fix/account-request-notices (`4e16850f`)
- Merge pull request #716 from jabahum/chore/users-duplicate-routes (`14d6ab21`)
- Announce account requests once an hour and let reviewers reject without emailing (`ea353800`)
- Merge pull request #715 from jabahum/chore/users-dead-code (`9bedd7cb`)
- Remove the old synchronous import and the duplicate user routes (`39264a9d`)
- Merge pull request #714 from jabahum/fix/users-import-polling (`bc9477b7`)
- Remove unused users code and keep one copy of shared rules (`5070d571`)
- Merge pull request #712 from jabahum/fix/users-row-actions (`2e12cbc2`)
- Poll the import job list only while an import is in progress (`6289db96`)
- Offer on the Users row menu only what the server will do (`48c6c540`)
- Keep the Users table on a page that exists (`b94df5cb`)
- Merge pull request #708 from jabahum/fix/users-bulk-rate-limit (`b030dc6c`)
- Let bulk grants and invites finish past the per-minute limit (`2ecfe655`)
- Remove the Users page role filter (`3233165d`)
- Merge pull request #706 from jabahum/fix/users-list-cache (`5c9b3b03`)
- Update the cached user list in place instead of reloading the realm (`e40f78d3`)
- Confirm bulk enable and disable, and report who was not changed (`8b0e4ee7`)
- Edit form sends account flags only when changed; enabling or disabling there is announced like the toggle (`fe6e6761`)

## @moh-sso/api 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/auth@1.39.0
  - @moh-sso/config@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Sign people out only when the server says the session ended (`3057e8dd`)

## @moh-sso/auth 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/api@1.39.0
  - @moh-sso/config@1.39.0
  - @moh-sso/state@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Sign people out only when the server says the session ended (`3057e8dd`)

## @moh-sso/config 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/types@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Remove the old synchronous import and the duplicate user routes (`39264a9d`)

## @moh-sso/extensions 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/framework 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/api@1.39.0
  - @moh-sso/auth@1.39.0
  - @moh-sso/config@1.39.0
  - @moh-sso/microfrontend@1.39.0
  - @moh-sso/state@1.39.0
  - @moh-sso/types@1.39.0
  - @moh-sso/ui@1.39.0
  - @moh-sso/utils@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/microfrontend 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/auth@1.39.0
  - @moh-sso/config@1.39.0
  - @moh-sso/extensions@1.39.0
  - @moh-sso/state@1.39.0
  - @moh-sso/ui@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/state 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/api@1.39.0
  - @moh-sso/auth@1.39.0
  - @moh-sso/types@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/types 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/ui@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Switch a client on or off only through enable/disable, never through edit (`0a92e61e`)

## @moh-sso/ui 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/types@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- Follow the paged deliveries and activity counts in the shell (`97c509bb`)

## @moh-sso/utils 1.39.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/types@1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.37.0`.

- No direct source changes; this release updates version or dependency metadata.
