#!/usr/bin/env python3
"""The portal distribution: one file that lists every module version.

`distribution.json` at the repository root is the distribution's bill of
materials, like an OpenMRS distro file. It names the version of every backend
Go module and every frontend npm module. The build tooling keeps reading its
usual files (`backend/go.mod`, `frontend/module-sources.json` and the npm lock);
this script writes them from `distribution.json`, and CI fails when they drift.

  check   verify go.mod and module-sources.json match distribution.json
  sync    update go.mod/go.sum, module-sources.json, the npm lock, the OpenAPI
          contract and the module coverage guide to match distribution.json
  show    print the distribution's modules and versions
  init    write distribution.json from the current pins

Run from anywhere; paths are resolved from the repository root.
"""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
from backend_module_pins import MODULE_PREFIX, MODULE_VERSION, module_pins  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
DISTRIBUTION = 'distribution.json'
MODULE_SOURCES = 'frontend/module-sources.json'
FRONTEND_ENVIRONMENTS = ('production', 'development')
NPM_VERSION = re.compile(r'(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-[0-9A-Za-z.-]+)?')
TOP_LEVEL = {'$schema', 'name', 'description', 'backend', 'frontend'}


class DistributionError(Exception):
    pass


def read_json(path):
    return json.loads(path.read_text())


def write_json(path, data):
    path.write_text(json.dumps(data, indent=2) + '\n')


def backend_module_ids(root):
    return sorted(path.parent.name for path in (root / 'backend/modules').glob('*/go.mod'))


def publishable_frontend_modules(root):
    names = set()
    for group in ('apps', 'packages'):
        for path in (root / 'frontend' / group).glob('*/package.json'):
            package = read_json(path)
            if not package.get('private'):
                names.add(package['name'])
    return names


def load(root=ROOT):
    path = root / DISTRIBUTION
    if not path.exists():
        raise DistributionError(f'{DISTRIBUTION} is missing; run distribution.py init')
    data = read_json(path)
    if not isinstance(data, dict) or set(data) - TOP_LEVEL or not isinstance(data.get('name'), str):
        raise DistributionError(f'{DISTRIBUTION} needs a name and only {sorted(TOP_LEVEL)}')

    backend = data.get('backend', {}).get('modules')
    known = backend_module_ids(root)
    if not isinstance(backend, dict) or set(backend) != set(known):
        raise DistributionError(
            f'backend.modules must list exactly the modules under backend/modules: {known}')
    for module_id, version in backend.items():
        if not isinstance(version, str) or not MODULE_VERSION.fullmatch(version):
            raise DistributionError(f'backend.modules.{module_id}: invalid Go module version {version!r}')

    frontend = data.get('frontend')
    expected = publishable_frontend_modules(root)
    if not isinstance(frontend, dict) or set(frontend) != set(FRONTEND_ENVIRONMENTS):
        raise DistributionError(f'frontend must have exactly {list(FRONTEND_ENVIRONMENTS)}')
    for environment, versions in frontend.items():
        if not isinstance(versions, dict) or set(versions) != expected:
            missing = sorted(expected - set(versions or {}))
            extra = sorted(set(versions or {}) - expected)
            raise DistributionError(
                f'frontend.{environment} must list every publishable frontend module '
                f'(missing {missing}, unknown {extra})')
        for name, version in versions.items():
            if not isinstance(version, str) or not NPM_VERSION.fullmatch(version):
                raise DistributionError(f'frontend.{environment}.{name}: pin an exact version, not {version!r}')
    return data


def current_backend(root):
    pins = module_pins(root / 'backend')
    return {path[len(MODULE_PREFIX):]: version for path, version in pins.items()}


def current_frontend(root):
    sources = read_json(root / MODULE_SOURCES)
    return {environment: dict(sources[environment].get('versions', {})) for environment in FRONTEND_ENVIRONMENTS}


def differences(data, root=ROOT):
    """Each pin whose file differs from distribution.json, as (where, name, pinned, wanted)."""
    found = []
    backend = current_backend(root)
    for module_id, wanted in data['backend']['modules'].items():
        if backend.get(module_id) != wanted:
            found.append(('backend/go.mod', module_id, backend.get(module_id), wanted))
    frontend = current_frontend(root)
    for environment in FRONTEND_ENVIRONMENTS:
        pinned = frontend[environment]
        wanted_versions = data['frontend'][environment]
        for name in sorted(set(pinned) | set(wanted_versions)):
            if pinned.get(name) != wanted_versions.get(name):
                found.append((f'{MODULE_SOURCES} {environment}', name, pinned.get(name), wanted_versions.get(name)))
    return found


