DELETE FROM ihp_account_requests WHERE status = 'unconfirmed';
DROP INDEX IF EXISTS ihp_account_requests_confirm_token;
ALTER TABLE ihp_account_requests
  DROP COLUMN IF EXISTS confirm_expires_at,
  DROP COLUMN IF EXISTS confirm_token_hash;
ALTER TABLE ihp_account_requests
  DROP CONSTRAINT IF EXISTS ihp_account_requests_status_check;
ALTER TABLE ihp_account_requests
  ADD CONSTRAINT ihp_account_requests_status_check
  CHECK (status IN ('pending', 'approved', 'rejected'));
