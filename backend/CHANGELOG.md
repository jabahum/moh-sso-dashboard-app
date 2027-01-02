# Backend changelog

## 1.39.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.38.1`.

- feat(audit): integrate v0.5.0 (`1cb44316`)
- Tidy the Audit logs leftovers (`b4ba22ad`)
- Update the audit fixture for the windowed action list (`9ddf0932`)
- feat(audit): integrate v0.4.0 (`e878fa34`)
- Fix the Audit logs counts, filters and export (`bb190ab5`)

## 1.38.1

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.38.0`.

- Start the portal when the data warehouse is unavailable (`63b105a1`)

## 1.38.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.37.0`.

- Remove the SMS\_FROM\_NAME setting (`f4b50537`)
- Page notification deliveries and sum activity per channel (`485abe6e`)
- Merge pull request #750 from jabahum/fix/email-outbox-tidy (`94abad7b`)
- Keep the direct issue-tracker sender as the default behind ISSUE\_TRACKER\_DIRECT\_EMAIL (`df67613d`)
- Queue issue emails through the outbox and escape user text in issue emails (`a967152a`)
- Embed inline email images and keep attachment content types (`7b5bb8fd`)
- Store outbox attachments once and clean up finished emails and unused files (`60a64b0c`)
- Notifications: connected-app sends follow people's settings, atomic phone code limits, delivery records need write access, unused admin endpoints removed (`15779e27`)
- Merge pull request #749 from mohuganda/release/pin-module-announcements-v0.8.0 (`e50385f8`)
- Merge pull request #747 from jabahum/fix/admin-email-safety (`0c234775`)
- feat(announcements): integrate v0.8.0 (`52d465f1`)
- Admin email: portal-set sender, one copy per person for group emails, private links hidden in the outbox (`6e7b010d`)
- Merge pull request #745 from jabahum/fix/announcement-verified-phone-setting (`f94c42e1`)
- Merge pull request #746 from jabahum/fix/announcement-feed (`12ab83bb`)
- Check feed and email agree on every audience; drop pass-through repository methods (`6153e43e`)
- Filter feeds in the database; require an audience and sensible times; test against the real migrations (`049328af`)
- Pass SMS\_REQUIRE\_VERIFIED\_PHONE to the announcements module (`09894f7e`)
- Keep notification sends from being lost, duplicated or misreported (`b8a41177`)
- feat(announcements): integrate v0.7.0 (`6c7c734d`)
- Merge pull request #741 from jabahum/fix/announcement-content-safety (`aba07078`)
- Merge pull request #740 from jabahum/fix/announcement-feed-portal (`0a205faa`)
- Accept only safe links and attachment types; give feeds a reader's view; optional verified-phone SMS (`de5f0372`)
- Keep the announcement feed working and in order; store announcement times with their time zone (`7372afc8`)
- Expect the announcement feed and download to need only a sign-in (`13c72e23`)
- feat(announcements): integrate v0.6.0 (`bc117af2`)
- Merge pull request #736 from jabahum/fix/announcement-publish-guard (`157fc97d`)
- Merge pull request #738 from jabahum/feat/phone-verification (`5677ed01`)
- Make requiring verified phones a setting (`fcb657cc`)
- Require publish permission to change what people receive; let users read their feed (`be90236a`)
- Let people verify their phone number by SMS code (`cdf9ebca`)
- Withdraw a deleted announcement's unsent email and SMS (`cfcea8a7`)
- feat(announcements): integrate v0.5.0 (`88ca1474`)
- Merge pull request #732 from jabahum/fix/announcement-audience (`04f7db26`)
- Send SMS to the phone number without spaces, so duplicates collapse predictably (`4ddbd7b5`)
- Find role audiences as tokens carry them and recall unsent announcement sends (`9886f4d2`)
- Reach announcement audiences as people and recall queued sends on delete (`91364551`)
- feat(announcements): integrate v0.4.0 (`304c324d`)
- Merge pull request #730 from jabahum/fix/announcement-sender (`0e004143`)
- Send announcement notifications once, from the background sender (`eceb292b`)
- Track announcement notifications as a due time set by publishing (`28b73e62`)
- Queue a notification's deliveries together and store attachments once (`e53332a2`)
- Merge pull request #728 from jabahum/refactor/one-systems-editor (`8370c3a7`)
- Edit applications in one place and share one sync path (`49d3e740`)
- Merge pull request #727 from jabahum/chore/systems-lean (`83235a1a`)
- Remove unused RBAC queries and the hand-kept copy of the seed (`b33ca6af`)
- Cache resolved access, lock the startup sync, and batch application queries (`05a6d0d5`)
- Fix live-application saves, bulk enable, permission saves and smaller systems bugs (`74fc93df`)
- Make access roles follow their system roles (`1e6e046d`)
- Merge pull request #722 from jabahum/fix/sync-apply-keeps-members (`490382bc`)
- Merge pull request #721 from jabahum/fix/startup-keeps-admin-edits (`7b88e76b`)
- Keep group members and owned applications when applying a sync (`3e4476ba`)
- Keep administrators' RBAC changes across restarts (`677d280a`)
- Keep the portal's own applications in the registry, and tighten registry permissions (`24d020dc`)
- Merge pull request #719 from jabahum/feat/account-request-email-confirm (`db5ef9bb`)
- Turn account request email confirmation on or off with ACCOUNT\_REQUEST\_EMAIL\_CONFIRMATION (`d59cac28`)
- Confirm the email address on an account request before review (`5f9b355f`)
- Merge pull request #718 from jabahum/feat/users-server-paging (`ea416d2b`)
- Page, search and filter the Users table on the server (`564d2aac`)
- Merge pull request #717 from jabahum/fix/account-request-notices (`4e16850f`)
- Merge pull request #716 from jabahum/chore/users-duplicate-routes (`14d6ab21`)
- Announce account requests once an hour and let reviewers reject without emailing (`ea353800`)
- Merge pull request #715 from jabahum/chore/users-dead-code (`9bedd7cb`)
- Remove the old synchronous import and the duplicate user routes (`39264a9d`)
- Remove unused users code and keep one copy of shared rules (`5070d571`)
- Read a user's client roles in two Keycloak requests, not one per client (`cca1d23a`)
- Merge pull request #711 from jabahum/fix/users-error-codes (`174274d8`)
- Answer user requests with the status that says what went wrong (`db2a4755`)
- Finish an import row a restart interrupted, with its email (`c8e8a770`)
- Merge pull request #708 from jabahum/fix/users-bulk-rate-limit (`b030dc6c`)
- Let bulk grants and invites finish past the per-minute limit (`2ecfe655`)
- Don't email accounts an import creates disabled (`5a7fcc23`)
- Merge pull request #703 from jabahum/fix/user-create-cleanup (`7bac9da7`)
- Merge pull request #702 from jabahum/fix/account-request-approval (`2c38156b`)
- Remove a new account when its standard role cannot be given (`f2a52e03`)
- Hold an account request while it is decided; give approval's roles through the service (`776c9453`)
- Require a full subscriber number when the country code is left out (`4158c496`)
- Check account requests with the rules approval applies (`02f6f82a`)
- Merge pull request #699 from jabahum/fix/announcement-realm-roles (`4eb62b12`)
- Merge pull request #698 from jabahum/fix/user-edit-enabled (`59f93bfa`)
- Find realm-role announcement audiences through Keycloak's role membership (`7c2d76dc`)
- Edit form sends account flags only when changed; enabling or disabling there is announced like the toggle (`fe6e6761`)
- Bound public account requests: daily limit, one admin email an hour, oldest waiting first, 180-day retention (`cc449528`)
- Leave administrator accounts and portal client roles to full administrators (`28b49137`)
- Drop unused client queries and repository code; one role-holder walk (`3f84463e`)
- Merge pull request #693 from jabahum/remove/legacy-client-create (`5c462468`)
- Merge pull request #692 from jabahum/fix/technical-clients-exact (`71337b08`)
- Remove the old POST /clients endpoint; clients are created through onboarding (`883fdb1c`)
- Hide only Keycloak's built-in clients and the portal's admin client by exact name (`8cb1145e`)
- Answer 409 when a client role already exists (`6a9d7aaa`)
- Merge pull request #689 from jabahum/fix/client-delete-and-role-ids (`a57cef20`)
- Merge pull request #688 from jabahum/fix/onboarded-client-plain-edit (`21c7ba40`)
- Send client role calls to the client's internal UUID directly (`6eec726b`)
- Treat a client delete as done once Keycloak has deleted it (`f1543621`)
- Refuse plain edits of onboarded clients before writing to Keycloak (`d16edf64`)
- List every client for callers with clients:read (`072a7245`)
- Merge pull request #682 from jabahum/fix/end-all-client-sessions (`f11f77b0`)
- Update clients only by their internal UUID (`f427b1d8`)
- Sign everyone out of a client past the first 1000 sessions (`82621b47`)
- Merge pull request #680 from jabahum/fix/client-edit-adminurl (`ebb35339`)
- Merge pull request #679 from jabahum/fix/client-edit-enabled (`8f6796e2`)
- Keep a client's admin URL when an edit leaves it out, and show its icon (`ccbedade`)
- Switch a client on or off only through enable/disable, never through edit (`0a92e61e`)
- Check redirect URIs when a client is edited, as on create (`9ea309bb`)
- Change a person's client roles only on the client named by clientId (`17ec44a0`)
- Fail document imports a restart cut off, so they can be reprocessed (`ec3df7ac`)
- Index the audit log and delete rows past AUDIT\_LOG\_RETENTION\_DAYS (`29c45006`)

