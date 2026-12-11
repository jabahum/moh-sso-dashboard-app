import {
  type CSSProperties,
  type ReactNode,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import type { MountParcel } from "./host";
import { useMountParcel } from "./context";
import { type ExtensionInstanceHandle, mountExtensionInstance } from "./instance";
import { type ExtensionRegistry, getExtensionRegistry } from "./registry";
import type {
  ExtensionAccessContext,
  ExtensionConfigurationLayer,
  ExtensionDiagnostic,
  ExtensionFailure,
  ExtensionMountProps,
  ExtensionRuntimeServices,
  ExtensionSettings,
  ResolvedExtensionInstance,
} from "./types";

export type ExtensionSlotServices = Omit<ExtensionRuntimeServices, "slotState" | "onRenderError">;

export type ExtensionSlotErrorProps = {
  instance: ResolvedExtensionInstance;
  failure: ExtensionFailure;
  retry: () => void;
};

export type ExtensionSlotProps = {
  /** The registered slot to render. */
  name: string;
  /** Accessible name of the slot's region, e.g. "Widgets". */
  label: string;
  /**
   * Who is looking. Keep its identity stable (useMemo) and change it when the user,
   * permissions or flags change; the slot re-resolves then.
   */
  access: ExtensionAccessContext;
  /** Configuration layers, lowest precedence first. Keep the array's identity stable. */
  configuration?: readonly ExtensionConfigurationLayer[];
  /** Runtime services passed to every instance. Keep the object's identity stable. */
  services?: ExtensionSlotServices;
  /** JSON data shared with every instance, e.g. a selected period. */
  slotState?: ExtensionSettings;
  /** Rendered instead of the slot when it has no instances. Nothing by default. */
  fallback?: ReactNode;
  renderLoading?: (instance: ResolvedExtensionInstance) => ReactNode;
  renderError?: (props: ExtensionSlotErrorProps) => ReactNode;
  /** Receives resolution problems (ids and messages only) whenever they change. */
  onDiagnostics?: (diagnostics: readonly ExtensionDiagnostic[]) => void;
  /** Logs resolution problems and instance failures to the console. */
  debug?: boolean;
  className?: string;
  itemClassName?: string;
  /** Drop the default responsive grid and style the slot with `className` alone. */
  unstyled?: boolean;
  /** Defaults to the page's registry. */
  registry?: ExtensionRegistry;
  /** Defaults to the enclosing application's mountParcel (orchestrated mode). */
  mountParcel?: MountParcel;
};

// The host owns layout: a responsive grid tuned with CSS custom properties.
const gridStyle: CSSProperties = {
  display: "grid",
  gridTemplateColumns:
    "repeat(auto-fill, minmax(min(100%, var(--moh-extension-slot-min-width, 20rem)), 1fr))",
  gap: "var(--moh-extension-slot-gap, 1rem)",
  alignItems: "start",
};

function defaultLoading(instance: ResolvedExtensionInstance) {
  return (
    <p className="moh-extension-slot__loading" role="status">
      Loading {instance.title}…
    </p>
  );
}

function defaultError({ instance, retry }: ExtensionSlotErrorProps) {
  return (
    <div className="moh-extension-slot__error" role="alert">
      <p>{instance.title} could not be shown.</p>
      <button type="button" onClick={retry}>
        Try again
      </button>
    </div>
  );
}

/** Settings and slot state are JSON, so equal content means no update is needed. */
function sameJson(a: unknown, b: unknown) {
  return a === b || JSON.stringify(a) === JSON.stringify(b);
}

/** Changes whenever the registry does, so the slot re-resolves. */
function useRegistryRevision(registry: ExtensionRegistry) {
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const bump = () => setRevision((current) => current + 1);
    const unsubscribe = registry.subscribe(bump);
    // A registration between the first render and this subscription sent no
    // notification to this slot: resolve once more to pick it up.
    bump();
    return unsubscribe;
  }, [registry]);
  return revision;
}

type ItemStatus = "loading" | "mounted" | "failed";

type ItemProps = {
  instance: ResolvedExtensionInstance;
  slotName: string;
  registry: ExtensionRegistry;
  services: ExtensionSlotServices | undefined;
  slotState: ExtensionSettings | undefined;
  mountParcel: MountParcel | undefined;
  renderLoading: (instance: ResolvedExtensionInstance) => ReactNode;
  renderError: (props: ExtensionSlotErrorProps) => ReactNode;
  debug: boolean;
  className?: string;
};

