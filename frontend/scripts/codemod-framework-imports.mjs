/* global console, process */
// One-off codemod: apps import the shared packages through @moh-sso/framework.
// Rewrites `import ... from "@moh-sso/<shared>"` (package roots only) into one
// value import and one type import from @moh-sso/framework per file. The utils
// versions of formatDateTime and formatRelativeTime stay on @moh-sso/utils,
// because the framework exports the @moh-sso/ui ones.
//   node scripts/codemod-framework-imports.mjs apps/<app>/src ...
import { readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";

const shared = new Set(
  ["api", "auth", "config", "extensions", "microfrontend", "state", "types", "ui", "utils"].map(
    (name) => `@moh-sso/${name}`,
  ),
);
const keepOnUtils = new Set(["formatDateTime", "formatRelativeTime"]);

function files(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory())
      return name === "node_modules" || name === "dist" ? [] : files(path);
    return /\.(ts|tsx)$/.test(name) && !name.endsWith(".d.ts") ? [path] : [];
  });
}

export function rewrite(source, filename = "file.tsx") {
  const tree = ts.createSourceFile(filename, source, ts.ScriptTarget.Latest, true);
  const values = [];
  const types = [];
  const utilsKept = [];
  const ranges = [];
  let insertAt;
  for (const node of tree.statements) {
    if (!ts.isImportDeclaration(node) || !ts.isStringLiteral(node.moduleSpecifier)) continue;
    const from = node.moduleSpecifier.text;
    if (!shared.has(from)) continue;
    const clause = node.importClause;
    // Only named imports are rewritten; anything else is left for review.
    if (
      !clause ||
      clause.name ||
      !clause.namedBindings ||
      !ts.isNamedImports(clause.namedBindings)
    ) {
      throw new Error(`${filename}: unsupported import from ${from}`);
    }
    for (const element of clause.namedBindings.elements) {
      const imported = (element.propertyName ?? element.name).text;
      const text = element.getText(tree).replace(/^type\s+/, "");
      const isType = clause.isTypeOnly || element.isTypeOnly;
      if (from === "@moh-sso/utils" && keepOnUtils.has(imported)) {
        utilsKept.push(isType ? `type ${text}` : text);
      } else {
        (isType ? types : values).push(text);
      }
    }
    insertAt ??= node.getStart(tree);
    let end = node.getEnd();
    if (source[end] === "\n") end += 1;
    ranges.push([node.getStart(tree), end]);
  }
  if (ranges.length === 0) return source;

  const unique = (list) => [...new Set(list)].sort((a, b) => a.localeCompare(b));
  const lines = [];
  if (values.length)
    lines.push(`import { ${unique(values).join(", ")} } from "@moh-sso/framework";`);
  if (types.length)
    lines.push(`import type { ${unique(types).join(", ")} } from "@moh-sso/framework";`);
  if (utilsKept.length)
    lines.push(`import { ${unique(utilsKept).join(", ")} } from "@moh-sso/utils";`);

  let output = source;
  for (const [start, end] of [...ranges].reverse())
    output = output.slice(0, start) + output.slice(end);
  return `${output.slice(0, insertAt)}${lines.join("\n")}\n${output.slice(insertAt)}`;
}

if (process.argv[1]?.endsWith("codemod-framework-imports.mjs")) {
  let changed = 0;
  for (const dir of process.argv.slice(2)) {
    for (const file of files(dir)) {
      const before = readFileSync(file, "utf8");
      const after = rewrite(before, file);
      if (after !== before) {
        writeFileSync(file, after);
        changed++;
      }
    }
  }
  console.log(`Rewrote ${changed} files`);
}
