// Contracts of the portal extension system: modules contribute independently
// loaded UI features ("extensions") to named places in a host screen ("slots").
// Configuration is data only; it adds, removes, orders and configures instances.
// See docs/portal-extension-system.md.

import type { EventBus, HostAuthState, HostHealthContext } from "./host";

/** A JSON value, so settings and configuration stay serializable data. */
export type ExtensionSettingValue =
  | string
  | number
  | boolean
  | null
  | readonly ExtensionSettingValue[]
  | { readonly [key: string]: ExtensionSettingValue };

export type ExtensionSettings = { readonly [key: string]: ExtensionSettingValue };

/**
 * Who may see an extension. Field names and meaning match MicrofrontendRoute and
 * the shell's PermissionRoute: every listed condition must hold.
 */
export type ExtensionRequirements = {
  /** All of these permissions. */
  requiredPermissions?: readonly string[];
  /** At least one of these permissions. */
  requiredAnyPermissions?: readonly string[];
  /** Access to every one of these systems. */
  requiredSystems?: readonly string[];
  requiredSystemRoles?: ReadonlyArray<{ system: string; role: string }>;
  /** Every one of these feature flags must be enabled. */
  featureFlags?: readonly string[];
};

/** What the host knows about the signed-in user, used to filter extensions. */
export type ExtensionAccessContext = {
  hasAllPermissions: (permissions: readonly string[]) => boolean;
  hasAnyPermission: (permissions: readonly string[]) => boolean;
  hasSystem: (system: string) => boolean;
  hasSystemRole: (system: string, role: string) => boolean;
  /** Absent means no feature flag is enabled. */
  isFeatureEnabled?: (flag: string) => boolean;
};

/** A named place in a host screen that renders extension instances. */
export type SlotDefinition = {
  /** Dotted, stable name, e.g. "admin.home.widgets". */
  name: string;
  /** Package that owns the host screen, e.g. "@moh-sso/shell". */
  owner: string;
  description?: string;
  /** Instances beyond this many, after ordering, are not rendered. */
  maxInstances?: number;
};

/** Which instance is mounting, and its resolved settings. */
export type ExtensionInstanceProps<S extends ExtensionSettings = ExtensionSettings> = {
  extensionId: string;
  instanceId: string;
  slotName: string;
  settings: S;
};

/**
 * Services the host passes to every instance. A parcel renders in its own React
 * root, outside the host's React tree, so it gets these as props, never by
 * reaching into the host's contexts or router.
 */
export type ExtensionRuntimeServices = {
  auth?: HostAuthState;
  apiBaseUrl?: string;
  eventBus?: EventBus;
  healthContext?: HostHealthContext;
  /** Navigate the portal to a path, through the host's router. */
  navigate?: (to: string) => void;
  /** Data the host shares with every instance in the slot, e.g. a selected period. */
  slotState?: ExtensionSettings;
  /** Reports an error a parcel caught while rendering; filled in by the mounting adapter. */
  onRenderError?: (error: unknown) => void;
};

/** Everything a parcel lifecycle receives, apart from the element it mounts into. */
export type ExtensionMountProps<S extends ExtensionSettings = ExtensionSettings> =
  ExtensionInstanceProps<S> & ExtensionRuntimeServices;

/**
 * The single-spa parcel an extension's `load` resolves to. `mount` and `unmount`
 * are required. Without `update`, the host unmounts and remounts the instance
 * when its props change. One parcel object serves every instance of its
 * extension at once, so it keeps per-instance state by `domElement`.
 */
export type ExtensionParcel<P extends ExtensionMountProps = ExtensionMountProps> = {
  bootstrap?: (props: P) => Promise<void> | void;
  mount: (props: P & { domElement: HTMLElement }) => Promise<void> | void;
  unmount: (props: P & { domElement: HTMLElement }) => Promise<void> | void;
  update?: (props: P & { domElement: HTMLElement }) => Promise<void> | void;
};

/** Where an extension appears when no configuration says otherwise. */
export type ExtensionDefaultSlot = {
  slot: string;
  /** Distinguishes several default instances of one extension in a slot. */
  key?: string;
  order?: number;
  settings?: ExtensionSettings;
};

export type ExtensionDefinition = {
  /** Dotted, stable id, e.g. "report-scheduler.scheduled-reports-summary". */
  id: string;
  /** Package that provides the extension. */
  module: string;
  /** EXTENSION_API_VERSION the extension was built against. */
  apiVersion: number;
  title: string;
  requirements?: ExtensionRequirements;
  defaultSettings?: ExtensionSettings;
  /** Returns problems with the merged settings; any problem hides the instance. */
  validateSettings?: (settings: ExtensionSettings) => readonly string[];
  defaultSlots?: readonly ExtensionDefaultSlot[];
  /** Loads the extension's UI. Called only for instances the user may see. */
  load: () => Promise<ExtensionParcel>;
};

/** One configuration change set for a slot. Applied as remove, add, configure, order. */
export type SlotConfiguration = {
  /** Instance ids to remove. */
  remove?: readonly string[];
  add?: ReadonlyArray<{
    extension: string;
    key?: string;
    order?: number;
    settings?: ExtensionSettings;
  }>;
  /** Settings merged (shallowly) onto an instance's current settings. */
  configure?: { readonly [instanceId: string]: ExtensionSettings };
  /** New order for existing instances. */
  order?: { readonly [instanceId: string]: number };
};

/**
 * Configuration from one source. Layers are applied in the order given, after
 * the extensions' own defaults, so a later layer overrides an earlier one.
 */
export type ExtensionConfigurationLayer = {
  /** Where this layer comes from, e.g. "deployment"; used in diagnostics. */
  source: string;
  slots: { readonly [slotName: string]: SlotConfiguration };
};

/** An instance a slot should render, in order. */
export type ResolvedExtensionInstance = {
  instanceId: string;
  extensionId: string;
  module: string;
  title: string;
  order: number | undefined;
  settings: ExtensionSettings;
};

export type ExtensionDiagnosticCode =
  | "incompatible-api-version"
  | "duplicate-extension"
  | "duplicate-slot"
  | "invalid-definition"
  | "unknown-slot"
  | "unknown-extension"
  | "unknown-instance"
  | "duplicate-instance"
  | "invalid-settings"
  | "slot-full";

/** A problem found while registering or resolving. Never contains user data or tokens. */
export type ExtensionDiagnostic = {
  code: ExtensionDiagnosticCode;
  message: string;
  slot?: string;
  extensionId?: string;
  instanceId?: string;
  source?: string;
};

export type SlotResolution = {
  slot: string;
  instances: ResolvedExtensionInstance[];
  /** Instances configured for the slot that the user may not see. */
  hiddenByAccess: string[];
  diagnostics: ExtensionDiagnostic[];
};

/** Why an instance failed; used by slot hosts to show per-instance errors. */
export type ExtensionFailure = {
  stage: "load" | "bootstrap" | "mount" | "update" | "unmount" | "render";
  extensionId: string;
  instanceId?: string;
  error: unknown;
};
