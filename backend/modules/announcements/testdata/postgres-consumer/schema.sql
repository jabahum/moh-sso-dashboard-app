-- Test-only stand-ins for the host tables the Announcements migrations refer
-- to, with only the columns these persistence checks need. The Announcements
-- tables themselves come from the portal's migrations, applied after this file
-- by infra/scripts/test-announcements-postgres-package.py. Never applied by
-- NewRepository.
CREATE TABLE users(id uuid PRIMARY KEY);
CREATE TABLE ihp_rbac_groups(id uuid PRIMARY KEY);
CREATE TABLE health_context_nodes(id uuid PRIMARY KEY);
CREATE TABLE notification_preferences(user_id uuid PRIMARY KEY, phone_number text,
 sms_enabled boolean NOT NULL, phone_verified boolean NOT NULL DEFAULT FALSE,
 updated_at timestamptz NOT NULL DEFAULT now());
