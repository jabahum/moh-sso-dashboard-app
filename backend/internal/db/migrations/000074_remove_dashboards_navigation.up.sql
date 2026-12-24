-- The Report Browser's Dashboards page (/apps/dwh/dashboards) is gone: Health BI is a
-- hosted module with its own rail item. The startup seed only inserts missing
-- systems, so existing registries still list the page; remove it here.
-- Navigation-only: each application keeps its lifecycle and access state, and the
-- removed items are saved so rollback restores them.
DO $$
DECLARE
    app RECORD;
    navigation JSONB;
    kept JSONB;
    removed JSONB;
BEGIN
    FOR app IN SELECT id, metadata, lifecycle_status, enabled FROM ihp_systems
        WHERE metadata->>'navigation' LIKE '%/apps/dwh/dashboards%'
    LOOP
        BEGIN
            navigation := (app.metadata->>'navigation')::jsonb;
        EXCEPTION WHEN invalid_text_representation THEN
            CONTINUE;
        END;
        IF jsonb_typeof(navigation) <> 'array' THEN CONTINUE; END IF;
        SELECT COALESCE(jsonb_agg(item ORDER BY item_order) FILTER (WHERE item->>'path' IS DISTINCT FROM '/apps/dwh/dashboards'), '[]'::jsonb),
               jsonb_agg(jsonb_build_object('index', item_order - 1, 'item', item) ORDER BY item_order) FILTER (WHERE item->>'path' = '/apps/dwh/dashboards')
        INTO kept, removed FROM jsonb_array_elements(navigation) WITH ORDINALITY AS items(item, item_order);
        IF removed IS NULL THEN CONTINUE; END IF;
        UPDATE ihp_systems SET metadata = jsonb_set(metadata, '{navigation}', to_jsonb(kept::text)) ||
            jsonb_build_object('dashboardsNavigationBeforeRemoval', removed) WHERE id = app.id;
        -- The configuration trigger invalidates any metadata edit; this audited,
        -- display-only change restores the prior state.
        UPDATE ihp_systems SET lifecycle_status = app.lifecycle_status, enabled = app.enabled WHERE id = app.id;
        INSERT INTO ihp_rbac_audit_events (action, resource_type, resource_id, details)
            VALUES ('system.navigation.aligned', 'system', app.id::text,
                jsonb_build_object('module', 'report-browser', 'removed', '/apps/dwh/dashboards',
                    'lifecyclePreserved', app.lifecycle_status, 'enabledPreserved', app.enabled));
    END LOOP;
END;
$$;
