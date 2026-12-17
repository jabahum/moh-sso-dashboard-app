#!/usr/bin/env python3
"""Checks for portal-config.json: the repository validator and the container script."""
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / 'infra/docker/frontend/40-runtime-config.sh'
spec = importlib.util.spec_from_file_location('portal_config', Path(__file__).with_name('portal_config.py'))
portal_config = importlib.util.module_from_spec(spec)
spec.loader.exec_module(portal_config)

VALID = {
    'branding': {'name': 'Partner Portal', 'prefix': '', 'logo': '/portal-assets/logo.png'},
    'modules': {'@moh-sso/issue-tracker': {'enabled': False}},
    'extensions': {'enabled': True, 'modules': ['@moh-sso/report-scheduler'], 'slots': {'admin.home.widgets': {}}},
}


class Validator(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = Path(self.tmp.name)
        (self.dir / 'assets').mkdir()
        (self.dir / 'assets/logo.png').write_bytes(b'png')

    def problems(self, data):
        path = self.dir / 'portal-config.json'
        path.write_text(json.dumps(data))
        return portal_config.problems(path)

    def test_feature_flags_are_checked(self):
        self.assertEqual(self.problems({'features': {'reports.bulk-export': True}}), [])
        found = self.problems({'features': {'Bad Name': True, 'ok': 'yes'}})
        self.assertEqual(len(found), 2)
        self.assertIn('Bad Name', found[0])

    def test_committed_example_is_valid(self):
        self.assertEqual(portal_config.problems(portal_config.EXAMPLE), [])

    def test_valid_config(self):
        self.assertEqual(self.problems(VALID), [])

    def test_empty_config_is_valid(self):
        self.assertEqual(self.problems({}), [])

    def test_modules_must_be_in_the_distribution(self):
        found = self.problems({'modules': {'@moh-sso/alerts-manager': {'enabled': True}}})
        self.assertIn('modules: @moh-sso/alerts-manager is not in distribution.json', found)

    def test_module_config(self):
        self.assertEqual(self.problems({'modules': {'@moh-sso/users': {'config': {'pageSize': 50}}}}), [])
        # A hosted module is not in distribution.json: it can be configured...
        self.assertEqual(self.problems({'modules': {'@partner/reports': {'config': {'a': 1}}}}), [])
        # ...but not turned off here.
        self.assertIn('modules: @partner/reports is not in distribution.json',
                      self.problems({'modules': {'@partner/reports': {'enabled': False}}}))
        self.assertTrue(self.problems({'modules': {'@moh-sso/users': {'config': []}}}))

    def test_extension_modules_must_export_extensions(self):
        found = self.problems({'extensions': {'modules': ['@moh-sso/users']}})
        self.assertIn('extensions.modules: @moh-sso/users has no ./extensions export', found)

    def test_extension_module_cannot_be_turned_off(self):
        found = self.problems({'modules': {'@moh-sso/audit': {'enabled': False}},
                               'extensions': {'modules': ['@moh-sso/audit']}})
        self.assertIn('extensions.modules: @moh-sso/audit is turned off in modules', found)

    def test_missing_asset(self):
        found = self.problems({'branding': {'favicon': '/portal-assets/favicon.ico'}})
        self.assertTrue(any('favicon.ico is not in' in problem for problem in found))

    def test_wrong_shapes(self):
        for data in ({'theme': {}}, {'branding': {'colour': 'red'}}, {'branding': {'name': 3}},
                     {'modules': {'@moh-sso/users': {'enabled': 'no'}}}, {'modules': {'users': {}}},
                     {'extensions': {'enabled': 'yes'}}, {'extensions': {'modules': 'audit'}}):
            with self.subTest(data=data):
                self.assertTrue(self.problems(data))


@unittest.skipUnless(shutil.which('jq'), 'the container script needs jq')
class ContainerScript(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = Path(self.tmp.name)

    def run_script(self, portal=None, **env):
        file = self.dir / 'portal-config.json'
        if portal is not None:
            file.write_text(json.dumps(portal))
        output = self.dir / 'config.js'
        result = subprocess.run(['sh', str(SCRIPT), str(output)], capture_output=True, text=True,
                                env={**os.environ, 'PORTAL_CONFIG_FILE': str(file), **env})
        if result.returncode:
            return None, result.stderr
        text = output.read_text()
        return json.loads(text.split('window.__APP_CONFIG__ = ', 1)[1].rstrip().removesuffix(';')), ''

    def test_without_a_file_nothing_changes(self):
        config, _ = self.run_script()
        self.assertNotIn('portal', config)
        self.assertFalse(config['dashboardExtensions'])

    def test_file_is_applied(self):
        config, _ = self.run_script(VALID)
        self.assertTrue(config['dashboardExtensions'])
        self.assertEqual(config['extensionSlots'], {'admin.home.widgets': {}})
        self.assertEqual(config['portal'], {
            'branding': VALID['branding'],
            'modules': VALID['modules'],
            'extensionModules': ['@moh-sso/report-scheduler'],
        })

    def test_features_pass_through_and_are_validated(self):
        config, _ = self.run_script({'features': {'reports.bulk-export': True, 'map-v2': False}})
        self.assertEqual(config['features'], {'reports.bulk-export': True, 'map-v2': False})
        config, _ = self.run_script({'branding': {'name': 'X'}})
        self.assertNotIn('features', config)
        for data in ({'features': []}, {'features': {'Bad Name': True}}, {'features': {'ok': 'yes'}}):
            with self.subTest(data=data):
                config, error = self.run_script(data)
                self.assertIsNone(config)
                self.assertIn('features', error)

    def test_module_config_reaches_the_browser(self):
        modules = {'@moh-sso/users': {'enabled': True, 'config': {'pageSize': 50}},
                   '@partner/reports': {'config': {'formats': ['csv']}}}
        config, _ = self.run_script({'modules': modules})
        self.assertEqual(config['portal']['modules'], modules)

    def test_devtools_stay_off_unless_set(self):
        config, _ = self.run_script()
        self.assertFalse(config['devtools'])
        config, _ = self.run_script(FRONTEND_DEVTOOLS='true')
        self.assertTrue(config['devtools'])

    def test_home_sample_data_stays_off_unless_set(self):
        config, _ = self.run_script()
        self.assertFalse(config['homeSampleData'])
        config, _ = self.run_script(FRONTEND_HOME_SAMPLE_DATA='true')
        self.assertTrue(config['homeSampleData'])

    def test_file_wins_over_environment(self):
        config, _ = self.run_script({'extensions': {'enabled': False}}, FRONTEND_DASHBOARD_EXTENSIONS='true')
        self.assertFalse(config['dashboardExtensions'])

    def test_environment_applies_when_the_file_is_silent(self):
        config, _ = self.run_script({'branding': {'name': 'X'}}, FRONTEND_DASHBOARD_EXTENSIONS='true',
                                    FRONTEND_EXTENSION_SLOTS='{"a":{}}')
        self.assertTrue(config['dashboardExtensions'])
        self.assertEqual(config['extensionSlots'], {'a': {}})
        self.assertNotIn('extensionModules', config['portal'])

    def test_invalid_file_stops_the_container(self):
        for data in ([], {'theme': {}}, {'branding': {'logo': 5}},
                     {'modules': {'@moh-sso/users': {'enabled': 'no'}}},
                     {'modules': {'@moh-sso/users': {'config': 'x'}}},
                     {'modules': {'@moh-sso/users': {'settings': {}}}},
                     {'extensions': {'modules': [1]}}):
            with self.subTest(data=data):
                config, error = self.run_script(data)
                self.assertIsNone(config)
                self.assertIn('portal-config.json', error)


if __name__ == '__main__':
    unittest.main()
