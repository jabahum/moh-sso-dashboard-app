# User bulk import

For the whole onboarding flow (invites, sign-up status, access requests), see [User onboarding](user-onboarding.md).

On **Admin → Users**, choose **Import users** (requires `users:write`). Download the template and upload a UTF-8 CSV of at most **2 MiB and 2,000 users**. Required columns are `username,email,first_name,last_name`; column order can vary. Commas and newlines in fields must follow CSV quoting rules. Unknown, repeated, or missing columns are rejected, including password and role columns.

Preview checks the full file without changing accounts. Invalid rows and duplicate usernames/email addresses are skipped. Comparisons ignore case; all valid rows sharing a username or email within the file are skipped. Existing accounts are never changed. Review the rows and account options, then start the background import. Changing the file or options clears review. Preview and progress tables show 50 rows per page to keep large imports responsive.

The server persists the job and rows in PostgreSQL before acknowledging submission. A background worker creates accounts sequentially, checkpoints each result, and renews its lease while working. Closing the panel, navigating away, or refreshing does not cancel the import. Reopen Import users to view progress and recent jobs; only the submitting administrator can access a job or its results. Up to three imports per administrator may be queued or running at once. Multiple backend instances claim jobs using database locks and expiring leases; an interrupted job can resume after its 90-second lease expires.

New accounts receive the existing standard `user` role. Assign additional roles separately. Email verification is off by default; only mark it on when addresses have already been verified. Account creation uses the existing onboarding-email flow: one email to verify the address and set a password, with a link that lasts `KEYCLOAK_INVITE_LINK_HOURS` (default 72). Accounts imported disabled get that email when they are enabled. Email delivery failure does not undo account creation. Retry an onboarding email from the user's row menu if needed. One summary notification is sent at the end rather than a notification per imported account.

The worker loads the existing account directory once per job and checks usernames and email addresses before each creation. After a restart, accounts already created are skipped without resending invitations. Account creation and its checkpoint cannot form one transaction across Keycloak and PostgreSQL. When a restart interrupts a row after its account was created, recovery finds that account (same username and email, password not yet set) and finishes the row as created, sending the set-password email then; an account that matches only partly, or whose owner has already set a password, is reported as already existing. Creation failures are reported per row without undoing successful rows. Five consecutive creation failures stop the job and mark remaining rows as not processed. Retry failed rows starts a new job and checks existing accounts again. Download results for all CSV line numbers, statuses, and confirmed account IDs; spreadsheet formula prefixes are escaped in exported fields.

API endpoints (JSON, authenticated admin routes):

- `POST /api/v1/admin/users/import/preview`: `{csv, enabled?, email_verified?}` returns rows and a `review_token` bound to the file and options.
- `POST /api/v1/admin/users/import/jobs`: add `review_token`, UUID `request_id`, and optional `filename`. Returns HTTP 202 with job metadata. Reuse the same request ID when retrying an interrupted submission; it returns the same job. Queue and retry submissions share a limit of 10 requests per administrator per minute.
- `GET /api/v1/admin/users/import/jobs`: the administrator's 20 most recent jobs.
- `GET /api/v1/admin/users/import/:jobId?offset=0&limit=50`: metadata and paginated rows (maximum page size 100). Poll while queued or running.
- `GET /api/v1/admin/users/import/:jobId/results.csv`: download all results.
- `POST /api/v1/admin/users/import/:jobId/retry`: `{request_id}` queues only failed/not-processed rows from a terminal job.
- `POST /api/v1/admin/users/import/execute`: retained for older clients; synchronous one-account batches with `offset`, `next_offset`, and `done`, limited to 120 requests per minute.

Deployment requires database migration **000069** before the updated backend starts. The `user-import` worker starts with the regular backend worker group and participates in worker health reporting. The core-only profile does not run background workers. Uploaded account fields and row outcomes remain in the import tables for job history; the raw CSV is not retained. Creation outcomes and job summaries are audited. No passwords are generated or stored by this importer.
