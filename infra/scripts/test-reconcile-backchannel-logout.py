import copy
import importlib.util
import json
from pathlib import Path
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).parent))
spec = importlib.util.spec_from_file_location(
    'backchannel_logout', Path(__file__).with_name('reconcile-backchannel-logout.py'))
bcl = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bcl)

URL = 'https://clims.example.org/api/v1/auth/sso/backchannel-logout'


class FakeKeycloak:
    def __init__(self, clients):
        self.clients = {c['clientId']: copy.deepcopy(c) for c in clients}
        self.writes = []

    def by_id(self, cid):
        return next(c for c in self.clients.values() if c['id'] == cid)

    def get(self, path):
        if path.startswith('/clients?clientId='):
            name = path.split('=', 1)[1]
            return [copy.deepcopy(self.clients[name])] if name in self.clients else []
        return copy.deepcopy(self.by_id(path.split('/')[2]))

    def request(self, method, path, body=None):
        self.writes.append((method, path))
        assert method == 'PUT'
        self.clients[body['clientId']] = copy.deepcopy(body)


def client(name, **extra):
    return {'id': name + '-uuid', 'clientId': name, 'standardFlowEnabled': True, 'enabled': True,
            'secret': 'never-printed', 'attributes': {'pkce.code.challenge.method': 'S256'}, **extra}


class Plan(unittest.TestCase):
    def test_sets_ready_clients_and_keeps_other_attributes(self):
        api = FakeKeycloak([client('clims')])
        plan = bcl.build_plan(api, [('clims', URL)], check=lambda url: 400)
        self.assertEqual([(e['clientId'], e['action']) for e in plan], [('clims', 'set')])
        bcl.apply_plan(api, plan)
        attrs = api.clients['clims']['attributes']
        self.assertEqual(attrs['backchannel.logout.url'], URL)
        self.assertEqual(attrs['backchannel.logout.session.required'], 'true')
        self.assertEqual(attrs['backchannel.logout.revoke.offline.tokens'], 'false')
        self.assertEqual(attrs['pkce.code.challenge.method'], 'S256')
        self.assertTrue(api.clients['clims']['enabled'])
        self.assertEqual(bcl.build_plan(api, [('clims', URL)], check=lambda url: 400)[0]['action'], 'none')

    def test_skips_endpoints_that_cannot_end_sessions(self):
        for status in (404, 503, 200, None):
            api = FakeKeycloak([client('poesgo')])
            plan = bcl.build_plan(api, [('poesgo', URL)], check=lambda url, s=status: s)
            self.assertEqual(plan[0]['action'], 'skip', status)
            bcl.apply_plan(api, plan)
            self.assertEqual(api.writes, [])

    def test_skips_missing_and_service_clients(self):
        api = FakeKeycloak([client('sync', standardFlowEnabled=False)])
        plan = bcl.build_plan(api, [('missing', URL), ('sync', URL)], check=lambda url: 400)
        self.assertEqual([e['action'] for e in plan], ['skip', 'skip'])

    def test_does_not_probe_when_already_set(self):
        api = FakeKeycloak([client('clims', attributes=bcl.wanted(URL))])
        calls = []
        bcl.build_plan(api, [('clims', URL)], check=lambda url: calls.append(url) or 400)
        self.assertEqual(calls, [])


class Specs(unittest.TestCase):
    def write(self, folder, name, data):
        path = Path(folder) / name
        path.write_text(json.dumps(data))
        return path

    def test_reads_only_drafts_with_urls_and_checks_them(self):
        with tempfile.TemporaryDirectory() as folder:
            a = self.write(folder, 'a.json', {'clientId': 'a', 'environment': 'production', 'backchannelLogoutUrl': URL})
            b = self.write(folder, 'b.json', {'clientId': 'b', 'environment': 'production'})
            self.assertEqual(bcl.load_specs('production', [a, b]), [('a', URL)])
            wrong = self.write(folder, 'c.json', {'clientId': 'c', 'environment': 'test', 'backchannelLogoutUrl': URL})
            with self.assertRaises(ValueError):
                bcl.load_specs('production', [wrong])
            plain = self.write(folder, 'd.json', {'clientId': 'd', 'environment': 'production', 'backchannelLogoutUrl': 'http://x.example.org/l'})
            with self.assertRaises(ValueError):
                bcl.load_specs('production', [plain])

    def test_production_drafts_name_https_urls(self):
        specs = dict(bcl.load_specs('production'))
        for name in ('clims', 'clims-portal', 'poesgo', 'digital-timesheets'):
            self.assertIn(name, specs)


if __name__ == '__main__':
    unittest.main()
