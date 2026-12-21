---
"@moh-sso/users": patch
---

Creating a user sends one email to set a password, not two, and unticking the email option now sends none. The server sends it while creating the account and reports whether it went out; imports say per row whether each person was emailed.
