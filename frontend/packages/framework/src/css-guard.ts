/**
 * Finds CSS that would restyle the whole portal, after OpenMRS's
 * carbon-css-guard. A hosted module shares the page with the portal, so its CSS
 * must only style its own markup. Flagged:
 *
 * - rules whose selector starts with an element, `*`, `:root`, `html` or `body`
 *   (they reach the portal's own markup);
 * - rules whose selector starts with a Carbon class such as `.cds--btn` (they
 *   restyle every Carbon component on the page; Carbon's own stylesheet, bundled
 *   by importing `@carbon/styles` or `@carbon/react` styles, is the usual cause);
 * - `@font-face` rules for IBM Plex, which the portal already loads.
 *
 * Rules scoped under the module's own class pass: `.reports-app .cds--btn`.
 * With `scope` (a selector such as `.reports-app`), every rule must start with it.
 * It needs no CSS parser and imports nothing.
 */
export type CssGuardOptions = {
  /** When set, every rule's selector must start with this selector. */
  scope?: string;
  /**
   * Exact selectors to accept anyway, for third-party CSS you have checked, such
   * as a library's harmless reset. Say why next to each one.
   */
  allow?: readonly string[];
};

export type CssGuardProblem = { selector: string; reason: string };

const GLOBAL = "styles the portal's own markup";
const CARBON = "restyles every Carbon component on the page";
const FONT = "loads IBM Plex, which the portal already provides";

/**
 * Splits a selector list at its top-level commas: not at an escaped comma
 * (Tailwind's `.max-h-\\[min\\(15rem\\,40svh\\)\\]`), inside parentheses
 * (`:is(.a, .b)`), inside an attribute selector or inside a quoted string.
 */
function splitSelectorList(prelude: string): string[] {
  const selectors: string[] = [];
  let depth = 0;
  let quote = "";
  let start = 0;
  for (let index = 0; index < prelude.length; index++) {
    const char = prelude[index];
    if (char === "\\") {
      index++;
    } else if (quote) {
      if (char === quote) quote = "";
    } else if (char === '"' || char === "'") {
      quote = char;
    } else if (char === "(" || char === "[") {
      depth++;
    } else if ((char === ")" || char === "]") && depth > 0) {
      depth--;
    } else if (char === "," && depth === 0) {
      selectors.push(prelude.slice(start, index));
      start = index + 1;
    }
  }
  selectors.push(prelude.slice(start));
  return selectors;
}

/**
 * The selector with each escape read: an escaped letter, digit, `-` or `_`
 * (also as a hex escape such as `\\62 `) becomes itself, so `\\62 ody` is
 * `body`; any other escaped character becomes `_`, so it stays part of the name
 * it is in and is never taken for a combinator, attribute or id.
 */
function readEscapes(selector: string): string {
  return selector.replace(/\\(?:([0-9a-f]{1,6})\s?|([\s\S]))/gi, (_, hex: string, char: string) => {
    const code = hex ? Number.parseInt(hex, 16) : 0;
    const value = hex ? String.fromCodePoint(code > 0 && code <= 0x10ffff ? code : 0xfffd) : char;
    return /^[\w-]$/.test(value) ? value : "_";
  });
}

function firstCompound(selector: string): string {
  return selector.trim().split(/\s*[\s>+~]\s*/)[0] ?? "";
}

function selectorProblem(selector: string, scope?: string): string | undefined {
  const trimmed = selector.trim();
  if (!trimmed) return undefined;
  if (scope) {
    return trimmed.startsWith(scope) ? undefined : `is outside the module's scope ${scope}`;
  }
  const first = firstCompound(readEscapes(trimmed));
  // html, body and :root reach the whole page whatever else the selector says.
  if (/^(?:html|body|:root)(?![\w-])/i.test(first)) return GLOBAL;
  // Carbon Charts' own classes (.cds--cc--*, .cds--chart-holder) only style charts.
  const classes = (first.match(/\.[\w-]+/g) ?? []).filter(
    (name) => !/^\.cds--(?:cc--|chart-holder)/.test(name),
  );
  if (!classes.length && /\.cds--(?:cc--|chart-holder)/.test(first)) return undefined;
  const ownClass = classes.some((name) => !/^\.(?:cds|bx)--/.test(name));
  // An id, attribute or class of the module's own narrows the rule to its markup.
  if (ownClass || /[#[]/.test(first)) return undefined;
  return classes.length ? CARBON : GLOBAL;
}

/** Problems in one stylesheet; an empty list means it is safe to ship. */
export function cssGuardProblems(css: string, options: CssGuardOptions = {}): CssGuardProblem[] {
  const text = css.replace(/\/\*[\s\S]*?\*\//g, "");
  const problems: CssGuardProblem[] = [];
  // One entry per open block: "keyframes", "font-face", "at" (a group such as
  // @media, whose children are rules) or "rule".
  const stack: string[] = [];
  let start = 0;
  for (let index = 0; index < text.length; index++) {
    const char = text[index];
    if (char === "{") {
      const prelude = text.slice(start, index).trim();
      start = index + 1;
      const parent = stack[stack.length - 1];
      if (prelude.startsWith("@")) {
        if (/^@(?:-[a-z]+-)?keyframes\b/i.test(prelude)) stack.push("keyframes");
        else if (/^@font-face\b/i.test(prelude)) {
          const end = text.indexOf("}", index);
          if (/IBM\s*Plex/i.test(text.slice(index, end))) {
            problems.push({ selector: "@font-face", reason: FONT });
          }
          stack.push("font-face");
        } else stack.push("at");
      } else {
        if (parent === undefined || parent === "at") {
          for (const selector of splitSelectorList(prelude)) {
            if (options.allow?.includes(selector.trim())) continue;
            const reason = selectorProblem(selector, options.scope);
            if (reason) problems.push({ selector: selector.trim(), reason });
          }
        }
        stack.push(parent === "keyframes" ? "keyframes" : "rule");
      }
    } else if (char === "}") {
      stack.pop();
      start = index + 1;
    } else if (char === ";" && stack[stack.length - 1] !== "rule") {
      // Statements such as @import or @charset end without a block.
      start = index + 1;
    }
  }
  return problems;
}

/** A readable report of the first problems, for build errors and checks. */
export function formatCssGuardProblems(file: string, problems: CssGuardProblem[], limit = 8) {
  const lines = problems
    .slice(0, limit)
    .map((problem) => `  ${problem.selector}: ${problem.reason}`);
  if (problems.length > limit) lines.push(`  ...and ${problems.length - limit} more`);
  return `${file} has CSS that would restyle the portal:\n${lines.join("\n")}\nScope each rule under the module's own root class, and don't bundle Carbon's stylesheet or fonts: the portal loads them.`;
}
