#!/usr/bin/env python3
"""Add sample users to the local dev stack so every Users column has data.

Creates (or refreshes) a fixed set of clearly fake accounts in the loopback
Keycloak realm, then gives them portal rows in the dev database:

- organisation, job title and phone (Keycloak user attributes)
- application access (the systems' access roles, as Keycloak client roles)
- health areas (user_health_context_assignments, marked source_reference 'dev-seed')
- a last sign-in time (users.last_login_at)
- a mix of enabled, disabled, verified and unverified accounts

Every account is named seed.* with an @seed.example.org email, and nothing
else in the realm or database is changed. Run it again to reset them; run it
with --remove to delete them. Only a loopback Keycloak is ever contacted.
"""
import argparse
import importlib.util
from pathlib import Path
import subprocess
import sys
import urllib.parse

HERE = Path(__file__).resolve().parent
SEED_REFERENCE = 'dev-seed'
EMAIL_DOMAIN = 'seed.example.org'

# Applications are client IDs; each gets its "<client>_access" role.
# Areas are (name, context type); the first is the user's default.
# last_login is "N days ago" (None = never signed in).
USERS = [
    dict(first='Amina', last='Nakato', job='District Health Officer', org='Ministry of Health',
         phone='+256772100101', apps=['data-statistics', 'outbreak-management'],
         areas=[('Kampala', 'DISTRICT')], last_login=0),
    dict(first='Joseph', last='Okello', job='Surveillance Officer', org='Gulu Regional Referral Hospital',
         phone='+256782100102', apps=['outbreak-management'],
         areas=[('Gulu', 'DISTRICT'), ('Acholi', 'REGION')], last_login=1),
    dict(first='Grace', last='Atim', job='Records Assistant', org='Lira District Local Government',
         phone='+256752100103', apps=['case-registers', 'data-statistics', 'eservices'],
         areas=[('Acholi', 'REGION')], last_login=3),
    dict(first='David', last='Mugisha', job='Biostatistician', org='Ministry of Health',
         phone='+256702100104', apps=['data-statistics', 'research-studies'],
         areas=[('Uganda', 'NATIONAL')], last_login=0),
    dict(first='Sarah', last='Namubiru', job='Human Resource Officer', org='Mbarara District Local Government',
         phone='+256772100105', apps=['digital-timesheets'],
         areas=[('Mbarara', 'DISTRICT'), ('Ankole', 'REGION')], last_login=12),
    dict(first='Peter', last='Ssempala', job='Laboratory Technologist', org='Jinja Regional Referral Hospital',
         phone='+256782100106', apps=['outbreak-management', 'case-registers'],
         areas=[('Jinja', 'DISTRICT')], last_login=None, verified=False),
    dict(first='Ruth', last='Achieng', job='Nursing Officer', org='Mbale Regional Referral Hospital',
         phone='+256752100107', apps=['digital-timesheets', 'eservices'],
         areas=[('Mbale', 'DISTRICT'), ('Bugisu', 'REGION')], last_login=40, enabled=False),
    dict(first='Isaac', last='Wanyama', job='Health Information Assistant', org='Arua District Local Government',
         phone='+256702100108', apps=['data-statistics'],
         areas=[('Arua', 'DISTRICT')], last_login=6),
    dict(first='Esther', last='Kyomuhendo', job='Programme Manager', org='Ministry of Health',
         phone=None, apps=['research-studies', 'data-statistics', 'outbreak-management', 'eservices'],
         areas=[('Uganda', 'NATIONAL')], last_login=2),
    dict(first='Moses', last='Kato', job='Data Clerk', org=None,
         phone='+256772100110', apps=[], areas=[], last_login=None, verified=False),
    dict(first='Florence', last='Adong', job='Pharmacist', org='Bunyoro Regional Office',
         phone='+256782100111', apps=['eservices'],
         areas=[('Bunyoro', 'REGION')], last_login=90, enabled=False),
    dict(first='Brian', last='Tumusiime', job='Systems Administrator', org='Ministry of Health',
         phone='+256752100112', apps=['case-registers', 'research-studies'],
         areas=[('Kampala', 'DISTRICT'), ('Uganda', 'NATIONAL')], last_login=0),
]


def load_local_sso():
    spec = importlib.util.spec_from_file_location('local_sso', HERE / 'local-sso.py')
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def username(user):
    return f"seed.{user['first']}.{user['last']}".lower()


def email(user):
    return f"{user['first']}.{user['last']}@{EMAIL_DOMAIN}".lower()


def sql_text(value):
    return 'NULL' if value is None else "'" + str(value).replace("'", "''") + "'"


def find_user(kc, name):
    found = kc.call('GET', '/users?' + urllib.parse.urlencode({'username': name, 'exact': 'true'}))
    return found[0] if found else None


def upsert_user(kc, user):
    name = username(user)
    attributes = {key: [value] for key, value in (
        ('organisation', user.get('org')), ('job_title', user.get('job')),
        ('phone_number', user.get('phone'))) if value}
    body = {
        'username': name, 'email': email(user), 'firstName': user['first'], 'lastName': user['last'],
        'enabled': user.get('enabled', True), 'emailVerified': user.get('verified', True),
        'attributes': attributes,
    }
    current = find_user(kc, name)
    if current is None:
        kc.call('POST', '/users', body)
        current = find_user(kc, name)
    else:
        kc.call('PUT', '/users/' + current['id'], body)
    return current['id']


