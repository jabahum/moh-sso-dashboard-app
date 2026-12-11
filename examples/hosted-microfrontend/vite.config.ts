import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

/**
 * Libraries the portal already loads through its import map. Leave them out of
 * the bundle: the module then shares the portal's single copy of React, the
 * router, the store and the @moh-sso packages (auth, extension registry, UI).
 * Bundling a second React breaks hooks; bundling @moh-sso packages splits
 * their registries from the portal's.
 */
const portalShared = [
  "react",
  "react-dom",
  "react-redux",
  "react-router-dom",
  "@reduxjs/toolkit",
  "@carbon/react",
  "single-spa",
  "single-spa-react",
];

const isPortalShared = (id: string) =>
  id.startsWith("@moh-sso/") ||
  portalShared.some((name) => id === name || id.startsWith(`${name}/`));

export default defineConfig(({ mode }) => ({
  plugins: [react()],
  // Relative URLs, so the build works from any host or path.
  base: "./",
  build: {
    target: "es2022",
    sourcemap: true,
    lib: {
      // One browser ES module: dist/single-spa.js is the manifest's entryUrl.
      entry: "src/single-spa.tsx",
      formats: ["es"],
      fileName: () => "single-spa.js",
      cssFileName: "style",
    },
    rollupOptions: { external: isPortalShared },
  },
  // The portal imports the entry from another origin, so allow CORS. In
  // production, set the same header on your web server or CDN.
  preview: { cors: true },
  // Library builds leave process.env.NODE_ENV in place; browsers have no process.
  define: {
    "process.env.NODE_ENV": JSON.stringify(
      mode === "development" ? "development" : "production",
    ),
  },
}));
