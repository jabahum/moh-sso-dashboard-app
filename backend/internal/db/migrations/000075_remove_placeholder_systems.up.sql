-- Outbreak Management, eServices, Research & Studies, Reference Registers, Case Registers and
-- Utilities were placeholder systems (their pages said "Coming soon" or showed empty states); integrated-outbreak-system is the legacy entry 000031
-- folded into Outbreak Management. They are no longer seeded, routed or exported, and
-- synchronization ignores their client IDs (rbac.removedClientIDs), so nothing recreates them.
--
-- Delete them the way Admin -> Systems -> Delete does: notifications and machine identities first,
-- then the system, whose roles, access roles, role permissions and group and realm-role grants
-- cascade. A system with an identity-sync integration is left in place, as the admin delete refuses
-- it too. Each deletion is audited; the audit trail stays. The outbreak:* permissions go as well.
DO $$
DECLARE
    app RECORD;
BEGIN
    FOR app IN SELECT s.id, s.client_id, s.display_name, s.lifecycle_status FROM ihp_systems s
        WHERE s.client_id IN ('outbreak-management', 'outbreak-management-admin', 'integrated-outbreak-system',
                              'eservices', 'research-studies', 'reference-registers',
                              'case-registers', 'utilities')
          AND NOT EXISTS (SELECT 1 FROM ihp_identity_sync_integrations i WHERE i.application_client_id = s.client_id)
    LOOP
        DELETE FROM ihp_application_notifications WHERE application_client_id = app.client_id;
        DELETE FROM ihp_application_identities WHERE application_client_id = app.client_id;
        DELETE FROM ihp_systems WHERE id = app.id;
        INSERT INTO ihp_rbac_audit_events (action, resource_type, resource_id, system_client_id, details)
            VALUES ('system.deleted', 'system', app.id::text, app.client_id,
                jsonb_build_object('reason', 'placeholder system removed from the portal (migration 000075)',
                    'displayName', app.display_name, 'lifecycleStatus', app.lifecycle_status,
                    'deleteKeycloakClient', false));
    END LOOP;
    DELETE FROM ihp_permissions WHERE permission_key IN ('outbreak:access', 'outbreak:manage');
END;
$$;
