# @moh-sso/users

## 1.21.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
- Updated dependencies [ddcf7c2]
  - @moh-sso/clients@1.21.0
  - @moh-sso/rbac@1.21.0
  - @moh-sso/api@1.22.0
  - @moh-sso/auth@1.22.0
  - @moh-sso/config@1.22.0
  - @moh-sso/microfrontend@1.22.0
  - @moh-sso/ui@1.22.0

<!-- scoped-source-changes -->
### Source changes

Changes since `frontend/v1.20.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.20.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies [7afc23d]
- Updated dependencies
- Updated dependencies [f335d34]
- Updated dependencies [29e752e]
  - @moh-sso/auth@1.21.0
  - @moh-sso/clients@1.20.0
  - @moh-sso/rbac@1.20.0
  - @moh-sso/api@1.21.0
  - @moh-sso/config@1.21.0
  - @moh-sso/microfrontend@1.21.0
  - @moh-sso/ui@1.21.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.19.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.19.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
- Updated dependencies [4323abc]
  - @moh-sso/clients@1.19.0
  - @moh-sso/rbac@1.19.0
  - @moh-sso/api@1.20.0
  - @moh-sso/auth@1.20.0
  - @moh-sso/config@1.20.0
  - @moh-sso/microfrontend@1.20.0
  - @moh-sso/ui@1.20.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.18.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.18.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- f27698a: Side panels are all the same width now, the one Announcements uses (28rem), so panels that opened small (account, admin navigation) or large (notifications, systems, documents, templates, report scheduler, user access) match the rest. Panels open right below the breadcrumb bar, which keeps its full width beside a docked panel; on pages without a breadcrumb bar they open below the header. Narrow-screen overlays open below the breadcrumb bar too. A maximized or narrow-screen overlay still dims the whole screen, header included, so nothing behind it looks clickable. A panel opened while another was maximized now starts at its own size, and a panel without the maximize button can't be left maximized.
- Updated dependencies
- Updated dependencies [f27698a]
  - @moh-sso/clients@1.18.0
  - @moh-sso/rbac@1.18.0
  - @moh-sso/api@1.19.0
  - @moh-sso/auth@1.19.0
  - @moh-sso/config@1.19.0
  - @moh-sso/microfrontend@1.19.0
  - @moh-sso/ui@1.19.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.17.0`.

- Give every side panel the Announcements size and open it below the breadcrumb (`f27698a3`)

## 1.17.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.
- dbba3b0: The Users list's row menu has an extension slot, `users.user.actions`, the first slot hosted by a microfrontend. Other modules add actions on a user (up to five) as menu items after the app's own. Choosing one opens it in a panel with the user (id, username, email, names, enabled) in `slotState`; its code loads only then. Navigating from it closes the panel. It follows `dashboardExtensions` and `extensionSlots` like the shell's slots.

  `@moh-sso/microfrontend` adds what an application needs to host a slot: `useAppExtensionSlot(definition, { apiBaseUrl, onNavigate })` registers the slot and returns the registry, access, deployment configuration and services (or null while extension slots are off); `useResolvedSlot` lists a slot's instances for a host that renders them itself; `navigateToPortalUrl` navigates the portal from inside an application's router.

### Patch Changes

- Updated dependencies
- Updated dependencies [c8080f5]
- Updated dependencies [dbba3b0]
  - @moh-sso/clients@1.17.0
  - @moh-sso/rbac@1.17.0
  - @moh-sso/api@1.18.0
  - @moh-sso/auth@1.18.0
  - @moh-sso/config@1.18.0
  - @moh-sso/microfrontend@1.18.0
  - @moh-sso/ui@1.18.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.16.0`.

- Add an extension slot to the Users row menu (`dbba3b0c`)

## 1.16.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.16.0
  - @moh-sso/rbac@1.16.0
  - @moh-sso/api@1.17.0
  - @moh-sso/auth@1.17.0
  - @moh-sso/config@1.17.0
  - @moh-sso/microfrontend@1.17.0
  - @moh-sso/ui@1.17.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.15.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.15.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
- Updated dependencies [71670c6]
- Updated dependencies [ca309f0]
- Updated dependencies [4ecba6e]
  - @moh-sso/clients@1.15.0
  - @moh-sso/rbac@1.15.0
  - @moh-sso/api@1.16.0
  - @moh-sso/auth@1.16.0
  - @moh-sso/config@1.16.0
  - @moh-sso/microfrontend@1.16.0
  - @moh-sso/ui@1.16.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.14.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.14.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.14.0
  - @moh-sso/rbac@1.14.0
  - @moh-sso/api@1.15.0
  - @moh-sso/auth@1.15.0
  - @moh-sso/config@1.15.0
  - @moh-sso/microfrontend@1.15.0
  - @moh-sso/ui@1.15.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.13.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.13.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.13.0
  - @moh-sso/rbac@1.13.0
  - @moh-sso/api@1.14.0
  - @moh-sso/auth@1.14.0
  - @moh-sso/config@1.14.0
  - @moh-sso/microfrontend@1.14.0
  - @moh-sso/ui@1.14.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.12.0`.

