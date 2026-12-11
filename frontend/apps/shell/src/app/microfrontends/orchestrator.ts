import {
  resolveRuntimeBasename,
  type MicrofrontendLifecycle,
  type MicrofrontendRoute,
} from "@moh-sso/microfrontend";

import {
  announcementsLifecycles,
  auditLifecycles,
  clientsLifecycles,
  dataValidationLifecycles,
  dataVisualizerLifecycles,
  documentsLifecycles,
  eServicesLifecycles,
  emailLifecycles,
  issueTrackerLifecycles,
  reportBrowserLifecycles,
  reportSchedulerLifecycles,
  rbacLifecycles,
  surveillanceLifecycles,
  usersLifecycles,
  utilitiesLifecycles,
} from "./lifecycles";
import { getMicrofrontendContainer } from "./containers";
import { isModuleEnabled } from "../../portal";
import { registeredMicrofrontends } from "./registerApps";

type MicrofrontendMountMode = "hybrid" | "orchestrated";

type RuntimeMicrofrontendConfig = {
  singleSpaOrchestration?: boolean;
  microfrontendMode?: "local" | "remote";
  microfrontendMountMode?: MicrofrontendMountMode;
};

type SingleSpaModule = {
  registerApplication: (config: {
    name: string;
    app: () => Promise<MicrofrontendLifecycle>;
    activeWhen: Array<(location: Location) => boolean>;
    customProps: Record<string, unknown>;
  }) => void;
  start: () => void;
};

export const MICROFRONTEND_ORCHESTRATION_EVENT = "moh-sso:microfrontend-orchestration";

let orchestrationStarted = false;
let orchestrationUnavailable = false;
let orchestrationStartPromise: Promise<boolean> | null = null;

const lifecycleLoaders: Record<string, () => Promise<MicrofrontendLifecycle>> = {
  "@moh-sso/announcements": announcementsLifecycles,
  "@moh-sso/audit": auditLifecycles,
  "@moh-sso/clients": clientsLifecycles,
  "@moh-sso/data-validation": dataValidationLifecycles,
  "@moh-sso/data-visualizer": dataVisualizerLifecycles,
  "@moh-sso/documents": documentsLifecycles,
  "@moh-sso/e-services": eServicesLifecycles,
  "@moh-sso/email": emailLifecycles,
  "@moh-sso/issue-tracker": issueTrackerLifecycles,
  "@moh-sso/report-browser": reportBrowserLifecycles,
  "@moh-sso/report-scheduler": reportSchedulerLifecycles,
  "@moh-sso/rbac": rbacLifecycles,
  "@moh-sso/surveillance": surveillanceLifecycles,
  "@moh-sso/users": usersLifecycles,
  "@moh-sso/utilities": utilitiesLifecycles,
};

function notifyOrchestrationState() {
  window.dispatchEvent(
    new CustomEvent(MICROFRONTEND_ORCHESTRATION_EVENT, {
      detail: {
        started: orchestrationStarted,
        unavailable: orchestrationUnavailable,
      },
    }),
  );
}

function getRuntimeConfig() {
  const runtimeConfig = (
    window as Window & {
      __APP_CONFIG__?: RuntimeMicrofrontendConfig;
    }
  ).__APP_CONFIG__;

  return runtimeConfig;
}

export function shouldUseSingleSpaOrchestration() {
  const runtimeConfig = getRuntimeConfig();
  const orchestrationEnabled =
    runtimeConfig?.singleSpaOrchestration ??
    import.meta.env.VITE_SINGLE_SPA_ORCHESTRATION === "true";

  return (
    orchestrationEnabled &&
    getMicrofrontendMode() === "remote" &&
    getMicrofrontendMountMode() === "orchestrated"
  );
}

export function isSingleSpaOrchestrationStarted() {
  return orchestrationStarted;
}

export function isSingleSpaOrchestrationUnavailable() {
  return orchestrationUnavailable;
}

function getMicrofrontendMode() {
  const runtimeConfig = getRuntimeConfig();
  return runtimeConfig?.microfrontendMode ?? import.meta.env.VITE_MICROFRONTEND_MODE ?? "local";
}

function getMicrofrontendMountMode(): MicrofrontendMountMode {
  const runtimeConfig = getRuntimeConfig();
  return (
    runtimeConfig?.microfrontendMountMode ??
    import.meta.env.VITE_MICROFRONTEND_MOUNT_MODE ??
    "hybrid"
  );
}

function pathMatches(pathname: string, basePath: string) {
  const normalizedPathname = pathname.replace(/\/+$/, "") || "/";
  const normalizedBasePath = basePath.replace(/\/+$/, "") || "/";

  return (
    normalizedPathname === normalizedBasePath ||
    normalizedPathname.startsWith(`${normalizedBasePath}/`)
  );
}

async function loadSingleSpa(): Promise<SingleSpaModule | null> {
  try {
    return await runtimeImport("single-spa");
  } catch {
    return null;
  }
}