def check(root=ROOT):
    drift = differences(load(root), root)
    if drift:
        lines = [f'  {where}: {name} is {pinned or "missing"}, distribution.json says {wanted or "absent"}'
                 for where, name, pinned, wanted in drift]
        raise DistributionError('pins differ from distribution.json; run `make distro-sync`:\n' + '\n'.join(lines))
    print(f'{DISTRIBUTION} matches backend/go.mod and {MODULE_SOURCES}')


def run(command, cwd, env=None):
    print('+ ' + ' '.join(command), flush=True)
    subprocess.run(command, cwd=cwd, env=env, check=True)


def sync(root=ROOT, dry_run=False):
    data = load(root)
    drift = differences(data, root)
    if not drift:
        print(f'Nothing to do: pins already match {DISTRIBUTION}')
        return
    for where, name, pinned, wanted in drift:
        print(f'{where}: {name} {pinned or "(none)"} -> {wanted}')
    if dry_run:
        return

    backend_changes = [(name, wanted) for where, name, _, wanted in drift if where == 'backend/go.mod']
    if backend_changes:
        env = {**os.environ, 'GOWORK': 'off'}
        go = os.environ.get('GO_CMD', 'go')
        run([go, 'get', *[f'{MODULE_PREFIX}{name}@{version}' for name, version in backend_changes]],
            root / 'backend', env)
        run([go, 'run', './cmd/cli', 'openapi', 'generate'], root / 'backend', env)

    frontend_changes = {where for where, *_ in drift if where.startswith(MODULE_SOURCES)}
    if frontend_changes:
        sources_path = root / MODULE_SOURCES
        sources = read_json(sources_path)
        for environment in FRONTEND_ENVIRONMENTS:
            sources[environment]['versions'] = dict(data['frontend'][environment])
        write_json(sources_path, sources)
        if f'{MODULE_SOURCES} production' in frontend_changes:
            run(['npm', 'run', 'modules:lock'], root / 'frontend')
        run([sys.executable, str(root / 'infra/scripts/check-module-catalog.py'), '--write'], root)

    check(root)


def show(root=ROOT):
    data = load(root)
    print(data['name'] + (f" - {data['description']}" if data.get('description') else ''))
    print('\nBackend modules (backend/go.mod)')
    for module_id, version in data['backend']['modules'].items():
        print(f'  {module_id:<24} {version}')
    production = data['frontend']['production']
    development = data['frontend']['development']
    print('\nFrontend modules (production, development)')
    for name in production:
        print(f'  {name:<32} {production[name]:<10} {development[name]}')


def init(root=ROOT, force=False):
    path = root / DISTRIBUTION
    if path.exists() and not force:
        raise DistributionError(f'{DISTRIBUTION} exists; pass --force to overwrite it')
    backend = current_backend(root)
    data = {
        'name': 'moh-integrated-health-portal',
        'description': 'Module versions of the Integrated Health Portal distribution.',
        'backend': {'modules': {module_id: backend[module_id] for module_id in sorted(backend)}},
        'frontend': current_frontend(root),
    }
    write_json(path, data)
    load(root)
    print(f'Wrote {DISTRIBUTION}')


def set_backend_pin(module_id, version, root=ROOT):
    """Records a backend module release in distribution.json (used by module_release.py pin)."""
    path = root / DISTRIBUTION
    data = read_json(path)
    data['backend']['modules'][module_id] = version
    write_json(path, data)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest='command', required=True)
    commands.add_parser('check', help='fail when go.mod or module-sources.json differ from distribution.json')
    sync_parser = commands.add_parser('sync', help='apply distribution.json to go.mod, module-sources.json and locks')
    sync_parser.add_argument('--dry-run', action='store_true', help='list the changes without making them')
    commands.add_parser('show', help='list the distribution')
    init_parser = commands.add_parser('init', help='write distribution.json from the current pins')
    init_parser.add_argument('--force', action='store_true')
    args = parser.parse_args(argv)
    try:
        if args.command == 'check':
            check()
        elif args.command == 'sync':
            sync(dry_run=args.dry_run)
        elif args.command == 'show':
            show()
        else:
            init(force=args.force)
    except (DistributionError, subprocess.CalledProcessError) as error:
        print(f'FAIL: {error}', file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
