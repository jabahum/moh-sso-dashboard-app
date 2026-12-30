import { useState } from "react";
import { CopyButton, InlineNotification, Modal, TextInput } from "@carbon/react";

import type { Client } from "@moh-sso/framework";

import { useRotateClientSecretMutation } from "../api";
import "./client-components.scss";

type RotateSecretModalProps = {
  client: Client | null;
  onClose: () => void;
};

function errorMessage(error: unknown): string {
  const data = (error as { data?: { error?: { message?: string }; message?: string } })?.data;
  return data?.error?.message || data?.message || "The secret could not be rotated.";
}

/**
 * Replaces a confidential client's secret and shows the new one once. The
 * portal keeps no copy, so the administrator copies it before closing.
 *
 * RTK Query keeps a mutation's result in the shared store, which every module
 * and hosted app can read, until the hook resets. The secret is copied into
 * this dialog's own state and the stored result is reset at once.
 */
export function RotateSecretModal({ client, onClose }: RotateSecretModalProps) {
  const [rotate, { isLoading, reset }] = useRotateClientSecretMutation();
  const [secret, setSecret] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const close = () => {
    if (isLoading) return;
    setSecret(null);
    setError(null);
    reset();
    onClose();
  };

  const submit = async () => {
    if (!client || isLoading) return;
    if (secret) return close();
    try {
      setError(null);
      const result = await rotate(client.id).unwrap();
      reset();
      setSecret(result.secret);
    } catch (failure) {
      setError(errorMessage(failure));
    }
  };

  return (
    <Modal
      open={Boolean(client)}
      danger={!secret}
      modalHeading={
        client
          ? secret
            ? `New secret for ${client.clientId}`
            : `Rotate the secret of ${client.clientId}?`
          : ""
      }
      primaryButtonText={secret ? "I have copied it" : isLoading ? "Rotating…" : "Rotate secret"}
      secondaryButtonText={secret ? undefined : "Cancel"}
      primaryButtonDisabled={isLoading}
      onRequestClose={close}
      onRequestSubmit={() => void submit()}
      preventCloseOnClickOutside
    >
      {client && !secret && (
        <div className="client-dialog">
          <p>
            Keycloak issues a new secret for <strong>{client.clientId}</strong> and the current one
            stops working at once. Every application or service that signs in with it fails until it
            is given the new secret.
          </p>
          {error && (
            <InlineNotification
              kind="error"
              lowContrast
              title="Not rotated"
              subtitle={error}
              onCloseButtonClick={() => setError(null)}
            />
          )}
        </div>
      )}
      {client && secret && (
        <div className="client-dialog">
          <InlineNotification
            kind="warning"
            lowContrast
            hideCloseButton
            title="Copy it now"
            subtitle="This is the only time the portal shows this secret."
          />
          <div className="client-secret">
            <TextInput
              id="client-new-secret"
              labelText="New client secret"
              value={secret}
              readOnly
              onFocus={(event) => event.target.select()}
            />
            <CopyButton
              iconDescription="Copy secret"
              feedback="Copied"
              onClick={() => void navigator.clipboard?.writeText(secret)}
            />
          </div>
        </div>
      )}
    </Modal>
  );
}
