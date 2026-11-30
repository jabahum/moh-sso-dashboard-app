# Password recovery integration tests

Run from the repository root with Docker Desktop running:

```sh
python3 e2e/password-reset/run.py
```

Requires Python 3 and Docker Compose; no Python packages or application stack
are needed. Ports 18080 and 18025 must be free. The runner creates fresh
synthetic development and production realms, waits for Keycloak, runs the
tests, and removes its containers and volumes, including on test failure.
Images are downloaded on the first run.

The fixtures retain the repository realm exports' login theme, password reset
settings and password policy. Accounts, applications and SMTP configuration are
replaced with disposable fixtures. The shipped FreeMarker templates are mounted
directly into Keycloak 26.0.5, and Mailpit receives real reset emails.

Coverage includes username and email recovery, matching confirmation messages
for existing/unknown/disabled users, no email for unknown/disabled users, empty
input, password confirmation mismatch, production password policy, invalid and
replayed reset links, and authentication with the new password while the old
password is rejected.

These are HTTP integration tests. They do not verify browser JavaScript,
visual layout, production SMTP credentials, or the dashboard OIDC callback.
