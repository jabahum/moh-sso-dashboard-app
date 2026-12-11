---
"@moh-sso/auth": patch
"@moh-sso/framework": patch
---

The framework has a generated API reference (`npm run docs:api`, typedoc), covering every export of `@moh-sso/framework`, `/testing` and `/vite`. `authReducer` is now a named export of the auth slice, so the reference documents it.
