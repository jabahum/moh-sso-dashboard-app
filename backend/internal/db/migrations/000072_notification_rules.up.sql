-- Rules admins set from Admin -> Notifications. A row overrides the built-in
-- rule for one notification type; with no row the built-in rule applies.
CREATE TABLE IF NOT EXISTS notification_rules (
    type TEXT PRIMARY KEY,
    -- How admins are emailed: off (in-app only), always, or repeated (only
    -- when repeat_count of this type happen within repeat_window_minutes).
    admin_email TEXT NOT NULL CHECK (admin_email IN ('off', 'always', 'repeated')),
    repeat_count INTEGER NOT NULL DEFAULT 3 CHECK (repeat_count BETWEEN 2 AND 1000),
    repeat_window_minutes INTEGER NOT NULL DEFAULT 60 CHECK (repeat_window_minutes BETWEEN 1 AND 10080),
    updated_by TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Weekly volume per type, repeat counting and the activity list.
CREATE INDEX IF NOT EXISTS idx_notifications_type_created_at
    ON notifications (type, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_notifications_created_at
    ON notifications (created_at DESC);
