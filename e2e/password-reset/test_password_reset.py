"""Real HTTP integration tests: Keycloak renders the shipped FreeMarker theme.

No mocked identity provider or SMTP server: Mailpit captures delivered email.
Only disposable users in password-reset-{dev,prod} are modified.
"""
import html
from html.parser import HTMLParser
import http.cookiejar
import json
import re
import time
import unittest
from urllib.error import HTTPError
from urllib.parse import urlencode, urlparse, urljoin
from urllib.request import HTTPCookieProcessor, build_opener, urlopen

from prepare import OLD_PASSWORD

BASE = "http://localhost:18080"
MAIL = "http://localhost:18025"
NEW_PASSWORD = "Replacement-E2e!Password73"


class Document(HTMLParser):
    def __init__(self, body):
        super().__init__()
        self.forms = {}
        self.links = []
        self.alert = []
        self.in_alert = False
        self.is_error = False
        self.feed(body)

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if "moh-state-icon-error" in attrs.get("class", "").split():
            self.is_error = True
        if tag == "form":
            self.forms[attrs.get("id")] = attrs.get("action")
        if tag == "a":
            self.links.append(attrs.get("href", ""))
        if tag == "div" and "moh-alert" in attrs.get("class", "").split():
            self.in_alert = True

    def handle_endtag(self, tag):
        if tag == "div":
            self.in_alert = False

    def handle_data(self, data):
        if self.in_alert:
            self.alert.append(data)

    @property
    def message(self):
        return " ".join(" ".join(self.alert).split())


def get_json(url):
    with urlopen(url, timeout=10) as response:
        return json.load(response)


def messages(address):
    return get_json(f"{MAIL}/api/v1/search?{urlencode({'query': 'to:' + address})}")["messages"] or []


class Flow:
    def __init__(self, environment):
        self.realm = f"password-reset-{environment}"
        self.environment = environment
        # Browsers accept Secure cookies on localhost; urllib requires an
        # explicit policy for this loopback-only disposable HTTP stack.
        policy = http.cookiejar.DefaultCookiePolicy(secure_protocols=("https", "http"))
        self.client = build_opener(HTTPCookieProcessor(http.cookiejar.CookieJar(policy)))

    def visit(self, url, data=None):
        encoded = None if data is None else urlencode(data).encode()
        try:
            response = self.client.open(urljoin(BASE, url), data=encoded, timeout=15)
        except HTTPError as error:
            # The synthetic OIDC client deliberately has no callback handler.
            # A redirect carrying an authorization code completes the flow;
            # credential validity is independently checked at the token endpoint.
            target = urlparse(error.url)
            if error.code == 404 and target.path == "/callback" and "code=" in target.query:
                error.close()
                return Document("")
            # Keycloak renders invalid/consumed action tokens with HTTP 400.
            if error.code != 400:
                raise
            response = error
        with response:
            return Document(response.read().decode())

    def start(self):
        query = urlencode({"client_id": "reset-test", "response_type": "code",
                           "redirect_uri": BASE + "/callback", "scope": "openid"})
        login = self.visit(f"{BASE}/realms/{self.realm}/protocol/openid-connect/auth?{query}")
        link = next(link for link in login.links if "/login-actions/reset-credentials" in link)
        return self.visit(link)

    def request_reset(self, identity):
        form = self.start()
        return self.visit(form.forms["kc-reset-password-form"], {"username": identity})

    def email_link(self, index):
        address = f"{self.environment}-reset-{index}@e2e.test"
        deadline = time.monotonic() + 15
        while time.monotonic() < deadline:
            found = messages(address)
            if found:
                body = get_json(f"{MAIL}/api/v1/message/{found[0]['ID']}")
                links = re.findall(r'https?://[^\s<>"\']+', html.unescape(body["Text"] + body["HTML"]))
                link = next(link for link in links if "/login-actions/action-token?" in link)
                if urlparse(link).netloc != "localhost:18080":
                    raise AssertionError("reset email points outside the disposable stack")
                return link
            time.sleep(0.2)
        raise AssertionError(f"No reset email delivered to {address}")

    def reset_form(self, index):
        self.request_reset(f"reset-{index}")
        return self.visit(self.email_link(index))

    def token(self, index, password):
        data = urlencode({"grant_type": "password", "client_id": "reset-test",
                          "username": f"reset-{index}", "password": password}).encode()
        url = f"{BASE}/realms/{self.realm}/protocol/openid-connect/token"
        try:
            with urlopen(url, data=data, timeout=15) as response:
                return response.status, json.load(response)
        except HTTPError as error:
            return error.code, json.load(error)


