# Extensions Package

`@moh-sso/extensions` is the Integrated Health Portal's extension runtime: the
slot and extension contracts, the page-wide registry and resolver, the parcel
lifecycle and the `ExtensionSlot` renderer. It depends only on React, so a module
built outside this repository can install it from npm.

## Responsibilities

- Define `ExtensionDefinition`, `SlotDefinition` and the configuration layers.
- Keep one registry per page (`getExtensionRegistry`), shared by every bundle.
- Mount, update and unmount extension parcels, one root per instance.
- Render a slot's instances with `ExtensionSlot`.

The registry and the host context are stored on `globalThis` under
`Symbol.for` keys, so a module that bundles its own copy of this package still
shares them with the portal.

## Usage

```ts
import { EXTENSION_API_VERSION, type ExtensionDefinition } from "@moh-sso/extensions";

export const extensions: ExtensionDefinition[] = [
  {
    id: "my-module.summary",
    module: "@my-org/my-module",
    apiVersion: EXTENSION_API_VERSION,
    title: "Summary",
    defaultSlots: [{ slot: "admin.home.widgets", order: 50 }],
    load: () => import("./summary").then((module) => module.parcel),
  },
];
```

Apps in this repository import the same API from `@moh-sso/microfrontend`, which
re-exports this package and adds the helpers that need the portal's store, auth
and theme: `createReactExtensionParcel`, `useAppExtensionSlot` and
`createExtensionAccessContext`.

See `docs/portal-extension-authoring.md` for writing an extension.

## Development

```bash
npm run build -w @moh-sso/extensions
```
