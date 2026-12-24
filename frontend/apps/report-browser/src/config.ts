import { defineConfigSchema, Type, validators } from "@moh-sso/framework";

const urlOrEmpty = (value: unknown) => (value === "" ? undefined : validators.isUrl()(value));

/**
 * Deployment settings (portal-config.json `modules["@moh-sso/report-browser"].config`).
 * With `moduleUrl` set, the page mounts Health BI's single-spa module
 * (@moh-sso/dwh-visualization) in place; without it, it shows Health BI in an iframe.
 */
export const reportBrowserConfig = defineConfigSchema("@moh-sso/report-browser", {
  healthBiBaseUrl: {
    _type: Type.String,
    _default: "",
    _description:
      "The Health BI server, base path included. Empty: HEALTH_BI_BASE_URL, VITE_HEALTH_BI_BASE_URL, then the production address.",
    _validators: [urlOrEmpty],
  },
  moduleUrl: {
    _type: Type.String,
    _default: "",
    _description:
      "single-spa.js of @moh-sso/dwh-visualization (Health BI without an iframe). Empty: VITE_HEALTH_BI_MODULE_URL, else the iframe.",
    _validators: [urlOrEmpty],
  },
});

type RuntimeWindow = Window & { __APP_CONFIG__?: { HEALTH_BI_BASE_URL?: string } };

export function healthBiBaseUrl(configured: string): string {
  const runtime = (window as RuntimeWindow).__APP_CONFIG__;
  return (
    configured ||
    runtime?.HEALTH_BI_BASE_URL ||
    import.meta.env.VITE_HEALTH_BI_BASE_URL ||
    "https://dashboards.health.go.ug/report-browser"
  ).replace(/\/+$/, "");
}

export function healthBiModuleUrl(configured: string): string {
  return configured || import.meta.env.VITE_HEALTH_BI_MODULE_URL || "";
}
