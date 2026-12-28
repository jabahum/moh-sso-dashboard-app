#!/usr/bin/env python3
"""Set up the platform API in the local dev realm for testing the platform client.

Local only: it refuses any Keycloak or portal that is not on this machine. It
configures what docs/integrations/platform-api.md asks an operator to set up,
for the dev realm and the applications named with --apps (default clims and
poesgo, both already registered in the portal):

  * the capability client scopes from the platform scope catalogue;
  * a platform-audience client scope that adds the platform audience;
  * the portal's introspection client (PLATFORM_AUTH_CLIENT_ID / _SECRET);
  * Keycloak's standard basic scope (sub in introspection) when the realm lacks it;
  * on each application's interactive client: the basic, roles and platform-audience
    scopes by default and identity:read as an optional scope, so a person's
    access token can be sent to the portal's access check;
  * a machine client <app>-platform per application, bound to it in the portal
    with identity:read, notifications:read and notifications:write;
  * a test user holding every application's access role.

Generated values are written, never printed, to .local-platform/ (owner-only
files) and the introspection client is written into infra/env/dev.env. Restart
the dashboard backend afterwards so it reads them.

  python3 infra/scripts/local-platform-api.py            # show what would change
  python3 infra/scripts/local-platform-api.py --apply    # make the changes

Re-running is safe: existing clients, scopes and the test user are reused and
their secrets kept, so env files already handed to CLIMS or POES stay valid.
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import urllib.parse

ROOT = Path(__file__).resolve().parents[2]
STATE = ROOT / '.local-platform'
DEV_ENV = ROOT / 'infra/env/dev.env'
INTROSPECTOR = 'platform-introspector'
AUDIENCE_SCOPE = 'platform-audience'
MACHINE_SCOPES = ['identity:read', 'notifications:read', 'notifications:write']
TEST_USER = 'platform.test'
LOOPBACK = {'localhost', '127.0.0.1', '::1'}
CLIENT_ID = re.compile(r'^[a-z][a-z0-9-]{1,62}$')


def load_module(name, file):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(file))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


transport = load_module('keycloak_defaults', 'reconcile-keycloak-user-defaults.py')
scope_catalogue = load_module('platform_scopes', 'reconcile-platform-scopes.py')
quote = transport.quote


def read_env(path):
    env = {}
    for line in path.read_text().splitlines():
        if '=' in line and not line.lstrip().startswith('#'):
            key, value = line.split('=', 1)
            env[key.strip()] = value.strip().strip('"').strip("'")
    return env


def require_loopback(url, what):
    host = urllib.parse.urlparse(url).hostname
    if host not in LOOPBACK:
        raise SystemExit(f'{what} must be on this machine (got host {host!r}); this script is for local testing only')


def private_write(path, content):
    path.parent.mkdir(parents=True, exist_ok=True)
    descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    os.fchmod(descriptor, 0o600)
    with os.fdopen(descriptor, 'w') as output:
        output.write(content)


def set_env_values(path, values):
    """Replace KEY=... lines in an env file, appending keys it lacks, keeping everything else."""
    lines = path.read_text().splitlines()
    remaining = dict(values)
    for index, line in enumerate(lines):
        key = line.split('=', 1)[0].strip()
        if '=' in line and not line.lstrip().startswith('#') and key in remaining:
            lines[index] = f'{key}={remaining.pop(key)}'
    lines += [f'{key}={value}' for key, value in remaining.items()]
    path.write_text('\n'.join(lines) + '\n')


class Setup:
    def __init__(self, api, apply):
        self.api, self.apply, self.changes = api, apply, []

    def change(self, description, method, path, body=None):
        self.changes.append(description)
        if self.apply:
            return self.api.request(method, path, body)
        return None

    def client(self, client_id):
        found = self.api.get('/clients?clientId=' + quote(client_id))
        return found[0] if found else None

    def scope_ids(self):
        return {scope['name']: scope['id'] for scope in self.api.get('/client-scopes')}

    def capability_scopes(self):
        plan = scope_catalogue.build_plan(self.api, scope_catalogue.load_catalogue())
        for action, name, *_ in plan:
            self.changes.append(f'{action} {name}')
        if self.apply and plan:
            scope_catalogue.apply_plan(self.api, plan)

    def audience_scope(self, audience):
        if AUDIENCE_SCOPE in self.scope_ids():
            return
        self.change(f'create client scope {AUDIENCE_SCOPE} (audience {audience})', 'POST', '/client-scopes', {
            'name': AUDIENCE_SCOPE, 'protocol': 'openid-connect',
            'description': 'Adds the platform API audience to access tokens',
            'attributes': {'include.in.token.scope': 'false', 'display.on.consent.screen': 'false'},
            'protocolMappers': [{
                'name': 'platform audience', 'protocol': 'openid-connect', 'protocolMapper': 'oidc-audience-mapper',
                'config': {'included.custom.audience': audience, 'access.token.claim': 'true',
                           'id.token.claim': 'false', 'introspection.token.claim': 'true'},
            }],
        })

    def basic_scope(self):
        """Keycloak's standard basic scope: without its subject mapper, introspection omits sub and
        the portal refuses the token. Realms imported before Keycloak 25 lack it."""
        if 'basic' in self.scope_ids():
            return
        self.change('create client scope basic (sub in tokens and introspection)', 'POST', '/client-scopes', {
            'name': 'basic', 'protocol': 'openid-connect',
            'description': 'OpenID Connect scope for adding all basic claims to the token',
            'attributes': {'include.in.token.scope': 'false', 'display.on.consent.screen': 'false'},
            'protocolMappers': [
                {'name': 'sub', 'protocol': 'openid-connect', 'protocolMapper': 'oidc-sub-mapper',
                 'config': {'access.token.claim': 'true', 'introspection.token.claim': 'true'}},
                {'name': 'auth_time', 'protocol': 'openid-connect', 'protocolMapper': 'oidc-usersessionmodel-note-mapper',
                 'config': {'user.session.note': 'AUTH_TIME', 'claim.name': 'auth_time', 'jsonType.label': 'long',
                            'id.token.claim': 'true', 'access.token.claim': 'true', 'introspection.token.claim': 'true'}},
            ],
        })

    def service_client(self, client_id, description):
        """Create a confidential client with only service accounts enabled, or reuse it."""
        current = self.client(client_id)
        if current:
            if not current.get('serviceAccountsEnabled') or current.get('publicClient'):
                raise SystemExit(f'{client_id} exists but is not a confidential service-account client; fix it by hand')
            return current
        self.change(f'create service client {client_id}', 'POST', '/clients', {
            'clientId': client_id, 'name': client_id, 'description': description, 'protocol': 'openid-connect',
            'enabled': True, 'publicClient': False, 'serviceAccountsEnabled': True,
            'standardFlowEnabled': False, 'implicitFlowEnabled': False, 'directAccessGrantsEnabled': False,
            'secret': secrets.token_urlsafe(32),
        })
        return self.client(client_id) if self.apply else None

    def attach(self, client, defaults=(), optional=()):
        if client is None:
            for name in list(defaults) + list(optional):
                self.changes.append(f'attach {name} to the new client')
            return
        ids = self.scope_ids()
        base = '/clients/' + quote(client['id'])
        current_default = {s['name'] for s in self.api.get(base + '/default-client-scopes')}
        current_optional = {s['name'] for s in self.api.get(base + '/optional-client-scopes')}
        for kind, names, current in (('default', defaults, current_default), ('optional', optional, current_optional)):
            for name in names:
                if name in current_default | current_optional:
                    continue
                if name not in ids and not self.apply:
                    self.changes.append(f'attach {name} to {client["clientId"]} as {kind}')
                    continue
                self.change(f'attach {name} to {client["clientId"]} as {kind}', 'PUT',
                            f'{base}/{kind}-client-scopes/{quote(ids[name])}')

    def local_redirect(self, client, origin):
        """Allow the application's local portal sign-in callback on its interactive client."""
        callback = origin.rstrip('/') + '/api/v1/auth/sso/callback'
        uris = list(client.get('redirectUris') or [])
        if callback in uris:
            return
        updated = dict(client, redirectUris=uris + [callback])
        self.change(f'allow {callback} on {client["clientId"]}', 'PUT', '/clients/' + quote(client['id']), updated)

    def secret(self, client):
        if client is None:
            return '<generated on --apply>'
        return self.api.get('/clients/' + quote(client['id']) + '/client-secret')['value']

    def service_subject(self, client):
        if client is None:
            return None
        return self.api.get('/clients/' + quote(client['id']) + '/service-account-user')['id']

    def test_user(self, apps):
        """Create the test user (or reuse it) and grant every app's access role and the portal's user role."""
        found = self.api.get('/users?exact=true&username=' + quote(TEST_USER))
        password = None
        if not found:
            password = secrets.token_urlsafe(18)
            self.change(f'create test user {TEST_USER}', 'POST', '/users', {
                'username': TEST_USER, 'enabled': True, 'emailVerified': True,
                'email': TEST_USER + '@example.org', 'firstName': 'Platform', 'lastName': 'Test',
                'credentials': [{'type': 'password', 'value': password, 'temporary': False}],
            })
            found = self.api.get('/users?exact=true&username=' + quote(TEST_USER)) if self.apply else []
        user = found[0] if found else None
        realm_role = next((r for r in self.api.get('/roles') if r['name'] == 'user'), None)
        if realm_role and (user is None or 'user' not in {r['name'] for r in self.api.get(f'/users/{quote(user["id"])}/role-mappings/realm')}):
            self.change(f'grant realm role user to {TEST_USER}', 'POST',
                        f'/users/{quote(user["id"]) if user else "-"}/role-mappings/realm', [realm_role])
        for app in apps:
            client = self.client(app)
            role = next((r for r in self.api.get(f'/clients/{quote(client["id"])}/roles') if r['name'] == app + '_access'), None)
            if role is None:
                raise SystemExit(f'{app} has no {app}_access client role in Keycloak')
            held = set() if user is None else {
                r['name'] for r in self.api.get(f'/users/{quote(user["id"])}/role-mappings/clients/{quote(client["id"])}')}
            if role['name'] not in held:
                self.change(f'grant {app} role {role["name"]} to {TEST_USER}', 'POST',
                            f'/users/{quote(user["id"]) if user else "-"}/role-mappings/clients/{quote(client["id"])}', [role])
        return user, password


