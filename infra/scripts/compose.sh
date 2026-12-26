#!/bin/sh
# One location-aware entry point for all deployment modes. No env-file sourcing.
set -eu
ROOT=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$ROOT"
mode=${1:-prod}
if [ "$#" -gt 0 ]; then shift; fi
case "$mode" in
  prod|remote) file=infra/compose/docker-compose.prod.yml; default_env=infra/env/prod.env ;;
  gateway) file=infra/compose/docker-compose-nginx.yml; default_env=infra/env/prod.env ;;
  distribution) file=infra/compose/docker-compose.distribution.yml; default_env=infra/env/prod.env ;;
  dev) file=infra/compose/docker-compose.dev.yml; default_env=infra/env/dev.env ;;
  external)
    file=infra/compose/docker-compose-without-keycloak.yml; default_env=infra/env/dev.env
    # A private external-dev.env from before the two-template layout still works.
    if [ -f infra/env/external-dev.env ]; then default_env=infra/env/external-dev.env; fi ;;
  *) echo "Usage: $0 prod|dev|gateway|remote|external|distribution <compose arguments>" >&2; exit 2 ;;
esac
env_file=${ENV_FILE:-$default_env}
if [ "$mode" = dev ] && [ ! -f "$env_file" ] && [ -z "${ENV_FILE:-}" ]; then
  env_file=infra/env/dev.env.example
fi
if [ ! -f "$env_file" ]; then
  echo "Missing environment file: $env_file. Copy ${default_env}.example to $env_file first." >&2
  exit 2
fi
if [ "${LOCAL_HTTPS:-0}" != 0 ] && [ "$mode" != dev ]; then
  echo "LOCAL_HTTPS applies only to the dev mode, not $mode. Unset it for this command." >&2
  exit 2
fi
env_file=$(CDPATH='' cd -- "$(dirname -- "$env_file")" && pwd)/$(basename -- "$env_file")
case "$mode" in
  dev|external) export DEV_ENV_FILE="$env_file" ;;
  *) export APP_ENV_FILE="$env_file" ;;
esac
if [ "$mode" = distribution ]; then
  # The shared production base interpolates these before its image fields are
  # replaced by distribution build tags. They do not select distribution images.
  export BACKEND_TAG=${BACKEND_TAG:-distribution-build}
  export FRONTEND_TAG=${FRONTEND_TAG:-distribution-build}
fi
if [ "$mode" = remote ]; then
  # Nginx runs on another machine, so the application must bind to this
  # server's private IP. Set APP_BIND_ADDRESS in the production env file; a
  # separate remote-proxy.env from older setups is still honoured.
  remote_env=${REMOTE_ENV_FILE:-infra/env/remote-proxy.env}
  if [ -f "$remote_env" ]; then
    exec docker compose --env-file "$env_file" --env-file "$remote_env" -f "$file" "$@"
  fi
  if [ -n "${REMOTE_ENV_FILE:-}" ]; then
    echo "Missing remote settings: $remote_env." >&2
    exit 2
  fi
  bind=$(sed -n 's/^[[:space:]]*APP_BIND_ADDRESS[[:space:]]*=[[:space:]]*//p' "$env_file" | tail -n 1 | tr -d "\"' ")
  case "$bind" in
    ''|127.*|localhost|0.0.0.0)
      echo "Remote mode needs APP_BIND_ADDRESS in $env_file set to this server's private IP (not ${bind:-empty})." >&2
      exit 2 ;;
  esac
  exec docker compose --env-file "$env_file" -f "$file" "$@"
fi
if [ "${LOCAL_HTTPS:-0}" != 0 ]; then
  # Opt-in local HTTPS for the dev stack (infra/compose/local-https/README.md):
  # Keycloak issuer on https://localhost:8443 plus the clims-tls front. Every
  # command on the stack must carry the override, or Compose recreates the
  # services on plain HTTP.
  https_dir=${LOCAL_HTTPS_DIR:-$HOME/.moh-dev-https}
  for need in leaf.crt leaf.key poes.crt poes.key bundle.pem clims-tls.Caddyfile; do
    if [ ! -f "$https_dir/$need" ]; then
      echo "Missing $https_dir/$need. Run 'make dev-https-setup' first." >&2
      exit 2
    fi
  done
  exec docker compose --env-file "$env_file" -f "$file" \
    -f infra/compose/local-https/dashboard.override.yml "$@"
fi
exec docker compose --env-file "$env_file" -f "$file" "$@"
