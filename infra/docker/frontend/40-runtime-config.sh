#!/bin/sh
set -eu
# Only these public settings reach the browser. jq escapes all values as JSON.
# FRONTEND_EXTENSION_SLOTS is a JSON object; an invalid one stops the container.
extension_slots="${FRONTEND_EXTENSION_SLOTS:-}"
[ -n "$extension_slots" ] || extension_slots='{}'
config="$(jq -cn \
  --arg api "${API_BASE_URL:-/api}" \
  --arg mode "${FRONTEND_MICROFRONTEND_MODE:-remote}" \
  --arg orchestration "${FRONTEND_SINGLE_SPA_ORCHESTRATION:-true}" \
  --arg mount "${FRONTEND_MICROFRONTEND_MOUNT_MODE:-orchestrated}" \
  --arg docking "${FRONTEND_SIDE_PANEL_DOCKING:-true}" \
  --arg extensions "${FRONTEND_DASHBOARD_EXTENSIONS:-false}" \
  --arg devtools "${FRONTEND_DEVTOOLS:-false}" \
  --arg homesample "${FRONTEND_HOME_SAMPLE_DATA:-false}" \
  --argjson slots "$extension_slots" \
  '{API_BASE_URL:$api,microfrontendMode:$mode,singleSpaOrchestration:($orchestration == "true"),microfrontendMountMode:$mount,sidePanelDocking:($docking != "false"),dashboardExtensions:($extensions == "true"),devtools:($devtools == "true"),homeSampleData:($homesample == "true"),extensionSlots:$slots}')"

# portal-config.json customises branding, modules and extensions (see
# docs/portal-configuration.md). Its settings win over the FRONTEND_* variables above.
# A file that is not valid stops the container rather than half-applying.
portal_file="${PORTAL_CONFIG_FILE:-/etc/moh-sso/portal/portal-config.json}"
if [ -f "$portal_file" ]; then
  config="$(jq -c --argjson base "$config" '
    def fail($message): error("portal-config.json: " + $message);
    def strings: type == "array" and all(.[]; type == "string");
    if type != "object" then fail("must be a JSON object") else . end
    | ((keys - ["$schema", "name", "branding", "modules", "extensions", "features"]) as $extra
       | if ($extra | length) > 0 then fail("unknown keys \($extra)") else . end)
    | (.branding // {}) as $branding
    | (.modules // {}) as $modules
    | (.extensions // {}) as $extensions
    | (.features // {}) as $features
    | if ($branding | type) != "object"
        or any($branding | to_entries[]; (.key | IN("name", "prefix", "logo", "favicon") | not) or (.value | type) != "string")
      then fail("branding takes only name, prefix, logo and favicon, as strings") else . end
    | if ($modules | type) != "object"
        or any($modules | to_entries[]; ((.key | startswith("@")) | not) or (.value | type) != "object"
          or (((.value | keys) - ["enabled", "config"]) | length) > 0
          or ((.value.enabled // true) | type) != "boolean" or ((.value.config // {}) | type) != "object")
      then fail("modules maps package names to {\"enabled\": true|false, \"config\": {...}}") else . end
    | if ($extensions | type) != "object"
        or ((($extensions | keys) - ["enabled", "modules", "slots"]) | length) > 0
        or (($extensions.enabled // false) | type) != "boolean"
        or (($extensions.modules // []) | strings | not)
        or (($extensions.slots // {}) | type) != "object"
      then fail("extensions takes enabled (boolean), modules (package names) and slots (object)") else . end
    | if ($features | type) != "object"
        or any($features | to_entries[]; (.key | test("^[a-z0-9]+([.-][a-z0-9]+)*$") | not) or (.value | type) != "boolean")
      then fail("features maps flag names (such as reports.bulk-export) to true or false") else . end
    | $base
      + (if $extensions.enabled != null then {dashboardExtensions: $extensions.enabled} else {} end)
      + (if $extensions.slots != null then {extensionSlots: $extensions.slots} else {} end)
      + (if ($features | length) > 0 then {features: $features} else {} end)
      + {portal: ({branding: $branding, modules: $modules}
          + (if $extensions.modules != null then {extensionModules: $extensions.modules} else {} end))}
  ' "$portal_file")"
fi

write_config() {
  # Helm supplies an existing config.js through a read-only ConfigMap mount.
  if [ -f "$1" ] && [ ! -w "$1" ]; then
    return
  fi
  mkdir -p "$(dirname "$1")"
  printf '/* generated from public container settings */\nwindow.__APP_CONFIG__ = %s;\n' "$config" > "$1"
}
if [ "$#" -gt 0 ]; then
  write_config "$1"
else
  write_config /usr/share/nginx/html/config.js
fi
