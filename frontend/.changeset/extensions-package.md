---
"@moh-sso/extensions": minor
"@moh-sso/microfrontend": minor
---

The extension runtime (contracts, registry, parcel lifecycle and `ExtensionSlot`) is now its own package, `@moh-sso/extensions`, which depends only on React, so modules outside this repository can install it from npm. `@moh-sso/microfrontend` bundles it and re-exports the same API, so existing imports keep working. The extension host context is now page-wide like the registry, so a module that bundles its own copy still mounts its slots through its application.