## 1.37.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.36.0`.

- Merge pull request #667 from jabahum/fix/token-audience (`f7815dbe`)
- Merge pull request #665 from jabahum/fix/identity-sync-credentials (`48f8d69e`)
- Accept only the portal web client's tokens on the portal API (`9829e141`)
- Test that cookie writes from other origins never reach a handler (`aad565d0`)
- Keep the portal's own clients and backend secrets out of identity sync (`d98c02a1`)
- Refuse client API writes to the portal's own Keycloak clients (`1d8be2ef`)
- Use one Compose file for production, replace MailHog with Mailpit (`bba9fd08`)
- Set back-channel logout URLs on connected app clients (`b30d3aa2`)

## 1.36.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.35.0`.

- Let connected systems notify audiences, look up their users, report status and receive portal events (`12deef30`)
- Give connected applications people's work areas with each access decision (`2f3a3b5d`)
- Merge remote-tracking branch 'upstream/main' into feat/platform-access-requests (`69ddd13e`)
- Count the audit module's new systems route in the module schema test (`b06281f2`)
- Merge remote-tracking branch 'upstream/main' into pin-audit-fix (`2df6787c`)
- Let connected applications ask for a role for a person (`802435d8`)
- feat(audit): integrate v0.3.0 (`0d55f407`)
- Merge pull request #649 from jabahum/feat/platform-tasks (`59113c39`)
- Merge remote-tracking branch 'upstream/main' into feat/audit-system-filter (`1d941593`)
- Let connected applications give people tasks on their portal Home (`b8b9740e`)
- Filter the audit log by system and by source (`ab3dbcb3`)
- Let connected applications record audit events in the portal's audit log (`33f5bd81`)

## 1.35.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.34.0`.

