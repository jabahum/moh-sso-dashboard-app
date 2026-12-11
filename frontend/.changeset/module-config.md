---
"@moh-sso/config": minor
"@moh-sso/microfrontend": minor
---

Module configuration, after OpenMRS's esm-config. `@moh-sso/config` adds `defineConfigSchema` (typed values from the schema), `Type`, `validators`, `getConfig`, `getConfigEntries`, `getConfigProblems`, `setConfigOverride` and `onConfigChange`; `@moh-sso/microfrontend` adds the `useModuleConfig` hook. Deployments set values in `portal-config.json` as `modules["<package>"].config`; hosted modules can be configured too. With developer tools on, `portalConfig.show/set/reset/problems` in the console inspects and overrides them in one browser.
