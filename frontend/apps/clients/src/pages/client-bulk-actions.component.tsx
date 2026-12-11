import { TableBatchAction } from "@carbon/react";
import { CheckmarkOutline, Misuse } from "@carbon/react/icons";

import { TableBulkActions } from "@moh-sso/framework";
import type { Client } from "@moh-sso/framework";

type Props = {
  clients: Client[];
  loadingAction?: "enable" | "disable" | null;
  onCancel: () => void;
  onEnable: () => Promise<void>;
  onDisable: () => Promise<void>;
};

export function ClientBulkActions({
  clients,
  loadingAction = null,
  onCancel,
  onEnable,
  onDisable,
}: Props) {
  const allEnabled = clients.every((c) => c.enabled);
  const allDisabled = clients.every((c) => !c.enabled);
  const busy = loadingAction !== null;

  return (
    <TableBulkActions
      label="Client bulk actions"
      totalSelected={clients.length}
      onCancel={onCancel}
      busy={busy}
      busyLabel={loadingAction === "disable" ? "Disabling…" : "Enabling…"}
    >
      <TableBatchAction
        renderIcon={CheckmarkOutline}
        iconDescription="Enable"
        disabled={allEnabled || busy}
        onClick={onEnable}
      >
        Enable
      </TableBatchAction>
      <TableBatchAction
        renderIcon={Misuse}
        iconDescription="Disable"
        disabled={allDisabled || busy}
        onClick={onDisable}
      >
        Disable
      </TableBatchAction>
    </TableBulkActions>
  );
}