- Refuse published credentials in production and drop committed test keys (`37fa6421`)
- Remove the Twilio SMS option (`f29e2853`)
- Keep only settings the portal uses, each with its purpose (`9c028ee7`)

## 1.34.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.33.0`.

- Name the token's client on auth.get\_me events (`3a9ac087`)
- Record the calling client on audit events (`3d7abc9e`)

## 1.33.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.32.0`.

- Make Notification deliveries the one log for every channel (`c9030e97`)
- Record whether an API call succeeded in its audit event (`60700b75`)

## 1.32.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.31.1`.

- Align the platform groups with one definition per access tier (`63a5b143`)
- Remove the test accounts from the seed and realm exports (`c70ac9cf`)
- Seed only the three platform groups (`a336d05a`)
- Remove the leftover routes and traces of the removed systems (`b7c71c6f`)
- Remove Case Registers and Utilities (`dc2af724`)
- Delete the placeholder systems' roles and remaining seed data (`fafbc738`)
- Remove the placeholder systems and the eServices app (`9e7afd27`)

## 1.31.1

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.31.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.31.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.30.0`.

- Remove the Dashboards page from stored navigation (`b8c25250`)
- Set sideNavigation explicitly in the application manifests (`9031b03c`)
- Let a hosted module keep its own navigation (`bc8409ee`)
- Remove the Report Browser module; Health BI is a hosted module (`ce9da397`)

## 1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.29.1`.

- Keep listing applications when a system is missing from Keycloak (`7eb3e961`)
- Work out announcement audiences with a few Keycloak calls (`c87cef46`)
- End a client's sessions several at a time and answer in time (`804624ec`)
- Save only the systems whose access changed (`1df7bfbc`)
- Merge pull request #598 from jabahum/fix/security-findings (`785c4dbd`)
- Keep rate limits in force while Redis is down (`8a6fdcc9`)
- Verify access token signatures against the realm's keys (`34f1e786`)
- Keep document exports in the caller's area and serve uploads so they cannot run scripts (`f7f86c72`)
- Email people when their account request is rejected (`0ab5bcbd`)

## 1.29.1

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.29.0`.

- Add 1.29.0 upgrade notes (`5dc93f9a`)

## 1.29.0

### Upgrade notes

- **Old notifications are deleted on the first start.** The new `notification-retention` worker runs at start and then every 6 hours. It deletes notifications older than `NOTIFICATION_RETENTION_DAYS` (default 90), with their deliveries and read state. Set it before upgrading to keep more; `0` keeps them forever. See [notifications](../docs/notifications.md#retention).
- **Migrations 000071–000073** run on start; nothing to do by hand:
  - 000071 saves each person's email with their notification preferences, so emails to someone who switched email off are skipped;
  - 000072 adds `notification_rules`, the email rules admins set in **Admin → Notifications**;
  - 000073 adds the notification `audience` and per-person read state (`notification_user_states`). Existing notifications keep going to their role.
- **Everyone has their own notifications and read state.** A notification goes to one person (`user:<id>`), a realm role or a permission. Feature notifications go to the people holding the permission that acts on them (for example `documents:process`). Access request decisions go to the requester, in the app and by email.
- **Quiet hours hold emails** until the person's quiet hours end, read in `NOTIFICATION_TIMEZONE` (default `Africa/Kampala`). Critical alerts are not held.
- **Admins are emailed only about notifications that need action**, and when someone requests an account. Admins can change the rule for each notification type in **Admin → Notifications → Rules**.
- **New admin routes** under `/api/v1/admin/notifications`: `activity`, `channels` and `rules`. The delivery list now shows how many people read an in-app notification and when it was first read. See the [API reference](../docs/api-reference.md).

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.28.0`.

- Merge pull request #588 from jabahum/feat/notification-delivery (`05295133`)
- Merge pull request #587 from jabahum/feat/notification-routing (`b2851219`)
- Hold emails in quiet hours, delete old notifications, show who read them (`416254ef`)
- Send each notification to the people it concerns (`307504bb`)
- Only an explicit audience addresses one person (`945bc697`)
- Merge pull request #586 from jabahum/feat/personal-notifications (`efc433ee`)
- Give everyone their own notifications with their own read state (`de87ad38`)
- Merge pull request #585 from jabahum/feat/notifications-console (`f47b818b`)
- Add the Admin → Notifications console: activity, email rules and channels (`85f52c4c`)
- Merge pull request #583 from jabahum/docs/release-1.28.0 (`71999624`)
- Email admins when someone requests an account (`6736a0c7`)
- Email admins only about notifications that need action (`7418735e`)
- Update docs for the 1.28.0 release (`59168055`)

## 1.28.0

### Upgrade notes

- **Migrations 000069 and 000070** add the background user import queue and the `ihp_account_requests` table. They run on start; nothing to do by hand.
- **Invite links now last 72 hours**, up from 12. Set `KEYCLOAK_INVITE_LINK_HOURS` (1–720) to change it. Password reset links stay at 12 hours. See [configuration](../docs/configuration.md).
- **New public routes, no sign-in:** `GET /api/v1/account-requests/form` and `POST /api/v1/account-requests`, the portal's account request form. Their per-IP limits (60 and 5 a minute) are enforced only when Redis is configured; without Redis they are not rate limited. Nothing is created until someone with `users:write` and `users:roles:write` approves a request in **Admin → Users → Account requests**. See [user onboarding](../docs/user-onboarding.md#0-account-requests).
- **Bulk user imports run in a background worker** in the backend process, in batches, so long imports no longer hit the 15-second write timeout.

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.27.7`.

- List the remaining implementing partners on the account request form (`b74f373d`)
- Take account requests from a public form and create the account on approval (`5bb8528f`)
- Approving an access request gives the role, and people can ask from Settings (`f3d03fe8`)
- Show who has not finished signing up, and invite disabled accounts when enabled (`8ac00c66`)
- Make invite links last 3 days by default, and configurable (`d20fedf0`)
- Merge pull request #576 from jabahum/fix/create-user-single-invite (`60177699`)
- Send one onboarding email when creating a user, and honour the form's choice (`40ebad49`)
- Turn the Users table into a directory with bulk access changes (`60427804`)
- Merge pull request #574 from jabahum/feat/users-create-form (`8f0ace3c`)
- Filter users by organisation and work area (`294f806b`)
- Copy a user's phone number into their SMS settings (`c0317d23`)
- Add contact, work area and application fields to the user form (`21a69d51`)
- Report accounts Keycloak already has as existing, not failed (`e83a3b49`)
- Process bulk user imports with a durable background worker (`b3636d72`)
- Add reviewed CSV bulk import for standard user accounts (`a3f49f2c`)

## 1.27.7

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.27.6`.

