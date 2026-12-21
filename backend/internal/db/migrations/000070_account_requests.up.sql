-- Requests for a portal account, filed from the public request form. Nothing
-- is created in Keycloak until an administrator approves the request.
CREATE TABLE ihp_account_requests (
  id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  first_name            TEXT NOT NULL,
  last_name             TEXT NOT NULL,
  email                 TEXT NOT NULL,
  phone_number          TEXT NOT NULL,
  job_title             TEXT NOT NULL,
  district              TEXT NOT NULL,
  organisation_category TEXT NOT NULL,
  organisation          TEXT NOT NULL,
  applications          TEXT[] NOT NULL DEFAULT '{}',
  status                TEXT NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending', 'approved', 'rejected')),
  decision_note         TEXT NOT NULL DEFAULT '',
  reviewed_by           TEXT NOT NULL DEFAULT '',
  reviewed_at           TIMESTAMPTZ,
  user_id               TEXT NOT NULL DEFAULT '',
  created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One waiting request per email address.
CREATE UNIQUE INDEX ihp_account_requests_pending_email
  ON ihp_account_requests (lower(email)) WHERE status = 'pending';
CREATE INDEX ihp_account_requests_status_created
  ON ihp_account_requests (status, created_at DESC);
