// The CSS guard (packages/framework/src/css-guard.ts): the rules hosted modules
// and the portal's own apps are held to.
import { test } from "node:test";
import assert from "node:assert/strict";
import { loadCssGuard } from "./css-guard-loader.mjs";

const { cssGuardProblems, formatCssGuardProblems } = await loadCssGuard();
const selectors = (css, options) => cssGuardProblems(css, options).map((p) => p.selector);

test("rules scoped to the module's own markup pass", () => {
  const css = `
    .reports-app { color: red }
    .reports-app .cds--btn, .reports-app > table th { margin: 0 }
    .cds--btn.reports-approve:hover { color: green }
    table.pvtTable thead th { padding: 0 }
    #reports-root a, [data-reports] p { color: blue }
    @media (max-width: 600px) { .reports-app .cds--data-table td { padding: 0 } }
    @keyframes spin { from { opacity: 0 } 50% { opacity: .5 } to { opacity: 1 } }
    @font-face { font-family: "Reports Icons"; src: url(icons.woff2) }`;
  assert.deepEqual(selectors(css), []);
});

test("global element rules, Carbon component rules and IBM Plex fonts are flagged", () => {
  const css = `/* .cds--btn { in a comment } */
    html, body { margin: 0 }
    :root { --x: 1 }
    * { box-sizing: border-box }
    a:hover { color: red }
    body.reports-open .reports-app { overflow: hidden }
    .cds--btn { border-radius: 4px }
    .cds--data-table td { padding: 0 }
    @media (min-width: 1px) { .cds--pagination { margin: 0 } }
    @supports (display: grid) { div > .cds--tile { gap: 0 } }
    @font-face { font-family: "IBM Plex Sans"; src: url(plex.woff2) }`;
  assert.deepEqual(selectors(css), [
    "html",
    "body",
    ":root",
    "*",
    "a:hover",
    "body.reports-open .reports-app",
    ".cds--btn",
    ".cds--data-table td",
    ".cds--pagination",
    "div > .cds--tile",
    "@font-face",
  ]);
  const report = formatCssGuardProblems("dist/style.css", cssGuardProblems(css), 3);
  assert.match(report, /^dist\/style\.css has CSS that would restyle the portal:/);
  assert.match(report, /\.\.\.and 8 more/);
});

test("Carbon Charts' own classes pass, as they only style charts", () => {
  const css = `.cds--chart-holder { display: block }
    .cds--cc--chart-wrapper .fill-1-1-1 { fill: red }
    div.cds--cc--legend { gap: 0 }`;
  assert.deepEqual(selectors(css), []);
});

test("scope requires every rule to start with the module's root, and allow accepts listed selectors", () => {
  const css = `.reports-app .x { a: b } .other { a: b } .cds--data-table td { a: b }`;
  assert.deepEqual(selectors(css, { scope: ".reports-app" }), [".other", ".cds--data-table td"]);
  assert.deepEqual(selectors(css, { allow: [".cds--data-table td"] }), []);
});

test("escaped characters and commas inside a selector do not split it (Tailwind classes)", () => {
  // From @moh-sso/clims 2.8.0: scoped rules whose class names escape commas,
  // brackets, parentheses, percent signs and spaces.
  const css = `
    .clims-module .max-h-\\[min\\(15rem\\,40svh\\)\\] { max-height: min(15rem, 40svh) }
    .clims-module .grid-cols-\\[minmax\\(0\\,1fr\\)_auto\\] { display: grid }
    .clims-module .w-\\[calc\\(100\\%\\ -\\ 2rem\\)\\] { width: calc(100% - 2rem) }
    .clims-module .\\!flex, .clims-module .md\\:hover\\:underline:hover { display: flex }
    .clims-module :is(.a, .b), .clims-module a[title="x, y"] { color: red }`;
  assert.deepEqual(selectors(css), []);
});

test("escapes and inner commas do not hide a global rule", () => {
  const css = `
    .\\!flex { display: flex }
    :where(p, li) { color: red }
    \\62 ody { margin: 0 }
    .clims-module .a, body { margin: 0 }`;
  // .\\!flex is the module's own class (Tailwind's !flex), like .flex; \\62 ody is body.
  assert.deepEqual(selectors(css), [":where(p, li)", "\\62 ody", "body"]);
});

test("an out-of-range hex escape is read as a replacement character, not an error", () => {
  assert.deepEqual(selectors(`.app .\\110000x { color: red } \\0 { color: red }`), ["\\0"]);
});