- Release backend/core v0.2.0 (`c362ee0b`)
- Docs: every flow core implements for connected applications (`f575d20c`)
- Docs: one start-here guide for building a connected application (`bec89dd3`)
- Core: sign-in gate and back-channel logout for connected applications (`4e3b3c5c`)
- Create missing Keycloak access roles on manifest import (`e1a6cd37`)
- Check access roles in Keycloak before validating an application (`c8a4ac66`)
- Log why client onboarding failed (`5ff6389a`)
- Verify onboarded clients' redirect URIs regardless of order (`b147ee51`)
- Give the development bypass user a UUID id (`38179463`)
- Serve document templates by id (`236054db`)
- Upload to plain-HTTP S3 endpoints with non-seekable bodies (`690eae67`)
- Read imported documents from their own storage location (`d6c2996b`)

## 1.27.6

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.27.5`.

- Merge pull request #559 from jabahum/chore/remove-timesheets-seed (`2f001b17`)
- Create Digital Timesheets from onboarding drafts and a manifest (`a3e7fa8c`)
- Register CLIMS only as a hosted module (`6e1804db`)

## 1.27.5

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.27.4`.

- Add CLIMS and POES manifests and onboarding drafts (`ba3988c9`)
- Register POES only from its application manifest (`4754c74a`)
- Remove CLIMS from the Keycloak realm exports (`f55666a2`)
- Register CLIMS only from its application manifest (`26532fc6`)

## 1.27.4

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.27.3`.

- Preserve unmanaged roles when saving user access (`3d53b8c8`)

## 1.27.3

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.27.2`.

- Toggle Keycloak clients without requiring a local database row (`693bf873`)

## 1.27.2

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.27.1`.

- Show application clients without portal metadata to administrators (`6d07860a`)

## 1.27.1

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.27.0`.

- Merge upstream main and retain both auth tracking features (`311ea2c2`)
- Fix the dashboard failed sign-ins count and show recent attempts (`34821fe8`)
- Record successful portal sign-ins and show the last login (`a193a9d0`)
- Clients: allow onboarding against a local Keycloak in development (`e7f4aa96`)

## 1.27.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.26.1`.

- RBAC: duplicate a group (`52326f72`)
- RBAC: export an application as a manifest (`3ee25476`)
- RBAC: duplicate an application (`b64b3741`)
- RBAC: remove a machine client from an application (`6ff57d26`)
- Clients: see who is signed in through a client and sign them out (`3cd7cf09`)
- Clients: rotate a confidential client's secret (`2947a6bc`)
- Sessions: let administrators see and end a user's sessions (`56a48d7b`)
- Users: delete a user from the row menu (`d6ed669f`)
- Delete retired applications and Keycloak clients from the admin console (`512912ba`)

## 1.26.1

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.26.0`.

- Read RBAC audit details and change request payloads as JSON (`29acbd5e`)
- Make the RBAC audit trail usable and its failures traceable (`48f32e8a`)
- Let Effective access find users by username or email (`edcef4a0`)

## 1.26.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.25.0`.

- Regenerate the OpenAPI contract for manifest navigation folders (`c4a303fa`)
- Let manifests declare side panel folders, and document where applications appear (`3b259d93`)
- Accept a hosted module's declared browser client in the platform access check (`0cfc236c`)
- Let each system choose where the application rail shows it (`a6e0425e`)

## 1.25.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.24.0`.

- Add the application rail and application panel to the signed-in shell (`b5cdf22e`)

## 1.24.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.23.0`.

- Leave clients of manifest-imported systems to onboarding (`1c075966`)

## 1.23.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.22.0`.

- Merge pull request #512 from jabahum/feat/partners-new-id (`5395536c`)
- Partners Portal: expect the 'partners' client id in the onboarding draft test (`47078d0d`)
- Record in-app notification deliveries as sent (`2a36f0b6`)
- Partners Portal: onboard again as 'partners' (`51b4c44f`)
- Require the partners API URL only in the development manifest (`20bbd86b`)

## 1.22.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.21.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.21.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.20.0`.

- Stop seeding the demo systems into every deployment (`ff6ae2e9`)
- Partners Portal: create its client with portal onboarding drafts (`fb9bcd95`)
- Onboard the Partners Portal as a hosted module (`ddcf7c2b`)

## 1.20.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.19.0`.

- Fix the cross-tab health context loop, OIDC return-to hashes and loopback redirect ports (`7afc23d4`)
- Add a hosted microfrontend starter and make module-check (`b83e69e8`)
- Let hosted microfrontend manifests carry public runtime settings (`f335d340`)

## 1.19.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.18.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.18.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.17.0`.

- Expect the priority diseases in the migration path check (`09834311`)
- Register and flag the remaining priority surveillance diseases (`5cf36f1c`)

## 1.17.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.16.0`.

