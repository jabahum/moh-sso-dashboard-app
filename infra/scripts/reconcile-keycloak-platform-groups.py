#!/usr/bin/env python3
"""Align the three platform groups in Keycloak and place people in them.

The portal has three access tiers under /MOH: Portal Users (every human account),
Platform Managers (holders of the manager realm role) and Platform Administrators
(holders of the admin realm role). Keycloak owns group role mappings and membership,
so this tool:

1. creates any of the groups that is missing;
2. sets each group's realm and client role mappings to exactly its tier's roles;
3. adds human accounts to the groups their realm roles call for.

It never removes a member from a group and never changes a user's own role mappings.
Group roles that are not in the tier are removed only after the memberships are added,
so a manager keeps, through Portal Users, the baseline roles Platform Managers no longer
repeats. Service accounts are never added.

Dry-run by default. Credentials come from the existing KEYCLOAK_* environment (see
reconcile-keycloak-user-defaults.py). Generate --policy with
`moh-sso system-rbac platform-groups`. Only counts are printed: no credentials or user
identities. --apply needs --backup, a new private file that receives the plan, including
each group's role mappings before the change.
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path

_spec = importlib.util.spec_from_file_location(
    'user_defaults', Path(__file__).with_name('reconcile-keycloak-user-defaults.py'))
_defaults = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(_defaults)
Keycloak, pages, quote, role_payload = (
    _defaults.Keycloak, _defaults.pages, _defaults.quote, _defaults.role_payload)

MEMBER_RULES = {'all-human-accounts', 'realm-role'}


def validate_policy(policy):
    groups = policy.get('groups') if isinstance(policy, dict) else None
    if not isinstance(groups, list) or not groups:
        raise ValueError('Policy must contain a nonempty "groups" list')
    seen = set()
    for group in groups:
        path = group.get('path', '') if isinstance(group, dict) else ''
        parts = [part for part in path.split('/') if part]
        if not path.startswith('/') or len(parts) < 1 or path in seen:
            raise ValueError('Each group needs a unique absolute path')
        seen.add(path)
        if not isinstance(group.get('realmRole'), str) or not group['realmRole'].strip():
            raise ValueError('Each group needs a realm role')
        if group.get('members') not in MEMBER_RULES:
            raise ValueError('Unknown membership rule for ' + path)
        roles = group.get('clientRoles')
        if not isinstance(roles, dict) or any(
                not isinstance(names, list) or not names or
                any(not isinstance(name, str) or not name.strip() for name in names)
                for names in roles.values()):
            raise ValueError('Client roles must map client IDs to nonempty role-name lists')
    return groups


def find_group(api, path):
    """Return the group at path, or None when it does not exist."""
    try:
        return api.get('/group-by-path/' + '/'.join(quote(part) for part in path.split('/') if part))
    except RuntimeError as error:
        if 'HTTP 404' in str(error):
            return None
        raise


def human_and_service_ids(api, clients):
    service_ids = set()
    for client in clients:
        if client.get('serviceAccountsEnabled'):
            service_ids.add(api.get('/clients/' + quote(client['id']) + '/service-account-user')['id'])
    humans = {
        user['id'] for user in pages(api, '/users?briefRepresentation=true')
        if user['id'] not in service_ids and not user.get('serviceAccountClientId') and
        not user.get('username', '').startswith('service-account-')
    }
    return humans, service_ids


def build_plan(api, policy):
    groups = validate_policy(policy)
    clients = api.get('/clients')
    by_client_id = {client['clientId']: client for client in clients}
    humans, service_ids = human_and_service_ids(api, clients)
    holders = {}
    planned = []
    for group in groups:
        realm_role = role_payload(api.get('/roles/' + quote(group['realmRole'])))
        desired_client = {}
        for client_id, names in sorted(group['clientRoles'].items()):
            if client_id not in by_client_id:
                raise ValueError('Required client is missing: ' + client_id)
            client = by_client_id[client_id]
            desired_client[client['id']] = [
                role_payload(api.get('/clients/' + quote(client['id']) + '/roles/' + quote(name)))
                for name in names]
        existing = find_group(api, group['path'])
        before_realm, before_client, members = [], {}, set()
        if existing:
            mappings = api.get('/groups/' + quote(existing['id']) + '/role-mappings') or {}
            before_realm = [role_payload(role) for role in mappings.get('realmMappings') or []]
            for client_id, entry in (mappings.get('clientMappings') or {}).items():
                before_client[entry['id']] = [role_payload(role) for role in entry.get('mappings') or []]
            members = {user['id'] for user in pages(
                api, '/groups/' + quote(existing['id']) + '/members?briefRepresentation=true')}
        if group['members'] == 'all-human-accounts':
            wanted = set(humans)
        else:
            role = group['realmRole']
            if role not in holders:
                holders[role] = {user['id'] for user in pages(api, '/roles/' + quote(role) + '/users')}
            wanted = holders[role] & humans
        realm_ids = {role['id'] for role in before_realm}
        add_client, remove_client = {}, {}
        for container in sorted(set(desired_client) | set(before_client)):
            current = {role['id'] for role in before_client.get(container, [])}
            target = desired_client.get(container, [])
            target_ids = {role['id'] for role in target}
            additions = [role for role in target if role['id'] not in current]
            removals = [role for role in before_client.get(container, []) if role['id'] not in target_ids]
            if additions:
                add_client[container] = additions
            if removals:
                remove_client[container] = removals
        planned.append({
            'path': group['path'],
            'id': existing['id'] if existing else None,
            'create': existing is None,
            'realmRole': realm_role,
            'desiredClientRoles': desired_client,
            'beforeRealmRoles': before_realm,
            'beforeClientRoles': before_client,
            'addRealmRoles': [] if realm_role['id'] in realm_ids else [realm_role],
            'removeRealmRoles': [role for role in before_realm if role['id'] != realm_role['id']],
            'addClientRoles': add_client,
            'removeClientRoles': remove_client,
            'addMembers': sorted(wanted - members),
            'wantedMembers': sorted(wanted),
            'serviceAccountMembers': len(members & service_ids),
        })
    return {'groups': planned, 'humanCount': len(humans), 'serviceAccountCount': len(service_ids)}


def summary(plan):
    return {
        'human_accounts': plan['humanCount'],
        'service_accounts_excluded': plan['serviceAccountCount'],
        'groups': [{
            'path': group['path'],
            'create': group['create'],
            'roles_to_add': len(group['addRealmRoles']) + sum(map(len, group['addClientRoles'].values())),
            'roles_to_remove': len(group['removeRealmRoles']) + sum(map(len, group['removeClientRoles'].values())),
            'members_to_add': len(group['addMembers']),
            'service_accounts_already_members': group['serviceAccountMembers'],
        } for group in plan['groups']],
    }


def create_group(api, path):
    parent = None
    walked = ''
    for part in [part for part in path.split('/') if part]:
        walked += '/' + part
        group = find_group(api, walked)
        if group is None:
            endpoint = '/groups' if parent is None else '/groups/' + quote(parent['id']) + '/children'
            api.request('POST', endpoint, {'name': part})
            group = find_group(api, walked)
            if group is None:
                raise RuntimeError('Created group could not be read back: ' + walked)
        parent = group
    return parent['id']


def apply_plan(api, plan, backup):
    # Exclusive creation prevents overwriting a previous recovery snapshot.
    fd = os.open(backup, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, 'w') as stream:
        json.dump(plan, stream, indent=2)
        stream.flush()
        os.fsync(stream.fileno())
    for group in plan['groups']:
        if group['create']:
            group['id'] = create_group(api, group['path'])
        base = '/groups/' + quote(group['id'])
        if group['addRealmRoles']:
            api.request('POST', base + '/role-mappings/realm', group['addRealmRoles'])
        for container, roles in group['addClientRoles'].items():
            api.request('POST', base + '/role-mappings/clients/' + quote(container), roles)
    added = 0
    for group in plan['groups']:
        for user_id in group['addMembers']:
            api.request('PUT', '/users/' + quote(user_id) + '/groups/' + quote(group['id']), None)
            added += 1
            if added % 200 == 0:
                print(json.dumps({'memberships_added': added}), flush=True)
    # Drop roles a tier does not include only once everyone is in their groups.
    for group in plan['groups']:
        base = '/groups/' + quote(group['id'])
        if group['removeRealmRoles']:
            api.request('DELETE', base + '/role-mappings/realm', group['removeRealmRoles'])
        for container, roles in group['removeClientRoles'].items():
            api.request('DELETE', base + '/role-mappings/clients/' + quote(container), roles)
    verify(api, plan)


def verify(api, plan):
    for group in plan['groups']:
        base = '/groups/' + quote(group['id'])
        mappings = api.get(base + '/role-mappings') or {}
        realm = {role['id'] for role in mappings.get('realmMappings') or []}
        client = {entry['id']: {role['id'] for role in entry.get('mappings') or []}
                  for entry in (mappings.get('clientMappings') or {}).values()}
        if realm != {group['realmRole']['id']}:
            raise RuntimeError('Realm roles differ after applying for ' + group['path'])
        desired = {container: {role['id'] for role in roles}
                   for container, roles in group['desiredClientRoles'].items()}
        if {k: v for k, v in client.items() if v} != desired:
            raise RuntimeError('Client roles differ after applying for ' + group['path'])
        members = {user['id'] for user in pages(api, base + '/members?briefRepresentation=true')}
        if not set(group['wantedMembers']).issubset(members):
            raise RuntimeError('Not all memberships could be verified for ' + group['path'])


def main():
    parser = argparse.ArgumentParser(description=__doc__,
                                     formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--policy', required=True, type=Path)
    parser.add_argument('--apply', action='store_true')
    parser.add_argument('--backup', type=Path, help='Required new private snapshot file when applying')
    args = parser.parse_args()
    if args.apply and not args.backup:
        parser.error('--apply requires --backup')
    api = Keycloak(os.environ)
    plan = build_plan(api, json.loads(args.policy.read_text()))
    print(json.dumps(summary(plan), indent=2), flush=True)
    if args.apply:
        apply_plan(api, plan, args.backup)
        print(json.dumps({'applied': True, 'platform_groups_verified': True}), flush=True)
    else:
        print('Dry run only; no changes applied.')


if __name__ == '__main__':
    try:
        main()
    except Exception as error:
        # Avoid a traceback containing request/connection objects with secrets.
        print('Reconciliation failed: ' + str(error), flush=True)
        raise SystemExit(1)
