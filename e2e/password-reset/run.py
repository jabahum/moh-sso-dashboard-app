"""Run the disposable integration suite; requires Python 3 and Docker Compose."""
from pathlib import Path
import subprocess
import sys
import time
from urllib.request import urlopen

from prepare import prepare

HERE = Path(__file__).resolve().parent
COMPOSE = ["docker", "compose", "-p", "password-reset-e2e", "-f", str(HERE / "compose.yaml")]


def main():
    prepare()
    subprocess.run(COMPOSE + ["down", "--volumes"], check=True)
    try:
        subprocess.run(COMPOSE + ["up", "-d"], check=True)
        deadline = time.monotonic() + 180
        while True:
            try:
                for environment in ("dev", "prod"):
                    url = f"http://localhost:18080/realms/password-reset-{environment}/.well-known/openid-configuration"
                    with urlopen(url, timeout=2) as response:
                        assert response.status == 200
                break
            except (OSError, AssertionError):
                if time.monotonic() >= deadline:
                    subprocess.run(COMPOSE + ["logs", "--tail", "80", "keycloak"])
                    raise RuntimeError("Keycloak realms were not ready within 180 seconds")
                time.sleep(1)
        return subprocess.run([sys.executable, "-m", "unittest", "discover", "-s", str(HERE), "-p", "test_*.py", "-v"]).returncode
    finally:
        subprocess.run(COMPOSE + ["down", "--volumes"], check=True)


if __name__ == "__main__":
    sys.exit(main())
