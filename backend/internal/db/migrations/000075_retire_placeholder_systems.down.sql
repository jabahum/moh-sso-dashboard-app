-- Restore the lifecycle state the placeholder systems had before 000075.
DO $$
DECLARE
    app RECORD;
    saved JSONB;
BEGIN
    FOR app IN SELECT id, metadata FROM ihp_systems
        WHERE metadata ? 'lifecycleBeforePlaceholderRetirement'
    LOOP
        saved := app.metadata->'lifecycleBeforePlaceholderRetirement';
        UPDATE ihp_systems SET metadata = metadata - 'lifecycleBeforePlaceholderRetirement' WHERE id = app.id;
        UPDATE ihp_systems
           SET lifecycle_status = saved->>'status', enabled = (saved->>'enabled')::boolean
         WHERE id = app.id;
    END LOOP;
END;
$$;
