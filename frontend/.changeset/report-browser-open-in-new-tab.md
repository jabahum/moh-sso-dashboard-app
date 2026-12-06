---
"@moh-sso/report-browser": patch
---

Report Browser's page header has an "Open in new tab" button that opens the Report Browser directly. The embedded view stays blank when the Report Browser host does not allow the portal's origin to frame it (as after the move to `portals.health.go.ug`); the button still reaches it. The deployment guide now includes the `frame-ancestors` change that host needs.
