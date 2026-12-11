/**
 * Feature flags, after OpenMRS's esm-feature-flags: a module registers a named
 * flag, ships the feature turned off, and each deployment turns it on.
 *
 *   registerFeatureFlag({
 *     name: "reports.bulk-export",
 *     label: "Bulk export",
 *     description: "Export several reports at once.",
 *   });
 *   if (isFeatureEnabled("reports.bulk-export")) { ... }
 *   // In React: const on = useFeatureFlag("reports.bulk-export"); (@moh-sso/microfrontend)
 *
 * A flag is on when, in order of precedence:
 * 1. this browser overrides it (only while the deployment has developer tools on);
 * 2. the deployment sets it: portal-config.json `features`, which the frontend
 *    container writes into config.js;
 * 3. the module registered it with `defaultEnabled: true`.
 * Otherwise it is off, including flags nobody registered.
 *
 * The registry is shared by every copy of this package on the page.
 */
export type FeatureFlagDefinition = {
  /** Lowercase words joined by dots or hyphens, prefixed by the module: "reports.bulk-export". */
  name: string;
  /** Short name for people, such as in an admin list. */
  label: string;
  /** What turning it on changes. */
  description?: string;
  /** On when the deployment does not set it. Default false. */
  defaultEnabled?: boolean;
};

export type FeatureFlagSource = "override" | "deployment" | "default";

export type FeatureFlagState = FeatureFlagDefinition & {
  enabled: boolean;
  source: FeatureFlagSource;
  /** False for a flag the deployment sets but no loaded module registered. */
  registered: boolean;
};

export const FEATURE_FLAG_NAME = /^[a-z0-9]+(?:[.-][a-z0-9]+)*$/;
/** Dispatched on window whenever a flag is registered or overridden. */
export const FEATURE_FLAGS_CHANGE_EVENT = "moh-sso:feature-flags";
/** localStorage key prefix for this browser's overrides: "on" or "off". */
export const FEATURE_FLAG_OVERRIDE_PREFIX = "moh-sso:feature:";

const REGISTRY_KEY = Symbol.for("@moh-sso/config/feature-flags");

type RuntimeConfig = { devtools?: boolean; features?: Record<string, unknown> };

function browser(): (Window & { __APP_CONFIG__?: RuntimeConfig }) | undefined {
  return typeof window === "undefined" ? undefined : window;
}

function registry(): Map<string, FeatureFlagDefinition> {
  const holder = globalThis as typeof globalThis & {
    [REGISTRY_KEY]?: Map<string, FeatureFlagDefinition>;
  };
  holder[REGISTRY_KEY] ??= new Map();
  return holder[REGISTRY_KEY];
}

function notify() {
  const page = browser();
  if (page && typeof page.dispatchEvent === "function") {
    page.dispatchEvent(new Event(FEATURE_FLAGS_CHANGE_EVENT));
  }
}

function deploymentSettings(): Record<string, boolean> {
  const features = browser()?.__APP_CONFIG__?.features;
  if (!features || typeof features !== "object") return {};
  return Object.fromEntries(
    Object.entries(features).filter(
      (entry): entry is [string, boolean] => typeof entry[1] === "boolean",
    ),
  );
}

function overridesAllowed(): boolean {
  return browser()?.__APP_CONFIG__?.devtools === true;
}

function override(name: string): boolean | undefined {
  if (!overridesAllowed()) return undefined;
  try {
    const value = browser()?.localStorage?.getItem(FEATURE_FLAG_OVERRIDE_PREFIX + name);
    return value === "on" ? true : value === "off" ? false : undefined;
  } catch {
    return undefined;
  }
}

/** Registers a flag. Registering the same name again replaces its description. */
export function registerFeatureFlag(definition: FeatureFlagDefinition): FeatureFlagDefinition {
  if (!FEATURE_FLAG_NAME.test(definition.name)) {
    throw new Error(
      `Feature flag name "${definition.name}" must be lowercase words joined by dots or hyphens, such as "reports.bulk-export".`,
    );
  }
  registry().set(definition.name, { ...definition });
  notify();
  return definition;
}

function resolve(name: string): { enabled: boolean; source: FeatureFlagSource } {
  const overridden = override(name);
  if (overridden !== undefined) return { enabled: overridden, source: "override" };
  const deployed = deploymentSettings()[name];
  if (deployed !== undefined) return { enabled: deployed, source: "deployment" };
  return { enabled: registry().get(name)?.defaultEnabled === true, source: "default" };
}

/** Whether a flag is on; see the module comment for the order of precedence. */
export function isFeatureEnabled(name: string): boolean {
  return resolve(name).enabled;
}

/** Every registered flag, and every flag the deployment sets, with its state. */
export function getFeatureFlags(): FeatureFlagState[] {
  const names = new Set([...registry().keys(), ...Object.keys(deploymentSettings())]);
  return [...names].sort().map((name) => {
    const definition = registry().get(name);
    return {
      ...(definition ?? { name, label: name }),
      ...resolve(name),
      registered: definition !== undefined,
    };
  });
}

/**
 * Turns a flag on or off in this browser only, or clears the override (null).
 * Works only while the deployment has developer tools on (FRONTEND_DEVTOOLS).
 */
export function setFeatureFlagOverride(name: string, enabled: boolean | null): void {
  if (!overridesAllowed()) {
    throw new Error(
      "Feature flag overrides need the deployment's developer tools (FRONTEND_DEVTOOLS=true).",
    );
  }
  const storage = browser()?.localStorage;
  if (!storage) return;
  if (enabled === null) storage.removeItem(FEATURE_FLAG_OVERRIDE_PREFIX + name);
  else storage.setItem(FEATURE_FLAG_OVERRIDE_PREFIX + name, enabled ? "on" : "off");
  notify();
}

/** Calls `listener` when flags are registered or overridden. Returns an unsubscribe function. */
export function onFeatureFlagsChange(listener: () => void): () => void {
  const page = browser();
  if (!page || typeof page.addEventListener !== "function") return () => {};
  page.addEventListener(FEATURE_FLAGS_CHANGE_EVENT, listener);
  // Overrides changed in another tab arrive as storage events.
  const storage = (event: StorageEvent) => {
    if (event.key?.startsWith(FEATURE_FLAG_OVERRIDE_PREFIX)) listener();
  };
  page.addEventListener("storage", storage);
  return () => {
    page.removeEventListener(FEATURE_FLAGS_CHANGE_EVENT, listener);
    page.removeEventListener("storage", storage);
  };
}
