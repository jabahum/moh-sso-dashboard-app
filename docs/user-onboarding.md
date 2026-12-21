# User onboarding

A person joins the portal in three steps. An administrator creates their account, the person sets their own password from one emailed link, and they ask for more roles from Settings. This page covers each step, what the Users list shows along the way, and what to do when a step fails. It is for portal administrators; health workers follow the User SOP.

| Step | Who | Where | Result |
| --- | --- | --- | --- |
| 1. Create the account | Administrator (`users:write`) | **Admin → Users → Create user**, or [Import users](user-bulk-import.md) | Keycloak account with the standard `user` role ([defaults](standard-user-defaults.md)) |
| 2. Set a password | The person | The emailed link | Account ready to sign in |
| 3. Ask for more access | The person (`portal:access`) | **Settings → Access requests** | A request waiting for review |
| 4. Decide | Administrator (`rbac:roles:write`) | **RBAC → Portal-wide → Governance → Access requests** | Role given in Keycloak |

## 1. Create the account

Fill in the user form and leave **Email them a link to set their password** ticked. The portal sends one Keycloak email that asks the person to verify their address and set a password. The administrator never sees or sends a password.

The link lasts `KEYCLOAK_INVITE_LINK_HOURS`, **72 hours** by default (allowed 1–720; see [configuration](configuration.md)). Password-reset links stay at 12 hours.

**Accounts created disabled.** Keycloak does not email a disabled user, so the invite is held back (`onboardingEmail: "deferred"`). It is sent when the account is enabled, whichever way that happens: the row switch, **Enable** on several selected users, or the edit form. The message after enabling names who was emailed and whose email failed.

If the email fails, the account is still created. Send it again with **Resend invite** from the user's actions, or select several users and use **Resend invite** on the bulk bar.

## 2. Follow sign-up in the Users list

Until the person sets a password, Keycloak keeps the `UPDATE_PASSWORD` required action on the account. The **Status** column shows it:

| Status | Meaning | What to do |
| --- | --- | --- |
| **Invite pending** | Enabled; the person has not set a password yet | Wait, or **Resend invite** if the link expired (after 72 hours) or the email was lost |
| **Invited when enabled** | Disabled and never signed in; the invite goes out on enable | Enable the account when the person should start |
| **Must set a new password** | Has signed in before, and must choose a new password at the next sign-in | Nothing; the sign-in page asks them |

Filter the list with **Status → Invite pending** to see everyone who has not finished signing up.

## 3. The person asks for access

Every new account starts with the standard baseline: the portal, reports, scheduler, issue tracker, documents and settings. For anything else, the person opens **Settings → Access requests**, picks an application and a role, and says why they need it (up to 500 characters).

- The request is always filed in the signed-in person's name.
- The list offers only roles the person does not hold, directly or through a group, and has not already asked for.
- Administrators with `rbac:roles:write` get an **Access requested** notification.
- The person follows the request on the same page (Waiting for review, Approved, Rejected with the reviewer's note, Withdrawn) and can withdraw it while it waits.
- They are not sent a message about the decision; notifications reach roles, not one person.

Systems or roles not offered there are still granted directly: **Admin → Users →** user **→ Roles and access → Application roles** ([application onboarding](onboarding-keycloak-and-portal.md)).

## 4. Decide the request

Open **RBAC → Portal-wide → Governance → Access requests**. Waiting requests come first, with who asked, the application and role, the date and the reason. Add an optional note for the requester, then:

- **Approve and give role** adds the role to the person's client roles in Keycloak first, and only then marks the request approved, recording you as reviewer. If Keycloak refuses, the request stays waiting and the panel shows the error; fix the cause and approve again.
- **Reject** records the decision and your note.

A request someone else already decided cannot be decided again (409 `ACCESS_REQUEST_DECIDED`). Decisions are audited.

The person sees the new application after their next sign-in, because roles travel in the sign-in token.

## When something fails

| Symptom | Cause | Fix |
| --- | --- | --- |
| The link says it expired | More than `KEYCLOAK_INVITE_LINK_HOURS` passed | **Resend invite** |
| The email never arrived | Spam folder, a wrong address, or the account is disabled | Check the address on the user, enable the account if it shows **Invited when enabled**, then **Resend invite** |
| Enabling says the email could not be sent | Realm SMTP failed | Check the realm's email settings, then **Resend invite** |
| Approving shows an error and the request stays waiting | Keycloak refused the role grant | Check the role still exists on the client and the admin service account can map it, then approve again |
| The person still cannot see the application after approval | Their sign-in started before the grant | They sign out and in again |
| The application opens but does not know the person | The connected app's own account is not linked | Run identity sync for that application ([connected applications](integrations/connected-applications.md)) |

API details: [users and access requests](api-reference.md#users), [RBAC governance](rbac-governance.md#approvals-and-requests).