function ExtensionSlotItem({
  instance,
  slotName,
  registry,
  services,
  slotState,
  mountParcel,
  renderLoading,
  renderError,
  debug,
  className,
}: ItemProps) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const handleRef = useRef<ExtensionInstanceHandle | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [status, setStatus] = useState<ItemStatus>("loading");
  const [failure, setFailure] = useState<ExtensionFailure | null>(null);
  const { extensionId, instanceId } = instance;

  // Settings and slot state keep their identity while their content is unchanged,
  // so re-resolving the slot does not update every instance.
  const settingsRef = useRef(instance.settings);
  if (!sameJson(settingsRef.current, instance.settings)) settingsRef.current = instance.settings;
  const settings = settingsRef.current;
  const slotStateRef = useRef(slotState);
  if (!sameJson(slotStateRef.current, slotState)) slotStateRef.current = slotState;
  const sharedState = slotStateRef.current;

  const props = useMemo<ExtensionMountProps>(
    () => ({ ...services, extensionId, instanceId, slotName, settings, slotState: sharedState }),
    [services, extensionId, instanceId, slotName, settings, sharedState],
  );
  const latestProps = useRef(props);
  const debugRef = useRef(debug);
  useLayoutEffect(() => {
    debugRef.current = debug;
  }, [debug]);

  useLayoutEffect(() => {
    latestProps.current = props;
    handleRef.current?.update(props);
  }, [props]);

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return undefined;
    let active = true;
    setStatus("loading");
    setFailure(null);
    const handle = mountExtensionInstance({
      host,
      extensionId,
      load: () => registry.loadExtension(extensionId),
      props: latestProps.current,
      mountParcel,
      onStateChange: (state) => {
        if (active && state === "mounted") setStatus("mounted");
      },
      onError: (error) => {
        if (debugRef.current || error.stage !== "unmount") {
          console.error(
            `Extension ${extensionId} (${instanceId}) failed at ${error.stage}`,
            error.error,
          );
        }
        if (!active || error.stage === "unmount") return;
        setFailure(error);
        setStatus("failed");
      },
    });
    handleRef.current = handle;
    return () => {
      active = false;
      if (handleRef.current === handle) handleRef.current = null;
      void handle.unmount();
    };
  }, [registry, extensionId, instanceId, mountParcel, attempt]);

  const retry = useCallback(() => setAttempt((current) => current + 1), []);

  return (
    <section
      className={className}
      aria-label={instance.title}
      aria-busy={status === "loading"}
      data-extension-id={extensionId}
      data-extension-instance={instanceId}
      data-extension-state={status}
    >
      {status === "loading" && renderLoading(instance)}
      {status === "failed" && failure && renderError({ instance, failure, retry })}
      <div ref={hostRef} hidden={status === "failed"} />
    </section>
  );
}

/**
 * Renders the extension instances configured for a slot, in order. Each instance
 * loads, mounts and fails on its own: one broken extension shows its own error
 * and retry while the others keep working. Instances keep their mounted state
 * across reordering, and are unmounted when they leave the slot or the slot is
 * removed.
 */
export function ExtensionSlot({
  name,
  label,
  access,
  configuration,
  services,
  slotState,
  fallback = null,
  renderLoading = defaultLoading,
  renderError = defaultError,
  onDiagnostics,
  debug = false,
  className,
  itemClassName,
  unstyled = false,
  registry: registryProp,
  mountParcel: mountParcelProp,
}: ExtensionSlotProps) {
  const registry = useMemo(() => registryProp ?? getExtensionRegistry(), [registryProp]);
  const contextMountParcel = useMountParcel();
  const mountParcel = mountParcelProp ?? contextMountParcel;
  const revision = useRegistryRevision(registry);

  const resolution = useMemo(
    () => registry.resolveSlot(name, access, configuration),
    // The revision re-resolves after registrations change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [registry, name, access, configuration, revision],
  );

  const diagnosticsKey = JSON.stringify(resolution.diagnostics);
  const reportDiagnostics = useRef(onDiagnostics);
  reportDiagnostics.current = onDiagnostics;
  useEffect(() => {
    const { diagnostics } = resolution;
    reportDiagnostics.current?.(diagnostics);
    if (debug) {
      for (const diagnostic of diagnostics)
        console.warn(`[extensions] ${diagnostic.code}: ${diagnostic.message}`);
    }
    // Report when the problems change, not on every resolution.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [diagnosticsKey, debug]);

  // Keep focus in the slot when the instance holding it is removed. Native
  // listeners also see focus inside parcels, which render in their own roots.
  const rootRef = useRef<HTMLDivElement | null>(null);
  const focusedInstance = useRef<string | null>(null);
  const hasInstances = resolution.instances.length > 0;
  useEffect(() => {
    const root = rootRef.current;
    if (!root) return undefined;
    const onFocusIn = (event: FocusEvent) => {
      const item = (event.target as Element | null)?.closest?.("[data-extension-instance]");
      focusedInstance.current = item?.getAttribute("data-extension-instance") ?? null;
    };
    const onFocusOut = (event: FocusEvent) => {
      // Focus moved somewhere else on purpose; a removed element reports no target.
      const next = event.relatedTarget as Node | null;
      if (next && !root.contains(next)) focusedInstance.current = null;
    };
    root.addEventListener("focusin", onFocusIn);
    root.addEventListener("focusout", onFocusOut);
    return () => {
      root.removeEventListener("focusin", onFocusIn);
      root.removeEventListener("focusout", onFocusOut);
    };
  }, [hasInstances]);
  const instanceIds = resolution.instances.map((instance) => instance.instanceId).join("\n");
  useLayoutEffect(() => {
    const removed = focusedInstance.current;
    if (!removed || instanceIds.split("\n").includes(removed)) return;
    focusedInstance.current = null;
    const root = rootRef.current;
    const active = root?.ownerDocument.activeElement;
    // Only when focus fell to the page because its element went away.
    if (root && (!active || active === root.ownerDocument.body)) {
      root.focus({ preventScroll: true });
    }
  }, [instanceIds]);

  if (resolution.instances.length === 0) return <>{fallback}</>;

  return (
    <div
      ref={rootRef}
      role="region"
      aria-label={label}
      tabIndex={-1}
      className={className}
      style={unstyled ? undefined : gridStyle}
      data-extension-slot={name}
    >
      {resolution.instances.map((instance) => (
        <ExtensionSlotItem
          key={instance.instanceId}
          instance={instance}
          slotName={name}
          registry={registry}
          services={services}
          slotState={slotState}
          mountParcel={mountParcel}
          renderLoading={renderLoading}
          renderError={renderError}
          debug={debug}
          className={itemClassName}
        />
      ))}
    </div>
  );
}
