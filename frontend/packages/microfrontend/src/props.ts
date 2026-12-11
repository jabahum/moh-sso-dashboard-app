import type { EventBus, HostAuthState, HostHealthContext, MountParcel } from "@moh-sso/extensions";

export type { AppEvent, EventBus, MountParcel, SingleSpaParcel } from "@moh-sso/extensions";

export type MicrofrontendRuntimeProps = {
  basename: string;
  /** Set in orchestrated mode; extension slots inside the app mount through it. */
  mountParcel?: MountParcel;
  auth?: HostAuthState;
  apiBaseUrl?: string;
  eventBus?: EventBus;
  healthContext?: HostHealthContext;
  /**
   * Public runtime settings from a hosted application's manifest
   * (`spec.launch.config`). Values are strings; never secrets. The shell also
   * passes each entry as a top-level prop, as single-spa does with customProps,
   * unless it names one of the props above.
   */
  config?: Readonly<Record<string, string>>;
};

export type MicrofrontendMountProps = MicrofrontendRuntimeProps & {
  domElement: HTMLElement;
};

declare global {
  interface Window {
    __MOH_SSO_AUTH__?: MicrofrontendRuntimeProps["auth"];
    __MOH_SSO_HEALTH_CONTEXT__?: MicrofrontendRuntimeProps["healthContext"];
  }
}
