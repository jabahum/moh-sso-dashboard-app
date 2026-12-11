---
"@moh-sso/config": minor
"@moh-sso/microfrontend": minor
---

Feature flags, after OpenMRS's esm-feature-flags. `@moh-sso/config` adds `registerFeatureFlag`, `isFeatureEnabled`, `getFeatureFlags`, `setFeatureFlagOverride` and `onFeatureFlagsChange`; `@moh-sso/microfrontend` adds the `useFeatureFlag` hook. Deployments set flags in `portal-config.json` `features` (Helm `frontend.features`). With developer tools on, `portalFeatures.set/reset/list` in the console overrides them in one browser.
