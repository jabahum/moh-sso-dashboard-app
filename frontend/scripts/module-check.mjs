#!/usr/bin/env node
/* global console, process, URL, fetch */
// Checks that a separately hosted microfrontend can be loaded by the portal
// shell, the way ManifestApplication loads a manifest's entryUrl:
//
//   node scripts/module-check.mjs <entryUrl> --portal <portalUrl> [--mount] [--config '{"apiBaseUrl":"..."}']
//   make module-check URL=<entryUrl> PORTAL=<portalUrl> [MOUNT=1]
//
// It reads the portal's import map, fetches the entry (and its relative
// chunks) with the portal's Origin, then imports it in Chromium on a blank page
// at the portal's origin with that import map. With --mount it also calls
// bootstrap, mount and unmount once with minimal props.
import { chromium } from "@playwright/test";
import {
  absolutizeImportMap,
  bundledReactMarker,
  corsAllows,
  entryUrlProblem,
  importMapFromHtml,
  importMapResolves,
  importSpecifiers,
  isBareSpecifier,
  isJavaScriptContentType,
  portalChromeProblems,
  stylesheetUrls,
} from "./module-check-lib.mjs";
import { loadCssGuard } from "./css-guard-loader.mjs";

const usage =
  "Usage: node scripts/module-check.mjs <entryUrl> --portal <portalUrl> [--mount] [--config JSON]";

function parseArgs(argv) {
  const options = { mount: false, config: {} };
  for (let index = 0; index < argv.length; index++) {
    const arg = argv[index];
    if (arg === "--portal") options.portal = argv[++index];
    else if (arg === "--mount") options.mount = true;
    else if (arg === "--config") options.config = JSON.parse(argv[++index] ?? "{}");
    else if (arg === "--help" || arg === "-h") options.help = true;
    else if (!options.entry) options.entry = arg;
    else throw new Error(`Unexpected argument: ${arg}`);
  }
  return options;
}

const results = [];
const pass = (message) => results.push({ ok: true, message });
const fail = (message, hint) => results.push({ ok: false, message, hint });
const warn = (message, hint) => results.push({ ok: true, warn: true, message, hint });

async function loadImportMap(portal) {
  const mapUrl = new URL("/import-map.json", portal);
  const response = await fetch(mapUrl).catch(() => null);
  if (response?.ok) return { map: await response.json(), source: mapUrl.href };
  const page = await fetch(portal).catch(() => null);
  const inline = page?.ok ? importMapFromHtml(await page.text()) : null;
  if (inline) return { map: inline, source: `${portal} (inline)` };
  throw new Error(`Could not read the portal import map from ${mapUrl.href} or ${portal}`);
}

/** Fetches the entry and the relative modules it imports, checking each response. */
async function inspectModules(entry, origin, imports) {
  const queue = [entry];
  const seen = new Set();
  const stylesheets = new Set();
  const bare = new Map();
  while (queue.length && seen.size < 100) {
    const url = queue.shift();
    if (seen.has(url)) continue;
    seen.add(url);
    const label = url === entry ? "entry" : new URL(url).pathname;
    const response = await fetch(url, { headers: { Origin: origin } }).catch((error) => error);
    if (response instanceof Error) {
      fail(
        `${label}: request failed (${response.message})`,
        "Check the URL and that the server is running.",
      );
      continue;
    }
    if (!response.ok) {
      fail(
        `${label}: HTTP ${response.status}`,
        "The manifest's entryUrl must return the built single-spa.js.",
      );
      continue;
    }
    const type = response.headers.get("content-type");
    if (!isJavaScriptContentType(type)) {
      fail(
        `${label}: content type is ${type ?? "missing"}`,
        "Serve .js files as text/javascript; browsers refuse other types for module scripts.",
      );
    }
    const cors = response.headers.get("access-control-allow-origin");
    if (!corsAllows(cors, origin)) {
      fail(
        `${label}: CORS does not allow ${origin} (Access-Control-Allow-Origin: ${cors ?? "missing"})`,
        "The portal imports the module from another origin. Send Access-Control-Allow-Origin: * or the portal origin.",
      );
    }
    const source = await response.text();
    for (const stylesheet of stylesheetUrls(source, url)) stylesheets.add(stylesheet);
    const marker = bundledReactMarker(source);
    if (marker) {
      fail(
        `${label}: contains a bundled copy of React (${marker})`,
        "Mark react, react-dom and the other portal-shared libraries as external; see examples/hosted-microfrontend/vite.config.ts.",
      );
    }
    let specifiers = [];
    try {
      specifiers = importSpecifiers(source);
    } catch (error) {
      fail(
        `${label}: is not a valid ES module (${error.message})`,
        'The entry and its chunks must be ES modules; build with formats: ["es"].',
      );
    }
    for (const specifier of specifiers) {
      if (isBareSpecifier(specifier)) {
        if (!bare.has(specifier)) bare.set(specifier, label);
      } else if (/^\.{1,2}\//.test(specifier) || specifier.startsWith("/")) {
        queue.push(new URL(specifier, url).href);
      }
    }
  }
  const missing = [...bare].filter(([specifier]) => !importMapResolves(specifier, imports));
  if (bare.size) {
    if (missing.length) {
      for (const [specifier, label] of missing) {
        fail(
          `${label}: imports "${specifier}", which the portal import map does not provide`,
          "Bundle it into the module, or import it by URL. Only libraries in the portal import map may stay bare.",
        );
      }
    } else {
      pass(
        `Shared imports resolve through the portal import map: ${[...bare.keys()].sort().join(", ")}`,
      );
    }
  }
  pass(`Fetched ${seen.size} module file(s)`);
  await inspectStylesheets([...stylesheets]);
}

