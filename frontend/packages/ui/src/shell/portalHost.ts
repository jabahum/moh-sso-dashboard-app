/**
 * The attribute the portal shell sets on `<html>` when it starts. A module, or a
 * shared component such as `ExternalAppHeader`, checks it to tell whether it is
 * running inside the portal, where the portal already draws the top bar, the
 * application switcher, the profile and sign-out controls and the side panel.
 * The portal shell writes the name literally in its entry (main.tsx), because it
 * builds against a released @moh-sso/ui: keep the two in step.
 */
export const PORTAL_HOST_ATTRIBUTE = "data-moh-portal";

/** True when the page is the portal shell. False outside a browser. */
export function isHostedInPortal(doc: Document | undefined = globalThis.document): boolean {
  return Boolean(doc?.documentElement?.hasAttribute(PORTAL_HOST_ATTRIBUTE));
}
