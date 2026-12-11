/* global console, process */
// After `typedoc` (npm run docs:api): every export of @moh-sso/framework's three
// entry points must have a page in the generated API reference. Typedoc drops
// some exports silently, such as a `default as name` re-export of an expression.
import { readdirSync } from "node:fs";
import ts from "typescript";

const out = process.argv[2] ?? "api-docs";
const entries = ["index", "testing", "vite"];

const config = ts.getParsedCommandLineOfConfigFile(
  "tsconfig.typedoc.json",
  {},
  { ...ts.sys, onUnRecoverableConfigFileDiagnostic: (d) => console.error(d.messageText) },
);
const program = ts.createProgram(config.fileNames, config.options);
const checker = program.getTypeChecker();

let pages;
try {
  pages = readdirSync(out, { recursive: true }).filter((file) => file.endsWith(".html"));
} catch {
  console.error(`${out} is missing; run npm run docs:api first.`);
  process.exit(1);
}

let failed = false;
for (const entry of entries) {
  const source = program.getSourceFile(`packages/framework/src/${entry}.ts`);
  const names = checker.getExportsOfModule(checker.getSymbolAtLocation(source)).map((s) => s.name);
  const documented = new Set(
    pages
      .map((file) => file.split("/").pop())
      .filter((file) => file.startsWith(`${entry}.`))
      .map((file) => file.slice(entry.length + 1, -".html".length)),
  );
  const missing = names.filter((name) => !documented.has(name));
  if (missing.length) {
    failed = true;
    console.error(`${entry}: ${missing.length} export(s) have no page: ${missing.join(", ")}`);
  } else {
    console.log(`${entry}: all ${names.length} exports documented`);
  }
}
process.exit(failed ? 1 : 0);
