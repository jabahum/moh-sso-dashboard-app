export type { MicrofrontendMountProps, MicrofrontendRuntimeProps } from "./props";
export type { MicrofrontendLifecycle } from "./lifecycle";
export type { MicrofrontendRoute } from "./routes";
export { resolveRuntimeBasename } from "./basename";
export { createReactMicrofrontendLifecycle } from "./react-lifecycle";
export { MICROFRONTEND_NAVIGATION_EVENT, notifyMicrofrontendNavigation } from "./navigation";
// The extension runtime lives in @moh-sso/extensions; re-exported so applications
// that import it from here keep working.
export * from "@moh-sso/extensions";
export { createExtensionAccessContext } from "./extensions/access";
export type { ReactExtensionOptions } from "./extensions/react-parcel";
export { createReactExtensionParcel } from "./extensions/react-parcel";
export type { AppExtensionSlot, AppExtensionSlotOptions } from "./extensions/app-slot";
export { navigateToPortalUrl, useAppExtensionSlot, useResolvedSlot } from "./extensions/app-slot";
export { useFeatureFlag } from "./feature-flags";
export { useModuleConfig } from "./module-config";
