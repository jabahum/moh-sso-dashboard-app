import { createReactMicrofrontendLifecycle } from "@moh-sso/microfrontend";
import { HostedExampleRoot } from "./root.component";
import { assetUrl } from "./assets";

/**
 * The portal shell imports this file (the manifest's entryUrl) and calls these
 * three lifecycle functions. They must be named exports.
 */
const lifecycle = createReactMicrofrontendLifecycle(HostedExampleRoot);

// Vite writes this module's CSS to dist/style.css. Load it next to the entry
// so it works wherever the build is hosted.
function ensureStylesheet() {
  const href = assetUrl("style.css");
  if (!document.querySelector(`link[data-hosted-example][href="${href}"]`)) {
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = href;
    link.dataset.hostedExample = "";
    document.head.append(link);
  }
}

export const bootstrap: typeof lifecycle.bootstrap = async (props) => {
  ensureStylesheet();
  return lifecycle.bootstrap(props);
};
export const mount = lifecycle.mount;
export const unmount = lifecycle.unmount;
