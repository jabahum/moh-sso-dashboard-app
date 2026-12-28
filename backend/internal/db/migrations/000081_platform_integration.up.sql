-- Platform API additions for connected applications: notifications to an
-- audience, status reports shown on app tiles, and portal events delivered to
-- an application's signed callback.

-- A notification an application sent to many people (its own roles or listed
-- users). Idempotent per application by the caller's key.
CREATE TABLE IF NOT EXISTS ihp_application_broadcasts (
    id UUID PRIMARY KEY,
    application_client_id TEXT NOT NULL REFERENCES ihp_systems(client_id),
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    recipients INTEGER NOT NULL,
    in_app INTEGER NOT NULL,
    email INTEGER NOT NULL,
    sms INTEGER NOT NULL,
    skipped INTEGER NOT NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (application_client_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS idx_application_broadcasts_recent
    ON ihp_application_broadcasts (application_client_id, created_at DESC);

-- The latest status each application reported about itself.
CREATE TABLE IF NOT EXISTS ihp_application_status (
    application_client_id TEXT PRIMARY KEY REFERENCES ihp_systems(client_id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('operational', 'degraded', 'down')),
    message TEXT NOT NULL DEFAULT '',
    reported_by TEXT NOT NULL,
    reported_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Where an application wants portal events, and which. Each delivery is signed
-- with a secret derived from PLATFORM_EVENT_SIGNING_KEY and secret_salt; the
-- secret itself is never stored and is shown once, when created or rotated.
CREATE TABLE IF NOT EXISTS ihp_application_event_subscriptions (
    application_client_id TEXT PRIMARY KEY REFERENCES ihp_systems(client_id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    events TEXT[] NOT NULL,
    secret_salt TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Events waiting for, or past, delivery to an application's callback.
CREATE TABLE IF NOT EXISTS ihp_application_event_deliveries (
    id UUID PRIMARY KEY,
    application_client_id TEXT NOT NULL REFERENCES ihp_systems(client_id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    delivered_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_application_event_deliveries_due
    ON ihp_application_event_deliveries (next_attempt_at)
    WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS idx_application_event_deliveries_recent
    ON ihp_application_event_deliveries (application_client_id, created_at DESC);

-- Announcements already sent as announcement.published. Those published
-- before portal events existed are marked sent, so none is replayed.
CREATE TABLE IF NOT EXISTS ihp_announcement_event_log (
    announcement_id UUID PRIMARY KEY REFERENCES announcements(id) ON DELETE CASCADE,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO ihp_announcement_event_log (announcement_id)
SELECT id FROM announcements WHERE status = 'PUBLISHED'
ON CONFLICT DO NOTHING;
