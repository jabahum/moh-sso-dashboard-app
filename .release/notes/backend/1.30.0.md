# Backend 1.30.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.29.1`.

- Keep listing applications when a system is missing from Keycloak (`7eb3e961`)
- Work out announcement audiences with a few Keycloak calls (`c87cef46`)
- End a client's sessions several at a time and answer in time (`804624ec`)
- Save only the systems whose access changed (`1df7bfbc`)
- Merge pull request #598 from jabahum/fix/security-findings (`785c4dbd`)
- Keep rate limits in force while Redis is down (`8a6fdcc9`)
- Verify access token signatures against the realm's keys (`34f1e786`)
- Keep document exports in the caller's area and serve uploads so they cannot run scripts (`f7f86c72`)
- Email people when their account request is rejected (`0ab5bcbd`)