class PasswordResetTests(unittest.TestCase):
    def flows(self):
        for environment in ("dev", "prod"):
            yield environment, Flow(environment)

    def test_username_recovery_changes_password_and_link_cannot_be_replayed(self):
        for environment, flow in self.flows():
            with self.subTest(environment=environment):
                self.assertEqual(flow.token(0, OLD_PASSWORD)[0], 200)
                flow.request_reset("reset-0")
                link = flow.email_link(0)
                form = flow.visit(link)
                self.assertIn("kc-passwd-update-form", form.forms)
                flow.visit(form.forms["kc-passwd-update-form"], {
                    "password-new": NEW_PASSWORD, "password-confirm": NEW_PASSWORD,
                    "logout-sessions": "on",
                })
                self.assertEqual(flow.token(0, NEW_PASSWORD)[0], 200)
                status, body = flow.token(0, OLD_PASSWORD)
                self.assertEqual(status, 401)
                self.assertEqual(body["error"], "invalid_grant")
                self.assertNotIn("kc-passwd-update-form", Flow(environment).visit(link).forms)

    def test_recovery_accepts_email_address(self):
        for environment, flow in self.flows():
            with self.subTest(environment=environment):
                flow.request_reset(f"{environment}-reset-1@e2e.test")
                self.assertIn("kc-passwd-update-form", flow.visit(flow.email_link(1)).forms)

    def test_unknown_and_disabled_accounts_get_same_confirmation_without_email(self):
        for environment, flow in self.flows():
            with self.subTest(environment=environment):
                known = flow.request_reset("reset-2")
                flow.email_link(2)  # Confirm SMTP worked before checking negative cases.
                unknown = Flow(environment).request_reset("missing@e2e.test")
                disabled = Flow(environment).request_reset("reset-9")
                self.assertTrue(known.message)
                self.assertEqual(known.message, unknown.message)
                self.assertEqual(known.message, disabled.message)
                time.sleep(1)
                self.assertEqual(messages("missing@e2e.test"), [])
                self.assertEqual(messages(f"{environment}-reset-9@e2e.test"), [])

    def test_empty_recovery_identity_shows_validation_error(self):
        for environment, flow in self.flows():
            with self.subTest(environment=environment):
                document = flow.request_reset("")
                self.assertIn("kc-reset-password-form", document.forms)
                self.assertTrue(document.message)

    def test_mismatched_passwords_do_not_change_credentials(self):
        for environment, flow in self.flows():
            with self.subTest(environment=environment):
                form = flow.reset_form(3)
                result = flow.visit(form.forms["kc-passwd-update-form"], {
                    "password-new": NEW_PASSWORD, "password-confirm": NEW_PASSWORD + "x",
                })
                self.assertIn("kc-passwd-update-form", result.forms)
                self.assertTrue(result.message)
                self.assertEqual(flow.token(3, OLD_PASSWORD)[0], 200)
                self.assertEqual(flow.token(3, NEW_PASSWORD)[0], 401)

    def test_empty_passwords_do_not_change_credentials(self):
        for environment, flow in self.flows():
            with self.subTest(environment=environment):
                form = flow.reset_form(4)
                result = flow.visit(form.forms["kc-passwd-update-form"], {
                    "password-new": "", "password-confirm": "",
                })
                self.assertIn("kc-passwd-update-form", result.forms)
                self.assertTrue(result.message)
                self.assertEqual(flow.token(4, OLD_PASSWORD)[0], 200)

    def test_production_password_policy_rejects_weak_password(self):
        flow = Flow("prod")
        form = flow.reset_form(5)
        result = flow.visit(form.forms["kc-passwd-update-form"], {
            "password-new": "weak", "password-confirm": "weak",
        })
        self.assertIn("kc-passwd-update-form", result.forms)
        self.assertTrue(result.message)
        self.assertEqual(flow.token(5, OLD_PASSWORD)[0], 200)
        self.assertEqual(flow.token(5, "weak")[0], 401)

    def test_invalid_reset_token_never_displays_password_form(self):
        for environment, flow in self.flows():
            with self.subTest(environment=environment):
                result = flow.visit(f"{BASE}/realms/{flow.realm}/login-actions/action-token?key=invalid")
                self.assertNotIn("kc-passwd-update-form", result.forms)
                self.assertTrue(result.is_error)


if __name__ == "__main__":
    unittest.main(verbosity=2)