- Merge remote-tracking branch 'upstream/main' into feat/admin-console-polish (`2c105d37`)
- Show dates in one format across admin pages (`1b1c65d7`)
- feat(frontend): consistent bulk actions and select-all across admin tables (`5f419937`)

## 1.12.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies [27bae43]
- Updated dependencies
- Updated dependencies [f07f989]
- Updated dependencies [9a4d49a]
  - @moh-sso/ui@1.13.0
  - @moh-sso/clients@1.12.0
  - @moh-sso/rbac@1.12.0
  - @moh-sso/api@1.13.0
  - @moh-sso/auth@1.13.0
  - @moh-sso/config@1.13.0
  - @moh-sso/microfrontend@1.13.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.11.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.11.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- 230c5fe: Show only a loading indicator until the first data load finishes, then the full page, as the Report Scheduler does.
- e752ec8: Add `PageLoading` and `useFirstLoad` to `@moh-sso/ui`, and use them for each app's first-load indicator instead of per-app `InlineLoading` code.
- Updated dependencies
- Updated dependencies [230c5fe]
- Updated dependencies [e752ec8]
  - @moh-sso/clients@1.11.0
  - @moh-sso/rbac@1.11.0
  - @moh-sso/api@1.12.0
  - @moh-sso/auth@1.12.0
  - @moh-sso/config@1.12.0
  - @moh-sso/microfrontend@1.12.0
  - @moh-sso/ui@1.12.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.10.0`.

- Share the first-load indicator as PageLoading and useFirstLoad (`e752ec86`)
- Show only a loading indicator until each app's first data load (`230c5fe3`)

## 1.10.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.10.0
  - @moh-sso/rbac@1.10.0
  - @moh-sso/api@1.11.0
  - @moh-sso/auth@1.11.0
  - @moh-sso/config@1.11.0
  - @moh-sso/microfrontend@1.11.0
  - @moh-sso/ui@1.11.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.9.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.9.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.9.0
  - @moh-sso/rbac@1.9.0
  - @moh-sso/api@1.10.0
  - @moh-sso/auth@1.10.0
  - @moh-sso/config@1.10.0
  - @moh-sso/microfrontend@1.10.0
  - @moh-sso/ui@1.10.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.8.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.8.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.8.0
  - @moh-sso/rbac@1.8.0
  - @moh-sso/api@1.9.0
  - @moh-sso/auth@1.9.0
  - @moh-sso/config@1.9.0
  - @moh-sso/microfrontend@1.9.0
  - @moh-sso/ui@1.9.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.7.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.7.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.7.0
  - @moh-sso/rbac@1.7.0
  - @moh-sso/api@1.8.0
  - @moh-sso/auth@1.8.0
  - @moh-sso/config@1.8.0
  - @moh-sso/microfrontend@1.8.0
  - @moh-sso/ui@1.8.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.6.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.6.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- 1f62724: Clean up list filters and empty states: title-case filter labels, a "Never logged in" checkbox, separate "no records yet" and "no matches" empty states, an empty state for the issues table, and visible status on small screens.
- bce82d0: Colour user status tags by account status: Active is green and Disabled is red, whatever the user's role.
- Updated dependencies
- Updated dependencies [95a3edd]
- Updated dependencies [1f62724]
- Updated dependencies [d83ac9c]
- Updated dependencies [77ef3f4]
  - @moh-sso/clients@1.6.0
  - @moh-sso/rbac@1.6.0
  - @moh-sso/api@1.7.0
  - @moh-sso/auth@1.7.0
  - @moh-sso/config@1.7.0
  - @moh-sso/microfrontend@1.7.0
  - @moh-sso/ui@1.7.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.5.1`.

