---
"@moh-sso/framework": minor
"@moh-sso/issue-tracker": patch
---

`@moh-sso/framework/vite` gains a CSS guard, after OpenMRS's carbon-css-guard: `hostedModuleConfig` fails the build when a stylesheet has rules that would restyle the whole portal (selectors starting with an element, `:root`, `html`, `body` or a Carbon class, or IBM Plex `@font-face` rules). Options: `cssGuard: { scope, allow }` or `false`. `portalCssGuard` and `cssGuardProblems` are exported. The issue tracker's tree, table and pagination rules are now scoped to the issue tracker, so they no longer restyle other pages.
