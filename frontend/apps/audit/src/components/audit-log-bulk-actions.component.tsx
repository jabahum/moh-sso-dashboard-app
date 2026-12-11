import { TableBatchAction } from "@carbon/react";
import { Download } from "@carbon/react/icons";

import { TableBulkActions } from "@moh-sso/framework";

import type { AuditLog } from "../types";

type AuditLogBulkActionsProps = {
  logs: AuditLog[];
  onCancel: () => void;
  onExportCsv: () => void;
  onExportJson: () => void;
};

export function AuditLogBulkActions({
  logs,
  onCancel,
  onExportCsv,
  onExportJson,
}: AuditLogBulkActionsProps) {
  return (
    <TableBulkActions
      label="Audit log bulk actions"
      totalSelected={logs.length}
      onCancel={onCancel}
    >
      <TableBatchAction renderIcon={Download} iconDescription="Export CSV" onClick={onExportCsv}>
        Export CSV
      </TableBatchAction>
      <TableBatchAction renderIcon={Download} iconDescription="Export JSON" onClick={onExportJson}>
        Export JSON
      </TableBatchAction>
    </TableBulkActions>
  );
}
