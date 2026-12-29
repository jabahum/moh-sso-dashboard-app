import { test } from "node:test";
import assert from "node:assert/strict";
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

test("import specifiers are found in readable and minified modules", () => {
  const readable = `import { a } from "react";\nimport "./side.js";\nexport * from '@moh-sso/microfrontend';\nconst x = () => import("./chunk-1.js");`;
  assert.deepEqual(importSpecifiers(readable).sort(), [
    "./chunk-1.js",
    "./side.js",
    "@moh-sso/microfrontend",
    "react",
  ]);
  const minified = `import{jsx as e}from"react/jsx-runtime";import{useState as t}from"react";export{a as mount}from"./m.js";import("lodash")`;
  assert.deepEqual(importSpecifiers(minified).sort(), [
    "./m.js",
    "lodash",
    "react",
    "react/jsx-runtime",
  ]);
});

test("import-like text in comments and strings is not an import", () => {
  // Both shapes come from @moh-sso/partners-portal 1.0.3: a JSDoc type import and
  // the word "export" followed by a string in bundled library code.
  const source = [
    `import { a } from "react";`,
    `/** @type {import('./keycloak-dpop.js').DPoPSignatureProvider=} */`,
    `const labels = { export: ", ", exportFileName: "data" };`,
    `const text = "you can export " + "rows";`,
    `const lazy = () => import("./keycloak-dpop-RgxaGDZb.js");`,
    `const meta = import.meta.url;`,
    `const computed = (name) => import(name);`,
  ].join("\n");
  assert.deepEqual(importSpecifiers(source).sort(), ["./keycloak-dpop-RgxaGDZb.js", "react"]);
});

test("a source that is not an ES module is reported", () => {
  assert.throws(() => importSpecifiers("import { from 'x"));
});

test("bare specifiers exclude paths and URLs", () => {
  for (const value of ["react", "@moh-sso/ui", "react-dom/client"])
    assert.ok(isBareSpecifier(value));
  for (const value of ["./a.js", "../b.js", "/c.js", "https://cdn/x.js", "data:text/javascript,"])
    assert.ok(!isBareSpecifier(value), value);
});

test("import map resolution supports exact and trailing-slash keys", () => {
  const imports = { react: "/r.js", "lodash/": "/lodash/" };
  assert.ok(importMapResolves("react", imports));
  assert.ok(importMapResolves("lodash/get", imports));
  assert.ok(!importMapResolves("react-dom", imports));
  assert.ok(!importMapResolves("toString", imports));
});

test("relative import map addresses resolve against the portal", () => {
  const map = absolutizeImportMap(
    {
      imports: { a: "/packages/a.js", b: "https://esm.sh/b" },
      scopes: { "/mf/": { c: "./c.js" } },
    },
    "https://portal.example.org/",
  );
  assert.deepEqual(map, {
    imports: { a: "https://portal.example.org/packages/a.js", b: "https://esm.sh/b" },
    scopes: { "https://portal.example.org/mf/": { c: "https://portal.example.org/c.js" } },
  });
  assert.deepEqual(absolutizeImportMap({ imports: {} }, "https://p/"), { imports: {} });
});

test("an inline import map is read from portal HTML", () => {
  const html = `<html><head><script type="importmap">{"imports":{"react":"/v/react.js"}}</script></head></html>`;
  assert.deepEqual(importMapFromHtml(html), { imports: { react: "/v/react.js" } });
  assert.equal(importMapFromHtml("<html></html>"), null);
});

test("CORS must allow the portal origin", () => {
  assert.ok(corsAllows("*", "https://portal"));
  assert.ok(corsAllows("https://portal", "https://portal"));
  assert.ok(!corsAllows("https://other", "https://portal"));
  assert.ok(!corsAllows(null, "https://portal"));
});

test("entry URLs follow the manifest rules", () => {
  assert.equal(entryUrlProblem("https://mods.example.org/x/single-spa.js"), null);
  assert.equal(entryUrlProblem("http://localhost:4317/single-spa.js"), null);
  assert.match(entryUrlProblem("http://mods.example.org/single-spa.js"), /HTTPS/);
  assert.match(entryUrlProblem("https://mods.example.org/single-spa.js?v=1"), /query/);
  assert.match(entryUrlProblem("single-spa.js"), /absolute/);
});

test("a bundled copy of React is detected", () => {
  assert.equal(bundledReactMarker(`import{useState}from"react"`), null);
  assert.ok(bundledReactMarker(`var x="https://react.dev/errors/"+e`));
});

test("module scripts need a JavaScript content type", () => {
  assert.ok(isJavaScriptContentType("text/javascript; charset=utf-8"));
  assert.ok(isJavaScriptContentType("application/javascript"));
  assert.ok(!isJavaScriptContentType("text/html"));
  assert.ok(!isJavaScriptContentType(undefined));
});

test("stylesheets a module refers to are found and resolved against the module", () => {
  const source = `const a = assetUrl("style.css"); const b = new URL('./chunks/extra.css?v=2', import.meta.url); const c = "not-css.js";`;
  assert.deepEqual(stylesheetUrls(source, "https://cdn.example.org/m/single-spa.js"), [
    "https://cdn.example.org/m/style.css",
    "https://cdn.example.org/m/chunks/extra.css",
  ]);
});

test("a module that draws the portal's own top bar or sign-out fails; a sidebar warns", () => {
  assert.deepEqual(portalChromeProblems({ banners: 0, signOut: [], sideNavs: 0 }), {
    failures: [],
    warnings: [],
  });
  assert.deepEqual(portalChromeProblems(undefined), { failures: [], warnings: [] });
  const partners = portalChromeProblems({ banners: 2, signOut: ["Log out"], sideNavs: 1 });
  assert.equal(partners.failures.length, 2);
  assert.match(partners.failures[0], /top bar \(2 header/);
  assert.match(partners.failures[1], /"Log out"/);
  assert.equal(partners.warnings.length, 1);
  assert.match(partners.warnings[0], /sidebar/);
});
