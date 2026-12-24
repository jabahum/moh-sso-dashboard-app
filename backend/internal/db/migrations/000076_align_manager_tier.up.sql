-- Align the manager realm role's default client roles with the manager tier
-- (authz.DefaultManagerClientRoles): it adds portal_manager and surveillance_manager
-- and leaves out roles the standard user baseline already gives. Managers also hold
-- the user realm role, so they keep data-statistics_access and settings_access from it.
-- The previous mapping is kept in ihp_manager_defaults_backup for the down migration.
CREATE TABLE IF NOT EXISTS ihp_manager_defaults_backup (
    id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    role_ids JSONB NOT NULL
);

INSERT INTO ihp_manager_defaults_backup (id, role_ids)
SELECT TRUE, COALESCE((SELECT jsonb_agg(system_role_id::text)
    FROM ihp_realm_role_system_roles WHERE realm_role = 'manager'), '[]'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- Realm-role defaults must be access roles of their system.
INSERT INTO ihp_system_access_roles (system_id, role_name)
SELECT s.id, r.role_name
FROM ihp_systems s
CROSS JOIN (VALUES ('portal_manager'), ('portal_admin')) r(role_name)
WHERE s.client_id = 'dashboard-web'
ON CONFLICT DO NOTHING;

DELETE FROM ihp_realm_role_system_roles WHERE realm_role = 'manager';

WITH tier (client_id, role_name) AS (VALUES
    ('dashboard-web', 'portal_manager'),
    ('data-statistics', 'report_manager'),
    ('data-statistics', 'surveillance_manager'),
    ('data-statistics', 'issue_tracker_manager'),
    ('data-statistics', 'document_manager')
)
INSERT INTO ihp_realm_role_system_roles (realm_role, system_role_id)
SELECT 'manager', sr.id FROM tier t
JOIN ihp_systems s ON s.client_id = t.client_id
JOIN ihp_system_roles sr ON sr.system_id = s.id AND sr.role_name = t.role_name
ON CONFLICT DO NOTHING;