/** Runs the CSS guard over the stylesheets the module refers to. */
async function inspectStylesheets(urls) {
  if (!urls.length) return;
  const { cssGuardProblems, formatCssGuardProblems } = await loadCssGuard();
  let clean = 0;
  for (const url of urls) {
    const label = new URL(url).pathname;
    const response = await fetch(url).catch((error) => error);
    if (response instanceof Error || !response.ok) {
      warn(
        `${label}: could not be fetched (${response instanceof Error ? response.message : `HTTP ${response.status}`})`,
        "The module refers to this stylesheet; check that it is deployed next to the entry.",
      );
      continue;
    }
    const problems = cssGuardProblems(await response.text());
    if (problems.length) {
      fail(
        formatCssGuardProblems(label, problems),
        "Build with hostedModuleConfig from @moh-sso/framework/vite, which runs the same check.",
      );
    } else clean++;
  }
  if (clean) pass(`${clean} stylesheet(s) style only the module's own markup`);
}

async function importInBrowser({ entry, portal, map, mount, config }) {
  // The harness page is injected by Playwright, so Chromium does not know it
  // comes from loopback and applies Local Network Access rules to a loopback
  // module. For a loopback (development) portal, turn those rules off; against
  // a deployed portal keep them, as real browsers apply them.
  const loopback = ["localhost", "127.0.0.1", "[::1]"].includes(new URL(portal).hostname);
  const browser = await chromium.launch(
    loopback
      ? {
          args: ["--disable-features=LocalNetworkAccessChecks,BlockInsecurePrivateNetworkRequests"],
        }
      : {},
  );
  try {
    const page = await browser.newPage();
    const pageErrors = [];
    page.on("pageerror", (error) => pageErrors.push(error.message));
    page.on("console", (message) => {
      if (message.type() === "error") pageErrors.push(message.text());
    });
    // A blank page at the portal's origin, so CORS and the import map behave
    // as they do in the shell, without signing in.
    const harness = new URL("/__moh_module_check__", portal).href;
    await page.route(harness, (route) =>
      route.fulfill({
        contentType: "text/html",
        // The same process shim as apps/shell/index.html; shared vendor files read it.
        body: `<!doctype html><html data-moh-portal><head><script>globalThis.process = { env: { NODE_ENV: "production" } };</script><script type="importmap">${JSON.stringify(map)}</script></head><body><div id="host"></div></body></html>`,
      }),
    );
    await page.goto(harness);
    const outcome = await page.evaluate(
      // Runs in the browser page, not in Node.
      async ({ entry, mount, config }) => {
        /* global document, setTimeout */
        const result = { exports: {}, error: null, mounted: null };
        let lifecycle;
        try {
          lifecycle = await import(entry);
        } catch (error) {
          result.error = `import failed: ${error?.message ?? error}`;
          return result;
        }
        for (const name of ["bootstrap", "mount", "unmount"])
          result.exports[name] = typeof lifecycle[name];
        if (!mount || Object.values(result.exports).some((type) => type !== "function"))
          return result;
        const domElement = document.getElementById("host");
        // Mirrors the shell: config entries are also top-level props, shell props win.
        const props = {
          ...config,
          name: "module-check",
          basename: "/apps/extensions/module-check",
          domElement,
          apiBaseUrl: config.apiBaseUrl,
          config,
          auth: { isAuthenticated: true, user: { username: "module-check" } },
          // The portal's side panel is on unless the manifest turns it off.
          navigation: { set() {}, clear() {} },
        };
        try {
          await lifecycle.bootstrap(props);
          await lifecycle.mount(props);
          await new Promise((resolve) => setTimeout(resolve, 1000));
          result.mounted = { text: domElement.textContent?.trim().slice(0, 120) ?? "" };
          // The portal draws the top bar, application switcher, profile, sign-out
          // and side panel; see portalChromeProblems in module-check-lib.mjs.
          const inside = (element, selector) => {
            const outer = element.parentElement?.closest(selector);
            return Boolean(outer && domElement.contains(outer));
          };
          const banners = [...domElement.querySelectorAll('[role="banner"], .cds--header, header')]
            .filter(
              (element) =>
                element.matches('[role="banner"], .cds--header') ||
                !inside(element, "article, aside, main, nav, section"),
            )
            .filter(
              (element, index, all) =>
                !all.some((other) => other !== element && other.contains(element)),
            );
          const signOut = [...domElement.querySelectorAll('button, a, [role="menuitem"]')]
            .map((element) =>
              [
                element.textContent,
                element.getAttribute("aria-label"),
                element.getAttribute("title"),
              ]
                .filter(Boolean)
                .join(" ")
                .trim(),
            )
            .filter((label) => /\b(sign|log)\s?-?out\b|\blogout\b/i.test(label))
            .map((label) => label.slice(0, 40));
          const sideNavs = domElement.querySelectorAll(".cds--side-nav, aside nav").length;
          result.mounted.chrome = {
            banners: banners.length,
            signOut: [...new Set(signOut)],
            sideNavs,
          };
          await lifecycle.unmount(props);
          result.mounted.leftover = domElement.childElementCount;
        } catch (error) {
          result.error = `lifecycle failed: ${error?.message ?? error}`;
        }
        return result;
      },
      { entry, mount, config },
    );
    return { ...outcome, pageErrors };
  } finally {
    await browser.close();
  }
}

