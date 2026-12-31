-- A live application went back to 'configured' (and was switched off) when
-- only a display setting changed, because the lifecycle trigger compared the
-- whole metadata column. The rail placement is where the portal shows the
-- application, not how it launches, and an empty navigation or signed-in
-- launch URL means the same as none: neither now counts as a configuration
-- change.
CREATE OR REPLACE FUNCTION ihp_lifecycle_metadata(metadata jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT COALESCE(jsonb_object_agg(key, value), '{}'::jsonb)
    FROM jsonb_each(COALESCE(metadata, '{}'::jsonb))
    WHERE key <> 'railPlacement' AND value <> '""'::jsonb AND value <> 'null'::jsonb
$$;

CREATE OR REPLACE FUNCTION ihp_enforce_application_lifecycle() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.lifecycle_managed THEN
        -- Ordinary edits cannot opt a newly onboarded integration out of review.
        NEW.lifecycle_managed := TRUE;
        IF OLD.lifecycle_status IN ('validated', 'approved', 'active') AND
           ROW(NEW.launch_url, NEW.owner_team, NEW.owner_name, NEW.owner_email,
               NEW.support_url, NEW.documentation_url, NEW.environment, NEW.system_type,
               NEW.launch_mode, NEW.integration_type, NEW.contract_version, ihp_lifecycle_metadata(NEW.metadata))
           IS DISTINCT FROM
           ROW(OLD.launch_url, OLD.owner_team, OLD.owner_name, OLD.owner_email,
               OLD.support_url, OLD.documentation_url, OLD.environment, OLD.system_type,
               OLD.launch_mode, OLD.integration_type, OLD.contract_version, ihp_lifecycle_metadata(OLD.metadata)) THEN
            NEW.lifecycle_status := 'configured';
            INSERT INTO ihp_rbac_audit_events (actor_user_id, action, resource_type, resource_id, system_client_id, details)
            VALUES (NULLIF(current_setting('ihp.actor_user_id', true), ''), 'system.lifecycle.invalidated', 'system', NEW.id::text, NEW.client_id,
                jsonb_build_object('from', OLD.lifecycle_status, 'to', 'configured', 'reason', 'application configuration changed'));
        END IF;
    END IF;
    IF NEW.lifecycle_status <> 'active' THEN
        NEW.enabled := FALSE;
    END IF;
    RETURN NEW;
END;
$$;
