---
"@moh-sso/users": minor
---

Add a Create user action to the Users page. The form checks usernames before saving, adds the chosen portal roles to the new account's standard role through the access endpoint (shown only to admins with `rbac:roles:write`), and can email the person a link to set their password. A step that fails after the account exists is reported instead of hidden. The edit form no longer shows a portal-role picker that the save ignored; roles change in Roles and access.
