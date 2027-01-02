---
title: User SOP
description: Standard operating procedure for health workers and staff using the Integrated Health Portal.
---

# Integrated Health Portal — User SOP

## Purpose and scope

This SOP tells health workers and staff how to sign in to the Integrated Health Portal at [portals.health.go.ug](https://portals.health.go.ug), open the systems they work in, and get help when something fails. One Ministry of Health account opens every connected system, so you sign in once and do not keep separate passwords for each.

**Who it is for:** anyone with a portal account who is not an administrator: facility, district and national staff, data managers and programme officers. Administrators who create accounts and grant access follow the administrator runbooks, not this SOP.

**What it covers:** first sign-in, the home page, opening connected systems, getting access, everyday tasks, signing out, and troubleshooting. How the system is built is in the [architecture](./architecture.md).

| Document control | |
| --- | --- |
| Owner | [Portal service owner, to be named] |
| Applies to | Integrated Health Portal, production (release 1.39.0) |
| Review | Every 6 months, or after a release that changes sign-in, navigation or notifications |

## Before you start

You need three things: a Ministry of Health account, a current web browser (Chrome, Edge, Firefox or Safari), and access granted to each system you use. The portal itself works on a phone, but some connected systems are built for a computer screen.

| Term | Meaning |
| --- | --- |
| Portal | The Integrated Health Portal, the single front door at portals.health.go.ug |
| Account | Your Ministry of Health sign-in (username and password). The same account opens the portal and every connected system |
| Connected system | A system you reach through the portal, such as CLIMS, POES or Digital Timesheets |
| Access | Permission to open a particular system. An administrator grants it; until then the system does not appear for you |
| Health context | The facility, district or national level you are working for. It decides which records you see |
| Single sign-on | Signing in once at the portal so connected systems open without asking for your password again |

## Procedure 1: Get an account and sign in for the first time

Ask for an account on the portal's request form. Nothing is created until a portal administrator approves the request. Every new account starts with the standard set of access (the portal, reports, the issue tracker, documents and your settings); other systems are added on request.

1. Open [portals.health.go.ug](https://portals.health.go.ug) and select **Request an account**, next to Sign in. Fill in both pages: your name, work email, phone number, job title, district, organisation category, organisation, and the systems you need. Select **Send request**. Send it once: an email address can have only one request waiting.
2. Open the email the portal sends you and select **Confirm my request** within 24 hours. Your request goes to an administrator only after you confirm it. No email? Check your spam folder, or send the request again: only the newest link works.
3. Wait for an administrator to review your request. When they approve it, you get an email with a link to set your password. The link works for **3 days**. If your account was created switched off, the email arrives when an administrator switches it on.
4. Open the link and choose a new password. Use one you do not use for any other system, and never share it.
5. Complete any extra verification the page asks for, such as setting up a one-time code app.
6. Open [portals.health.go.ug](https://portals.health.go.ug) in your browser and select **Sign in**.
7. Enter your username and the password you just chose.
8. You arrive on the portal home page, under **Your applications**.

**Check:** your name appears in the account menu at the top right, and at least one application tile shows on the home page.

If the link has expired or the email never came, ask the administrator to send it again; they can resend it from your account in the user list. Check your spam folder first.

## Procedure 2: Find your way around

The home page lists every system your account can open; a system you do not have access to is not shown at all.

| Part of the screen | Where | What it does |
| --- | --- | --- |
| **Your applications** | Home page | One tile per system you can open. Type in **Find an application** to filter them |
| App rail | Left edge | **Home**, your pinned systems, **More apps** (all applications) and **Help**. Administrators also see **Admin** |
| Health context | Top bar | Shows the facility, district or national level you are working for. Shown only if you have one; you can switch only if you have more than one |
| Notifications | Top bar, bell | Messages and alerts meant for you: decisions on your requests, and work for the roles and permissions you hold. The number on the bell is your unread count; it updates by itself every couple of minutes while the portal is open, and when you come back to the tab. Select one to read it; it is marked read for you only |
| Account menu | Top right, your name | Your profile and settings, and **Sign out** |

### Switch your health context

1. Open the **Health context** list in the top bar.
2. Choose the facility, district or national level you are working for now.
3. Wait for the page to refresh. Reports and records now show that level.

If the change fails, the portal says *Context change failed* and keeps your previous context. Try again; if it keeps failing, report it (see [Getting help](#getting-help)).

**Check:** the top bar shows the context you chose.

## Procedure 3: Open a connected system

Connected systems open without asking for your password again, because the portal has already signed you in. Some open inside the portal; others open in a new browser tab, and their tile says **New tab**.

1. On the home page, find the system's tile, or type its name in **Find an application**. You can also use the app rail or **More apps**.
2. Select the tile. If it shows **Degraded** or **Down**, the system itself has reported a problem, usually with a short message under the name. You can still open it, but expect it to be slow or unavailable; try again later rather than reporting it.
3. If the system opens inside the portal, its menu appears either in the portal's side panel or in the system's own sidebar, as the administrator has set it. Use it as you would the system on its own.
4. If the system opens in a new tab, keep the portal tab open. Signing out of the portal also signs you out of the system.
5. If the system shows its own sign-in page instead, choose its **Sign in with the Ministry of Health / portal** option, not a username and password.

**Check:** the system shows your name, and the records match your health context.

Your account in each system is linked to your portal account by an administrator. If you have just been given access and the system says it does not know you, the link has not been made yet: report it (see [Getting help](#getting-help)) instead of creating a new account in that system.

## Procedure 4: Get access to a system you cannot see

Ask for access from **Settings → Access requests**. An administrator reviews the request; when they approve it, the role is given to your account at once. You get a notification and an email with the decision, and it also shows on the same page. Some connected systems also let you ask from inside the system when you reach a page you cannot use; that request lands in the same place, marked with the system it came from, and is decided the same way.

1. Select your name at the top right, then **Settings → Access requests**.
2. Under **Request access**, choose the **Application**, then the **Role**. Only roles you do not already have, and have not already asked for, are listed.
3. In **Why do you need it?**, say what you will use the role for (up to 500 characters), then select **Send request**.
4. Follow the request under **Your requests**: *Waiting for review*, *Approved*, *Rejected* (with the reviewer's note) or *Withdrawn*. When it is approved or rejected you also get a notification and an email. To cancel a request that is still waiting, select **Withdraw**.
5. When it shows *Approved*, select **Sign out** in the account menu, then sign in again. New access shows only after a fresh sign-in.
6. Find the new tile on the home page and open it (Procedure 3).

**Check:** the new system's tile is on your home page and opens without asking for a password.

If the tile appears but the system says you have no account or no access, the administrator still needs to link your account in that system. Reply to them with the exact message you saw.

If the system or role you need is not in the lists, write to your supervisor or the portal administrator instead. Give your username, the system, the role, the facility or district, and why your work needs it.

## Procedure 5: Everyday tasks in the portal

What you can do depends on the access your account holds; tasks you are not allowed to do are hidden or show *Access denied*.

| Task | Where | Steps |
| --- | --- | --- |
| Find a document or upload one | **Documents** | Open Documents, search or browse by folder, open the file. To add one, choose the upload action, pick the file and fill in its details. Upload only work files you are allowed to share |
| See a report sent to you | **Report Scheduler → Delivered to me** | Open the delivery and download the report |
| Schedule a regular report | **Report Scheduler → Scheduled reports** | Choose the report, set its parameters, health scope, recipients and how often it runs |
| Report or follow a problem | **Issue Tracker** | Log a new issue with a clear title and steps, or open **assigned to you** to work on yours |
| Read your messages | Bell in the top bar | Select a notification to read it |
| Choose how you are notified | Account menu → **Settings → Notification preferences** | Pick delivery channels (email, SMS), enter and verify your phone number for SMS, set quiet hours, save. If something is wrong, such as a phone number that is too short, the page says what to fix. If you change your phone number, verify the new one: a code sent to the old number no longer counts. Emails that arrive during your quiet hours wait until they end (East Africa Time); urgent security alerts still arrive straight away. Systems connected to the portal follow the same choices when they notify you |
| Update your profile | Account menu → **Settings → Profile** | Check your name, email and phone are correct |
| Change your password or set up MFA | Account menu → **Settings → Security** | Open the account management portal (it opens in a new tab), change your password or set up a one-time code app |
| Check where you are signed in | **Settings → Active sessions** | Review your sessions; end any you do not recognise |
| Ask for access to a system or role | Account menu → **Settings → Access requests** | Choose the application and role, say why, send; follow the decision on the same page (Procedure 4) |

## Procedure 6: Sign out and keep your account safe

Sign out at the end of every session on a shared or public computer; signing out of the portal also ends your sign-in to the connected systems.

1. Select your name at the top right.
2. Select **Sign out**.
3. Close the browser on a shared computer.

**Rules for every user:**

- Never share your password or let someone else work under your account. Every action is recorded against your name.
- Use a strong password you do not use anywhere else, and set up multi-factor authentication where offered.
- Type the address yourself (portals.health.go.ug). Do not enter your password on a page reached from an email link you did not expect.
- Download or upload patient data only when your work needs it, and only on a Ministry or approved device.
- Review **Active sessions** now and then, and end any you do not recognise.
- Report suspicious activity, or a lost device that was signed in, to support at once.

## Troubleshooting

Most problems come from access that was not granted yet, or granted after you signed in; signing out and in again fixes the second.

| What you see | Likely cause | What to do |
| --- | --- | --- |
| *No applications assigned* on the home page | No system access has been granted to your account | Ask for access (Procedure 4) |
| A system you were just given is not on the home page | Your sign-in started before the access was granted | Sign out, sign in again |
| Your access request shows Rejected | The reviewer decided you do not need that role, or need to ask someone first | Read the reviewer's note under Your requests and follow it; you can ask again once it is resolved |
| The set-password link says it has expired | The link works for 3 days after it is sent | Ask the administrator to send a new one |
| The email to set your password never came | It went to spam, the email address on your account is wrong, or your account has not been switched on yet | Check spam, then ask the administrator to check your email address and resend it |
| You sent an account request and heard nothing for a week | It is still waiting for an administrator. A decision always comes by email: the set-password link, or a message saying it was not approved | Check your spam folder, then contact your focal person or support. Do not send another request with the same email while it is waiting |
| *Access denied: You do not have permission to open this area* | Your role does not cover that page | Ask your supervisor whether you need it; if so, request it (Procedure 4) |
| The system opens but says it does not know you, or shows an error message | Your account in that system is not linked to your portal account yet | Send the exact message to support. Do not create a second account |
| A connected system asks you to set a new password | That system treats you as a local user | Report it to support; your portal password still works for the portal |
| A system's mobile app does not accept portal sign-in | Mobile apps still use their own username and password | Use the account details the system's administrator gave you, or the web version through the portal |
| *Context change failed* | The portal could not save your new health context | Try again; if it repeats, report it |
| Forgotten password | | Use **Forgot password** on the sign-in page if it is shown; otherwise ask the administrator to reset it |
| You are sent back to the sign-in page | Your session expired after a period without use | Sign in again; unsaved work in an open form may be lost |
| A page will not load or shows an unexpected error | A network problem or a fault in the portal | Reload once. If it repeats, note the time and the page address and report it |

## Getting help

Start with your facility or district focal person; they escalate to the portal support desk when they cannot fix it.

| Level | Who | Contact | Use for |
| --- | --- | --- | --- |
| 1 | Facility or district focal person | [name, phone] | Sign-in help, access requests, first check of any problem |
| 2 | Portal support desk | [email, phone, hours] | Problems level 1 cannot fix, account links, errors |
| 3 | Portal engineering team | Through the support desk only | Outages and faults in the portal itself |

When you report a problem, include:

- your username (never your password);
- the system and page you were on, and the time;
- the exact message you saw, or a screenshot with patient details hidden;
- what you were trying to do.

Open questions for the service owner: the support contacts above, and whether the sign-in page offers self-service password reset.
