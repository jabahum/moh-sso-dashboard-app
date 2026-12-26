#!/usr/bin/env python3
"""Compose/environment contracts; Python 3, Docker Compose 2.24.4+ and jq."""
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import unittest

import cd_bundle
from cd_server import Server

ROOT = Path(__file__).resolve().parents[2]


def config(filename, env_file='infra/env/prod.env.example', **values):
    env = {key: value for key, value in os.environ.items()
           if key not in {'COMPOSE_PROFILES', 'COMPOSE_FILE', 'DEV_ENV_FILE', 'APP_BIND_ADDRESS'}}
    env.update(APP_ENV_FILE=str(ROOT / env_file), BACKEND_TAG='1.2.3', FRONTEND_TAG='sha-1234567')
    env.update(values)
    result = subprocess.run(['docker', 'compose', '--env-file', str(ROOT / env_file),
                             '-f', str(ROOT / filename), 'config', '--format', 'json'],
                            env=env, cwd=ROOT, text=True, capture_output=True)
    if result.returncode:
        raise AssertionError(result.stderr)
    return json.loads(result.stdout)


class ComposeTests(unittest.TestCase):
    def test_cd_bundle_resolves_all_production_modes_with_exact_image_digests(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            metadata = root / 'metadata'
            metadata.mkdir()
            commit = 'a' * 40
            images = {}
            for component in ('backend', 'frontend'):
                images[component] = {'repository': f'ghcr.io/example/portal-{component}',
                                     'digest': 'sha256:' + 'b' * 64, 'tag': 'sha-aaaaaaa',
                                     'version': '1.2.3', 'commit': commit}
                (metadata / f'{component}.json').write_text(json.dumps(images[component]))
            manifest = cd_bundle.package(metadata, root / 'bundle', commit, '1', '1')
            release = root / 'releases' / manifest['release_id']
            cd_bundle.extract(root / 'bundle/deployment.tar.gz', root / 'bundle/deployment.tar.gz.sha256', release)
            for mode in ('prod', 'remote', 'gateway', 'distribution'):
                configuration = root / 'deploy.json'
                trust = ROOT / 'infra/nginx/trusted-proxies.conf'
                remote_env = root / 'remote.env'
                remote_env.write_text('APP_BIND_ADDRESS=10.0.0.20\n')
                configuration.write_text(json.dumps({
                    'schema_version': 1, 'deploy_root': str(root), 'mode': mode,
                    'env_file': str(ROOT / 'infra/env/prod.env.example'),
                    'remote_env_file': str(remote_env),
                    'gateway_trusted_proxies_file': str(trust),
                    'secret_files': {}, 'verify_public_edge': False}))
                server = Server(configuration)
                record = server.candidate(release)
                model = json.loads(server.compose(record, 'config', '--format', 'json'))
                for component, image in images.items():
                    self.assertEqual(model['services'][component]['image'],
                                     f"{image['repository']}:{image['version']}@{image['digest']}")
                self.assertEqual(model['name'], 'moh-sso-distribution' if mode == 'distribution' else 'moh-sso-dashboard')
                if mode == 'distribution':
                    for component in images:
                        self.assertNotIn('build', model['services'][component])
                if mode in ('gateway', 'distribution'):
                    mounts = model['services']['nginx']['volumes']
                    self.assertEqual(next(v['source'] for v in mounts if v['target'] == '/etc/nginx/trusted-proxies.conf'), str(trust))
                cd_bundle.extract(root / 'bundle/deployment.tar.gz', root / 'bundle/deployment.tar.gz.sha256', release)

    def test_launcher_resolves_paths_from_outside_the_repository(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            fake = tmp / 'docker'
            fake.write_text('#!/usr/bin/env python3\nimport json,os,sys\n'
                            'print(json.dumps({"args":sys.argv[1:],"cwd":os.getcwd(),'
                            '"app":os.environ.get("APP_ENV_FILE"),"dev":os.environ.get("DEV_ENV_FILE")}))\n')
            fake.chmod(0o755)
            marker = tmp / 'must-not-exist'
            private_env = tmp / 'settings with spaces.env'
            private_env.write_text(f'BACKEND_TAG=1.2.3\nDONT_SOURCE=$(touch "{marker}")\n')
            remote_env = tmp / 'remote.env'
            remote_env.write_text('APP_BIND_ADDRESS=10.0.0.20\n')
            env = {**os.environ, 'PATH': str(tmp) + os.pathsep + os.environ['PATH'],
                   'ENV_FILE': str(private_env), 'REMOTE_ENV_FILE': str(remote_env)}
            for mode in ('prod', 'dev', 'gateway', 'remote', 'external', 'distribution'):
                result = subprocess.run(['sh', str(ROOT / 'infra/scripts/compose.sh'), mode, 'config', '--quiet'],
                                        cwd=tmp, env=env, text=True, capture_output=True, check=True)
                call = json.loads(result.stdout)
                self.assertEqual(call['cwd'], str(ROOT))
                self.assertEqual(call['args'][-2:], ['config', '--quiet'])
                self.assertEqual(call['args'][call['args'].index('--env-file') + 1], str(private_env))
                if mode == 'remote':
                    self.assertEqual(call['args'].count('--env-file'), 2)
                self.assertEqual(call['dev' if mode in ('dev', 'external') else 'app'], str(private_env))
            self.assertFalse(marker.exists(), 'Environment files must never execute as shell code')

    def test_remote_mode_reads_the_bind_address_from_the_production_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            fake = tmp / 'docker'
            fake.write_text('#!/usr/bin/env python3\nimport json,sys\nprint(json.dumps(sys.argv[1:]))\n')
            fake.chmod(0o755)
            settings = tmp / 'prod.env'
            env = {**os.environ, 'PATH': str(tmp) + os.pathsep + os.environ['PATH'], 'ENV_FILE': str(settings)}
            env.pop('REMOTE_ENV_FILE', None)
            run = lambda: subprocess.run(['sh', str(ROOT / 'infra/scripts/compose.sh'), 'remote', 'config', '--quiet'],
                                         cwd=tmp, env=env, text=True, capture_output=True)
            for loopback in ('APP_BIND_ADDRESS=127.0.0.1\n', 'OTHER=1\n'):
                settings.write_text(loopback)
                result = run()
                self.assertEqual(result.returncode, 2)
                self.assertIn("private IP", result.stderr)
            settings.write_text('APP_BIND_ADDRESS=10.0.0.20\n')
            result = run()
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(json.loads(result.stdout).count('--env-file'), 1)

    def test_local_https_switch_adds_the_override_only_in_dev(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            fake = tmp / 'docker'
            fake.write_text('#!/usr/bin/env python3\nimport json,sys\nprint(json.dumps(sys.argv[1:]))\n')
            fake.chmod(0o755)
            certs = tmp / 'certs'
            base = {**os.environ, 'PATH': str(tmp) + os.pathsep + os.environ['PATH'],
                    'LOCAL_HTTPS_DIR': str(certs)}
            base.pop('ENV_FILE', None)

            def run(mode, **values):
                return subprocess.run(['sh', str(ROOT / 'infra/scripts/compose.sh'), mode, 'config', '--quiet'],
                                      cwd=ROOT, env={**base, **values}, text=True, capture_output=True)

            override = 'infra/compose/local-https/dashboard.override.yml'
            for off in ({}, {'LOCAL_HTTPS': '0'}):
                result = run('dev', **off)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertNotIn(override, json.loads(result.stdout))
            missing = run('dev', LOCAL_HTTPS='1')
            self.assertEqual(missing.returncode, 2)
            self.assertIn('make dev-https-setup', missing.stderr)
            certs.mkdir()
            for name in ('leaf.crt', 'leaf.key', 'poes.crt', 'poes.key', 'bundle.pem', 'clims-tls.Caddyfile'):
                (certs / name).write_text('fixture')
            result = run('dev', LOCAL_HTTPS='1')
            self.assertEqual(result.returncode, 0, result.stderr)
            args = json.loads(result.stdout)
            self.assertEqual(args[args.index(override) - 1], '-f')
            self.assertEqual(args[-2:], ['config', '--quiet'])
            for mode in ('prod', 'external'):
                refused = run(mode, LOCAL_HTTPS='1', ENV_FILE=str(ROOT / 'infra/env/dev.env.example'))
                self.assertEqual(refused.returncode, 2, mode)
                self.assertIn('only to the dev mode', refused.stderr)

    def test_local_https_override_moves_the_dev_issuer_to_https(self):
        with tempfile.TemporaryDirectory() as certs:
            env = {key: value for key, value in os.environ.items()
                   if key not in {'COMPOSE_PROFILES', 'COMPOSE_FILE', 'DEV_ENV_FILE', 'APP_BIND_ADDRESS'}}
            env.update(DEV_ENV_FILE=str(ROOT / 'infra/env/dev.env.example'), LOCAL_HTTPS_DIR=certs)
            result = subprocess.run(['docker', 'compose', '--env-file', str(ROOT / 'infra/env/dev.env.example'),
                                     '-f', str(ROOT / 'infra/compose/docker-compose.dev.yml'),
                                     '-f', str(ROOT / 'infra/compose/local-https/dashboard.override.yml'),
                                     'config', '--format', 'json'],
                                    env=env, cwd=ROOT, text=True, capture_output=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            services = json.loads(result.stdout)['services']
        self.assertEqual(services['keycloak']['environment']['KC_HOSTNAME'], 'https://localhost:8443')
        self.assertTrue(any(p['target'] == 8443 and p.get('host_ip') == '127.0.0.1'
                            for p in services['keycloak']['ports']))
        backend = services['backend']['environment']
        for key in ('KEYCLOAK_EXTERNAL_URL', 'KEYCLOAK_INTERNAL_URL', 'KEYCLOAK_BASE_URL'):
            self.assertTrue(backend[key].startswith('https://'), (key, backend[key]))
        self.assertEqual(backend['SSL_CERT_FILE'], '/dev-tls/bundle.pem')
        self.assertEqual(set(services['clims-tls']['networks']['sso_network']['aliases']),
                         {'clims.local.test', 'poes.local.test'})

    def test_relocated_build_and_bind_mount_paths_exist(self):
        model = config('infra/compose/docker-compose.dev.yml', 'infra/env/dev.env.example')
        for service in model['services'].values():
            if 'build' in service:
                context = Path(service['build']['context'])
                self.assertEqual(context, ROOT)
                self.assertTrue((context / service['build']['dockerfile']).is_file())
            for volume in service.get('volumes', []):
                if volume['type'] == 'bind':
                    self.assertTrue(Path(volume['source']).exists(), volume['source'])
        self.assertFalse((ROOT / 'docker-compose.yml').exists())
        self.assertTrue((ROOT / '.dockerignore').is_file())

    def test_production_entry_points_match(self):
        default, prod = config('infra/compose/docker-compose.yml'), config('infra/compose/docker-compose.prod.yml')
        for field in ('name', 'services', 'networks', 'volumes', 'secrets'):
            self.assertEqual(default[field], prod[field], field)

    def test_distribution_builds_pinned_images_and_preserves_runtime_contracts(self):
        model = config('infra/compose/docker-compose.distribution.yml',
                       DISTRIBUTION_TAG='0.1.0-fixture', DISTRIBUTION_COMMIT='a' * 40)
        self.assertEqual(model['name'], 'moh-sso-distribution')
        services = model['services']
        for name, dockerfile in [('backend', 'backend/Dockerfile'),
                                 ('frontend', 'frontend/Dockerfile.npm-modules')]:
            service = services[name]
            self.assertEqual(service['image'], f'moh-sso-distribution-{name}:0.1.0-fixture')
            self.assertEqual(Path(service['build']['context']), ROOT)
            self.assertEqual(service['build']['dockerfile'], 'infra/docker/' + dockerfile)
            self.assertEqual(service['build']['args']['COMMIT'], 'a' * 40)
            self.assertFalse(service.get('ports'))
        for service in services.values():
            self.assertNotIn('container_name', service)
            self.assertIn('healthcheck', service)
        api, database = services['backend'], services['observatory-db']
        self.assertEqual(api['environment']['OBSERVATORY_DB_HOST'], 'observatory-db')
        self.assertEqual(api['environment']['OBSERVATORY_DB_NAME'], database['environment']['POSTGRES_DB'])
        self.assertEqual(api['environment']['OBSERVATORY_DB_PASSWORD_FILE'], database['environment']['POSTGRES_PASSWORD_FILE'])
        self.assertEqual(api['depends_on']['observatory-db']['condition'], 'service_healthy')
        self.assertEqual(len(api['secrets']), 4)
        self.assertEqual(database['volumes'][0]['source'], 'observatory_data')
        self.assertEqual(api['stop_grace_period'], '1m0s')
        self.assertTrue(api['init'])
        self.assertNotIn('ports', database)
        self.assertNotIn('keycloak', services)

    def test_all_application_envs_reach_backend_and_frontend_is_public_only(self):
        for filename, example in [('infra/compose/docker-compose.yml', 'infra/env/prod.env.example'),
                                  ('infra/compose/docker-compose.dev.yml', 'infra/env/dev.env.example')]:
            services = config(filename, example)['services']
            declared = set(re.findall(r'^([A-Z][A-Z0-9_]+)=', (ROOT / example).read_text(), re.M))
            backend = services['backend']['environment']
            self.assertTrue(declared <= backend.keys(), sorted(declared - backend.keys()))
            frontend = services['frontend']['environment']
            self.assertFalse(any(key.endswith(('PASSWORD', 'SECRET', 'TOKEN', 'KEY')) for key in frontend))
            self.assertNotIn('DB_USER', frontend)
        # Application config fields must appear in both examples; Keycloak container
        # infrastructure belongs only to development because production uses an IdP.
        fields = set(re.findall(r'mapstructure:"([A-Z][A-Z0-9_]+)"', (ROOT / 'backend/internal/config/config.go').read_text()))
        infrastructure = {'KEYCLOAK_VERSION', 'KEYCLOAK_DB', 'KEYCLOAK_DB_NAME', 'KEYCLOAK_DB_USER',
                          'KEYCLOAK_DB_PASSWORD', 'KEYCLOAK_ADMIN', 'KEYCLOAK_ADMIN_PASSWORD', 'KEYCLOAK_HOSTNAME'}
        for example in ('infra/env/prod.env.example', 'infra/env/dev.env.example'):
            declared = set(re.findall(r'^([A-Z][A-Z0-9_]+)=', (ROOT / example).read_text(), re.M))
            self.assertFalse(fields - infrastructure - declared, (example, fields - infrastructure - declared))

    def test_disabled_modules_reach_only_backend(self):
        for filename, example in [('infra/compose/docker-compose.yml', 'infra/env/prod.env.example'),
                                  ('infra/compose/docker-compose.dev.yml', 'infra/env/dev.env.example')]:
            with self.subTest(compose=filename), tempfile.TemporaryDirectory() as tmp:
                env_file = Path(tmp) / 'application.env'
                env_file.write_text((ROOT / example).read_text().replace(
                    '\nDISABLED_MODULES=\n', '\nDISABLED_MODULES=metrics\n'))
                services = config(filename, str(env_file), DEV_ENV_FILE=str(env_file))['services']
                self.assertEqual(services['backend']['environment']['DISABLED_MODULES'], 'metrics')
                self.assertNotIn('DISABLED_MODULES', services['frontend']['environment'])

    def test_production_database_redis_secrets_and_remote_binding(self):
        services = config('infra/compose/docker-compose.prod.yml', DB_USER='custom_owner', DB_NAME='custom_database',
                          REDIS_PASSWORD='fixture-password', APP_BIND_ADDRESS='10.0.0.20')['services']
        db = services['backend-db']['environment']
        api = services['backend']['environment']
        self.assertEqual(db['POSTGRES_USER'], api['DB_USER'])
        self.assertEqual(db['POSTGRES_DB'], api['DB_NAME'])
        self.assertEqual(db['POSTGRES_PASSWORD_FILE'], api['DB_PASSWORD_FILE'])
        self.assertEqual(services['redis']['environment']['REDIS_PASSWORD'], api['REDIS_PASSWORD'])
        self.assertEqual(api['ENVIRONMENT'], 'production')
        self.assertEqual(api['DEV_AUTH_BYPASS'], 'false')
        self.assertEqual(len(services['backend']['secrets']), 3)
        for name in ('frontend', 'backend'):
            self.assertEqual(services[name]['ports'][0]['host_ip'], '10.0.0.20')
        for name in ('redis', 'backend-db'):
            self.assertNotIn('ports', services[name])
        gateway = config('infra/compose/docker-compose-nginx.yml')['services']
        for name in ('frontend', 'backend'):
            self.assertFalse(gateway[name].get('ports'))
        for name in ('backend', 'frontend', 'redis', 'backend-db'):
            expected = config('infra/compose/docker-compose.yml')['services'][name]
            for field in ('environment', 'healthcheck', 'volumes', 'secrets'):
                self.assertEqual(gateway[name].get(field), expected.get(field), (name, field))

    def test_dev_realm_accepts_the_post_logout_redirect_the_backend_sends(self):
        # The backend trims FRONTEND_BASE_URL (config.go) and sends it as
        # post_logout_redirect_uri; Keycloak matches it exactly, so a mismatch
        # strands users on "Invalid redirect uri" instead of the portal.
        frontend = config('infra/compose/docker-compose.dev.yml', 'infra/env/dev.env.example')[
            'services']['backend']['environment']['FRONTEND_BASE_URL']
        realm = json.loads((ROOT / 'infra/keycloak/realm-export.json').read_text())
        client = next(c for c in realm['clients'] if c['clientId'] == 'dashboard-web')
        allowed = client['attributes']['post.logout.redirect.uris'].split('##')
        self.assertIn(frontend.rstrip('/'), allowed)
        # The portal is plain HTTP in dev; HSTS from https://localhost:8443
        # would upgrade every localhost port and break the redirect.
        self.assertEqual(realm['browserSecurityHeaders']['strictTransportSecurity'], 'max-age=0')
        prod = json.loads((ROOT / 'infra/keycloak/realm-export-prod.json').read_text())
        self.assertNotEqual((prod.get('browserSecurityHeaders') or {}).get('strictTransportSecurity'), 'max-age=0')

    def test_development_topology_and_new_module_ports(self):
        model = config('infra/compose/docker-compose.dev.yml', 'infra/env/dev.env.example')
        self.assertEqual(model['name'], 'moh-sso-dashboard-dev')
        self.assertFalse(model['networks']['sso_network'].get('external'))
        services = model['services']
        backend = services['backend']
        self.assertEqual(backend['environment']['DWH_HOST'], 'remote-postgres')
        self.assertEqual(backend['environment']['SMTP_HOST'], 'mailhog')
        self.assertEqual(backend['environment']['ENVIRONMENT'], 'development')
        for name in ('backend-db', 'remote-postgres', 'observatory-db', 'redis', 'keycloak'):
            self.assertEqual(backend['depends_on'][name]['condition'], 'service_healthy')
        published = {int(port['published']) for port in services['frontend']['ports']}
        self.assertTrue({3000, *range(4101, 4116)} <= published)
        for service in services.values():
            for port in service.get('ports', []):
                self.assertEqual(port['host_ip'], '127.0.0.1')

    def test_observatory_is_in_main_development_stack(self):
        for values in ({}, {'OBSERVATORY_DB_PASSWORD': 'canonical-fixture'}):
            model = config('infra/compose/docker-compose.dev.yml', 'infra/env/dev.env.example', **values)
            db = model['services']['observatory-db']
            api = model['services']['backend']
            self.assertEqual(api['environment']['OBSERVATORY_DB_HOST'], 'observatory-db')
            for pg, app in [('USER', 'USER'), ('DB', 'NAME'), ('PASSWORD', 'PASSWORD')]:
                self.assertEqual(db['environment']['POSTGRES_' + pg],
                                 api['environment']['OBSERVATORY_DB_' + app])
            self.assertEqual(db['environment']['POSTGRES_DB'], 'observatory')
            self.assertEqual(set(db['networks']), set(api['networks']))
            self.assertEqual(db['volumes'][0]['source'], 'observatory_data')
            expected = values.get('OBSERVATORY_DB_PASSWORD', 'dev_observatory_only')
            self.assertEqual(db['environment']['POSTGRES_PASSWORD'], expected)

    def test_user_development_env_wins_over_fallback(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'dev.env'
            path.write_text('NOTIFICATION_DELIVERY_BATCH_SIZE=57\nSMTP_SEND_TIMEOUT=29s\nKEYCLOAK_REALM=moh-dev\n')
            model = config('infra/compose/docker-compose.dev.yml', 'infra/env/dev.env.example', DEV_ENV_FILE=str(path))
            env = model['services']['backend']['environment']
            self.assertEqual(env['NOTIFICATION_DELIVERY_BATCH_SIZE'], '57')
            self.assertEqual(env['SMTP_SEND_TIMEOUT'], '29s')
            self.assertEqual(env['KEYCLOAK_REALM'], 'moh-dev')

    def test_external_keycloak_mode_has_no_local_idp_dependency(self):
        model = config('infra/compose/docker-compose-without-keycloak.yml', 'infra/env/dev.env.example',
                       DEV_ENV_FILE=str(ROOT / 'infra/env/dev.env.example'),
                       KEYCLOAK_INTERNAL_URL='https://identity.example.org',
                       KEYCLOAK_BASE_URL='https://identity.example.org',
                       KEYCLOAK_EXTERNAL_URL='https://identity.example.org', KEYCLOAK_REALM='external',
                       KEYCLOAK_ADMIN_CLIENT_ID='external-admin', KEYCLOAK_ADMIN_CLIENT_SECRET='fixture-admin',
                       KEYCLOAK_WEB_CLIENT_ID='external-web', KEYCLOAK_WEB_CLIENT_SECRET='fixture-web')
        backend = model['services']['backend']
        self.assertNotIn('keycloak', backend['depends_on'])
        self.assertEqual(backend['environment']['KEYCLOAK_REALM'], 'external')
        self.assertNotIn('keycloak', model['services'])
        self.assertNotIn('keycloak-db', model['services'])

    def test_file_secrets_override_placeholders_and_fail_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'password'
            path.write_text('fixture-secret-with-$-and-quotes"\n')
            env = {**os.environ, 'DB_PASSWORD': 'placeholder', 'DB_PASSWORD_FILE': str(path)}
            entrypoint = ROOT / 'infra/docker/backend/entrypoint.sh'
            result = subprocess.run(['sh', str(entrypoint), 'sh', '-ec',
                                     'test "$DB_PASSWORD" = \'fixture-secret-with-$-and-quotes"\''], env=env, capture_output=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(result.stdout, b'')
            for value in (None, ''):
                if value is None:
                    path.unlink()
                else:
                    path.write_text(value)
                result = subprocess.run(['sh', str(entrypoint), 'true'], env=env, capture_output=True)
                self.assertNotEqual(result.returncode, 0)
                self.assertNotIn(b'fixture-secret', result.stderr)

    def test_default_frontend_api_root_matches_runtime_image(self):
        model = config('infra/compose/docker-compose.yml', API_BASE_URL='')
        self.assertEqual(model['services']['frontend']['environment']['API_BASE_URL'], '/api')
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'config.js'
            env = dict(os.environ)
            env.pop('API_BASE_URL', None)
            subprocess.run(['sh', str(ROOT / 'infra/docker/frontend/40-runtime-config.sh'), str(path)],
                           env=env, check=True, capture_output=True)
            data = json.loads(path.read_text().split('window.__APP_CONFIG__ = ', 1)[1].rstrip().removesuffix(';'))
            self.assertEqual(data['API_BASE_URL'], '/api')

    def test_browser_config_is_escaped_and_excludes_backend_secrets(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'config.js'
            api = 'https://api.example.org/path?label="quoted"'
            env = {**os.environ, 'API_BASE_URL': api, 'DB_PASSWORD': 'never-publish',
                   'KEYCLOAK_WEB_CLIENT_SECRET': 'never-publish',
                   'FRONTEND_MICROFRONTEND_MODE': 'local', 'FRONTEND_SINGLE_SPA_ORCHESTRATION': 'false'}
            subprocess.run(['sh', str(ROOT / 'infra/docker/frontend/40-runtime-config.sh'), str(path)],
                           env=env, check=True, capture_output=True)
            text = path.read_text()
            data = json.loads(text.split('window.__APP_CONFIG__ = ', 1)[1].rstrip().removesuffix(';'))
            self.assertEqual(data['API_BASE_URL'], api)
            self.assertFalse(data['singleSpaOrchestration'])
            self.assertEqual(data['microfrontendMode'], 'local')
            self.assertNotIn('never-publish', text)


if __name__ == '__main__':
    unittest.main()