- Open on reported weeks and show unlinked districts' own status (`ef665478`)

## 1.16.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.15.0`.

- Merge pull request #457 from jabahum/fix/observatory-migration-hardening (`75a9d7ef`)
- Explain stuck Observatory migrations and tolerate existing tables (`30916a8a`)
- Summarize a week's facility metrics in the backend for the dashboard (`3742b695`)
- Address the surveillance team's dashboard review (`35bc1162`)

## 1.15.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.14.0`.

- No direct source changes; this release updates version or dependency metadata.

## 1.14.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.13.0`.

- Fall back to Go when the weekly status SQL fails (`2024fdac`)
- Compute weekly disease status from facility facts (`18690d5e`)
- Regenerate sqlc models for the source-row ledger (`9a9d7928`)
- Import the data and eidsr tables automatically (`5939cdb2`)
- Pin the Observatory connection to the surveillance schema (`69c77af8`)

## 1.13.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.12.0`.

- Merge pull request #428 from jabahum/fix/keycloak-users-paging (`013b18cb`)
- List every Keycloak user, not just the first 100 (`f517752a`)
- Add email upgrade notes to the backend 1.12.0 changelog (`56bedfb7`)
- Publish the release changelogs in the documentation site (`c391994d`)

## 1.12.0

### Upgrade notes

