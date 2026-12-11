---
"@moh-sso/framework": minor
---

New package `@moh-sso/framework`: one import for portal modules. It re-exports the public API of `@moh-sso/api`, `auth`, `config`, `microfrontend` (with the extension runtime), `state`, `types`, `ui` and `utils`, bundling none of them, so the import map still provides one copy of each. `formatDateTime` and `formatRelativeTime` come from `@moh-sso/ui`. `@moh-sso/framework/vite` gives hosted modules the portal's build settings (`hostedModuleConfig`, `isPortalProvided`). `@moh-sso/framework/testing` adds a runner-independent test harness: `testUser`, `createTestStore`, `mockApi`, `TestProviders`, `createMicrofrontendProps` and `createTestEventBus`.
