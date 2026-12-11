---
"@moh-sso/microfrontend": patch
---

Documents that the shell passes each `launch.config` entry of a hosted application's manifest as a top-level prop as well as under `config`, as single-spa passes customProps, so existing single-spa modules read their settings unchanged. The shell's own props (`basename`, `auth`, `apiBaseUrl`, and so on) take precedence.