- **Platform email moves to Gmail when `SMTP_HOST_GM` is set** (#420). The
  email outbox, notifications and the admin send endpoint now use the
  `SMTP_*_GM` account, as issue-tracker mail already did. Mail is sent from
  `SMTP_FROM_EMAIL_GM` (or `SMTP_USERNAME_GM`) with `SMTP_FROM_NAME` as the
  display name. Before deploying, check that daily email volume fits Gmail's
  sending limit (about 500 messages a day for a personal account, 2,000 for
  Google Workspace); leave `SMTP_HOST_GM` empty to keep using `SMTP_*`.
  `go run ./cmd/cli doctor` and the startup log name the account in use.
- **Admin email retry returns 409 for emails that have not failed** (#420),
  and requeues the failed email itself instead of creating a copy.
- **New optional setting `EMAIL_OUTBOX_SENT_RETENTION_DAYS`** (#420) deletes
  sent outbox emails that many days after sending. The default `0` keeps them.

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.11.0`.

- fix(platform): verify and harden external application email (`16be13f5`)
- Test the email outbox queries against PostgreSQL (`cad1b03e`)
- Send platform email through the Gmail SMTP account when it is configured (`89b85566`)
- Optionally delete sent outbox emails after a retention period (`41d71aba`)
- Retry only failed outbox emails, in place (`a7bce7ec`)
- Apply SMTP timeouts so a silent server cannot stall email sending (`741ca35e`)
- Release email outbox rows left PROCESSING by a stopped worker (`32ec598b`)
- Back off between email outbox retries and allow each email's max\_attempts (`48d36118`)
- Merge branch 'main' of https://github.com/akileng56/moh-sso-dashboard into fix/biostat-listing (`b64f4da8`)
- Fix group member lists returned (`0ee2fa46`)
- Add status, assignment filters & action unassigned issues (`ed622c0a`)

## 1.11.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.10.0`.

- Document the platform API conformance suite (`9ac8a351`)
- Run the platform API conformance suite against a real stack (`92be3910`)
- Add moh-sso platform conformance (`7d9c5d70`)
- Add a conformance suite for the platform API (`af5394f1`)
- Merge main into feat/platform-scope-catalogue (`94a5ee28`)
- Merge pull request #403 from jabahum/feat/platform-go-client (`96d207c7`)
- Add the platform scope catalogue (`c03c2f3f`)
- Add a Go client for the platform API (`46987f55`)
- Publish the platform API contract with a breaking-change check (`22c58102`)
- Add an admin network-check endpoint for identity sync (`b1a05691`)
- Add a network check for identity-sync applications (`6efaae75`)
- Explain network failures when saving identity sync (`a10967bd`)
- Merge remote-tracking branch 'upstream/main' into feat/module-migration-streams (`8833a588`)
- Format the module migrator integration test (`1bbd6e33`)
- Let compiled modules own their schema through migration streams (`e7692b40`)
- Add a standard platform capability set for compiled modules (`88ad430d`)
- feat(announcements): integrate v0.3.0 and run the scheduled publisher (`b75850b3`)
- Ship the project license inside the announcements module (`fd1f2487`)
- release(announcements): prepare v0.3.0 (`dc81063c`)
- Merge branch 'fix/announcement-remaining' into release/announcements-v0.3.0 (`73d4d52a`)
- Merge branch 'fix/announcement-create-status' into release/announcements-v0.3.0 (`c4511ff0`)
- Merge branch 'fix/announcement-scheduling' into release/announcements-v0.3.0 (`dd53af40`)
- Remove Service.ListMyAnnouncements, which ignored audience targeting (`d83f07c5`)
- Stop attaching the same file twice to announcement emails (`2425b0f8`)
- Hide only the affected announcement when its audience check fails (`b3c97c33`)
- Mark announcement email/SMS as sent only after they are handed off (`4616b602`)
- Apply the status sent with an announcement update (`dff9c962`)
- Stop announcement updates from silently widening the audience (`3fd81371`)
- Require the publish permission to create published or scheduled announcements (`a89bd4e0`)
- Publish scheduled announcements when due and stop pre-queuing their notifications (`ed3a1f48`)
- Stop email attachments from reading arbitrary server files (`ddc79c55`)
- Let a deployment declare its realm for client onboarding (`8f7164d9`)
- Serve the backend at /api instead of /ssobackend (`236e8a3f`)

## 1.10.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.9.0`.

- Serve the portal from portals.health.go.ug (`ba02bee7`)
- Serve the portal at the site root instead of /portal/ (`0dde9e56`)

## 1.9.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.8.0`.

- Add opt-in identity-sync auto-link at backend startup (`6e63753d`)

## 1.8.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.7.0`.

- Allow keycloak: credential references in the integrations table (`d745bb3c`)
- Merge pull request #364 from jabahum/fix/service-client-roles-for-manifest-apps (`3a59fbd4`)
- Create service-client roles for manifest-imported systems and push every service client (`ce3730ff`)
- Merge pull request #363 from jabahum/fix/identity-sync-null-integration (`9ea08e6b`)
- Answer an unregistered identity-sync integration with 200 and data: null (`54e650f0`)
- Read identity-sync client secrets from Keycloak with a keycloak: credential reference (`234b07d2`)

## 1.7.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.6.0`.

- Create the identity-sync service clients in Keycloak from the system RBAC seed (`9816975e`)

## 1.6.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.5.1`.

- Format Go files introduced since 1.5.1 with gofmt (`b8cd6daf`)
- License the project under MIT (`10848d29`)
- Merge docs/content-structure (with upstream/main) into docs/accuracy (`50b0444f`)
- Apply migrations 38 and 61 in the application manifest PostgreSQL tests (`4f0fb963`)
- Correct module and platform docs to match the code (`088b1440`)
- Prepare the backend/core module release with pre- and post-tag checks (`894b57e6`)
- Register an application's service identity from the Identity sync page (`963f8621`)
- Make the identity-sync local-command test independent of map order (`dda23113`)
- Check retry safety in the identity-sync conformance suite (`cd263903`)
- Add the identity-sync run and revocation admin API for the portal (`55929e8a`)
- Read user role mappings explicitly when loading a user profile (`3605a66c`)
- Harden identity-sync connectors against proxies and silent contract downgrades (`cd94e57b`)
- Let identity-sync rows for permanently missing accounts become final (`9598f4c6`)
- Let database-only identity-sync commands run without Keycloak admin flags (`8f11f82c`)
- Fail closed in deprecated identity-sync aliases when the registry is unusable (`c3da64fe`)
- Regenerate OpenAPI for identity-sync access-change warnings (`9cfaa334`)
- Surface incomplete portal revocations and restore revocations on re-grant (`cbbb7790`)
- Refuse identity-sync origins that resolve to non-public addresses (`f78861d7`)
- Keep identity-sync rows retryable when the account walk skipped them (`28245794`)
- Allow disabling an identity-sync integration after its binding broke (`abde5466`)
- Refuse linked accounts in single apply and show revoked identities in preview (`56a769da`)
- Keep a registered 1.1 identity-sync application at 1.1 when GET / returns 404 (`d5923735`)
- Serialise identity-sync grants with revocations per application and subject (`0c4a528c`)
- Let identity-sync conformance run without Keycloak admin credentials (`daa38372`)
- Regenerate sqlc models for identity-sync migrations 62-64 (`94b98af6`)
- Refuse revoked identities in single-account identity-sync apply (`f26e0a3e`)
- Wire the identity-sync tracks together in the CLI (`5a8714da`)
- Merge idsync/track-d: core adapter, conformance suite and CLI (`42681401`)
- Fix duplicate identifiers after merging Tracks B and C (`a8d16bfc`)
- Merge idsync/track-c: immediate revocation and portal hooks (`35f0b870`)
- Add identity-sync revoke, restore and revocations CLI commands (`b7983047`)
- Revoke identity-sync access when the access role is removed in the portal (`a4f1f24c`)
- Add the Keycloak access directory and portal revocation hook (`5f29d0fd`)
- Add identity-sync revocations (migration 64) and the revoke service (`07624400`)
- Add Keycloak helpers to remove one client role and revoke one client's consents (`c72dec3f`)
- Add the identity-sync run CLI (start, show, approve, reject, apply, resume) (`20c107c5`)
- Add reviewed batch identity sync and Keycloak invitations (`7d6df27c`)
- Add the registry-based identity-sync CLI (`75a3f48f`)
- Add the identity-sync registry admin API (`c2ac1fc9`)
- Document the identity-sync adapter, conformance suite and core release (`3978f580`)
- Document the test-only identity-sync session probe (`11bfffc6`)
- Add identity-sync conformance CLI command (not yet registered) (`dd44ff00`)
- Add the identity-sync app registry (migration 62) and registry service (`91688a97`)
- Upgrade the identity-sync connector to contract 1.1 with 1.0 fallback (`73d4f899`)
- Add identity-sync conformance runner to core (`053141bb`)
- Add identity-sync contract 1.1 adapter and in-memory store to core (`1306e4d6`)
- Define identity-sync contract v1.1 and the shared integration design (`7eb450e4`)
- Test service-only role migration and triggers on PostgreSQL (`a6283731`)
- Prevent service-account roles from being granted to people (`5ce06be3`)
- Use the public Keycloak issuer for CLIMS/POES identity links (`8e3714cb`)
- Add identity-sync service clients and client-credentials tokens for CLIMS/POES reconcile (`82de7d5d`)
- Feat/platform identity sync (#339) (`95a3edd7`)
- Feature Unresolved Aging Issues (#338) (`97d5fe98`)

## 1.5.1

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.5.0`.

- Feat/external system rbac seed (#334) (`c59af98`)
- Consume Report Scheduler as a self-contained backend module (#331) (`e25d69a`)
- Expose local delivery worker polling status (#330) (`9006dfe`)
- Standardize request metadata and module HTTP errors (#328) (`87920fc`)
- Give Report Scheduler a module-owned HTTP contract (#326) (`d9bb6f8`)
- Centralize application transition validation policy in core (`a92cd98`)
- Reuse core permission decisions in host middleware (`c897b60`)
- Move shared background worker shutdown to core (`82efcd1`)
- Share an audit event contract across module adapters (`a57b0c2`)
- Define core request access for standalone modules (`7126ba2`)
- Move report scheduler HTTP API into standalone module (#324) (`1fd8214`)

## 1.5.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.4.0`.

- feat(announcements): integrate self-contained v0.2.0 (`8526d84`)
- release(announcements): prepare self-contained v0.2.0 (`e79ca82`)
- feat(announcements): own HTTP routes and provider composition (`fcdf300`)
- feat(announcements): own standalone PostgreSQL persistence (`cc46893`)
- feat(audit): integrate published v0.2.0 and retain core recorder (`47f76ad`)
- chore(audit): prepare self-contained v0.2.0 release (`fe1e6f6`)
- feat(audit): build self-contained HTTP and read-query package (`fc7df55`)
- feat(metrics): integrate published v0.2.0 and remove host implementation (`bc6463c`)
- chore(metrics): prepare self-contained v0.2.0 release (`ce93be8`)
- feat(metrics): build self-contained HTTP and PostgreSQL package (`c011831`)
- feat(admin-units): integrate published self-contained v0.2.0 (`138e217`)
- chore(admin-units): prepare self-contained v0.2.0 release (`ddbc5a3`)
- feat(admin-units): build self-contained HTTP and warehouse package (`d6e5433`)
- refactor(geojson): pin v0.2.0 and remove host adapter and assets (`269bf38`)
- feat(geojson): finalize v0.2.0 self-contained API contract (`2c78cc7`)
- feat(geojson): add self-contained HTTP module and embedded maps (`4d828b7`)
- refactor(modules): separate published host adapters from features (`4ad8569`)
- feat(core): add core-only startup and conditional provider wiring (`4d2ef90`)
- refactor(core): add governance and contextual policy contracts (`2f9a341`)
- refactor(core): add identity session and authorization contracts (`8419fb5`)
- refactor(core): establish portable runtime and platform boundaries (`c5bac09`)
- feat(admin-units): pin v0.1.0 and replace host core with adapters (`e57a503`)
- feat(admin-units): build and verify standalone Go package (`d299ea7`)
- feat(admin-units): register module and verify route disablement (`95d062b`)
- refactor(admin-units): isolate portable core and visibility ports (`2af6e60`)
- feat(announcements): pin v0.1.0 and replace host core with adapters (`09d0a5a`)
- feat(announcements): build and verify standalone Go package (`e384437`)
- feat(announcements): register module and enforce route disablement (`9df7f32`)
- refactor(announcements): isolate portable persistence and delivery models (`1a7a9df`)
- refactor(announcements): isolate audience storage and delivery ports (`72aeffa`)
- feat(geojson): integrate published v0.1.0 through host adapters (`64af27a`)
- release(geojson): prepare standalone v0.1.0 (`f6d681c`)
- feat(geojson): prepare verified standalone package (`547f3f5`)
- refactor(geojson): extract portable layer resolution and read errors (`ac77fc3`)
- refactor(geojson): isolate asset reader and host file adapter (`15c74dc`)
- feat(audit): integrate published v0.1.0 through host adapters (`477680d`)
- release(audit): prepare standalone v0.1.0 (`bd1bc5d`)
- feat(audit): prepare verified standalone read package (`646d147`)
- refactor(audit): separate portable cached reads and export formatting (`f15f9a5`)
- refactor(audit): isolate read repository and cache contracts (`b51766c`)
- feat(report-scheduler): integrate published v0.1.0 through host adapters (`05d0c58`)
- release(report-scheduler): prepare standalone v0.1.0 (`7589a53`)
- feat(report-scheduler): prepare verified standalone Go package (`1d38828`)
- feat(report-scheduler): own routes and worker through module lifecycle (`e1995ff`)
- refactor(report-scheduler): isolate dependency ports for extraction (`46835e2`)

## 1.4.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.3.1`.

- Feat/modular distribution phase 6 (#305) (`a1984449`)
- Feat/modular distribution (#302) (`290a0bce`)
- feat: own shared geography in primary and replicate it to Observatory (#297) (`9bb0936e`)

## 1.3.1

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.3.0`.

- fix: recover Observatory connectivity without blocking portal startup (`7bfb7d93`)

## 1.3.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.2.3`.

- fix: keep existing clients active outside new-client onboarding (#293) (`6f214b25`)
- fix: provide National health context to every user by default (#292) (`39eb762f`)
- Feat/observatory reference geography (#290) (`599b8655`)
- feat: add health-context access control and administration (#289) (`0a35faab`)
- feat(identity): add guided client onboarding and isolated environments (#287) (`0f1cf71b`)
- Isolate surveillance database and import the root CSV datasets (#279) (`e0c7a922`)
- Automatically update generated OpenAPI contracts on pull requests (#278) (`34e056ce`)

## 1.2.3

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.2.2`.

- Align standard human-user role defaults and Keycloak provisioning (#275) (`39eab1b9`)

## 1.2.2

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.2.1`.

- No direct source changes; this release updates version or dependency metadata.

## 1.2.1

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.2.0`.

- Fix Issue Summary (#270) (`44dc912c`)

## 1.2.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.1.0`.

- Platform/phase 1 application registry (#252) (`3dcac948`)
- Allow explicit private HTTP deployments (#257) (`d6fea6c7`)

## 1.1.1

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.1.0`.

- Allow explicit private HTTP deployments (#257) (`d6fea6c7`)

## 1.1.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v0.0.1`.

- fix(ci): refresh data quality OpenAPI contract (`515dbe7f`)
- Merge remote-tracking branch 'upstream/main' into improve-nginx-config (`70ffe3c3`)
- Feature Issue Summary Charts (#253) (`83df0c04`)
- add scheduler  env generation (`64801d72`)
- add more tests (`ee60e24d`)
- move all deploy files and scripts to infro folder (`c4dd12b6`)
- move all deploy files and scripts to infro folder (`14cc00f8`)
- add align stacks (`751bffe7`)
- align compose files and separate prod from dev (`a55fe11e`)
- Feat/report scheduler v1 (#239) (`340ceb3b`)
- Add swagger documentation to backend endpoints (#250) (`99fd059b`)
- Unpush commits (#247) (`362f5f97`)
- Logout on 401 (#245) (`73081201`)
- chore : fix frontend modules and packages  versioning gaps (#246) (`b334746d`)
- Fixing Issue Tracker issues (#244) (`ce47fa20`)
- Apply the run scope to raw\_sql rules and drop the date picker from the modal (#242) (`5925284a`)
- Add Issue Summary Table to Issue Tracking Dropdown (#243) (`889be7f0`)
- Merge branch 'mohuganda:main' into main (`bf4ea743`)
- Save a table's column configuration instead of rejecting the request (`98e38b05`)
- Add disaggregation by facility (#240) (`e157a564`)
- Add the DQA changes to existing files that the previous commit omitted (`2a8c90c9`)
- feat(data\_quality): implement run scope management and scheduling for data quality scans (`f7ab5228`)
- Optmize data querying (`b8e5f19c`)
- Store DQA results in the dqa schema and promote flag filter dimensions (`f5c8a2c7`)
- Remove legacy Validation Rules feature (DQA engine = Data Validation) (`3c1c199e`)
- refactor(ApplicationTile): streamline onLaunch handling in handleLaunch function (`7ad55d1e`)
- feat(dqa): implement DQA engine components and API integration (`dcc74c9c`)
- Changes on transactions history & links on emails (#232) (`259f68d3`)
- Feature assigning an issue to a user (#231) (`d69cecf1`)
- Fix Region Filter on Issue Tracker (#230) (`b4bd1a28`)
- make backend auto reload on code change (#223) (`d035aaaa`)
- Fix series upload (#229) (`ad200e37`)
- Group issues returned by region and district (#227) (`d4912454`)
- Merge pull request #222 from jabahum/add-url-referer (`426d3825`)
- Refactored the file upload to work with the custom tables in the landing zone instead of the template tables  (#224) (`386d42a5`)
- make sure visualiser is shown on the app menu (`d5c50133`)
- add data visuliser to app menu (`db8311b6`)
- add authenticated launch url (`d1a1423f`)
- Merge pull request #221 from akileng56/feat/issue-summary (`c784b82a`)
- Add summaries of issues open & resolved per program (`6ee8a86c`)
- Merge pull request #219 from jabahum/add-modules-sidenav (`8065c56d`)
- Add Issue summary & all issues tabs (`8bed1ec7`)
- Add an endpoint to return a list of issues reported by program (`dd2d81f4`)
- Update Facility Details & Changes from data-values retrieval  (#220) (`4ca31292`)
- add modules to the app menu (`c85d0a8f`)

## 1.0.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v0.0.1`.

- add auto release of both frontend and backend for traceability (`634f0363`)
- update project and folder make files to provide release scripts (`d4a655ab`)
- chore : fix frontend modules and packages  versioning gaps (`936e7178`)
- Fixing Issue Tracker issues (#244) (`ce47fa20`)
- Apply the run scope to raw\_sql rules and drop the date picker from the modal (#242) (`5925284a`)
- Add Issue Summary Table to Issue Tracking Dropdown (#243) (`889be7f0`)
- Merge branch 'mohuganda:main' into main (`bf4ea743`)
- Save a table's column configuration instead of rejecting the request (`98e38b05`)
- Add disaggregation by facility (#240) (`e157a564`)
- Add the DQA changes to existing files that the previous commit omitted (`2a8c90c9`)
- feat(data\_quality): implement run scope management and scheduling for data quality scans (`f7ab5228`)
- Optmize data querying (`b8e5f19c`)
- Store DQA results in the dqa schema and promote flag filter dimensions (`f5c8a2c7`)
- Remove legacy Validation Rules feature (DQA engine = Data Validation) (`3c1c199e`)
- refactor(ApplicationTile): streamline onLaunch handling in handleLaunch function (`7ad55d1e`)
- feat(dqa): implement DQA engine components and API integration (`dcc74c9c`)
- Changes on transactions history & links on emails (#232) (`259f68d3`)
- Feature assigning an issue to a user (#231) (`d69cecf1`)
- Fix Region Filter on Issue Tracker (#230) (`b4bd1a28`)
- make backend auto reload on code change (#223) (`d035aaaa`)
- Fix series upload (#229) (`ad200e37`)
- Group issues returned by region and district (#227) (`d4912454`)
- Merge pull request #222 from jabahum/add-url-referer (`426d3825`)
- Refactored the file upload to work with the custom tables in the landing zone instead of the template tables  (#224) (`386d42a5`)
- make sure visualiser is shown on the app menu (`d5c50133`)
- add data visuliser to app menu (`db8311b6`)
- add authenticated launch url (`d1a1423f`)
- Merge pull request #221 from akileng56/feat/issue-summary (`c784b82a`)
- Add summaries of issues open & resolved per program (`6ee8a86c`)
- Merge pull request #219 from jabahum/add-modules-sidenav (`8065c56d`)
- Add Issue summary & all issues tabs (`8bed1ec7`)
- Add an endpoint to return a list of issues reported by program (`dd2d81f4`)
- Update Facility Details & Changes from data-values retrieval  (#220) (`4ca31292`)
- add modules to the app menu (`c85d0a8f`)

