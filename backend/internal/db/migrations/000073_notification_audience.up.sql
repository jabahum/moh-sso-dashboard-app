-- Who a notification is for: "user:<id>" for one person, "role:<role>" for
-- everyone holding a realm role, or "permission:<permission>" for everyone
-- holding a permission. A person's feed lists the notifications whose
-- audience matches them. Rows written before this change keep their role.
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS audience TEXT NOT NULL DEFAULT '';

UPDATE notifications
SET audience = 'role:' || target_role
WHERE audience = '' AND target_role <> '' AND target_role NOT LIKE '%:%';

CREATE INDEX IF NOT EXISTS idx_notifications_audience_created_at
    ON notifications (audience, created_at DESC);

-- Each person's own read and dismissed state. notifications.read was shared
-- by everyone with the role; it is no longer written, and a notification it
-- already marks read stays read for everyone.
CREATE TABLE IF NOT EXISTS notification_user_states (
    notification_id UUID NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL,
    read_at TIMESTAMPTZ,
    dismissed_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (notification_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_notification_user_states_user
    ON notification_user_states (user_id);
