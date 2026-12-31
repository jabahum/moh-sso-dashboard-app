-- Test rows and failure triggers, applied after the Announcements migrations.
INSERT INTO users VALUES ('10000000-0000-0000-0000-000000000001');
INSERT INTO ihp_rbac_groups VALUES ('20000000-0000-0000-0000-000000000001');
INSERT INTO health_context_nodes VALUES ('30000000-0000-0000-0000-000000000001');
INSERT INTO notification_preferences(user_id,phone_number,sms_enabled,phone_verified) VALUES
 ('10000000-0000-0000-0000-000000000001','+256700000001',true,true),
 ('10000000-0000-0000-0000-000000000002','+256700000002',false,true),
 ('10000000-0000-0000-0000-000000000003',' ',true,true),
 ('10000000-0000-0000-0000-000000000004','+256700000004',true,false);
-- Inject an insert failure AFTER replacement has deleted and inserted rows.
-- Clients/users have no production FK; this trigger tests transaction atomicity.
CREATE FUNCTION fail_fixture_audience() RETURNS trigger AS $$
BEGIN
 IF to_jsonb(NEW)->>TG_ARGV[0] = 'ffffffff-ffff-ffff-ffff-ffffffffffff' THEN
  RAISE EXCEPTION 'injected audience insert failure';
 END IF;
 RETURN NEW;
END; $$ LANGUAGE plpgsql;
CREATE TRIGGER fail_client BEFORE INSERT ON announcement_clients
 FOR EACH ROW EXECUTE FUNCTION fail_fixture_audience('client_id');
CREATE TRIGGER fail_user BEFORE INSERT ON announcement_users
 FOR EACH ROW EXECUTE FUNCTION fail_fixture_audience('user_id');
