import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location(
    'groups', Path(__file__).with_name('reconcile-keycloak-platform-groups.py'))
groups = importlib.util.module_from_spec(spec)
spec.loader.exec_module(groups)

POLICY = {'groups': [
    {'path': '/MOH/Portal Users', 'realmRole': 'user', 'members': 'all-human-accounts',
     'clientRoles': {'portal': ['access', 'basic']}},
    {'path': '/MOH/Platform Managers', 'realmRole': 'manager', 'members': 'realm-role',
     'clientRoles': {'portal': ['manage']}},
]}


def role(role_id, client=True):
    payload = {'id': role_id, 'name': role_id}
    if client:
        payload.update({'clientRole': True, 'containerId': 'portal-id'})
    return payload


class FakeKeycloak:
    """Portal Users exists with the manager's role mapped by mistake; Platform Managers and
    /MOH's other children are missing; one manager and one plain human; a service account
    that holds manager too."""

    def __init__(self):
        self.writes = []
        self.groups = {
            '/MOH': {'id': 'moh', 'children': []},
            '/MOH/Portal Users': {'id': 'portal-users', 'realm': [role('user-role', False)],
                                  'client': [role('access'), role('manage')], 'members': {'manager-human'}},
        }
        self.realm_roles = {'user': role('user-role', False), 'manager': role('manager-role', False)}

    def _group(self, path):
        for group_path, group in self.groups.items():
            if group['id'] == path:
                return group_path, group
        raise AssertionError('unknown group id ' + path)

    def get(self, path):
        if path == '/clients':
            return [{'id': 'portal-id', 'clientId': 'portal'},
                    {'id': 'worker-id', 'clientId': 'worker', 'serviceAccountsEnabled': True}]
        if path == '/clients/worker-id/service-account-user':
            return {'id': 'worker'}
        if path.startswith('/users?'):
            return [{'id': 'manager-human', 'username': 'a'}, {'id': 'plain-human', 'username': 'b'},
                    {'id': 'worker', 'username': 'service-account-worker'}]
        if path.startswith('/roles/') and '/users' in path:
            return [{'id': 'manager-human'}, {'id': 'worker'}] if path.startswith('/roles/manager/') else []
        if path.startswith('/roles/'):
            return self.realm_roles[path.split('/')[2]]
        if path.startswith('/clients/portal-id/roles/'):
            return role(path.rsplit('/', 1)[1])
        if path.startswith('/group-by-path/'):
            wanted = '/' + path[len('/group-by-path/'):].replace('%20', ' ')
            if wanted not in self.groups:
                raise RuntimeError('Keycloak request rejected (HTTP 404)')
            return {'id': self.groups[wanted]['id'], 'path': wanted}
        if path.startswith('/groups/') and path.endswith('/role-mappings'):
            _, group = self._group(path.split('/')[2])
            client = group.get('client', [])
            return {'realmMappings': group.get('realm', []),
                    'clientMappings': {'portal': {'id': 'portal-id', 'mappings': client}} if client else {}}
        if path.startswith('/groups/') and '/members' in path:
            _, group = self._group(path.split('/')[2])
            return [{'id': member} for member in sorted(group.get('members', set()))]
        raise AssertionError('unexpected endpoint: ' + path)

    def request(self, method, path, body):
        self.writes.append((method, path, body))
        parts = path.split('/')
        if method == 'POST' and path == '/groups/moh/children':
            new_path = '/MOH/' + body['name']
            self.groups[new_path] = {'id': 'new-' + str(len(self.groups)), 'realm': [], 'client': [], 'members': set()}
            return None
        if path.startswith('/groups/') and '/role-mappings/' in path:
            _, group = self._group(parts[2])
            key = 'realm' if parts[4] == 'realm' else 'client'
            ids = {item['id'] for item in body}
            if method == 'POST':
                group[key] = group[key] + [item for item in body if item['id'] not in {r['id'] for r in group[key]}]
            elif method == 'DELETE':
                group[key] = [item for item in group[key] if item['id'] not in ids]
            return None
        if method == 'PUT' and path.startswith('/users/') and '/groups/' in path:
            _, group = self._group(parts[4])
            group['members'].add(parts[2])
            return None
        raise AssertionError('unexpected mutation: %s %s' % (method, path))


class PlatformGroupTests(unittest.TestCase):
    def test_dry_run_plans_without_writing(self):
        api = FakeKeycloak()
        plan = groups.build_plan(api, POLICY)
        self.assertEqual(api.writes, [])
        portal, managers = plan['groups']
        self.assertFalse(portal['create'])
        self.assertEqual(portal['addMembers'], ['plain-human'])
        self.assertEqual([r['id'] for r in portal['addClientRoles']['portal-id']], ['basic'])
        self.assertEqual([r['id'] for r in portal['removeClientRoles']['portal-id']], ['manage'])
        self.assertTrue(managers['create'])
        # The service account holds manager but is never placed in a group.
        self.assertEqual(managers['addMembers'], ['manager-human'])
        summary = groups.summary(plan)
        self.assertEqual(summary['human_accounts'], 2)
        self.assertNotIn('manager-human', json.dumps(summary))

    def test_apply_adds_members_before_removing_roles_and_verifies(self):
        api = FakeKeycloak()
        plan = groups.build_plan(api, POLICY)
        with tempfile.TemporaryDirectory() as directory:
            backup = Path(directory) / 'before.json'
            groups.apply_plan(api, plan, backup)
            self.assertEqual(backup.stat().st_mode & 0o777, 0o600)
            saved = json.loads(backup.read_text())
            self.assertEqual([r['id'] for r in saved['groups'][0]['beforeClientRoles']['portal-id']],
                             ['access', 'manage'])
            with self.assertRaises(FileExistsError):
                groups.apply_plan(api, plan, backup)
        methods = [(method, path) for method, path, _ in api.writes]
        first_removal = next(i for i, (m, _) in enumerate(methods) if m == 'DELETE')
        last_member = max(i for i, (m, _) in enumerate(methods) if m == 'PUT')
        self.assertLess(last_member, first_removal)
        self.assertFalse(any('worker' in path for _, path in methods))
        self.assertFalse(any(m == 'DELETE' and '/groups/' in p and '/role-mappings' not in p
                             for m, p in methods), 'no membership is ever removed')
        again = groups.build_plan(api, POLICY)
        for group in again['groups']:
            self.assertFalse(group['create'])
            self.assertEqual(group['addMembers'], [])
            self.assertEqual(group['addClientRoles'], {})
            self.assertEqual(group['removeClientRoles'], {})

    def test_rejects_malformed_policy(self):
        for policy in ({}, {'groups': []}, {'groups': [{'path': 'MOH', 'realmRole': 'user',
                                                         'members': 'realm-role', 'clientRoles': {}}]},
                       {'groups': [dict(POLICY['groups'][0], members='everyone')]}):
            with self.assertRaises(ValueError):
                groups.build_plan(FakeKeycloak(), policy)


if __name__ == '__main__':
    unittest.main()
