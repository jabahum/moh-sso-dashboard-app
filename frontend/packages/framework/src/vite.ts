/**
 * @moh-sso/framework/vite: the build settings a separately hosted portal module
 * needs, kept in step with the portal (the counterpart of OpenMRS's shared
 * webpack config). It imports nothing, so it adds no dependency to a build.
 *
 *   // vite.config.ts
 *   import react from "@vitejs/plugin-react";
 *   import { defineConfig } from "vite";
 *   import { hostedModuleConfig } from "@moh-sso/framework/vite";
 *
 *   export default defineConfig(({ mode }) =>
 *     hostedModuleConfig({ mode, entry: "src/single-spa.tsx", plugins: [react()] }),
 *   );
 */

import { cssGuardProblems, formatCssGuardProblems, type CssGuardOptions } from "./css-guard";

/**
 * Libraries the portal's import map provides. A module must not bundle them: it
 * then shares the portal's single React, router, store, Carbon and single-spa.
 * A second React breaks hooks.
 */
export const portalSharedLibraries = [
  "react",
  "react-dom",
  "react-redux",
  "react-router-dom",
  "@reduxjs/toolkit",
  "@carbon/react",
  "single-spa",
  "single-spa-react",
] as const;

/**
 * True for an import the portal provides: a shared library, one of its subpaths
 * (such as `react/jsx-runtime`), or any `@moh-sso` package (whose registries, such as
 * the extension registry and auth state, must be the portal's own).
 */
export function isPortalProvided(id: string): boolean {
  return (
    id.startsWith("@moh-sso/") ||
    portalSharedLibraries.some((name) => id === name || id.startsWith(`${name}/`))
  );
}

export {
  cssGuardProblems,
  formatCssGuardProblems,
  type CssGuardOptions,
  type CssGuardProblem,
} from "./css-guard";

type EmittedFile = { type: string; fileName: string; source?: string | Uint8Array };

/**
 * A Vite (Rollup) plugin that fails the build when an emitted stylesheet would
 * restyle the whole portal; see cssGuardProblems. hostedModuleConfig adds it.
 */
export function portalCssGuard(options: CssGuardOptions = {}) {
  return {
    name: "moh-sso-css-guard",
    generateBundle(
      this: { error: (message: string) => never },
      _options: unknown,
      bundle: Record<string, EmittedFile>,
    ) {
      for (const file of Object.values(bundle)) {
        if (file.type !== "asset" || !file.fileName.endsWith(".css")) continue;
        const css =
          typeof file.source === "string" ? file.source : new TextDecoder().decode(file.source);
        const problems = cssGuardProblems(css, options);
        if (problems.length) this.error(formatCssGuardProblems(file.fileName, problems));
      }
    },
  };
}

export type HostedModuleConfigOptions = {
  /** Vite's mode; "development" builds unminified React warnings in. */
  mode?: string;
  /** The module's entry, which exports bootstrap, mount and unmount. Default src/single-spa.tsx. */
  entry?: string;
  /** The built entry's file name, the manifest's entryUrl. Default single-spa.js. */
  fileName?: string;
  /** Vite plugins, such as @vitejs/plugin-react. */
  plugins?: unknown[];
  /** Further imports to leave out of the bundle. */
  external?: (id: string) => boolean;
  /**
   * The CSS guard (portalCssGuard): on by default. Pass options to set a
   * `scope` or `allow` selectors, or false to turn it off.
   */
  cssGuard?: CssGuardOptions | false;
};

/**
 * A Vite config for a hosted module: one browser ES module with relative URLs,
 * portal libraries left external, CORS on the preview server and
 * process.env.NODE_ENV replaced, and stylesheets checked by the CSS guard.
 * Spread or extend the result for anything else.
 */
export function hostedModuleConfig(options: HostedModuleConfigOptions = {}) {
  const {
    mode = "production",
    entry = "src/single-spa.tsx",
    fileName = "single-spa.js",
    plugins = [],
    external,
    cssGuard = {},
  } = options;
  return {
    plugins: cssGuard === false ? plugins : [...plugins, portalCssGuard(cssGuard)],
    // Relative URLs, so the build works from any host or path.
    base: "./",
    build: {
      target: "es2022",
      sourcemap: true,
      lib: {
        entry,
        formats: ["es" as const],
        fileName: () => fileName,
        cssFileName: "style",
      },
      rollupOptions: {
        external: (id: string) => isPortalProvided(id) || (external?.(id) ?? false),
      },
    },
    // The portal imports the entry from another origin. In production, set the
    // same header on your web server or CDN.
    preview: { cors: true },
    // Library builds leave process.env.NODE_ENV in place; browsers have no process.
    define: {
      "process.env.NODE_ENV": JSON.stringify(mode === "development" ? "development" : "production"),
    },
  };
}
