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