def bind_identities(container, database, db_user, bindings, apply):
    """Record each machine client's binding in the portal, as the admin API would."""
    statements = []
    for app, client_id, subject in bindings:
        if not CLIENT_ID.match(app) or not CLIENT_ID.match(client_id) or not re.match(r'^[0-9a-f-]{36}$', subject or ''):
            raise SystemExit(f'refusing to bind unexpected values for {app}')
        scopes = '{' + ','.join(MACHINE_SCOPES) + '}'
        statements.append(
            "INSERT INTO ihp_application_identities (application_client_id, oauth_client_id, subject, scopes, enabled) "
            f"VALUES ('{app}', '{client_id}', '{subject}', '{scopes}', true) "
            "ON CONFLICT (oauth_client_id) DO UPDATE SET subject = EXCLUDED.subject, scopes = EXCLUDED.scopes, "
            "enabled = true, updated_at = now();")
    if apply and statements:
        sql = '\\set ON_ERROR_STOP on\nBEGIN;\n' + '\n'.join(statements) + '\nCOMMIT;\n'
        subprocess.run(['docker', 'exec', '-i', container, 'psql', '-q', '-U', db_user, '-d', database],
                       input=sql, text=True, check=True, stdout=subprocess.DEVNULL)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--apply', action='store_true', help='make the changes (default: show them)')
    parser.add_argument('--apps', default='clims,poesgo', help='registered applications to set up (default: clims,poesgo)')
    parser.add_argument('--keycloak', default='http://localhost:8081', help='Keycloak admin base URL on this machine')
    parser.add_argument('--issuer', default='https://localhost:8443/realms/moh-realm',
                        help='realm issuer the tokens carry (default: the local HTTPS issuer)')
    parser.add_argument('--portal', default='http://localhost:9000', help='portal origin for the generated env files')
    parser.add_argument('--db-container', default='moh-sso-dashboard-dev-backend-db-1')
    parser.add_argument('--app-origin', action='append', default=[], metavar='APP=ORIGIN',
                        help='local origin of an application backend, e.g. clims=http://localhost:8080; allows its '
                             'portal sign-in callback and writes its OIDC_* settings (repeatable)')
    parser.add_argument('--env-file', type=Path, default=DEV_ENV, help='dashboard dev env file (default: infra/env/dev.env)')
    parser.add_argument('--state-dir', type=Path, default=STATE, help='where to write the env files (default: .local-platform)')
    args = parser.parse_args()
    dev_env, state = args.env_file.resolve(), args.state_dir.resolve()

    require_loopback(args.keycloak, 'Keycloak')
    require_loopback(args.issuer, 'The issuer')
    require_loopback(args.portal, 'The portal')
    apps = [app.strip() for app in args.apps.split(',') if app.strip()]
    if not apps or not all(CLIENT_ID.match(app) for app in apps):
        raise SystemExit('--apps must list application client IDs')
    origins = {}
    for item in args.app_origin:
        app, _, origin = item.partition('=')
        if app not in apps or not origin:
            raise SystemExit(f'--app-origin {item!r} must be APP=ORIGIN for one of --apps')
        require_loopback(origin, f'The {app} origin')
        origins[app] = origin.rstrip('/')

    env = read_env(dev_env)
    env['KEYCLOAK_INTERNAL_URL'] = args.keycloak
    audience = env.get('PLATFORM_AUTH_AUDIENCE') or 'moh-platform-api'
    setup = Setup(transport.Keycloak(env), args.apply)

    setup.capability_scopes()
    setup.audience_scope(audience)
    setup.basic_scope()
    introspector = setup.service_client(INTROSPECTOR, 'Portal platform API token introspection')
    bindings, app_env = [], {}
    for app in apps:
        interactive = setup.client(app)
        if interactive is None:
            raise SystemExit(f'Keycloak has no {app} client; register the application first')
        setup.attach(interactive, defaults=['basic', 'roles', AUDIENCE_SCOPE], optional=['identity:read'])
        if app in origins:
            setup.local_redirect(interactive, origins[app])
        machine = setup.service_client(app + '-platform', f'{app} backend calls to the portal platform API')
        setup.attach(machine, defaults=['basic', 'profile', AUDIENCE_SCOPE], optional=MACHINE_SCOPES)
        bindings.append((app, app + '-platform', setup.service_subject(machine)))
        app_env[app] = (interactive, machine)
    user, password = setup.test_user(apps)

    print(('Applied' if args.apply else 'Would apply') + f' {len(setup.changes)} change(s):')
    for description in setup.changes:
        print('  - ' + description)
    if not args.apply:
        print('Bindings and env files are written with --apply.')
        return

    bind_identities(args.db_container, env.get('DB_NAME', 'sso_dashboard'), env.get('DB_USER', 'postgres'), bindings, True)
    token_url = args.issuer.rstrip('/') + '/protocol/openid-connect/token'
    introspector_secret = setup.secret(introspector)
    # Keep an existing event signing key: a new one changes every app's secret.
    event_key = env.get('PLATFORM_EVENT_SIGNING_KEY') or secrets.token_urlsafe(48)
    set_env_values(dev_env, {'PLATFORM_AUTH_CLIENT_ID': INTROSPECTOR, 'PLATFORM_AUTH_CLIENT_SECRET': introspector_secret,
                             'PLATFORM_AUTH_AUDIENCE': audience, 'PLATFORM_EVENT_SIGNING_KEY': event_key})
    private_write(state / 'portal.env', f'PLATFORM_AUTH_CLIENT_ID={INTROSPECTOR}\n'
                  f'PLATFORM_AUTH_CLIENT_SECRET={introspector_secret}\nPLATFORM_AUTH_AUDIENCE={audience}\n')
    for app, (interactive, machine) in app_env.items():
        oidc = [] if app not in origins else [
            '# Portal sign-in (OIDC_CLIENT_SECRET is the interactive client\'s current secret).',
            f'OIDC_ISSUER={args.issuer}',
            f'OIDC_CLIENT_ID={app}',
            f'OIDC_CLIENT_SECRET={setup.secret(interactive)}',
            f'OIDC_PUBLIC_ORIGIN={origins[app]}']
        private_write(state / f'{app}.env', '\n'.join(oidc + [
            '# The application backend: portal sign-in access check (PORTAL_ORIGIN) and,',
            '# for machine calls and the conformance suite, its bound machine client.',
            f'PORTAL_ORIGIN={args.portal}',
            f'PLATFORM_APPLICATION_ID={app}',
            f'PLATFORM_CLIENT_ID={app}-platform',
            f'PLATFORM_CLIENT_SECRET={setup.secret(machine)}',
            f'KEYCLOAK_TOKEN_URL={token_url}',
            f'PLATFORM_SCOPES={",".join(MACHINE_SCOPES)}', '']))
    if password:
        private_write(state / 'test-user.env', f'PLATFORM_TEST_USERNAME={TEST_USER}\nPLATFORM_TEST_PASSWORD={password}\n'
                      f'PLATFORM_TEST_SUBJECT={user["id"]}\n')
    elif not (state / 'test-user.env').exists():
        print(f'{TEST_USER} already existed; its password is not known. Reset it in Keycloak if you need to sign in.')
    print(f'Wrote {dev_env} (PLATFORM_AUTH_*) and {state}/'
          ' (portal.env, ' + ', '.join(f'{app}.env' for app in apps) + (', test-user.env' if password else '') + ').')
    print('Restart the dashboard backend so it reads PLATFORM_AUTH_*. No secrets were printed.')


if __name__ == '__main__':
    main()
