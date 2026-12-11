#!/usr/bin/env python3
"""Checks for distribution.json validation, drift detection and pin updates."""
import importlib.util
import io
import json
from contextlib import redirect_stdout
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location('distribution', Path(__file__).with_name('distribution.py'))
distribution = importlib.util.module_from_spec(spec)
spec.loader.exec_module(distribution)

PREFIX = distribution.MODULE_PREFIX


class Distribution(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        for module in ('audit', 'metrics'):
            path = self.root / 'backend/modules' / module / 'go.mod'
            path.parent.mkdir(parents=True)
            path.write_text(f'module {PREFIX}{module}\n')
        self.write_go_mod({'audit': 'v0.2.0', 'metrics': 'v0.2.0'})
        for group, name, private in (('apps', 'users', False), ('apps', 'shell', True),
                                     ('packages', 'ui', False)):
            path = self.root / 'frontend' / group / name / 'package.json'
            path.parent.mkdir(parents=True)
            path.write_text(json.dumps({'name': f'@moh-sso/{name}', 'private': private}))
        self.sources = {
            'development': {'source': 'workspace', 'versions': {'@moh-sso/users': '1.4.0', '@moh-sso/ui': '1.4.1'}},
            'production': {'source': 'npm', 'versions': {'@moh-sso/users': '1.18.0', '@moh-sso/ui': '1.19.0'},
                           'lockfile': 'module-locks/production/package-lock.json'},
        }
        self.write_json('frontend/module-sources.json', self.sources)

    def write_json(self, name, data):
        (self.root / name).write_text(json.dumps(data, indent=2) + '\n')

    def write_go_mod(self, pins):
        lines = ''.join(f'\t{PREFIX}{module} {version}\n' for module, version in pins.items())
        (self.root / 'backend/go.mod').write_text(f'module example\n\ngo 1.24\n\nrequire (\n{lines})\n')

    def init(self):
        with redirect_stdout(io.StringIO()):
            distribution.init(self.root)
        return json.loads((self.root / 'distribution.json').read_text())

    def test_init_records_current_pins(self):
        data = self.init()
        self.assertEqual(data['backend']['modules'], {'audit': 'v0.2.0', 'metrics': 'v0.2.0'})
        self.assertEqual(data['frontend']['production'], {'@moh-sso/users': '1.18.0', '@moh-sso/ui': '1.19.0'})
        with redirect_stdout(io.StringIO()):
            distribution.check(self.root)

    def test_init_refuses_to_overwrite(self):
        self.init()
        with self.assertRaises(distribution.DistributionError):
            distribution.init(self.root)

    def test_check_reports_backend_and_frontend_drift(self):
        data = self.init()
        data['backend']['modules']['audit'] = 'v0.3.0'
        data['frontend']['production']['@moh-sso/users'] = '1.20.0'
        self.write_json('distribution.json', data)
        with self.assertRaises(distribution.DistributionError) as raised:
            distribution.check(self.root)
        message = str(raised.exception)
        self.assertIn('audit is v0.2.0, distribution.json says v0.3.0', message)
        self.assertIn('@moh-sso/users is 1.18.0, distribution.json says 1.20.0', message)

    def test_dry_run_changes_nothing(self):
        data = self.init()
        data['frontend']['development']['@moh-sso/ui'] = '1.19.0'
        self.write_json('distribution.json', data)
        before = (self.root / 'frontend/module-sources.json').read_text()
        with redirect_stdout(io.StringIO()) as out:
            distribution.sync(self.root, dry_run=True)
        self.assertIn('@moh-sso/ui 1.4.1 -> 1.19.0', out.getvalue())
        self.assertEqual((self.root / 'frontend/module-sources.json').read_text(), before)

    def test_every_module_must_be_listed(self):
        data = self.init()
        del data['backend']['modules']['metrics']
        self.write_json('distribution.json', data)
        with self.assertRaises(distribution.DistributionError):
            distribution.load(self.root)
        data['backend']['modules']['metrics'] = 'v0.2.0'
        del data['frontend']['production']['@moh-sso/ui']
        self.write_json('distribution.json', data)
        with self.assertRaisesRegex(distribution.DistributionError, r"missing \['@moh-sso/ui'\]"):
            distribution.load(self.root)

    def test_unknown_and_private_modules_are_rejected(self):
        data = self.init()
        data['frontend']['production']['@moh-sso/shell'] = '1.0.0'
        self.write_json('distribution.json', data)
        with self.assertRaisesRegex(distribution.DistributionError, r"unknown \['@moh-sso/shell'\]"):
            distribution.load(self.root)

    def test_versions_must_be_exact(self):
        for section, name, version in (('frontend', '@moh-sso/users', '^1.18.0'),
                                       ('frontend', '@moh-sso/users', 'latest'),
                                       ('backend', 'audit', '0.2.0'),
                                       ('backend', 'audit', 'main')):
            data = self.init() if not (self.root / 'distribution.json').exists() else json.loads(
                (self.root / 'distribution.json').read_text())
            original = json.loads(json.dumps(data))
            if section == 'frontend':
                data['frontend']['production'][name] = version
            else:
                data['backend']['modules'][name] = version
            self.write_json('distribution.json', data)
            with self.subTest(version=version), self.assertRaises(distribution.DistributionError):
                distribution.load(self.root)
            self.write_json('distribution.json', original)

    def test_pseudo_versions_are_accepted(self):
        data = self.init()
        data['backend']['modules']['audit'] = 'v0.1.1-0.20261120164120-d9bb6f8c819f'
        self.write_json('distribution.json', data)
        distribution.load(self.root)

    def test_set_backend_pin_records_a_release(self):
        self.init()
        distribution.set_backend_pin('audit', 'v0.3.0', self.root)
        data = json.loads((self.root / 'distribution.json').read_text())
        self.assertEqual(data['backend']['modules']['audit'], 'v0.3.0')

    def test_sync_writes_frontend_pins(self):
        data = self.init()
        data['frontend']['development']['@moh-sso/ui'] = '1.19.0'
        self.write_json('distribution.json', data)
        # Development pins need no npm lock; stub the catalogue guide regeneration.
        calls = []
        original = distribution.run
        distribution.run = lambda command, cwd, env=None: calls.append(command)
        self.addCleanup(setattr, distribution, 'run', original)
        with redirect_stdout(io.StringIO()):
            distribution.sync(self.root)
        sources = json.loads((self.root / 'frontend/module-sources.json').read_text())
        self.assertEqual(sources['development']['versions']['@moh-sso/ui'], '1.19.0')
        self.assertEqual(sources['production']['lockfile'], 'module-locks/production/package-lock.json')
        self.assertFalse(any('modules:lock' in command for command in calls))
        self.assertTrue(any(str(part).endswith('check-module-catalog.py') for command in calls for part in command))


if __name__ == '__main__':
    unittest.main()
