-- Work items connected applications assign to people ("waiting for you"),
-- shown on the person's portal Home. An application creates and updates its
-- own tasks through PUT /api/v1/platform/tasks/{id}; the portal records the
-- application from the caller's token.
CREATE TABLE IF NOT EXISTS ihp_application_tasks (
    application_client_id TEXT NOT NULL REFERENCES ihp_systems(client_id),
    task_id TEXT NOT NULL,
    -- The person's Keycloak user ID. Not a foreign key: they may not have
    -- signed in to the portal yet.
    assignee_user_id UUID NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL,
    priority TEXT NOT NULL DEFAULT 'normal' CHECK (priority IN ('normal', 'high')),
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'cancelled')),
    due_at TIMESTAMPTZ,
    -- The application's own last-change time: an older update is ignored, so
    -- updates arriving out of order can't reopen a closed task.
    source_updated_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at TIMESTAMPTZ,
    PRIMARY KEY (application_client_id, task_id)
);

CREATE INDEX IF NOT EXISTS idx_application_tasks_assignee
    ON ihp_application_tasks (assignee_user_id, status, due_at);

CREATE INDEX IF NOT EXISTS idx_application_tasks_recent
    ON ihp_application_tasks (application_client_id, updated_at DESC);
