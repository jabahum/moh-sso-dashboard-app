-- 000075 deletes the placeholder systems, their roles and grants, and the outbreak:* permissions.
-- That data is not restored: a backend at the previous version recreates the systems and roles
-- from its seed and from Keycloak at startup, and people's role grants come from Keycloak.
SELECT 1;
