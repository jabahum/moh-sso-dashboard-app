# User bulk import

On **Admin → Users**, choose **Import users** (requires `users:write`). Download the template and upload a UTF-8 CSV of at most 512 KiB and 100 users. The required columns are `username,email,first_name,last_name`; column order can vary. Commas and newlines in fields must follow CSV quoting rules. Unknown, repeated, or missing columns are rejected, including password and role columns.

Preview checks the full file without changing accounts. Invalid rows and duplicate usernames/email addresses are skipped. Duplicate comparisons ignore case; all valid rows sharing a username or email within the file are skipped. Existing accounts are never changed. Review the ready rows and account options, then confirm creation. Changing the file or options clears review.

New accounts receive the existing standard `user` role. Assign additional roles separately. Email verification is off by default; only mark it on when addresses have already been verified. Account creation uses the existing onboarding-email flow; an email delivery failure does not undo account creation. Retry an onboarding email from the user's row menu if needed.

Imports create at most one account per HTTP request to fit the existing server response timeout. The panel advances through the batches and retains acknowledged results. Closing the panel stops subsequent batches, but a request already in progress may finish. After an interruption, preview the file again: accounts already created are skipped, preventing duplicate invitations on retries. Do not assume an account was not created just because its response was lost. Download results to retain CSV line numbers, statuses, and account IDs.

API endpoints (JSON, authenticated admin routes):

- `POST /api/v1/admin/users/import/preview`: `{csv, enabled?, email_verified?}` returns rows and a `review_token` bound to the file and options.
- `POST /api/v1/admin/users/import/execute`: add `review_token` and `offset` (initially `0`). The response returns the processed rows, batch counts, `next_offset`, and `done`. Continue with the returned offset until `done` is true. Every batch rechecks existing users. Execution is limited to 120 batch requests per user per minute.

Creation failures are reported per row and do not undo successful rows. If loading existing accounts fails, that batch creates no users. Imports do not store the uploaded CSV or generate passwords. Completed batches and created account IDs are recorded in the audit log.
