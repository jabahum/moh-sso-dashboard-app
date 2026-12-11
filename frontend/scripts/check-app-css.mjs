/* global console, process, URL */
// The CSS guard (packages/framework/src/css-guard.ts) over the portal's own
// built apps: no app may ship CSS that restyles the rest of the portal, because
// an app's stylesheet stays on the page after the user navigates away.
// Run after `npm run build:apps`.
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { loadCssGuard } from "./css-guard-loader.mjs";

const root = fileURLToPath(new URL("..", import.meta.url));

// Selectors from third-party stylesheets that were checked and accepted.
const allow = [
  // @carbon/charts/styles.css: background-clip on table cells, in Firefox only.
  ".cds--data-table td",
];

function cssFiles(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return cssFiles(path);
    return name.endsWith(".css") ? [path] : [];
  });
}

const { cssGuardProblems, formatCssGuardProblems } = await loadCssGuard();
const failures = [];
let checked = 0;
for (const app of readdirSync(join(root, "apps"))) {
  if (app === "shell") continue; // The shell owns the page's global styles.
  const dist = join(root, "apps", app, "dist");
  let files;
  try {
    files = cssFiles(dist);
  } catch {
    failures.push(`apps/${app}/dist is missing; run npm run build:apps first`);
    continue;
  }
  for (const file of files) {
    checked++;
    const problems = cssGuardProblems(readFileSync(file, "utf8"), { allow });
    if (problems.length) failures.push(formatCssGuardProblems(file.slice(root.length), problems));
  }
}
if (failures.length) {
  console.error(failures.join("\n\n"));
  process.exit(1);
}
console.log(`CSS guard passed: ${checked} app stylesheet(s) style only their own markup.`);
