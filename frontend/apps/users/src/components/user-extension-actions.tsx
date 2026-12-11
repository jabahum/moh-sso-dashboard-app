import { InlineLoading, Button } from "@carbon/react";
import { useMemo } from "react";
import { ExtensionSlot } from "@moh-sso/framework";
import type { AppExtensionSlot, ResolvedExtensionInstance } from "@moh-sso/framework";

import type { User } from "../types";

/** Actions other modules add to each user row's menu (docs/portal-extension-system.md). */
export const USER_ACTIONS_SLOT = {
  name: "users.user.actions",
  owner: "@moh-sso/users",
  description:
    "Actions on a user, from other modules. Each is a menu item that opens the extension in a panel, with the user in slotState.",
  maxInstances: 5,
};

/** What an action learns about the user it was opened for (JSON, no secrets). */
function userSlotState(user: User) {
  return {
    user: {
      id: user.id,
      username: user.username,
      email: user.email ?? null,
      firstName: user.firstName ?? null,
      lastName: user.lastName ?? null,
      enabled: user.enabled ?? user.isActive ?? false,
    },
  };
}

type Props = {
  slot: AppExtensionSlot;
  instance: ResolvedExtensionInstance;
  /** Every instance the menu offered, so the panel shows only the chosen one. */
  offered: readonly ResolvedExtensionInstance[];
  user: User;
};

/**
 * The panel body for one chosen action: the slot narrowed to that instance by a
 * host configuration layer, with the user in slotState. The action loads only now.
 */
export function UserExtensionActionPanel({ slot, instance, offered, user }: Props) {
  const configuration = useMemo(
    () => [
      ...slot.configuration,
      {
        source: "users.user-actions.selected",
        slots: {
          [USER_ACTIONS_SLOT.name]: {
            remove: offered
              .map((item) => item.instanceId)
              .filter((id) => id !== instance.instanceId),
          },
        },
      },
    ],
    [slot.configuration, offered, instance.instanceId],
  );
  const slotState = useMemo(() => userSlotState(user), [user]);

  return (
    <ExtensionSlot
      name={USER_ACTIONS_SLOT.name}
      label={instance.title}
      access={slot.access}
      configuration={configuration}
      services={slot.services}
      slotState={slotState}
      unstyled
      className="user-extension-action"
      renderLoading={(item) => <InlineLoading description={`Loading ${item.title}…`} />}
      renderError={({ instance: failed, retry }) => (
        <div role="alert" className="user-extension-action__error">
          <p>{failed.title} could not be shown.</p>
          <Button kind="tertiary" size="sm" onClick={retry}>
            Try again
          </Button>
        </div>
      )}
      fallback={<p>This action is no longer available.</p>}
    />
  );
}
