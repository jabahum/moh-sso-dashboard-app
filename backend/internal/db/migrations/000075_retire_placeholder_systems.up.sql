-- Outbreak Management, eServices, Research & Studies and Reference Registers were placeholder
-- systems (their pages said "Coming soon"), and integrated-outbreak-system is the legacy entry
-- 000031 folded into Outbreak Management. They are no longer seeded, routed or exported. The
-- startup seed only inserts missing systems, so retire the existing entries here, the way
-- Admin -> Systems does (lifecycle 'retired', disabled, one audit event each). Retired systems
-- leave the rail, launcher and access checks; an administrator can then delete them, with their
-- Keycloak clients, from Admin -> Systems. The previous state is saved for the down migration.
DO $$
DECLARE
    app RECORD;
BEGIN
    FOR app IN SELECT id, client_id, lifecycle_status, enabled FROM ihp_systems
        WHERE client_id IN ('outbreak-management', 'integrated-outbreak-system', 'eservices',
                            'research-studies', 'reference-registers')
          AND lifecycle_status <> 'retired'
    LOOP
        UPDATE ihp_systems
           SET lifecycle_status = 'retired', enabled = FALSE, updated_at = now(),
               metadata = COALESCE(metadata, '{}'::jsonb) || jsonb_build_object('lifecycleBeforePlaceholderRetirement',
                   jsonb_build_object('status', app.lifecycle_status, 'enabled', app.enabled))
         WHERE id = app.id;
        -- The metadata write above makes the lifecycle guard move an active system to
        -- 'configured'; set the retirement again so it sticks.
        UPDATE ihp_systems SET lifecycle_status = 'retired', enabled = FALSE WHERE id = app.id;
        INSERT INTO ihp_rbac_audit_events (action, resource_type, resource_id, system_client_id, details)
            VALUES ('system.lifecycle.changed', 'system', app.id::text, app.client_id,
                jsonb_build_object('from', app.lifecycle_status, 'to', 'retired',
                    'reason', 'placeholder system removed from the portal (migration 000075)', 'outcome', 'accepted'));
    END LOOP;
END;
$$;
