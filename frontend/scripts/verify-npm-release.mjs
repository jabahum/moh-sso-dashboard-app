/* global console, process, URL, fetch, setTimeout, AbortSignal */
import { existsSync, readdirSync, readFileSync, realpathSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const frontend = fileURLToPath(new URL("../", import.meta.url));
export function releaseModules(root = frontend) {
  const shell = JSON.parse(readFileSync(join(root, "apps/shell/package.json"), "utf8"));
  if (shell.private !== true) throw new Error("The shell must remain private");
  const modules = ["apps", "packages"].flatMap((group) =>
    readdirSync(join(root, group)).flatMap((name) => {
      const path = join(root, group, name, "package.json");
      if (!existsSync(path) || (group === "apps" && name === "shell")) return [];
      const pkg = JSON.parse(readFileSync(path, "utf8"));
      if (pkg.private !== false || pkg.publishConfig?.access !== "public")
        throw new Error(`${pkg.name} must be publishable with public access`);
      if (
        pkg.repository?.url !== "git+https://github.com/mohuganda/moh-sso-dashboard.git" ||
        pkg.repository.directory !== `frontend/${group}/${name}`
      )
        throw new Error(
          `${pkg.name} must identify its upstream repository and workspace directory`,
        );
      if (
        pkg.publishConfig.registry &&
        pkg.publishConfig.registry.replace(/\/$/, "") !== "https://registry.npmjs.org"
      )
        throw new Error(`${pkg.name} must publish to npmjs.org`);
      return [{ name: pkg.name, version: pkg.version }];
    }),
  );
  if (!modules.length) throw new Error("No frontend modules to release");
  return modules;
}
const registry = "https://registry.npmjs.org";

// npm's CDN can keep answering 404 for an exact version URL for several minutes
// after the version is published, if that URL was asked for just before. Every
// lookup therefore carries a unique query string, and a 404 is checked against
// the package's version list, which npm updates on publish.
export async function npmLookup(module, { fetcher = fetch, now = Date.now } = {}) {
  const name = encodeURIComponent(module.name);
  const fresh = `cache=${now()}`;
  const get = (path, accept) =>
    fetcher(`${registry}/${path}?${fresh}`, {
      signal: AbortSignal.timeout(15000),
      headers: { Accept: accept, "Cache-Control": "no-cache" },
    });
  const exact = await get(`${name}/${encodeURIComponent(module.version)}`, "application/json");
  if (exact.status !== 404) return exact;
  const listing = await get(name, "application/vnd.npm.install-v1+json");
  if (!listing.ok) return listing.status === 404 ? exact : listing;
  const published = (await listing.json()).versions?.[module.version];
  if (!published) return exact;
  return {
    status: 200,
    ok: true,
    json: async () => ({ ...published, name: published.name ?? module.name }),
  };
}

export async function verifyNpmRelease(
  modules,
  {
    lookup = (module) => npmLookup(module),
    // About ten minutes: propagation has taken more than five.
    attempts = 61,
    wait = () => new Promise((resolve) => setTimeout(resolve, 10000)),
  } = {},
) {
  let pending = modules;
  for (let attempt = 0; attempt < attempts; attempt++) {
    const missing = [];
    for (const module of pending) {
      const response = await lookup(module);
      if (response.status === 404 || response.status >= 500) {
        missing.push(module);
        continue;
      }
      if (!response.ok)
        throw new Error(
          `npm lookup failed for ${module.name}@${module.version}: HTTP ${response.status}`,
        );
      const published = await response.json();
      if (
        published.name !== module.name ||
        published.version !== module.version ||
        !published.dist?.tarball
      )
        throw new Error(`Unexpected npm metadata for ${module.name}@${module.version}`);
    }
    if (!missing.length) return;
    pending = missing;
    if (attempt + 1 < attempts) await wait();
  }
  throw new Error(
    `Frontend release incomplete; missing npm versions: ${pending.map((module) => `${module.name}@${module.version}`).join(", ")}`,
  );
}
if (process.argv[1] && realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    const modules = releaseModules();
    if (process.argv[2] === "--check")
      console.log(`Validated ${modules.length} public npm modules; shell excluded.`);
    else {
      await verifyNpmRelease(modules);
      console.log(`Confirmed all ${modules.length} frontend module versions on npm.`);
    }
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
