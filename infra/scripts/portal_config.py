#!/usr/bin/env python3
"""Validate a portal-config.json before deploying it.

The frontend container applies portal-config.json when it starts and refuses
a file with the wrong shape. This check goes further, against the repository:

  - every module it names is in distribution.json, so it is built into the portal
  - every extension module actually exports `./extensions`
  - every /portal-assets/ file it points at exists in the assets folder beside it

Usage: portal_config.py check [FILE]   (default infra/portal/portal-config.json,
falling back to the committed example)
"""
import argparse
import json
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[2]
DEFAULT = ROOT / 'infra/portal/portal-config.json'
EXAMPLE = ROOT / 'infra/portal/portal-config.example.json'
PACKAGE = re.compile(r'^@[a-z0-9-]+/[a-z0-9-]+$')
TOP_LEVEL = {'$schema', 'name', 'branding', 'modules', 'extensions', 'features'}
FLAG = re.compile(r'^[a-z0-9]+(?:[.-][a-z0-9]+)*$')
BRANDING = {'name', 'prefix', 'logo', 'favicon'}
EXTENSIONS = {'enabled', 'modules', 'slots'}
ASSET_PREFIX = '/portal-assets/'


def distribution_modules(root):
    return set(json.loads((root / 'distribution.json').read_text())['frontend']['production'])


def exports_extensions(root, name):
    for group in ('apps', 'packages'):
        path = root / 'frontend' / group / name.split('/', 1)[1] / 'package.json'
        if path.exists():
            return './extensions' in (json.loads(path.read_text()).get('exports') or {})
    return False


def problems(path, root=ROOT):
    try:
        data = json.loads(path.read_text())
    except (OSError, json.JSONDecodeError) as error:
        return [f'cannot read {path}: {error}']
    if not isinstance(data, dict):
        return ['must be a JSON object']
    found = []
    if set(data) - TOP_LEVEL:
        found.append(f'unknown keys {sorted(set(data) - TOP_LEVEL)}')
    known = distribution_modules(root)

    branding = data.get('branding', {})
    if not isinstance(branding, dict):
        found.append('branding must be an object')
        branding = {}
    for key, value in branding.items():
        if key not in BRANDING:
            found.append(f'branding.{key} is not a branding setting ({sorted(BRANDING)})')
        elif not isinstance(value, str):
            found.append(f'branding.{key} must be a string')
        elif key in ('logo', 'favicon') and value.startswith(ASSET_PREFIX):
            asset = path.parent / 'assets' / value[len(ASSET_PREFIX):]
            if not asset.is_file():
                found.append(f'branding.{key}: {value} is not in {path.parent / "assets"}')

    modules = data.get('modules', {})
    if not isinstance(modules, dict):
        found.append('modules must be an object')
        modules = {}
    for name, setting in modules.items():
        if not PACKAGE.fullmatch(name):
            found.append(f'modules: {name!r} is not a package name')
        elif name not in known and not (isinstance(setting, dict) and set(setting) == {'config'}):
            # A hosted module (added by manifest) is not in distribution.json:
            # it can be configured, but not turned off here.
            found.append(f'modules: {name} is not in distribution.json')
        if (
            not isinstance(setting, dict)
            or set(setting) - {'enabled', 'config'}
            or not isinstance(setting.get('enabled', True), bool)
            or not isinstance(setting.get('config', {}), dict)
        ):
            found.append(f'modules.{name} takes "enabled": true|false and "config": {{...}}')

    extensions = data.get('extensions', {})
    if not isinstance(extensions, dict):
        found.append('extensions must be an object')
        extensions = {}
    if set(extensions) - EXTENSIONS:
        found.append(f'extensions takes only {sorted(EXTENSIONS)}')
    if not isinstance(extensions.get('enabled', False), bool):
        found.append('extensions.enabled must be true or false')
    if not isinstance(extensions.get('slots', {}), dict):
        found.append('extensions.slots must be an object')
    extension_modules = extensions.get('modules', [])
    if not isinstance(extension_modules, list) or not all(isinstance(name, str) for name in extension_modules):
        found.append('extensions.modules must be a list of package names')
        extension_modules = []
    if len(set(extension_modules)) != len(extension_modules):
        found.append('extensions.modules lists a module twice')
    for name in extension_modules:
        if name not in known:
            found.append(f'extensions.modules: {name} is not in distribution.json')
        elif not exports_extensions(root, name):
            found.append(f'extensions.modules: {name} has no ./extensions export')
        if modules.get(name, {}).get('enabled') is False:
            found.append(f'extensions.modules: {name} is turned off in modules')

    features = data.get('features', {})
    if not isinstance(features, dict):
        found.append('features must be an object of flag names to true or false')
        features = {}
    for name, value in features.items():
        if not FLAG.match(name):
            found.append(f'features: {name} is not a flag name (lowercase words joined by . or -)')
        if not isinstance(value, bool):
            found.append(f'features.{name} must be true or false')
    return found


def check(path, root=ROOT):
    found = problems(path, root)
    if found:
        raise SystemExit(f'FAIL: {path}\n' + '\n'.join(f'  - {problem}' for problem in found))
    print(f'{path} is valid')


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest='command', required=True)
    check_parser = commands.add_parser('check', help='validate a portal-config.json')
    check_parser.add_argument('file', nargs='?', type=Path)
    args = parser.parse_args(argv)
    check(args.file or (DEFAULT if DEFAULT.exists() else EXAMPLE))
    return 0


if __name__ == '__main__':
    sys.exit(main())
