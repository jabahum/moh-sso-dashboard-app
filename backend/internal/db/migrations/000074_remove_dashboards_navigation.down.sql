-- Put the removed Dashboards items back where they were.
DO $$
DECLARE
    app RECORD;
    restored JSONB;
    entry JSONB;
BEGIN
    FOR app IN SELECT id, metadata, lifecycle_status, enabled FROM ihp_systems
        WHERE metadata ? 'dashboardsNavigationBeforeRemoval'
    LOOP
        restored := (app.metadata->>'navigation')::jsonb;
        FOR entry IN SELECT value FROM jsonb_array_elements(app.metadata->'dashboardsNavigationBeforeRemoval')
        LOOP
            restored := jsonb_insert(restored, ARRAY[LEAST((entry->>'index')::int, jsonb_array_length(restored))::text], entry->'item');
        END LOOP;
        UPDATE ihp_systems SET metadata = jsonb_set(metadata - 'dashboardsNavigationBeforeRemoval',
            '{navigation}', to_jsonb(restored::text)) WHERE id = app.id;
        UPDATE ihp_systems SET lifecycle_status = app.lifecycle_status, enabled = app.enabled WHERE id = app.id;
    END LOOP;
END;
$$;
