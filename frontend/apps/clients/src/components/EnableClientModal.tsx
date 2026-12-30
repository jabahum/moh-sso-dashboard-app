import { Button, InlineLoading } from "@carbon/react";
import React, { useState } from "react";

import "./client-components.scss";

type EnableClientModalProps = {
  /** The client's name, or the names of several clients. */
  clientName: string;
  /** How many clients the action covers; more than one words it for all of them. */
  clientCount?: number;
  enabled: boolean;
  onConfirm: () => Promise<void> | void;
  onCancel: () => void;
};

export const EnableClientModal: React.FC<EnableClientModalProps> = ({
  clientName,
  clientCount = 1,
  enabled,
  onConfirm,
  onCancel,
}) => {
  const [loading, setLoading] = useState(false);
  const many = clientCount > 1;

  async function handleConfirm() {
    try {
      setLoading(true);
      await onConfirm();
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="client-confirm-modal">
      <p>
        Are you sure you want to <strong>{enabled ? "disable" : "enable"}</strong>{" "}
        {many ? `these ${clientCount} clients:` : "the client"}
        <strong> {clientName}</strong>?
      </p>

      <p className="client-confirm-modal__description">
        {enabled
          ? `${many ? "These clients" : "This client"} will no longer be able to authenticate or access applications.`
          : `${many ? "These clients" : "This client"} will regain access to authenticate and use assigned applications.`}
      </p>

      {loading && (
        <InlineLoading
          description={
            enabled ? `Disabling client${many ? "s" : ""}…` : `Enabling client${many ? "s" : ""}…`
          }
        />
      )}

      <div className="client-confirm-modal__actions">
        <Button kind="secondary" onClick={onCancel} disabled={loading}>
          Cancel
        </Button>

        <Button kind={enabled ? "danger" : "primary"} onClick={handleConfirm} disabled={loading}>
          {enabled ? "Disable client" : "Enable client"}
          {many ? "s" : ""}
        </Button>
      </div>
    </div>
  );
};
