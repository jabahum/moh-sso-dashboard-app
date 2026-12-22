# Frontend 1.29.0

## @moh-sso/announcements 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/rbac@1.29.0
  - @moh-sso/users@1.29.0
  - @moh-sso/framework@1.30.0
  - @moh-sso/utils@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/audit 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/clients 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/rbac@1.29.0
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/data-validation 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/data-visualizer 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/documents 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/users@1.29.0
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/e-services 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/email 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/rbac@1.29.0
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/issue-tracker 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/data-visualizer@1.29.0
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/rbac 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/users@1.29.0
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/report-browser 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/report-scheduler 0.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/shell 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.
- 416254e: Delivery history shows how many people have read a notification and when it was first read, and
  notification settings explain that emails during quiet hours wait until the quiet hours end.
- 85f52c4: Admin → Notifications is a new page for everything the portal sends. It shows delivery totals per channel and flags deliveries stuck in Pending. Activity lists what was sent to whom, groups repeats, and retries failed deliveries. Rules choose which notifications email the admin address: every time, only when one repeats, or never. The Noisiest panel suggests rules for the busiest notifications. Channels shows how email, in-app, SMS and webhooks are set up, and can send a test email. The delivery log is still at Admin → Notifications → Delivery log.
- de87ad3: The bell shows your own notifications. Each person has their own read and dismissed state: reading a notification, marking all read or removing one no longer changes it for other admins. Everyone signed in now has a bell, and only people who manage notifications see delivery history. The bell and the Home notifications list have **Mark all as read**.

### Patch Changes

- Updated dependencies
  - @moh-sso/announcements@1.29.0
  - @moh-sso/audit@1.29.0
  - @moh-sso/clients@1.29.0
  - @moh-sso/data-validation@1.29.0
  - @moh-sso/data-visualizer@1.29.0
  - @moh-sso/documents@1.29.0
  - @moh-sso/e-services@1.29.0
  - @moh-sso/email@1.29.0
  - @moh-sso/issue-tracker@1.29.0
  - @moh-sso/rbac@1.29.0
  - @moh-sso/report-browser@1.29.0
  - @moh-sso/report-scheduler@0.30.0
  - @moh-sso/surveillance@1.29.0
  - @moh-sso/users@1.29.0
  - @moh-sso/utilities@1.29.0
  - @moh-sso/api@1.30.0
  - @moh-sso/auth@1.30.0
  - @moh-sso/config@1.30.0
  - @moh-sso/microfrontend@1.30.0
  - @moh-sso/state@1.30.0
  - @moh-sso/types@1.30.0
  - @moh-sso/ui@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- Hold emails in quiet hours, delete old notifications, show who read them (`416254ef`)
- Give everyone their own notifications with their own read state (`de87ad38`)
- Keep the noisiest panel's switch label out of view (`00276f2c`)
- Add the Admin → Notifications console: activity, email rules and channels (`85f52c4c`)

## @moh-sso/surveillance 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/documents@1.29.0
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/users 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.29.0
  - @moh-sso/rbac@1.29.0
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/utilities 1.29.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/framework@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/api 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/auth@1.30.0
  - @moh-sso/config@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/auth 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/api@1.30.0
  - @moh-sso/config@1.30.0
  - @moh-sso/state@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/config 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/types@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/extensions 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/framework 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/api@1.30.0
  - @moh-sso/auth@1.30.0
  - @moh-sso/config@1.30.0
  - @moh-sso/microfrontend@1.30.0
  - @moh-sso/state@1.30.0
  - @moh-sso/types@1.30.0
  - @moh-sso/ui@1.30.0
  - @moh-sso/utils@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/microfrontend 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/auth@1.30.0
  - @moh-sso/config@1.30.0
  - @moh-sso/extensions@1.30.0
  - @moh-sso/state@1.30.0
  - @moh-sso/ui@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/state 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/api@1.30.0
  - @moh-sso/auth@1.30.0
  - @moh-sso/types@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/types 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/ui@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/ui 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/types@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.

## @moh-sso/utils 1.30.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/types@1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.28.0`.

- No direct source changes; this release updates version or dependency metadata.
