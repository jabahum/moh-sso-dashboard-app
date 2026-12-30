import { useState } from "react";
import { InlineNotification, Modal, TextInput } from "@carbon/react";

import type { Client } from "@moh-sso/framework";

import { useDeleteClientMutation } from "../api";
import "./client-components.scss";
import { getApiErrorMessage } from "./api-error";

type DeleteClientModalProps = {
  client: Client | null;
  onClose: () => void;
  onDeleted: (client: Client) => void;
};

/**
 * Deletes a Keycloak client after the administrator types its client ID. The
 * server refuses a client the portal still registers as a system.
 */
export function DeleteClientModal({ client, onClose, onDeleted }: DeleteClientModalProps) {
  const [deleteClient, { isLoading }] = useDeleteClientMutation();
  const [confirmation, setConfirmation] = useState("");
  const [error, setError] = useState<string | null>(null);

  const ready = Boolean(client) && confirmation.trim() === client?.clientId && !isLoading;

  const close = () => {
    if (isLoading) return;
    setConfirmation("");
    setError(null);
    onClose();
  };

  const submit = async () => {
    if (!client || !ready) return;
    try {
      setError(null);
      await deleteClient(client.id).unwrap();
      setConfirmation("");
      onDeleted(client);
    } catch (failure) {
      setError(getApiErrorMessage(failure, "The client could not be deleted."));
    }
  };

  return (
    <Modal
      open={Boolean(client)}
      danger
      modalHeading={client ? `Delete ${client.name || client.clientId}?` : ""}
      modalLabel="Delete client"
      primaryButtonText={isLoading ? "Deleting…" : "Delete client"}
      secondaryButtonText="Cancel"
      primaryButtonDisabled={!ready}
      onRequestClose={close}
      onRequestSubmit={() => void submit()}
      preventCloseOnClickOutside
    >
      {client && (
        <div className="client-delete">
          <p>
            This deletes the Keycloak client <strong>{client.clientId}</strong>, with its roles,
            secrets and settings. Nobody can sign in through it any more. This cannot be undone.
          </p>
          <p>
            A client the portal registers as an application can&apos;t be deleted here: retire and
            delete the application in Admin → RBAC first.
          </p>
          <TextInput
            id="client-delete-confirm"
            labelText={`Type ${client.clientId} to confirm`}
            value={confirmation}
            autoComplete="off"
            disabled={isLoading}
            onChange={(event) => setConfirmation(event.target.value)}
          />
          {error && (
            <InlineNotification
              kind="error"
              lowContrast
              title="Not deleted"
              subtitle={error}
              onCloseButtonClick={() => setError(null)}
            />
          )}
        </div>
      )}
    </Modal>
  );
}
