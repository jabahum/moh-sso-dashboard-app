-- A request from the public form waits as 'unconfirmed' until the person opens
-- the link emailed to the address they gave; only then does it reach
-- reviewers as 'pending'. The link's token is stored as its SHA-256 hash.
ALTER TABLE ihp_account_requests
  DROP CONSTRAINT IF EXISTS ihp_account_requests_status_check;
ALTER TABLE ihp_account_requests
  ADD CONSTRAINT ihp_account_requests_status_check
  CHECK (status IN ('unconfirmed', 'pending', 'approved', 'rejected'));
ALTER TABLE ihp_account_requests
  ADD COLUMN confirm_token_hash TEXT NOT NULL DEFAULT '',
  ADD COLUMN confirm_expires_at TIMESTAMPTZ;
CREATE INDEX ihp_account_requests_confirm_token
  ON ihp_account_requests (confirm_token_hash) WHERE status = 'unconfirmed';
