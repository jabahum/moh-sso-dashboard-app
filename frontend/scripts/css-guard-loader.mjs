// Loads the CSS guard from the framework's TypeScript source, so repository
// scripts use the same rules as @moh-sso/framework/vite without a package build.
/* global Buffer, URL */
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

export async function loadCssGuard() {
  const entry = fileURLToPath(new URL("../packages/framework/src/css-guard.ts", import.meta.url));
  const result = await build({
    entryPoints: [entry],
    bundle: true,
    write: false,
    format: "esm",
    platform: "neutral",
  });
  const code = Buffer.from(result.outputFiles[0].text).toString("base64");
  return import(`data:text/javascript;base64,${code}`);
}
