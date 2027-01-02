#!/usr/bin/env bash
# Start the conformance stack (Keycloak + stand-in portal), run the React
# Native runner against it, and remove the stack. KEEP_STACK=1 leaves it up.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
sdk="$(dirname "$here")"
compose=(docker compose -f "$here/compose.yaml")

cleanup() {
  if [[ "${KEEP_STACK:-0}" != 1 ]]; then
    "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

"${compose[@]}" up -d --wait --wait-timeout 300

(
  cd "$sdk/mobile-auth-react-native"
  [[ -d node_modules ]] || npm ci --no-audit --no-fund
  npm run build
)

if ! node --test --test-reporter=spec "$here/runners/react-native/run.mjs"; then
  "${compose[@]}" logs --tail 80 portal keycloak || true
  exit 1
fi
