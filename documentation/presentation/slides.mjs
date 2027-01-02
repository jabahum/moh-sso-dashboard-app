// Source of the portal presentation. `npm run presentation` (in documentation/)
// turns it into static/files/integrated-health-portal.pptx and
// docs/overview/presentation.md. Edit this file, never the generated ones, and
// rerun the script whenever the portal changes in a way the slides describe.

export const deck = {
  title: 'The Integrated Health Portal and connecting your system',
  subtitle:
    'One sign-in and one front door for the Ministry’s health systems, and how your system connects and renders inside it.',
  asOf: 'Release 1.39.0 · January 2027',
  file: 'integrated-health-portal.pptx',
};

// kind: title | cards | steps | table | list-code | list
// theme: dark | light | white
export const slides = [
  {
    id: 'cover',
    kind: 'title',
    theme: 'dark',
    eyebrow: 'Ministry of Health, Republic of Uganda',
    title: 'The Integrated Health Portal',
    lead: deck.subtitle,
    footer: `portals.health.go.ug · ${deck.asOf}`,
    notes:
      'Introduce the portal as the single front door to MoH systems. The second half of the talk is for system owners and developers: how to connect a system so it opens, or renders, inside the portal.',
  },
  {
    id: 'problem',
    kind: 'cards',
    theme: 'light',
    eyebrow: 'The problem',
    title: 'Every system brought its own login, and its own list of users',
    cards: [
      {
        tag: 'For health workers',
        title: 'A password per system',
        body: 'Staff keep separate accounts for CLIMS, POES, timesheets and reports, and reset them often.',
      },
      {
        tag: 'For administrators',
        title: 'Access set up many times',
        body: 'Each system adds, changes and removes the same person in its own way.',
      },
      {
        tag: 'For the Ministry',
        title: 'No single view of access',
        body: 'When someone leaves, nobody can confirm every system has closed their account.',
      },
    ],
    notes:
      'The pain is duplication: accounts, onboarding steps, and offboarding. The portal fixes all three by making Keycloak the one identity.',
  },
  {
    id: 'portal',
    kind: 'cards',
    theme: 'dark',
    eyebrow: 'The answer',
    title: 'One Ministry account opens every connected system',
    cards: [
      {
        tag: 'Sign in once',
        body: 'The Ministry sign-in service checks the person once; connected systems accept that sign-in without asking again.',
      },
      {
        tag: 'See only what you may use',
        body: 'The home page shows a tile for each system the person has access to, filtered by their role and health context.',
      },
      {
        tag: 'Grant and remove in one place',
        body: 'Administrators give or take access centrally; removal also ends the person’s open sessions in the connected system.',
        accent: true,
      },
    ],
    footer: 'Production: portals.health.go.ug',
    notes:
      'Three promises: one sign-in, a personal home page, and central access control including revocation.',
  },
  {
    id: 'architecture',
    kind: 'cards',
    theme: 'light',
    eyebrow: 'Architecture at a glance',
    title: 'A React shell and a Go backend, with Keycloak as the one identity',
    cards: [
      {
        tag: 'Frontend',
        title: 'Portal shell',
        body: 'React, Carbon and single-spa. Loads each module (documents, reports, surveillance…) from pinned @moh-sso packages, and hosted modules from their own servers.',
      },
      {
        tag: 'Backend',
        title: 'Go API',
        body: 'Sign-in and sessions, access control, health context, documents, notifications, scheduled jobs and the Platform API.',
      },
      {
        tag: 'Identity',
        title: 'Keycloak',
        body: 'auth.health.go.ug. One account per person; client roles such as clims_access decide which systems they may open. Connected systems sign in through the same Keycloak.',
        accent: true,
      },
    ],
    footer:
      'Data: PostgreSQL (portal data), Redis (sessions and rate limits), file storage for uploads, and the data warehouse and surveillance databases.',
    notes:
      'Production runs as containers on one host: frontend (nginx), backend (Go), PostgreSQL 15 and Redis 7. Keycloak runs separately at auth.health.go.ug. Releases are tagged, published to npm and pinned before deployment.',
  },
  {
    id: 'signin',
    kind: 'steps',
    theme: 'white',
    eyebrow: 'Single sign-on',
    title: 'The password is typed once, at the Ministry sign-in page',
    steps: [
      { title: 'Open the portal', body: 'The person selects Sign in at portals.health.go.ug.' },
      {
        title: 'Sign in once',
        body: 'The Ministry sign-in service (Keycloak) checks the password and any second factor.',
        accent: true,
      },
      {
        title: 'Portal session',
        body: 'The portal backend sets its own secure session; no token goes into a link.',
      },
      {
        title: 'Open a system',
        body: 'The system asks Keycloak, finds the open sign-in, and lets the person straight in.',
      },
    ],
    notes:
      'Each connected system is its own Keycloak client using the standard OpenID Connect code flow with PKCE. Because the Keycloak session already exists, step 4 needs no password.',
  },
  {
    id: 'connect-ways',
    kind: 'cards',
    theme: 'dark',
    eyebrow: 'Connecting your system',
    title: 'Pick the depth of integration your system needs',
    cards: [
      {
        tag: '1 · Launcher tile',
        title: 'Opens in a new tab',
        body: 'Your web app keeps its own pages; the portal shows a tile and your app signs people in through Keycloak.',
        note: 'Manifest mode: external · e.g. POES, Digital Timesheets',
      },
      {
        tag: '2 · Hosted module',
        title: 'Renders inside the portal',
        body: 'Your team builds and hosts a frontend that the portal loads into its own page, menu and header.',
        note: 'Manifest mode: microfrontend · e.g. CLIMS, Partners',
        accent: true,
      },
      {
        tag: '3 · Behind the scenes',
        title: 'Identity sync and APIs',
        body: 'Link local accounts to Keycloak, end sessions when access is removed, and call the Platform API: notify people, give them tasks, ask for roles, read work areas and names, report status, receive portal events.',
        note: 'Platform contract 1.5 · core Go module v0.2.0',
      },
    ],
    footer:
      'None of these need a change or release of the portal itself: an administrator imports your manifest.',
    notes:
      'Most systems start with a launcher tile plus identity sync, then move to a hosted module when they want to live inside the portal. Notifications sent through the Platform API follow each person’s email opt-out, quiet hours and verified phone number, and reach the bell only of people who use your system.',
  },
  {
    id: 'render-inside',
    kind: 'steps',
    theme: 'white',
    eyebrow: 'Rendering inside the portal',
    title: 'The shell loads your module only for people allowed to see it',
    steps: [
      {
        title: 'Open the route',
        body: 'The person opens /apps/extensions/<your-id> from a tile or the app rail.',
      },
      {
        title: 'Ask the backend',
        body: 'The shell fetches your manifest. It answers only for an active app the person can access.',
        accent: true,
      },
      {
        title: 'Import your entry',
        body: 'The browser imports your entryUrl, sharing the portal’s React, Carbon and router.',
      },
      {
        title: 'Mount',
        body: 'Your bootstrap, mount and unmount run, and your pages fill the portal’s content area.',
      },
    ],
    notes:
      'Access roles in the manifest gate both the tile and the page. Because shared libraries come from the portal’s import map, the page has one React and one auth registry.',
  },
  {
    id: 'manifest',
    kind: 'list-code',
    theme: 'light',
    eyebrow: 'The application manifest',
    title: 'One YAML file registers your system',
    lead: 'Import one per environment in Admin → Systems. Only the environment, URLs and config usually change.',
    bullets: [
      'id equals your Keycloak client ID',
      'route is /apps/extensions/<id>',
      'config holds public settings only, never secrets',
      'a person needs any one access role',
    ],
    code: `apiVersion: portal.moh.go.ug/v1alpha1
kind: Application
metadata:
  id: partners
  name: Partners portal
spec:
  environment: production
  launch:
    mode: microfrontend
    route: /apps/extensions/partners
    appName: "@moh-extensions/partners"
    entryUrl: https://partners.example.org/portal/single-spa.js
    config:
      apiBaseUrl: https://partners.example.org/api
  access:
    roles: [partners_viewer, partners_editor]`,
    notes:
      'Example adapted from the hosted modules guide. Navigation entries and owner details are left out here for space.',
  },
  {
    id: 'shell-props',
    kind: 'table',
    theme: 'white',
    eyebrow: 'Building a hosted module',
    title: 'The shell hands your module everything it needs to feel built in',
    table: {
      head: ['Prop', 'What your module gets'],
      rows: [
        ['domElement, basename', 'The container to render into, and the route to root your router at'],
        ['auth', 'The signed-in person, for display only; your backend still checks a Keycloak token'],
        ['healthContext', 'The person’s selected facility, district or national context, and a change event'],
        ['navigation', 'Set your own pages in the portal’s side panel, up to four folder levels'],
        ['config, apiBaseUrl', 'The public settings from your manifest'],
        ['eventBus', 'Publish and subscribe to events between portal modules'],
      ],
    },
    footer:
      'Depend on @moh-sso/framework, export bootstrap, mount and unmount, and keep React, Carbon and single-spa external.',
    notes:
      'Start from the hosted microfrontend starter in the portal repository: it already follows every rule. Bundle your own extras such as keycloak-js and chart libraries.',
  },
  {
    id: 'identity-sync',
    kind: 'cards',
    theme: 'dark',
    eyebrow: 'Accounts and sign-out',
    title: 'Grant once, revoke everywhere',
    cards: [
      {
        tag: 'Sign-in gate',
        title: 'Admit the right person',
        body: 'Your app checks the Keycloak ID token, finds the linked local account, and refuses with a clear reason when access is missing.',
      },
      {
        tag: 'Identity sync',
        title: 'Link local accounts',
        body: 'The portal links each local user to their Keycloak identity and, when access is removed, calls your app to end their sessions.',
        accent: true,
      },
      {
        tag: 'Back-channel logout',
        title: 'Sign out together',
        body: 'When the person signs out of Keycloak, your app ends its own session too.',
      },
    ],
    footer:
      'The core Go module, backend/core v0.2.0, provides all three with a conformance suite. CLIMS, POES and Digital Timesheets use it.',
    notes:
      'Packages: appauth/signin, appauth/backchannel and identitysync/adapter. Sync calls use a dedicated Keycloak service client, so the portal and your app never share a secret.',
  },
  {
    id: 'onboarding',
    kind: 'list',
    theme: 'light',
    eyebrow: 'Going live',
    title: 'Eight steps across Keycloak and the portal',
    numbered: true,
    bullets: [
      'Keycloak: create your client (Admin → Clients → Onboard application)',
      'Keycloak: enable the client',
      'Keycloak: create the access roles named in your manifest',
      'Portal: import the manifest (Admin → Systems)',
      'Portal: review it: configured → validated → approved → active',
      'Portal: map permissions to roles, if needed',
      'Keycloak: grant the access role, or people ask for it in Settings → Access requests',
      'People sign in again and the tile appears',
    ],
    footer:
      'A person sees your system only when Keycloak puts the role in their token and the portal lists that role for an active application.',
    notes:
      'Step 3 is the one most often missed. The manifest import creates missing roles, and activation refuses while any are missing. Since 1.29.0 people hear about access request decisions in the app and by email.',
  },
  {
    id: 'golive-checks',
    kind: 'cards',
    theme: 'white',
    eyebrow: 'Make sure it renders',
    title: 'Check a hosted module against the real portal before go-live',
    cards: [
      {
        tag: 'Host it correctly',
        body: 'Serve the entry and its chunks over HTTPS, as JavaScript, with Access-Control-Allow-Origin set to * or the portal’s origin on every file.',
      },
      {
        tag: 'Share, don’t bundle',
        body: 'Keep React, Carbon, React Router, Redux and single-spa external; a second React copy breaks the page.',
      },
      {
        tag: 'Stay in your box',
        body: 'Render only inside domElement, and ship no CSS that restyles the portal around you.',
      },
      {
        tag: 'Run the check',
        body: 'make module-check URL=<your entryUrl> reports missing CORS, wrong content types, bundled React and global styles. Then test with an import-map override in a deployed portal.',
        accent: true,
      },
    ],
    notes:
      'The override lets a developer point a deployed portal at a local build in their own browser only, so you can test before anything is imported.',
  },
  {
    id: 'live-today',
    kind: 'table',
    theme: 'light',
    eyebrow: 'Connected today',
    title: 'Three Ministry systems already connect through the portal',
    table: {
      head: ['System', 'How it connects', 'Sign-in and accounts'],
      rows: [
        ['CLIMS', 'Hosted module, renders inside the portal', 'Portal sign-in, identity sync, core module v0.2.0'],
        ['POES', 'Launcher tile, opens in a new tab', 'Portal sign-in, identity sync, core module v0.2.0'],
        ['Digital Timesheets', 'Launcher tile, opens in a new tab', 'Core sign-in and identity sync in review'],
        ['Partners Portal', 'Hosted module', 'Manifest ready'],
      ],
    },
    footer:
      'Built-in portal modules also include documents, reports and scheduling, surveillance, the issue tracker, data validation and notifications.',
    notes:
      'Mobile apps for CLIMS and POES still use their own passwords; the next slide shows the plan to bring them onto portal sign-in.',
  },
  {
    id: 'mobile',
    kind: 'table',
    theme: 'light',
    eyebrow: 'Mobile roadmap',
    title: 'Every mobile app signs in through the portal, in any language',
    table: {
      head: ['Phase', 'Work', 'Gate'],
      rows: [
        ['0', 'Decisions and the mobile contract v1', 'Reviewed by portal, POES and CLIMS'],
        ['1', 'POES accepts portal sign-in and passwords at once', 'Phone app keeps working'],
        ['2–3', 'Mobile Keycloak clients; backends accept portal tokens', 'Suspended users refused'],
        ['4', 'React Native library and shared test suite', 'Library passes the suite'],
        ['5', 'POES and CLIMS phone apps adopt it; pilot', 'A full field day on portal sign-in'],
        ['6–7', 'Link accounts, then retire passwords', 'No password sign-ins for 30 days'],
      ],
    },
    footer:
      'One contract and one thin library per platform (React Native first, then Flutter and Kotlin), each passing the same test suite.',
    notes:
      'Today POES can run portal sign-in or password sign-in, not both, so its phone app holds back portal sign-in on the web. Phase 1 removes that block.',
  },
  {
    id: 'next',
    kind: 'cards',
    theme: 'dark',
    eyebrow: 'Next steps',
    title: 'Bring your system into the portal',
    numbered: true,
    cards: [
      { title: 'Choose a mode', body: 'Launcher tile or hosted module, plus identity sync.' },
      {
        title: 'Build with the kit',
        body: 'The hosted module starter, @moh-sso/framework and the core Go module.',
      },
      {
        title: 'Onboard',
        body: 'Send your manifest and Keycloak draft to the portal team for review.',
        accent: true,
      },
    ],
    footer:
      'Guides: docs/hosted-modules.md · docs/integrations/build-a-connected-application.md · Contact: [portal team email]',
    notes:
      'Close with the ask: each system owner names a technical contact and picks a target date for the first environment.',
  },
];
