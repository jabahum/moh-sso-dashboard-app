import type {
  ExtensionAccessContext,
  ExtensionConfigurationLayer,
  ExtensionDefinition,
  ExtensionDiagnostic,
  ExtensionParcel,
  ExtensionRequirements,
  ExtensionSettings,
  ResolvedExtensionInstance,
  SlotDefinition,
  SlotResolution,
} from "./types";

/**
 * Version of the registry contract. An extension declares the version it was
 * built against; a registry accepts only its own version.
 */
export const EXTENSION_API_VERSION = 1;

const DEFAULTS_SOURCE = "defaults";
const NAME_PATTERN = /^[a-z0-9]+(?:[.-][a-z0-9]+)*$/;

export type ExtensionRegistry = {
  readonly apiVersion: number;
  /** Registers a slot; returns false (with a diagnostic) if it is rejected. */
  registerSlot: (slot: SlotDefinition) => boolean;
  /** Registers an extension; returns false (with a diagnostic) if it is rejected. */
  registerExtension: (extension: ExtensionDefinition) => boolean;
  getSlot: (name: string) => SlotDefinition | undefined;
  getExtension: (id: string) => ExtensionDefinition | undefined;
  /** Resolves what a slot renders for this user and configuration. */
  resolveSlot: (
    slot: string,
    access: ExtensionAccessContext,
    layers?: readonly ExtensionConfigurationLayer[],
  ) => SlotResolution;
  /**
   * Loads an extension's parcel once and caches it; a failed load is not cached,
   * so a retry loads again. Mount state belongs to each instance, not to this cache.
   */
  loadExtension: (id: string) => Promise<ExtensionParcel>;
  /** Called after any registration change. Returns an unsubscribe function. */
  subscribe: (listener: () => void) => () => void;
  /** Problems found while registering. */
  getDiagnostics: () => readonly ExtensionDiagnostic[];
};

/** Instance id of an extension in a slot: the extension id, plus ":key" for extra instances. */
export function extensionInstanceId(extensionId: string, key?: string) {
  return key ? `${extensionId}:${key}` : extensionId;
}

/** Whether a user may see something with these requirements, as PermissionRoute decides. */
export function meetsExtensionRequirements(
  requirements: ExtensionRequirements | undefined,
  access: ExtensionAccessContext,
) {
  if (!requirements) return true;
  const {
    requiredPermissions,
    requiredAnyPermissions,
    requiredSystems,
    requiredSystemRoles,
    featureFlags,
  } = requirements;
  if (requiredPermissions?.length && !access.hasAllPermissions(requiredPermissions)) return false;
  if (requiredAnyPermissions?.length && !access.hasAnyPermission(requiredAnyPermissions))
    return false;
  if (requiredSystems?.some((system) => !access.hasSystem(system))) return false;
  if (requiredSystemRoles?.some(({ system, role }) => !access.hasSystemRole(system, role))) {
    return false;
  }
  if (featureFlags?.some((flag) => !(access.isFeatureEnabled?.(flag) ?? false))) return false;
  return true;
}

type WorkingInstance = {
  instanceId: string;
  extension: ExtensionDefinition;
  order: number | undefined;
  settings: ExtensionSettings;
};

/** Order ascending (unordered last), then instance id, independent of locale. */
function compareInstances(a: WorkingInstance, b: WorkingInstance) {
  const left = a.order ?? Number.POSITIVE_INFINITY;
  const right = b.order ?? Number.POSITIVE_INFINITY;
  if (left !== right) return left < right ? -1 : 1;
  if (a.instanceId === b.instanceId) return 0;
  return a.instanceId < b.instanceId ? -1 : 1;
}

function sameSlot(a: SlotDefinition, b: SlotDefinition) {
  return (
    a.name === b.name &&
    a.owner === b.owner &&
    a.description === b.description &&
    a.maxInstances === b.maxInstances
  );
}

