#!/usr/bin/env python3
"""Point live Keycloak clients at their applications' back-channel logout URLs.

Reads the backchannelLogoutUrl of each onboarding draft under
infra/applications for one environment (or the --spec files given), and sets
the client's "Backchannel logout URL", with "Backchannel logout session
required" on and offline-token revocation off. When the person's Keycloak
session ends (signing out of the portal, or an administrator ending it),
Keycloak then posts a logout token to that URL and the application ends its
own sessions.

Unlike reconcile-keycloak-clients.py this works on enabled clients, because it
changes only those three attributes. Before setting a URL it checks that the
application answers there: a logout token that is not valid must get HTTP 400.
An application that is not deployed yet, or has portal sign-in turned off,
is skipped, so Keycloak is never pointed at an endpoint that cannot end
sessions.

Dry-run by default; --apply writes and reads each client back. Credentials
come from the KEYCLOAK_* environment (see reconcile-keycloak-user-defaults.py)
and are never printed. Client secrets are never read into output.
"""
import argparse
import json
import os
from pathlib import Path
import urllib.error
import urllib.parse
import urllib.request

from keycloak_client_provisioning import ROOT, Keycloak, quote

REALMS = json.loads((ROOT / 'backend/internal/keycloak/identity-environments.json').read_text())
APPLICATIONS = ROOT / 'infra/applications'
ATTRIBUTES = ('backchannel.logout.url', 'backchannel.logout.session.required',
              'backchannel.logout.revoke.offline.tokens')


def wanted(url):
    return dict(zip(ATTRIBUTES, (url, 'true', 'false')))


def load_specs(environment, paths=()):
    """Return (clientId, url) for each draft of this environment that names a URL."""
    paths = list(paths) or sorted(APPLICATIONS.glob('*/onboarding-draft*.%s.json' % environment))
    specs = []
    for path in paths:
        spec = json.loads(Path(path).read_text())
        url = spec.get('backchannelLogoutUrl')
        if not url:
            continue
        if spec.get('environment') != environment:
            raise ValueError('%s is for %s, not %s' % (path, spec.get('environment'), environment))
        parts = urllib.parse.urlsplit(url)
        if parts.scheme != 'https' or not parts.hostname or parts.username or parts.fragment:
            raise ValueError('%s: the back-channel logout URL must be an exact HTTPS URL' % path)
        specs.append((spec['clientId'], url))
    return specs


def probe(url, timeout=15):
    """HTTP status for a logout token that is not valid; 400 means the endpoint is ready."""
    request = urllib.request.Request(url, data=b'logout_token=not-a-token', method='POST',
                                     headers={'Content-Type': 'application/x-www-form-urlencoded',
                                              # Some front proxies refuse urllib's default agent.
                                              'User-Agent': 'moh-portal-backchannel-check/1'})
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return response.status
    except urllib.error.HTTPError as error:
        return error.code
    except (urllib.error.URLError, OSError):
        return None


def lookup(api, client_id):
    matches = [c for c in api.get('/clients?clientId=' + quote(client_id)) if c['clientId'] == client_id]
    if len(matches) != 1:
        return None
    return matches[0]


def build_plan(api, specs, check=probe):
    """Return a list of {clientId, url, action, reason, id} entries."""
    plan = []
    for client_id, url in specs:
        entry = {'clientId': client_id, 'url': url}
        client = lookup(api, client_id)
        if client is None:
            plan.append({**entry, 'action': 'skip', 'reason': 'client not found in this realm'})
            continue
        if not client.get('standardFlowEnabled'):
            plan.append({**entry, 'action': 'skip', 'reason': 'not a browser sign-in client'})
            continue
        attributes = client.get('attributes') or {}
        if all(attributes.get(k) == v for k, v in wanted(url).items()):
            plan.append({**entry, 'action': 'none', 'reason': 'already set'})
            continue
        status = check(url)
        if status != 400:
            reason = 'endpoint not ready (%s)' % ('no answer' if status is None else 'HTTP %d' % status)
            plan.append({**entry, 'action': 'skip', 'reason': reason})
            continue
        previous = attributes.get(ATTRIBUTES[0]) or 'none'
        plan.append({**entry, 'action': 'set', 'reason': 'was ' + previous, 'id': client['id']})
    return plan


def apply_plan(api, plan):
    for entry in plan:
        if entry['action'] != 'set':
            continue
        path = '/clients/' + quote(entry['id'])
        client = api.get(path)
        client['attributes'] = {**(client.get('attributes') or {}), **wanted(entry['url'])}
        api.request('PUT', path, client)
        after = api.get(path).get('attributes') or {}
        if any(after.get(k) != v for k, v in wanted(entry['url']).items()):
            raise RuntimeError('Keycloak did not keep the back-channel logout settings for ' + entry['clientId'])


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--environment', required=True, choices=REALMS)
    parser.add_argument('--spec', type=Path, action='append', default=[],
                        help='Onboarding draft to read (default: every draft for the environment)')
    parser.add_argument('--client', action='append', default=[], help='Only this client ID (repeatable)')
    parser.add_argument('--apply', action='store_true', help='Write the changes (default: print the plan)')
    args = parser.parse_args()
    api = Keycloak(os.environ)
    expected = os.environ.get('IDENTITY_ENVIRONMENT_REALM', '').strip() or REALMS[args.environment]
    if api.realm != expected:
        raise ValueError('KEYCLOAK_REALM does not match the %s environment' % args.environment)
    specs = [s for s in load_specs(args.environment, args.spec) if not args.client or s[0] in args.client]
    if not specs:
        print('No onboarding draft names a back-channel logout URL.')
        return
    plan = build_plan(api, specs)
    for entry in plan:
        print('%-6s %s -> %s (%s)' % (entry['action'], entry['clientId'], entry['url'], entry['reason']))
    changes = sum(entry['action'] == 'set' for entry in plan)
    if not changes:
        print('Nothing to change.')
    elif args.apply:
        apply_plan(api, plan)
        print('Applied and read back %d change(s).' % changes)
    else:
        print('Dry run: %d change(s). Re-run with --apply to write them.' % changes)


if __name__ == '__main__':
    try:
        main()
    except Exception as error:
        print('Back-channel logout setup failed: ' + str(error))
        raise SystemExit(1)
