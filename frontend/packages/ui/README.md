# MOH SSO UI Package

## External application header

Use `ExternalAppHeader` in independently hosted React apps to share the MOH header
while setting `appName` to the current application's name. The host supplies its
verified username, authorized launch links, profile action and logout flow.
No portal Redux store or authentication provider is required. Import Carbon's
stylesheet and `@moh-sso/ui/styles.css` once in the host application.

Inside the portal (when `isHostedInPortal()` is true: the shell sets
`data-moh-portal` on `<html>`) `ExternalAppHeader` renders nothing, because the
portal already shows its header, application switcher, profile and sign-out.

See [the external header integration guide](../../../docs/external-app-header.md)
for a full example, session ownership and acceptance checks. `UserHeader` also
accepts optional `appName` and `onProfile` props; the portal title remains the default.

## Rules

- Do not import from `@moh-sso/api`, `@moh-sso/state`, or app folders.
- Components should be presentation-only.
- Business data fetching stays in apps.
- Use Carbon tokens and MOH CSS variables.
- Avoid inline styles.
- Use `PageShell`, `SectionCard`, `EmptyState`, and `ErrorState` for consistency.
- Return `PageLoading` until an app's first data load finishes; use `useFirstLoad` when later queries must not hide the page again.

## Theme Usage

Wrap shell and independently mounted modules with `MohThemeProvider`.
The shell owns the global provider, while `@moh-sso/microfrontend` wraps standalone app lifecycles so microfrontends receive the same MOH/Carbon theme in local, hybrid, and remote modes.

Use the default `theme="white"` unless a product requirement explicitly calls for another Carbon theme.

## Data Display

Use `DataTableShell` for feature pages that share the standard table frame:

- title and description
- filter region
- loading state
- empty table state
- table tile/container
- custom row rendering through a render prop

Use `TableStatusTag` for simple status tags, `RowActionsCell` for row action alignment, and `DataTablePagination` for standard paginated tables.

Keep feature-specific behavior in the feature app:

- API hooks and mutations
- search/filter state
- row action menus
- bulk action business logic
- drawers, modals, and feature-specific panels

## Portal side navigation

`ClientSideNav` presents application groups and nested menus as expandable
folders with open/closed icons, plus/minus controls, and dotted connectors.
Leaf links have document icons and retain the selected-page highlight.
Its scoped stylesheet travels with the component; the shell controls placement
and drawer sizing. Existing permission filtering, menu ordering, URL handling,
keyboard expansion, and mobile focus trapping remain in the component.

### Application navigation rail

`ClientSideNav` supports an optional `collapsed` presentation flag. The shell
sets `visible={false}` and `collapsed={true}` on desktop to retain a compact
rail of page links. Nested destinations use the same permission filtering as
the expanded tree; hover titles include their application/folder path. The
expanded tree stays mounted so open folders survive collapse/expand cycles.
Mobile drawers leave `collapsed` false and retain their existing focus and
Escape behavior. The footer control expands or collapses navigation.

This is a shared UI package change. Publish the shared-package release recorded
in the Changeset and update the production module pins before deploying the
rail through npm-backed builds. Workspace builds use the change immediately;
older pinned UI packages retain their existing navigation behavior.

## Panel actions

The shared panel renders its footer outside the scrolling body. Pass static
controls with `openPanel({ title, content, actions })`. Existing primary and
secondary action options remain supported as a fallback.

Stateful forms register their controls with `usePanelActions(actions, options)`
from `@moh-sso/ui` (also exported by `@moh-sso/framework`). Call the hook
unconditionally and use `options.active` for hidden tabs or loading states.
Give a form an ID and use the button's `form` attribute for native submission:

```tsx
const formId = useId();
usePanelActions(
  <Button type="submit" form={formId} disabled={saving}>
    Save
  </Button>,
  { active: !loading },
);
return (
  <Form id={formId} onSubmit={handleSubmit}>
    {fields}
  </Form>
);
```

The most recently activated task owns the footer. Updating its controls does
not change task order; deactivating or unmounting it restores the previous
active task. `PanelActions` remains a compatibility registration component for
existing consumers, but new forms should use the hook. Neither API renders
footer controls inside the form body.