async function main() {
  const options = parseArgs(process.argv.slice(2));
  if (options.help || !options.entry || !options.portal) {
    console.log(usage);
    process.exit(options.help ? 0 : 2);
  }
  const portal = new URL("/", options.portal).href;
  const origin = new URL(portal).origin;
  const problem = entryUrlProblem(options.entry);
  if (problem) fail(`entryUrl ${problem}`, "The manifest import applies the same rule.");

  const { map, source } = await loadImportMap(portal);
  const absoluteMap = absolutizeImportMap(map, portal);
  pass(
    `Read the portal import map from ${source} (${Object.keys(absoluteMap.imports).length} entries)`,
  );

  await inspectModules(options.entry, origin, absoluteMap.imports);

  const outcome = await importInBrowser({
    entry: options.entry,
    portal,
    map: absoluteMap,
    mount: options.mount,
    config: options.config,
  });
  if (outcome.error?.startsWith("import failed")) {
    fail(
      `Browser ${outcome.error}`,
      "Fix the errors above first; an unresolved bare import or blocked CORS request fails here.",
    );
  } else {
    const missing = Object.entries(outcome.exports).filter(([, type]) => type !== "function");
    if (missing.length) {
      fail(
        `Missing lifecycle exports: ${missing.map(([name, type]) => `${name} (${type})`).join(", ")}`,
        "Export bootstrap, mount and unmount as named functions from the entry file.",
      );
    } else {
      pass("Exports bootstrap, mount and unmount");
    }
    if (outcome.error)
      fail(outcome.error, "Run the module locally with the portal to see the full stack trace.");
    else if (outcome.mounted) {
      if (outcome.mounted.text) pass(`Mounted and rendered: "${outcome.mounted.text}"`);
      else warn("Mounted, but rendered no text within a second");
      const chrome = portalChromeProblems(outcome.mounted.chrome);
      for (const message of chrome.failures)
        fail(
          message,
          "Inside the portal, leave the header, application switcher, profile and sign-out to the portal: check isHostedInPortal() from @moh-sso/framework. See docs/hosted-modules.md#leave-the-portals-own-controls-to-the-portal.",
        );
      for (const message of chrome.warnings)
        warn(
          message,
          "Hide it while props.navigation is set, or set spec.sideNavigation: false in the manifest to keep it.",
        );
      if (!chrome.failures.length && !chrome.warnings.length)
        pass(
          "Leaves the header, sign-out and side panel to the portal on the screen shown before sign-in (open the module in the portal while signed in to check the rest)",
        );
      if (outcome.mounted.leftover)
        warn(`unmount left ${outcome.mounted.leftover} element(s) in the container`);
      else pass("Unmounted cleanly");
    }
  }
  for (const message of outcome.pageErrors) warn(`Browser reported: ${message}`);

  for (const result of results) {
    const mark = result.ok ? (result.warn ? "!" : "✓") : "✗";
    console.log(`${mark} ${result.message}`);
    if (!result.ok || result.warn) if (result.hint) console.log(`    ${result.hint}`);
  }
  const failures = results.filter((result) => !result.ok).length;
  console.log(
    failures
      ? `\n${failures} problem(s): the portal cannot load this module yet.`
      : "\nThe portal can load this module.",
  );
  process.exit(failures ? 1 : 0);
}

main().catch((error) => {
  console.error(`module-check: ${error.message}`);
  process.exit(2);
});
