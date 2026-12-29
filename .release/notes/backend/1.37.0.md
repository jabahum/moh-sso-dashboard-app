# Backend 1.37.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.36.0`.

- Merge pull request #667 from jabahum/fix/token-audience (`f7815dbe`)
- Merge pull request #665 from jabahum/fix/identity-sync-credentials (`48f8d69e`)
- Accept only the portal web client's tokens on the portal API (`9829e141`)
- Test that cookie writes from other origins never reach a handler (`aad565d0`)
- Keep the portal's own clients and backend secrets out of identity sync (`d98c02a1`)
- Refuse client API writes to the portal's own Keycloak clients (`1d8be2ef`)
- Use one Compose file for production, replace MailHog with Mailpit (`bba9fd08`)
- Set back-channel logout URLs on connected app clients (`b30d3aa2`)