export function createExtensionRegistry(): ExtensionRegistry {
  const slots = new Map<string, SlotDefinition>();
  const extensions = new Map<string, ExtensionDefinition>();
  const loads = new Map<string, Promise<ExtensionParcel>>();
  const listeners = new Set<() => void>();
  const diagnostics: ExtensionDiagnostic[] = [];

  const reject = (diagnostic: ExtensionDiagnostic) => {
    diagnostics.push(diagnostic);
    return false;
  };
  const changed = () => {
    for (const listener of [...listeners]) listener();
  };

  const registerSlot = (slot: SlotDefinition) => {
    if (!NAME_PATTERN.test(slot.name) || !slot.owner) {
      return reject({
        code: "invalid-definition",
        message: `Slot "${slot.name}" needs a dotted lowercase name and an owner.`,
        slot: slot.name,
      });
    }
    const existing = slots.get(slot.name);
    if (existing) {
      if (sameSlot(existing, slot)) return true; // the same module registering again
      return reject({
        code: "duplicate-slot",
        message: `Slot "${slot.name}" is already registered by ${existing.owner}.`,
        slot: slot.name,
      });
    }
    slots.set(slot.name, slot);
    changed();
    return true;
  };

  const registerExtension = (extension: ExtensionDefinition) => {
    if (extension.apiVersion !== EXTENSION_API_VERSION) {
      return reject({
        code: "incompatible-api-version",
        message: `Extension "${extension.id}" targets extension API ${extension.apiVersion}; this portal supports ${EXTENSION_API_VERSION}.`,
        extensionId: extension.id,
      });
    }
    if (
      !NAME_PATTERN.test(extension.id) ||
      !extension.module ||
      typeof extension.load !== "function"
    ) {
      return reject({
        code: "invalid-definition",
        message: `Extension "${extension.id}" needs a dotted lowercase id, a module and a load function.`,
        extensionId: extension.id,
      });
    }
    const existing = extensions.get(extension.id);
    if (existing && existing.module !== extension.module) {
      return reject({
        code: "duplicate-extension",
        message: `Extension "${extension.id}" is already registered by ${existing.module}.`,
        extensionId: extension.id,
      });
    }
    // The same module may register again (a reload); its new definition replaces the old.
    extensions.set(extension.id, extension);
    loads.delete(extension.id);
    changed();
    return true;
  };

  const resolveSlot = (
    slotName: string,
    access: ExtensionAccessContext,
    layers: readonly ExtensionConfigurationLayer[] = [],
  ): SlotResolution => {
    const found: ExtensionDiagnostic[] = [];
    const slot = slots.get(slotName);
    if (!slot) {
      found.push({
        code: "unknown-slot",
        message: `Slot "${slotName}" is not registered.`,
        slot: slotName,
      });
      return { slot: slotName, instances: [], hiddenByAccess: [], diagnostics: found };
    }

    const working = new Map<string, WorkingInstance>();
    const add = (
      source: string,
      extensionId: string,
      key: string | undefined,
      order: number | undefined,
      settings: ExtensionSettings | undefined,
    ) => {
      const extension = extensions.get(extensionId);
      const instanceId = extensionInstanceId(extensionId, key);
      if (!extension) {
        found.push({
          code: "unknown-extension",
          message: `${source} adds unknown extension "${extensionId}".`,
          slot: slotName,
          extensionId,
          source,
        });
        return;
      }
      if (working.has(instanceId)) {
        found.push({
          code: "duplicate-instance",
          message: `${source} adds "${instanceId}", which is already in the slot; configure it instead.`,
          slot: slotName,
          instanceId,
          source,
        });
        return;
      }
      working.set(instanceId, { instanceId, extension, order, settings: { ...settings } });
    };
    const existing = (source: string, instanceId: string, action: string) => {
      const instance = working.get(instanceId);
      if (!instance) {
        found.push({
          code: "unknown-instance",
          message: `${source} ${action} "${instanceId}", which is not in the slot.`,
          slot: slotName,
          instanceId,
          source,
        });
      }
      return instance;
    };

    // Extensions' own defaults, in id order so the result never depends on load order.
    for (const extension of [...extensions.values()].sort((a, b) => (a.id < b.id ? -1 : 1))) {
      for (const contribution of extension.defaultSlots ?? []) {
        if (contribution.slot === slotName) {
          add(
            DEFAULTS_SOURCE,
            extension.id,
            contribution.key,
            contribution.order,
            contribution.settings,
          );
        }
      }
    }

    for (const layer of layers) {
      const config = layer.slots[slotName];
      if (!config) continue;
      for (const instanceId of config.remove ?? []) {
        if (existing(layer.source, instanceId, "removes")) working.delete(instanceId);
      }
      for (const entry of config.add ?? []) {
        add(layer.source, entry.extension, entry.key, entry.order, entry.settings);
      }
      for (const [instanceId, settings] of Object.entries(config.configure ?? {})) {
        const instance = existing(layer.source, instanceId, "configures");
        if (instance) instance.settings = { ...instance.settings, ...settings };
      }
      for (const [instanceId, order] of Object.entries(config.order ?? {})) {
        const instance = existing(layer.source, instanceId, "orders");
        if (instance) instance.order = order;
      }
    }

    const hiddenByAccess: string[] = [];
    const visible: WorkingInstance[] = [];
    for (const instance of [...working.values()].sort(compareInstances)) {
      // Access first: settings of an extension the user cannot see are not their concern.
      if (!meetsExtensionRequirements(instance.extension.requirements, access)) {
        hiddenByAccess.push(instance.instanceId);
        continue;
      }
      const settings = { ...instance.extension.defaultSettings, ...instance.settings };
      const problems = instance.extension.validateSettings?.(settings) ?? [];
      if (problems.length > 0) {
        found.push({
          code: "invalid-settings",
          message: `"${instance.instanceId}" has invalid settings: ${problems.join("; ")}`,
          slot: slotName,
          extensionId: instance.extension.id,
          instanceId: instance.instanceId,
        });
        continue;
      }
      visible.push({ ...instance, settings });
    }

    if (slot.maxInstances !== undefined && visible.length > slot.maxInstances) {
      for (const dropped of visible.splice(slot.maxInstances)) {
        found.push({
          code: "slot-full",
          message: `Slot "${slotName}" shows at most ${slot.maxInstances}; "${dropped.instanceId}" is not shown.`,
          slot: slotName,
          instanceId: dropped.instanceId,
        });
      }
    }

    const instances: ResolvedExtensionInstance[] = visible.map((instance) => ({
      instanceId: instance.instanceId,
      extensionId: instance.extension.id,
      module: instance.extension.module,
      title: instance.extension.title,
      order: instance.order,
      settings: instance.settings,
    }));
    return { slot: slotName, instances, hiddenByAccess, diagnostics: found };
  };

  const loadExtension = (id: string) => {
    const cached = loads.get(id);
    if (cached) return cached;
    const extension = extensions.get(id);
    if (!extension) return Promise.reject(new Error(`Extension "${id}" is not registered.`));
    const loading = Promise.resolve()
      .then(() => extension.load())
      .then((parcel) => {
        if (!parcel || typeof parcel.mount !== "function" || typeof parcel.unmount !== "function") {
          throw new Error(`Extension "${id}" did not load a parcel with mount and unmount.`);
        }
        return parcel;
      });
    loads.set(id, loading);
    loading.catch(() => {
      if (loads.get(id) === loading) loads.delete(id);
    });
    return loading;
  };

  return {
    apiVersion: EXTENSION_API_VERSION,
    registerSlot,
    registerExtension,
    getSlot: (name) => slots.get(name),
    getExtension: (id) => extensions.get(id),
    resolveSlot,
    loadExtension,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    getDiagnostics: () => [...diagnostics],
  };
}

const REGISTRY_KEY = Symbol.for("@moh-sso/microfrontend/extension-registry");

type RegistryHolder = { [REGISTRY_KEY]?: ExtensionRegistry };

/**
 * The page's one registry, shared by the shell and every module bundle, including
 * modules loaded from the import map with their own copy of this package.
 */
export function getExtensionRegistry(): ExtensionRegistry {
  const holder = globalThis as RegistryHolder;
  const existing = holder[REGISTRY_KEY];
  if (existing) {
    if (existing.apiVersion !== EXTENSION_API_VERSION) {
      throw new Error(
        `The page's extension registry uses API ${existing.apiVersion}, but this module was built for ${EXTENSION_API_VERSION}.`,
      );
    }
    return existing;
  }
  const registry = createExtensionRegistry();
  holder[REGISTRY_KEY] = registry;
  return registry;
}