function routeActivePaths(route: MicrofrontendRoute) {
  const excludedPaths = (route.excludedPaths ?? []).map((path) =>
    resolveRuntimeBasename(path, import.meta.env.BASE_URL),
  );

  return (route.paths ?? [route.path])
    .map((path) => resolveRuntimeBasename(path, import.meta.env.BASE_URL))
    .map((activePath) => (pathname: string) => {
      if (!pathMatches(pathname, activePath)) {
        return false;
      }

      return !excludedPaths.some((excludedPath) => pathMatches(pathname, excludedPath));
    });
}

type MicrofrontendPreloads = Record<string, { modules?: string[]; styles?: string[] }>;

function addPreload(href: string, rel: "modulepreload" | "preload") {
  if (typeof href !== "string" || !href.startsWith("/") || href.startsWith("//")) {
    return;
  }

  const existing = Array.from(document.head.querySelectorAll<HTMLLinkElement>("link[href]"));
  if (existing.some((link) => link.getAttribute("href") === href)) {
    return;
  }

  const link = document.createElement("link");
  link.rel = rel;
  link.href = href;
  if (rel === "preload") {
    // Matches the <link rel="stylesheet"> that the microfrontend entry adds.
    link.as = "style";
  } else {
    link.crossOrigin = "anonymous";
  }
  document.head.appendChild(link);
}

/**
 * Starts fetching the microfrontend for the current route before the shell
 * has authenticated and mounted it. The build writes each app's static module
 * graph and stylesheets to the moh-microfrontend-preloads manifest in
 * index.html (scripts/inline-import-map.mjs). Without the manifest, or outside
 * orchestrated mode, this does nothing.
 */
export function preloadActiveMicrofrontend(pathname = window.location.pathname) {
  try {
    if (!shouldUseSingleSpaOrchestration()) {
      return;
    }

    const route = registeredMicrofrontends.find(
      (candidate) =>
        isModuleEnabled(candidate.appName) &&
        routeActivePaths(candidate).some((isActive) => isActive(pathname)),
    );
    const manifestText = document.getElementById("moh-microfrontend-preloads")?.textContent;
    if (!route || !manifestText) {
      return;
    }

    const preloads = (JSON.parse(manifestText) as MicrofrontendPreloads)[route.appName];
    preloads?.modules?.forEach((href) => addPreload(href, "modulepreload"));
    preloads?.styles?.forEach((href) => addPreload(href, "preload"));
  } catch {
    // Preloading is an optimisation; the app still loads when it is mounted.
  }
}

function registerRoute(singleSpa: SingleSpaModule, route: MicrofrontendRoute) {
  const mode = getMicrofrontendMode();
  const routeBasename = resolveRuntimeBasename(route.path, import.meta.env.BASE_URL);
  const activeWhen = routeActivePaths(route).map(
    (isActive) => (location: Location) => isActive(location.pathname),
  );
  const loader =
    mode === "remote"
      ? () => runtimeImport<MicrofrontendLifecycle>(route.appName)
      : lifecycleLoaders[route.appName];

  if (!loader) {
    return;
  }

  singleSpa.registerApplication({
    name: route.appName,
    app: async () => {
      const lifecycle = await loader();
      const propsWithContainer = (props: Record<string, unknown>) => ({
        ...props,
        basename: routeBasename,
        domElement: getMicrofrontendContainer(route.appName),
      });

      return {
        bootstrap: (props) => lifecycle.bootstrap(propsWithContainer(props)),
        mount: (props) => lifecycle.mount(propsWithContainer(props)),
        unmount: (props) => lifecycle.unmount(propsWithContainer(props)),
      };
    },
    activeWhen,
    customProps: {
      basename: routeBasename,
    },
  });
}

function runtimeImport<T>(specifier: string): Promise<T> {
  const load = new Function("specifier", "return import(specifier)") as (
    specifier: string,
  ) => Promise<T>;
  return load(specifier);
}

async function startMicrofrontendOrchestrationOnce() {
  if (!shouldUseSingleSpaOrchestration()) {
    orchestrationStarted = false;
    orchestrationUnavailable = false;
    notifyOrchestrationState();
    return false;
  }

  const singleSpa = await loadSingleSpa();

  if (!singleSpa) {
    orchestrationStarted = false;
    orchestrationUnavailable = true;
    notifyOrchestrationState();
    return false;
  }

  registeredMicrofrontends
    .filter((route) => isModuleEnabled(route.appName))
    .forEach((route) => registerRoute(singleSpa, route));
  singleSpa.start();
  orchestrationStarted = true;
  orchestrationUnavailable = false;
  notifyOrchestrationState();
  return true;
}

export function startMicrofrontendOrchestration() {
  if (orchestrationStarted) {
    return Promise.resolve(true);
  }

  if (orchestrationStartPromise) {
    return orchestrationStartPromise;
  }

  orchestrationStartPromise = startMicrofrontendOrchestrationOnce().finally(() => {
    if (!orchestrationStarted) {
      orchestrationStartPromise = null;
    }
  });

  return orchestrationStartPromise;
}
