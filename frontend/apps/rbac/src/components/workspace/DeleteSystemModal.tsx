import { useState } from "react";
import { Checkbox, InlineNotification, Modal, TextArea, TextInput } from "@carbon/react";

import { PermissionGuard, PERMISSIONS } from "@moh-sso/framework";

import { useDeleteRbacSystemMutation } from "../../api";
import type { RbacDeleteSystemResult, RbacSystemDetail } from "../../types";
import { getApiErrorMessage } from "./workspace-helpers";

type DeleteSystemModalProps = {
  system: RbacSystemDetail;
  open: boolean;
  onClose: () => void;
  onDeleted: (result: RbacDeleteSystemResult) => void;
};

/**
 * Deletes a retired application from the portal. The administrator types the
 * client ID and gives a reason; deleting the Keycloak client too is opt-in.
 */
export function DeleteSystemModal({ system, open, onClose, onDeleted }: DeleteSystemModalProps) {
  const [deleteSystem, { isLoading }] = useDeleteRbacSystemMutation();
  const [confirmation, setConfirmation] = useState("");
  const [reason, setReason] = useState("");
  const [deleteKeycloakClient, setDeleteKeycloakClient] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const confirmed = confirmation.trim() === system.clientId;
  const ready = confirmed && reason.trim().length > 0 && !isLoading;

  const close = () => {
    if (isLoading) return;
    setConfirmation("");
    setReason("");
    setDeleteKeycloakClient(false);
    setError(null);
    onClose();
  };

  const submit = async () => {
    if (!ready) return;
    try {
      setError(null);
      const result = await deleteSystem({
        clientId: system.clientId,
        confirmClientId: confirmation.trim(),
        reason: reason.trim(),
        deleteKeycloakClient,
      }).unwrap();
      onDeleted(result);
    } catch (failure) {
      setError(getApiErrorMessage(failure, "The application could not be deleted."));
    }
  };

  return (
    <Modal
      open={open}
      danger
      modalHeading={`Delete ${system.displayName}?`}
      modalLabel="Delete application"
      primaryButtonText={isLoading ? "Deleting…" : "Delete application"}
      secondaryButtonText="Cancel"
      primaryButtonDisabled={!ready}
      onRequestClose={close}
      onRequestSubmit={() => void submit()}
      preventCloseOnClickOutside
    >
      <div className="rbac-delete-system">
        <p>
          This removes <strong>{system.displayName}</strong> from the portal: its registry entry,
          roles, access roles, group grants, machine identities and notification log. The audit
          trail is kept. This cannot be undone.
        </p>
        <TextInput
          id="rbac-delete-system-confirm"
          labelText={`Type ${system.clientId} to confirm`}
          value={confirmation}
          autoComplete="off"
          disabled={isLoading}
          onChange={(event) => setConfirmation(event.target.value)}
        />
        <TextArea
          id="rbac-delete-system-reason"
          labelText="Reason (required)"
          helperText="Recorded in the audit trail."
          rows={2}
          maxLength={2000}
          value={reason}
          disabled={isLoading}
          onChange={(event) => setReason(event.target.value)}
        />
        {/* Deleting the Keycloak client needs the Clients page's permission. */}
        <PermissionGuard permission={PERMISSIONS.clientsWrite}>
          <Checkbox
            id="rbac-delete-system-keycloak"
            labelText={`Also delete the Keycloak client ${system.clientId}`}
            helperText="Nobody can sign in to the application through it any more, and its roles and secrets are lost. Leave unticked to keep the client."
            checked={deleteKeycloakClient}
            disabled={isLoading}
            onChange={(_event, { checked }) => setDeleteKeycloakClient(checked)}
          />
        </PermissionGuard>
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
    </Modal>
  );
}