def set_realm_role(kc, user_id, role_name):
    role = kc.call('GET', '/roles/' + urllib.parse.quote(role_name), missing=True)
    if role:
        kc.call('POST', f'/users/{user_id}/role-mappings/realm', [role])


def set_application_roles(kc, user_id, apps, clients):
    """Grant each wanted app's access role and drop seed-granted ones no longer wanted."""
    for client_id, client in clients.items():
        role = client['access_role']
        path = f"/users/{user_id}/role-mappings/clients/{client['id']}"
        if client_id in apps:
            kc.call('POST', path, [role])
        else:
            kc.call('DELETE', path, [role], missing=True)


def application_clients(kc, wanted):
    clients = {}
    for client_id in sorted(wanted):
        client = kc.client(client_id)
        if client is None:
            print(f'  skip {client_id}: no such client in the realm', file=sys.stderr)
            continue
        role = kc.call('GET', f"/clients/{client['id']}/roles/{client_id}_access", missing=True)
        if not role:
            print(f'  skip {client_id}: it has no {client_id}_access role', file=sys.stderr)
            continue
        clients[client_id] = {'id': client['id'], 'access_role': role}
    return clients


def database_sql(seeded):
    """SQL for the portal rows: sign-in times and health areas."""
    ids = ', '.join(sql_text(user_id) for user_id, _ in seeded)
    lines = ['BEGIN;',
             f'DELETE FROM user_health_context_assignments WHERE source_reference = {sql_text(SEED_REFERENCE)}'
             f' AND user_id IN ({ids});']
    for user_id, user in seeded:
        last_login = ('NULL' if user['last_login'] is None
                      else f"NOW() - INTERVAL '{user['last_login']} days' - INTERVAL '{3 + len(user['first'])} hours'")
        lines.append(
            'INSERT INTO users (id, username, first_name, last_name, email, enabled, last_login_at) VALUES '
            f"({sql_text(user_id)}, {sql_text(username(user))}, {sql_text(user['first'])}, "
            f"{sql_text(user['last'])}, {sql_text(email(user))}, {str(user.get('enabled', True)).upper()}, {last_login}) "
            'ON CONFLICT (id) DO UPDATE SET username = EXCLUDED.username, first_name = EXCLUDED.first_name, '
            'last_name = EXCLUDED.last_name, email = EXCLUDED.email, enabled = EXCLUDED.enabled, '
            'last_login_at = EXCLUDED.last_login_at, updated_at = NOW();')
        for index, (area, kind) in enumerate(user['areas']):
            lines.append(
                'INSERT INTO user_health_context_assignments '
                '(user_id, context_node_id, scope_mode, is_default, source, source_reference, created_by) '
                f"SELECT {sql_text(user_id)}, id, 'NODE_AND_DESCENDANTS', {str(index == 0).upper()}, "
                f"'PORTAL', {sql_text(SEED_REFERENCE)}, 'dev-seed' FROM health_context_nodes "
                f'WHERE name = {sql_text(area)} AND context_type = {sql_text(kind)} AND enabled '
                'ORDER BY id LIMIT 1;')
    lines.append('COMMIT;')
    return '\n'.join(lines) + '\n'


def removal_sql(user_ids):
    ids = ', '.join(sql_text(user_id) for user_id in user_ids)
    return (f'BEGIN;\nDELETE FROM user_health_context_assignments WHERE source_reference = '
            f'{sql_text(SEED_REFERENCE)} AND user_id IN ({ids});\n'
            f'DELETE FROM users WHERE id::text IN ({ids});\nCOMMIT;\n')


def backend_db_container():
    names = subprocess.check_output(
        ['docker', 'ps', '--filter', 'label=com.docker.compose.service=backend-db',
         '--format', '{{.Names}}'], text=True).split()
    if len(names) != 1:
        raise SystemExit('Expected one running backend-db container, found: ' + (', '.join(names) or 'none')
                         + '. Pass --db-container NAME.')
    return names[0]


def run_sql(container, sql):
    subprocess.run(['docker', 'exec', '-i', container, 'sh', '-c',
                    'psql -q -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1'],
                   input=sql, text=True, check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument('--remove', action='store_true', help='delete the seed users instead')
    parser.add_argument('--db-container', help='backend database container (default: the running backend-db)')
    parser.add_argument('--sql-only', action='store_true', help='print the database SQL instead of running it')
    args = parser.parse_args()

    kc = load_local_sso().local_keycloak()

    if args.remove:
        removed = []
        for user in USERS:
            current = find_user(kc, username(user))
            if current:
                kc.call('DELETE', '/users/' + current['id'])
                removed.append(current['id'])
        if removed:
            sql = removal_sql(removed)
            print(sql) if args.sql_only else run_sql(args.db_container or backend_db_container(), sql)
        print(f'Removed {len(removed)} seed users.', file=sys.stderr)
        return

    clients = application_clients(kc, {app for user in USERS for app in user['apps']})
    seeded = []
    for user in USERS:
        user_id = upsert_user(kc, user)
        set_realm_role(kc, user_id, 'user')
        set_application_roles(kc, user_id, set(user['apps']), clients)
        seeded.append((user_id, user))
        print(f'  {username(user)}', file=sys.stderr)

    sql = database_sql(seeded)
    if args.sql_only:
        print(sql)
    else:
        run_sql(args.db_container or backend_db_container(), sql)
    print(f'Seeded {len(seeded)} users (seed.*@{EMAIL_DOMAIN}). Remove them with --remove.', file=sys.stderr)


if __name__ == '__main__':
    main()
