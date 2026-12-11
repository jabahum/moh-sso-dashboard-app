/**
 * What a host page gives extensions. `@moh-sso/microfrontend` builds its
 * application props from these, so the two packages describe the same runtime.
 */

export type AppEvent = {
  type: string;
  source: string;
  payload?: unknown;
};

export type EventBus = {
  publish: (event: AppEvent) => void;
  subscribe: (type: string, handler: (event: AppEvent) => void) => () => void;
};

/** A parcel mounted by single-spa's mountParcel. */
export type SingleSpaParcel = {
  mountPromise: Promise<unknown>;
  unmount: () => Promise<unknown>;
  update?: (props: Record<string, unknown>) => Promise<unknown>;
};

/**
 * single-spa's application-bound mountParcel. In orchestrated mode single-spa
 * passes it to every application, and the parcels it mounts are unmounted with
 * that application.
 */
export type MountParcel = (
  config: object,
  props: Record<string, unknown> & { domElement: HTMLElement },
) => SingleSpaParcel;

/** The signed-in state the portal shares with applications and extensions. */
export type HostAuthState = {
  isAuthenticated: boolean;
  user?: unknown;
};

/** The health context the portal shares with applications and extensions. */
export type HostHealthContext = {
  activeContext?: {
    id: string;
    code: string;
    name: string;
    contextType: string;
  };
  contexts: Array<{
    id: string;
    code: string;
    name: string;
    contextType: string;
    scopeMode: string;
    assignmentType: string;
  }>;
  selectContext?: (contextId: string) => Promise<void>;
};
