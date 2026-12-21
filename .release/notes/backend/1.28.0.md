# Backend 1.28.0

<!-- scoped-source-changes -->
### Source changes

Changes since `backend/v1.27.7`.

- List the remaining implementing partners on the account request form (`b74f373d`)
- Take account requests from a public form and create the account on approval (`5bb8528f`)
- Approving an access request gives the role, and people can ask from Settings (`f3d03fe8`)
- Show who has not finished signing up, and invite disabled accounts when enabled (`8ac00c66`)
- Make invite links last 3 days by default, and configurable (`d20fedf0`)
- Merge pull request #576 from jabahum/fix/create-user-single-invite (`60177699`)
- Send one onboarding email when creating a user, and honour the form's choice (`40ebad49`)
- Turn the Users table into a directory with bulk access changes (`60427804`)
- Merge pull request #574 from jabahum/feat/users-create-form (`8f0ace3c`)
- Filter users by organisation and work area (`294f806b`)
- Copy a user's phone number into their SMS settings (`c0317d23`)
- Add contact, work area and application fields to the user form (`21a69d51`)
- Report accounts Keycloak already has as existing, not failed (`e83a3b49`)
- Process bulk user imports with a durable background worker (`b3636d72`)
- Add reviewed CSV bulk import for standard user accounts (`a3f49f2c`)
