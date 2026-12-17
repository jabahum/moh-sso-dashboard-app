import type { PortalRuntimeConfig } from "./portal";

type ShellRuntimeConfig = {
  singleSpaOrchestration?: boolean;
  microfrontendMode?: "local" | "remote";
  microfrontendMountMode?: "hybrid" | "orchestrated";
  /** Shows extension slots, such as the Admin Overview widgets. Off by default. */
  dashboardExtensions?: boolean;
  /** Deployment configuration for extension slots, keyed by slot name. */
  extensionSlots?: Record<string, unknown>;
  /** Loads public/devtools.js's module overrides and panel. Off by default. */
  devtools?: boolean;
  /**
   * Fills Home's panels that have no backend yet (data-check tasks, access requests,
   * due dates, affected systems) with labelled sample data, for previews. Off by default.
   */
  homeSampleData?: boolean;
  /** The deployment's portal-config.json: branding, modules and extension modules. */
  portal?: PortalRuntimeConfig;
};

const DEFAULT_DEV_CONFIG: Required<ShellRuntimeConfig> = {
  singleSpaOrchestration: false,
  microfrontendMode: "local",
  microfrontendMountMode: "hybrid",
  dashboardExtensions: false,
  devtools: false,
  homeSampleData: false,
  extensionSlots: {},
  portal: {},
};

const runtimeConfig = (
  window as Window & {
    __APP_CONFIG__?: ShellRuntimeConfig;
  }
).__APP_CONFIG__;

const isLocalDevelopmentHost =
  window.location.hostname === "localhost" ||
  window.location.hostname === "127.0.0.1" ||
  window.location.hostname === "::1";

export const APP_CONFIG: Required<ShellRuntimeConfig> = isLocalDevelopmentHost
  ? {
      ...DEFAULT_DEV_CONFIG,
      ...runtimeConfig,
      singleSpaOrchestration: false,
      microfrontendMode: "local",
      microfrontendMountMode: "hybrid",
    }
  : {
      ...DEFAULT_DEV_CONFIG,
      ...runtimeConfig,
    };
