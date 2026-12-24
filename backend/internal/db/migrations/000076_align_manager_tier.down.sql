-- Restore the manager realm role's previous default client roles. The dashboard-web
-- access roles added by the up migration are left in place: they only make the portal
-- launchable for holders of portal_manager and portal_admin.
DELETE FROM ihp_realm_role_system_roles WHERE realm_role = 'manager';

INSERT INTO ihp_realm_role_system_roles (realm_role, system_role_id)
SELECT 'manager', sr.id
FROM ihp_manager_defaults_backup b
CROSS JOIN LATERAL jsonb_array_elements_text(b.role_ids) AS saved(role_id)
JOIN ihp_system_roles sr ON sr.id = saved.role_id::uuid
ON CONFLICT DO NOTHING;

DROP TABLE IF EXISTS ihp_manager_defaults_backup;
