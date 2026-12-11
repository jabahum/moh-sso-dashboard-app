import { type Context, createContext, useContext } from "react";

import type { MountParcel } from "./host";

/** What an application tells the extension slots rendered inside it. */
export type ExtensionHostContextValue = {
  /** single-spa's mountParcel in orchestrated mode; undefined in hybrid mode. */
  mountParcel?: MountParcel;
};

const CONTEXT_KEY = Symbol.for("@moh-sso/extensions/host-context");

type ContextHolder = { [CONTEXT_KEY]?: Context<ExtensionHostContextValue> };

/**
 * One context per page, like the registry: a module that bundles its own copy of
 * this package still reads the mountParcel its application provides.
 */
function pageContext(): Context<ExtensionHostContextValue> {
  const holder = globalThis as ContextHolder;
  holder[CONTEXT_KEY] ??= createContext<ExtensionHostContextValue>({});
  return holder[CONTEXT_KEY];
}

export const ExtensionHostContext = pageContext();

/**
 * The enclosing application's mountParcel, if single-spa orchestrates it.
 * createReactMicrofrontendLifecycle provides it from the application's props.
 */
export function useMountParcel() {
  return useContext(ExtensionHostContext).mountParcel;
}
