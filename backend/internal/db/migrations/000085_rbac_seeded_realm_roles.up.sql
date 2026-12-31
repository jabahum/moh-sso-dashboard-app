-- Realm roles whose grants the startup seed has set up. At startup the seed
-- gives a realm role its permissions and system roles only the first time, so
-- what administrators later remove stays removed.
CREATE TABLE IF NOT EXISTS ihp_rbac_seeded_realm_roles (
    realm_role TEXT PRIMARY KEY,
    seeded_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Every realm role that already has grants was set up before.
INSERT INTO ihp_rbac_seeded_realm_roles (realm_role)
SELECT realm_role FROM ihp_realm_role_permissions
UNION
SELECT realm_role FROM ihp_realm_role_system_roles
ON CONFLICT DO NOTHING;
