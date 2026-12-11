---
"@moh-sso/config": minor
---

Error reporting, after OpenMRS's esm-error-handling: `reportError(error, { source, title, notify })` logs an error and dispatches a `moh-sso:error` window event, which the portal shell shows as an error toast. `describeError` reads the message, backend code and request id from RTK Query errors, the portal API's error envelope, `Error`s and strings. `createErrorHandler(source)` makes a catch handler, and `onReportedError` subscribes to reports.
