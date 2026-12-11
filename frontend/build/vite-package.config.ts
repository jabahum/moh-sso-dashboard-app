import react from "@vitejs/plugin-react";
import { readFileSync } from "node:fs";
import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";

type PackageConfigOptions = {
  packageUrl: string;
  name: string;
  /** Entry points by output name, relative to the package. Defaults to `{ index: "./src/index.ts" }`. */
  entries?: Record<string, string>;
};

export function definePackageConfig({
  packageUrl,
  name,
  entries = { index: "./src/index.ts" },
}: PackageConfigOptions) {
  const pathFromPackage = (path: string) => fileURLToPath(new URL(path, packageUrl));
  const pathFromFrontend = (path: string) => fileURLToPath(new URL(`../../${path}`, packageUrl));
  const shell = JSON.parse(readFileSync(pathFromFrontend("apps/shell/package.json"), "utf8"));

  return defineConfig({
    define: {
      "import.meta.env.VITE_APP_VERSION": JSON.stringify(
        process.env.VITE_APP_VERSION || shell.version,
      ),
      "import.meta.env.VITE_BUILD_TIME": JSON.stringify(
        process.env.VITE_BUILD_TIME || new Date().toISOString(),
      ),
    },
    plugins: [react()],
    resolve: {
      alias: [
        { find: "@moh-sso/api", replacement: pathFromFrontend("packages/api/src") },
        { find: "@moh-sso/auth", replacement: pathFromFrontend("packages/auth/src") },
        { find: "@moh-sso/config", replacement: pathFromFrontend("packages/config/src") },
        {
          find: "@moh-sso/extensions",
          replacement: pathFromFrontend("packages/extensions/src"),
        },
        {
          find: "@moh-sso/microfrontend",
          replacement: pathFromFrontend("packages/microfrontend/src"),
        },
        { find: "@moh-sso/state", replacement: pathFromFrontend("packages/state/src") },
        { find: "@moh-sso/types", replacement: pathFromFrontend("packages/types/src") },
        { find: "@moh-sso/ui", replacement: pathFromFrontend("packages/ui/src") },
        { find: "@moh-sso/utils", replacement: pathFromFrontend("packages/utils/src") },
      ],
    },
    build: {
      outDir: pathFromPackage("./dist"),
      emptyOutDir: true,
      lib: {
        entry: Object.fromEntries(
          Object.entries(entries).map(([entryName, path]) => [entryName, pathFromPackage(path)]),
        ),
        name,
        formats: ["es"],
        fileName: (_format, entryName) => `${entryName}.js`,
      },
      rollupOptions: {
        external: [
          // Share the host renderer and JSX runtimes as well as the root peers.
          // Exact root names alone let react-dom/client embed its own version.
          /^react(?:-dom)?(?:\/|$)/,
          "react-redux",
          "react-router-dom",
          "@reduxjs/toolkit",
          "@carbon/react",
          "@carbon/react/icons",
          "@moh-sso/api",
          "@moh-sso/auth",
          "@moh-sso/config",
          // @moh-sso/extensions is left out on purpose: @moh-sso/microfrontend
          // bundles it, so the import map needs no entry for it. Its registry and
          // host context are page-wide, so every bundled copy shares them.
          "@moh-sso/framework",
          "@moh-sso/microfrontend",
          "@moh-sso/state",
          "@moh-sso/types",
          "@moh-sso/ui",
          "@moh-sso/utils",
        ],
      },
    },
  });
}