- Correct frontend docs and READMEs to match the code (`2a18c23c`)
- Clean up list filters and empty states (#343) (`1f627241`)
- Colour user status tags by account status instead of admin role (#340) (`bce82d09`)

## 1.5.1

### Patch Changes

- Automatic patch release of all frontend apps and shared packages.
- Updated dependencies
- Updated dependencies [e017093]
  - @moh-sso/clients@1.5.1
  - @moh-sso/rbac@1.5.1
  - @moh-sso/api@1.6.0
  - @moh-sso/auth@1.6.0
  - @moh-sso/config@1.6.0
  - @moh-sso/microfrontend@1.6.0
  - @moh-sso/ui@1.6.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.5.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.5.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.5.0
  - @moh-sso/rbac@1.5.0
  - @moh-sso/api@1.5.0
  - @moh-sso/auth@1.5.0
  - @moh-sso/config@1.5.0
  - @moh-sso/microfrontend@1.5.0
  - @moh-sso/ui@1.5.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.4.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.4.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.4.0
  - @moh-sso/rbac@1.4.0
  - @moh-sso/api@1.4.0
  - @moh-sso/auth@1.4.0
  - @moh-sso/config@1.4.0
  - @moh-sso/microfrontend@1.4.0
  - @moh-sso/ui@1.4.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.3.2`.

- No direct source changes; this release updates version or dependency metadata.

## 1.3.2

### Patch Changes

- Automatic patch release of all frontend apps and shared packages.
- Updated dependencies
  - @moh-sso/clients@1.3.2
  - @moh-sso/rbac@1.3.2
  - @moh-sso/api@1.3.2
  - @moh-sso/auth@1.3.2
  - @moh-sso/config@1.3.2
  - @moh-sso/microfrontend@1.3.2
  - @moh-sso/ui@1.3.2

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.3.1`.

- ci(frontend): publish npm modules on release tags (#300) (`851c9bc8`)
- Release/frontend modules npm (#298) (`fcb6d3a4`)

## 1.3.1

### Patch Changes

- Automatic patch release of all frontend apps and shared packages.
- Updated dependencies
  - @moh-sso/clients@1.3.1
  - @moh-sso/rbac@1.3.1
  - @moh-sso/api@1.3.1
  - @moh-sso/auth@1.3.1
  - @moh-sso/config@1.3.1
  - @moh-sso/microfrontend@1.3.1
  - @moh-sso/ui@1.3.1

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.3.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.3.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.3.0
  - @moh-sso/rbac@1.3.0
  - @moh-sso/api@1.3.0
  - @moh-sso/auth@1.3.0
  - @moh-sso/config@1.3.0
  - @moh-sso/microfrontend@1.3.0
  - @moh-sso/ui@1.3.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.2.3`.

- feat: add health-context access control and administration (#289) (`0a35faab`)
- Refine admin workspaces and fix onboarding recovery (#288) (`df845ca2`)

## 1.2.3

### Patch Changes

- Automatic patch release of all frontend apps and shared packages.
- Updated dependencies
  - @moh-sso/clients@1.2.3
  - @moh-sso/rbac@1.2.3
  - @moh-sso/api@1.2.3
  - @moh-sso/config@1.2.3
  - @moh-sso/microfrontend@1.2.3
  - @moh-sso/ui@1.2.3

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.2.2`.

- No direct source changes; this release updates version or dependency metadata.

## 1.2.2

### Patch Changes

- Automatic patch release of all frontend apps and shared packages.
- Updated dependencies
  - @moh-sso/clients@1.2.2
  - @moh-sso/rbac@1.2.2
  - @moh-sso/api@1.2.2
  - @moh-sso/config@1.2.2
  - @moh-sso/microfrontend@1.2.2
  - @moh-sso/ui@1.2.2

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.2.1`.

- No direct source changes; this release updates version or dependency metadata.

## 1.2.1

### Patch Changes

- Automatic patch release of all frontend apps and shared packages.
- Updated dependencies
  - @moh-sso/clients@1.2.1
  - @moh-sso/rbac@1.2.1
  - @moh-sso/api@1.2.1
  - @moh-sso/config@1.2.1
  - @moh-sso/microfrontend@1.2.1
  - @moh-sso/ui@1.2.1

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.2.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.2.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.2.0
  - @moh-sso/rbac@1.2.0
  - @moh-sso/api@1.2.0
  - @moh-sso/config@1.2.0
  - @moh-sso/microfrontend@1.2.0
  - @moh-sso/ui@1.2.0

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.1.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.1.1

### Patch Changes

- Automatic patch release of all frontend apps and shared packages.
- Updated dependencies
  - @moh-sso/clients@1.1.1
  - @moh-sso/rbac@1.1.1
  - @moh-sso/api@1.1.1
  - @moh-sso/config@1.1.1
  - @moh-sso/microfrontend@1.1.1
  - @moh-sso/ui@1.1.1

<!-- scoped-source-changes -->

### Source changes

Changes since `frontend/v1.1.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.1.0

### Minor Changes

- Automatic minor release of all frontend apps and shared packages.

### Patch Changes

- Updated dependencies
  - @moh-sso/clients@1.1.0
  - @moh-sso/rbac@1.1.0
  - @moh-sso/api@1.1.0
  - @moh-sso/config@1.1.0
  - @moh-sso/microfrontend@1.1.0
  - @moh-sso/ui@1.1.0

<!-- scoped-source-changes -->

### Source changes

Initial release; includes available source history.

- Unpush commits (#247) (`362f5f97`)
- chore : fix frontend modules and packages versioning gaps (#246) (`b334746d`)
- Feat keycloak authorization groups (#203) (`622dbd94`)
- Clean inline styles (#202) (`1e501c12`)
- add mobile responsivenes (#200) (`c6613ef0`)
- Extract apis to features (#166) (`50f1700d`)
- Add data quality checks and validation rules (#132) (`4bb5c8e6`)
- Fix merge (#130) (`9b5192ad`)
- Feat rbac (#128) (`a0420950`)
- Fix forgot password (#122) (`df457dd0`)
- Improve newfeeds (#99) (`11c780ea`)
- Frontend docker prod deployment (#93) (`757cb3de`)
- add documentation and dependencies (#90) (`2f6fc1cf`)
- fix docker build error (#89) (`15472b87`)
- Feat email notification dispatch (#87) (`79e072cd`)

## 1.0.0

### Major Changes

- Automatic major release of all frontend apps and shared packages.

### Patch Changes

- 936e717: Use the shell version in frontend runtime build metadata, keep internal dependency ranges compatible, and clear expired authentication when an API retry remains unauthorized.
- Updated dependencies
- Updated dependencies [936e717]
  - @moh-sso/clients@1.0.0
  - @moh-sso/rbac@1.0.0
  - @moh-sso/api@1.0.0
  - @moh-sso/config@1.0.0
  - @moh-sso/microfrontend@1.0.0
  - @moh-sso/ui@1.0.0

<!-- scoped-source-changes -->

### Source changes

Initial release; includes available source history.

- chore : fix frontend modules and packages versioning gaps (`936e7178`)
- Feat keycloak authorization groups (#203) (`622dbd94`)
- Clean inline styles (#202) (`1e501c12`)
- add mobile responsivenes (#200) (`c6613ef0`)
- Extract apis to features (#166) (`50f1700d`)
- Add data quality checks and validation rules (#132) (`4bb5c8e6`)
- Fix merge (#130) (`9b5192ad`)
- Feat rbac (#128) (`a0420950`)
- Fix forgot password (#122) (`df457dd0`)
- Improve newfeeds (#99) (`11c780ea`)
- Frontend docker prod deployment (#93) (`757cb3de`)
- add documentation and dependencies (#90) (`2f6fc1cf`)
- fix docker build error (#89) (`15472b87`)
- Feat email notification dispatch (#87) (`79e072cd`)
