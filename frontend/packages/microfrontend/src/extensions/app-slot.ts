import { useEffect, useMemo, useRef, useState } from "react";
import { useSelector } from "react-redux";
import { selectUser } from "@moh-sso/auth";

import {
  type ExtensionAccessContext,
  type ExtensionConfigurationLayer,
  type ExtensionRegistry,
  type ExtensionSlotServices,
  getExtensionRegistry,
  type ResolvedExtensionInstance,
  type SlotConfiguration,
  type SlotDefinition,
} from "@moh-sso/extensions";

import { createExtensionAccessContext } from "./access";

type RuntimeExtensionConfig = {
  dashboardExtensions?: boolean;
  extensionSlots?: { [slotName: string]: SlotConfiguration };
};

function runtimeConfig(): RuntimeExtensionConfig {
  if (typeof window === "undefined") return {};
  return (window as Window & { __APP_CONFIG__?: RuntimeExtensionConfig }).__APP_CONFIG__ ?? {};
}

/**
 * Navigates the portal to an absolute path from inside an application, whose own
 * router only sees its basename. The shell's router and single-spa follow popstate.
 */
export function navigateToPortalUrl(to: string) {
  window.history.pushState(null, "", to);
  window.dispatchEvent(new PopStateEvent("popstate", { state: null }));
}

export type AppExtensionSlot = {
  registry: ExtensionRegistry;
  access: ExtensionAccessContext;
  configuration: readonly ExtensionConfigurationLayer[];
  services: ExtensionSlotServices;
};

export type AppExtensionSlotOptions = {
  /** Passed to every instance; usually `API.base` from `@moh-sso/config`. */
  apiBaseUrl?: string;
  /** Runs before an instance navigates, e.g. to close the panel it is in. */
  onNavigate?: () => void;
};

/**
 * What an application needs to host a slot: it registers the slot (once per page)
 * and returns the registry, who is looking, the deployment's configuration and the
 * runtime services. Null when the deployment has not turned extension slots on
 * (`dashboardExtensions` in config.js), so the screen stays as it was.
 *
 * Contributing modules are registered by the shell on every signed-in page.
 */
export function useAppExtensionSlot(
  slot: SlotDefinition,
  { apiBaseUrl, onNavigate }: AppExtensionSlotOptions = {},
): AppExtensionSlot | null {
  const config = runtimeConfig();
  const enabled = config.dashboardExtensions === true;
  const user = useSelector(selectUser);

  const registry = useMemo(() => {
    if (!enabled) return null;
    const pageRegistry = getExtensionRegistry();
    if (!pageRegistry.getSlot(slot.name)) pageRegistry.registerSlot(slot);
    return pageRegistry;
    // The definition is static: its name identifies it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, slot.name]);

  const access = useMemo(() => createExtensionAccessContext(user), [user]);
  const configuration = useMemo<ExtensionConfigurationLayer[]>(
    () => [{ source: "deployment", slots: runtimeConfig().extensionSlots ?? {} }],
    [],
  );

  // Read through a ref, so a new callback each render does not update every instance.
  const onNavigateRef = useRef(onNavigate);
  onNavigateRef.current = onNavigate;
  const services = useMemo<ExtensionSlotServices>(
    () => ({
      apiBaseUrl,
      navigate: (to: string) => {
        onNavigateRef.current?.();
        navigateToPortalUrl(to);
      },
    }),
    [apiBaseUrl],
  );

  return useMemo(
    () => (registry ? { registry, access, configuration, services } : null),
    [registry, access, configuration, services],
  );
}

/**
 * The instances a slot shows this user, kept current as registrations change, for
 * a host that renders them itself (menu items, a heading) before any is loaded.
 */
export function useResolvedSlot(
  slot: AppExtensionSlot | null,
  name: string,
): readonly ResolvedExtensionInstance[] {
  const [revision, setRevision] = useState(0);
  const registry = slot?.registry;
  useEffect(() => {
    if (!registry) return undefined;
    const bump = () => setRevision((current) => current + 1);
    const unsubscribe = registry.subscribe(bump);
    // Pick up a registration made before this subscription.
    bump();
    return unsubscribe;
  }, [registry]);
  return useMemo(
    () => (slot ? slot.registry.resolveSlot(name, slot.access, slot.configuration).instances : []),
    // The revision re-resolves after registrations change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [slot, name, revision],
  );
}
