import { SHELL_APP_RAIL } from "./extension-host";
import { useShellExtensionSlot } from "./useShellExtensionSlot";

/**
 * Applications that modules contribute to the rail (`shell.app-rail`), after the
 * hosted extensions from the registry. Each contribution renders its own compact
 * entry: an icon over a short label, using the `app-rail__item` class. Renders
 * nothing while they load, when none apply to the user, or when extension slots
 * are off.
 */
export function RailExtensionApps({ onNavigate }: { onNavigate?: () => void }) {
  const slot = useShellExtensionSlot({ onNavigate });
  if (!slot) return null;
  const { ExtensionSlot, access, configuration, services } = slot;
  return (
    <ExtensionSlot
      name={SHELL_APP_RAIL}
      label="Extension applications"
      access={access}
      configuration={configuration}
      services={services}
      unstyled
      className="app-rail__slot"
      itemClassName="app-rail__slot-item"
      // A loading line would shift the rail: show nothing until mounted.
      renderLoading={() => null}
      renderError={() => null}
    />
  );
}
