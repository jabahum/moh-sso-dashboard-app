import type { ComponentType, ReactNode } from "react";
import * as microfrontend from "@moh-sso/microfrontend";

import { extensionModuleSpecifiers } from "../../portal";

/** The Admin Overview's widget slot (docs/portal-extension-system.md). */
export const ADMIN_HOME_WIDGETS = "admin.home.widgets";

/** Actions on the primary navigation bar, before the portal's own actions. */
export const SHELL_HEADER_ACTIONS = "shell.header.actions";

/** Cards in the Admin Overview's Quick actions, after the portal's own. */
export const ADMIN_HOME_QUICK_ACTIONS = "admin.home.quick-actions";

/** Links in the "Your account" panel, after the portal's own. */
export const SHELL_ACCOUNT_LINKS = "shell.account.links";

/** Section cards on the Settings overview, after the portal's own. */
export const SETTINGS_HOME_SECTIONS = "settings.home.sections";

/** Applications in the rail's extension section, after hosted extensions from the registry. */
export const SHELL_APP_RAIL = "shell.app-rail";

type SlotDefinition = {
  name: string;
  owner: string;
  description?: string;
  maxInstances?: number;
};

/** The slots the shell renders. */
const SHELL_SLOTS: SlotDefinition[] = [
  {
    name: ADMIN_HOME_WIDGETS,
    owner: "@moh-sso/shell",
    description: "Read-only summary widgets on the Admin Overview.",
  },
  {
    name: SHELL_HEADER_ACTIONS,
    owner: "@moh-sso/shell",
    description:
      "Compact actions on the primary navigation bar of every signed-in page, before the portal's own actions.",
    // The bar is 48px high and shares its width with the portal's own actions.
    maxInstances: 4,
  },
  {
    name: ADMIN_HOME_QUICK_ACTIONS,
    owner: "@moh-sso/shell",
    description: "Task shortcuts in the Admin Overview's Quick actions, after the portal's own.",
    maxInstances: 6,
  },
  {
    name: SHELL_ACCOUNT_LINKS,
    owner: "@moh-sso/shell",
    description: 'Personal links in the "Your account" panel, after the portal\'s own.',
    maxInstances: 6,
  },
  {
    name: SETTINGS_HOME_SECTIONS,
    owner: "@moh-sso/shell",
    description: "Cards for module settings on the Settings overview, after the portal's own.",
    maxInstances: 8,
  },
  {
    name: SHELL_APP_RAIL,
    owner: "@moh-sso/shell",
    description:
      "Compact application entries (an icon and a short label) in the rail's extension section, after hosted extensions from the registry.",
    maxInstances: 4,
  },
];

/**
 * Modules whose `extensions` export contributes to the portal's slots. They load
 * through the import map at run time, so the shell does not bundle them, and a
 * deployment whose pinned packages predate extensions simply shows none.
 * portal-config.json can replace this list (`extensions.modules`).
 */
const EXTENSION_MODULES = [
  "@moh-sso/report-scheduler/extensions",
  "@moh-sso/audit/extensions",
  "@moh-sso/issue-tracker/extensions",
];

type ExtensionDefinition = { id: string };

type ExtensionRegistry = {
  registerSlot(definition: SlotDefinition): boolean;
  registerExtension(definition: ExtensionDefinition): boolean;
  getSlot(name: string): unknown;
  getExtension(id: string): unknown;
  resolveSlot(
    name: string,
    access: ExtensionAccess,
    configuration?: readonly ExtensionConfigurationLayer[],
  ): { instances: readonly unknown[] };
  subscribe(listener: () => void): () => void;
};

export type ExtensionAccess = {
  hasAllPermissions(permissions: readonly string[]): boolean;
  hasAnyPermission(permissions: readonly string[]): boolean;
  hasSystem(system: string): boolean;
  hasSystemRole(system: string, role: string): boolean;
  isFeatureEnabled?(flag: string): boolean;
};

export type ExtensionConfigurationLayer = {
  source: string;
  slots: Record<string, unknown>;
};

type ResolvedInstance = { instanceId: string; extensionId: string; title: string };

export type ExtensionSlotComponent = ComponentType<{
  name: string;
  label: string;
  access: ExtensionAccess;
  configuration?: readonly ExtensionConfigurationLayer[];
  services?: { navigate?: (to: string) => void; apiBaseUrl?: string };
  fallback?: ReactNode;
  renderLoading?: (instance: ResolvedInstance) => ReactNode;
  renderError?: (props: { instance: ResolvedInstance; retry: () => void }) => ReactNode;
  className?: string;
  itemClassName?: string;
  unstyled?: boolean;
}>;

export type ExtensionHost = {
  ExtensionSlot: ExtensionSlotComponent;
  registry: Pick<ExtensionRegistry, "resolveSlot" | "subscribe">;
};

type ExtensionApi = {
  ExtensionSlot?: ExtensionSlotComponent;
  getExtensionRegistry?: () => ExtensionRegistry;
};

// The shell builds against the production-pinned @moh-sso/microfrontend, which may
// predate the extension API: look it up instead of importing it by name.
const api = microfrontend as unknown as ExtensionApi;

function runtimeImport(specifier: string): Promise<{ extensions?: unknown }> {
  // The Vite dev server has no import map; /@id/ resolves the module through its aliases.
  const url = import.meta.env.DEV ? `/@id/${specifier}` : specifier;
  const load = new Function("specifier", "return import(specifier)") as (
    specifier: string,
  ) => Promise<{ extensions?: unknown }>;
  return load(url);
}

async function registerModule(registry: ExtensionRegistry, specifier: string) {
  try {
    const { extensions } = await runtimeImport(specifier);
    if (!Array.isArray(extensions)) return;
    for (const definition of extensions as ExtensionDefinition[]) {
      if (!registry.getExtension(definition.id)) registry.registerExtension(definition);
    }
  } catch (error) {
    // One contributor that cannot load must not take the others, or the page, down.
    console.warn(`[extensions] ${specifier} could not be loaded`, error);
  }
}

let hostPromise: Promise<ExtensionHost | null> | null = null;

/**
 * Registers the shell's slots and the contributed extensions once per page, and
 * resolves to the slot component, or null when this build has no extension API.
 */
export function loadExtensionHost(): Promise<ExtensionHost | null> {
  hostPromise ??= (async () => {
    const { ExtensionSlot, getExtensionRegistry } = api;
    if (!ExtensionSlot || !getExtensionRegistry) return null;
    const registry = getExtensionRegistry();
    for (const slot of SHELL_SLOTS) {
      if (!registry.getSlot(slot.name)) registry.registerSlot(slot);
    }
    await Promise.all(
      extensionModuleSpecifiers(EXTENSION_MODULES).map((specifier) =>
        registerModule(registry, specifier),
      ),
    );
    return { ExtensionSlot, registry };
  })();
  return hostPromise;
}
