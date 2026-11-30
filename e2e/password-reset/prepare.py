"""Generate synthetic realms from the real development and production settings."""
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
OLD_PASSWORD = "Original-E2e!Password42"


def prepare():
    output = HERE / "generated"
    output.mkdir(exist_ok=True)
    for environment, filename in (("dev", "realm-export.json"), ("prod", "realm-export-prod.json")):
        source = json.loads((ROOT / "infra/keycloak" / filename).read_text())
        # Keep the actual theme, reset settings and password policy. Strip all
        # accounts, SMTP credentials, applications and roles from the source.
        keys = ("loginTheme", "resetPasswordAllowed", "loginWithEmailAllowed",
                "duplicateEmailsAllowed", "passwordPolicy", "registrationAllowed")
        realm = {key: source[key] for key in keys if key in source}
        realm.update({
            "realm": f"password-reset-{environment}", "enabled": True,
            "sslRequired": "none",  # This disposable stack binds only to loopback.
            "smtpServer": {"host": "mailpit", "port": "1025", "from": "sso@e2e.test",
                           "auth": "false", "ssl": "false", "starttls": "false"},
            "clients": [{"clientId": "reset-test", "enabled": True, "publicClient": True,
                         "standardFlowEnabled": True, "directAccessGrantsEnabled": True,
                         "redirectUris": ["http://localhost:18080/callback"]}],
            "users": [
                {"username": f"reset-{i}", "email": f"{environment}-reset-{i}@e2e.test",
                 "enabled": i != 9, "emailVerified": True,
                 "firstName": "Reset", "lastName": "Fixture",
                 "credentials": [{"type": "password", "value": OLD_PASSWORD,
                                  "temporary": False}]}
                for i in range(10)
            ],
        })
        (output / f"{environment}-realm.json").write_text(json.dumps(realm, indent=2) + "\n")


if __name__ == "__main__":
    prepare()
