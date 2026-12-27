// A hosted module's stylesheets apply only while it is open
// (apps/shell/src/app/microfrontends/moduleStylesheets.ts).
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  moduleStylesheetFolders,
  setModuleStylesheetsEnabled,
} from "../apps/shell/src/app/microfrontends/moduleStylesheets.ts";

const page = "https://portals.health.go.ug/apps/extensions/partners";
const partners = "https://cdn.jsdelivr.net/npm/@moh-sso/partners-portal@1.1.1/dist/";

function documentWith(...hrefs) {
  const links = hrefs.map((href) => ({ href, disabled: false }));
  return { links, querySelectorAll: () => links };
}

test("folders come from the entry file and assetsBaseUrl", () => {
  assert.deepEqual(
    moduleStylesheetFolders(
      `${partners}single-spa.js?v=1`,
      "https://dashboards.health.go.ug/report-browser",
      page,
    ),
    [partners, "https://dashboards.health.go.ug/report-browser/"],
  );
  assert.deepEqual(moduleStylesheetFolders(`${partners}single-spa.js`, `${partners}`, page), [
    partners,
  ]);
  assert.deepEqual(moduleStylesheetFolders("/modules/x/single-spa.js", undefined, page), [
    "https://portals.health.go.ug/modules/x/",
  ]);
});

test("a folder at a site's root is left out, so the portal's own stylesheets are never touched", () => {
  assert.deepEqual(
    moduleStylesheetFolders("https://portals.health.go.ug/single-spa.js", "/", page),
    [],
  );
  assert.deepEqual(moduleStylesheetFolders(undefined, 42, page), []);
  assert.deepEqual(
    moduleStylesheetFolders("not a url ::", "javascript:alert(1)", "about:blank"),
    [],
  );
});

test("only the module's stylesheets are turned off and back on", () => {
  const doc = documentWith(
    `${partners}assets/partners-portal-CL2Dt1F2.css`,
    "https://portals.health.go.ug/assets/index-BsalDkfe.css",
    "https://cdn.jsdelivr.net/npm/@moh-sso/partners-portal@1.1.10/dist/assets/other.css",
  );
  setModuleStylesheetsEnabled([partners], false, doc);
  assert.deepEqual(
    doc.links.map((link) => link.disabled),
    [true, false, false],
  );
  setModuleStylesheetsEnabled([partners], true, doc);
  assert.deepEqual(
    doc.links.map((link) => link.disabled),
    [false, false, false],
  );
});

test("no folders changes nothing", () => {
  const doc = documentWith("https://portals.health.go.ug/assets/index.css");
  setModuleStylesheetsEnabled([], false, doc);
  assert.equal(doc.links[0].disabled, false);
});
