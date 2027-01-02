import { Button, Checkbox, InlineNotification, Stack, TextArea } from "@carbon/react";
import { useState } from "react";
import { usePanelActions } from "@moh-sso/ui";
import {
  useImportApplicationManifestMutation,
  usePreviewApplicationManifestMutation,
  type ApplicationManifestPreview,
  type KeycloakRoleStatus,
} from "../api/application-manifests.api";
import "./application-manifest-panel.scss";

function errorMessage(error: unknown): string {
  if (typeof error === "object" && error !== null && "data" in error) {
    const data = error.data;
    if (typeof data === "object" && data !== null && "error" in data) {
      const detail = data.error;
      if (
        typeof detail === "object" &&
        detail !== null &&
        "message" in detail &&
        typeof detail.message === "string"
      ) {
        return detail.message;
      }
    }
  }
  return error instanceof Error
    ? error.message
    : "The manifest request failed. Check your connection and permissions, then retry.";
}

export function ApplicationManifestPanel() {
  const [document, setDocument] = useState("");
  const [preview, setPreview] = useState<ApplicationManifestPreview | null>(null);
  const [reviewed, setReviewed] = useState(false);
  const [error, setError] = useState("");
  const [imported, setImported] = useState(false);
  const [importResult, setImportResult] = useState<ApplicationManifestPreview | null>(null);
  const [reading, setReading] = useState(false);
  const [previewManifest, { isLoading: previewing }] = usePreviewApplicationManifestMutation();
  const [importManifest, { isLoading: importing }] = useImportApplicationManifestMutation();
  const busy = previewing || importing || reading;

  const changeDocument = (value: string) => {
    setDocument(value);
    setPreview(null);
    setReviewed(false);
    setImported(false);
    setError("");
  };

  usePanelActions(
    <>
      {error && (
        <InlineNotification
          kind="error"
          title="Manifest request failed"
          subtitle={error}
          hideCloseButton
        />
      )}
      <div className="moh-panel-actions__buttons">
        <Button
          kind={preview ? "secondary" : "primary"}
          disabled={busy || !document.trim()}
          onClick={async () => {
            setError("");
            setPreview(null);
            setReviewed(false);
            setImported(false);
            try {
              setPreview(await previewManifest(document).unwrap());
            } catch (failure) {
              setError(errorMessage(failure));
            }
          }}
        >
          {previewing ? "Validating…" : "Validate and preview"}
        </Button>
        {preview && (
          <Button
            disabled={busy || !reviewed || imported}
            onClick={async () => {
              setError("");
              try {
                setImportResult(
                  await importManifest({ document, reviewToken: preview.reviewToken }).unwrap(),
                );
                setImported(true);
              } catch (failure) {
                setError(errorMessage(failure));
                setPreview(null);
                setReviewed(false);
              }
            }}
          >
            {importing ? "Importing…" : "Import reviewed manifest"}
          </Button>
        )}
      </div>
    </>,
  );

  return (
    <Stack gap={5} className="application-manifest-panel">
      <p>Upload or paste one application manifest, then review its registry and access changes.</p>
      <label htmlFor="application-manifest-file">YAML or JSON manifest</label>
      <input
        id="application-manifest-file"
        type="file"
        accept=".yaml,.yml,.json"
        disabled={busy}
        onChange={async (event) => {
          const file = event.target.files?.[0];
          if (!file) return;
          changeDocument("");
          if (file.size > 128 * 1024) {
            changeDocument("");
            setError("The manifest must be at most 128 KiB.");
            return;
          }
          try {
            setReading(true);
            changeDocument(await file.text());
          } catch (failure) {
            setError(errorMessage(failure));
          } finally {
            setReading(false);
          }
        }}
      />
      <TextArea
        id="application-manifest-document"
        labelText="Manifest document"
        rows={14}
        value={document}
        disabled={busy}
        onChange={(event) => changeDocument(event.target.value)}
      />
      {preview && (
        <>
          <h3>
            Proposed {preview.operation === "noop" ? "unchanged registration" : preview.operation}
          </h3>
          <p>
            {preview.manifest.metadata.name} · {preview.manifest.metadata.version} ·{" "}
            {preview.manifest.spec.environment}
          </p>
          <p>
            Access requires any of these {preview.manifest.metadata.id} client roles:{" "}
            {preview.accessRoles.join(", ")}.
          </p>
          {preview.manifest.spec.mobile && (
            <p>
              Mobile clients:{" "}
              {preview.manifest.spec.mobile.clients
                .map((client) => `${client.keycloakClientId} (${client.platforms.join(", ")})`)
                .join("; ")}
              .
            </p>
          )}
          {preview.rolesToCreate.length > 0 && (
            <p>
              <strong>Portal:</strong> role definitions to create:{" "}
              {preview.rolesToCreate.join(", ")}.
            </p>
          )}
          <KeycloakRolesSummary clientId={preview.manifest.metadata.id} status={preview.keycloak} />
          {preview.warnings.map((warning) => (
            <p key={warning}>{warning}</p>
          ))}
          <details>
            <summary>Current registration</summary>
            <pre>{JSON.stringify(preview.before ?? null, null, 2)}</pre>
          </details>
          <details open>
            <summary>Proposed registration</summary>
            <pre>{JSON.stringify(preview.after, null, 2)}</pre>
          </details>
          <Checkbox
            id="application-manifest-reviewed"
            labelText="I reviewed the application, environment, URLs and access roles."
            checked={reviewed}
            disabled={busy || imported}
            onChange={(_, { checked }) => setReviewed(checked)}
          />
        </>
      )}
      {imported && (
        <InlineNotification
          kind={keycloakReady(importResult?.keycloak) ? "success" : "warning"}
          title="Manifest imported"
          subtitle={importedSubtitle(importResult)}
          hideCloseButton
        />
      )}
    </Stack>
  );
}

// Without Keycloak administration the check is skipped; treat that as ready so
// the panel doesn't warn about something it couldn't check.
function keycloakReady(status?: KeycloakRoleStatus) {
  return !status || (status.checked && status.clientExists && status.missingRoles.length === 0);
}

function importedSubtitle(result: ApplicationManifestPreview | null) {
  const status = result?.keycloak;
  const created = status?.createdRoles?.length
    ? ` Created in Keycloak: ${status.createdRoles.join(", ")}.`
    : "";
  if (status && !status.checked) {
    return "The registry is up to date, but Keycloak could not be reached to check the client roles. Validation checks them again.";
  }
  if (status && !status.clientExists) {
    return `The registry is up to date. Keycloak has no client ${result?.manifest.metadata.id} yet: onboard it on Admin → Clients, then use Create in Keycloak on the application. It can't be validated until then.`;
  }
  if (status && status.missingRoles.length > 0) {
    return `The registry is up to date.${created} Still missing in Keycloak: ${status.missingRoles.join(", ")}. Create them before validating.`;
  }
  return `The registry is up to date.${created} Review the application's lifecycle status before activation.`;
}

function KeycloakRolesSummary({
  clientId,
  status,
}: {
  clientId: string;
  status?: KeycloakRoleStatus;
}) {
  if (!status) return null;
  let text: string;
  if (!status.checked) {
    text = "could not be checked; validation checks them again.";
  } else if (!status.clientExists) {
    text = `no client ${clientId} yet. Onboard it on Admin → Clients; import creates no client.`;
  } else if (status.missingRoles.length > 0) {
    text = `client ${clientId} lacks ${status.missingRoles.join(", ")}.`;
  } else {
    text = `client ${clientId} has every access role.`;
  }
  return (
    <p>
      <strong>Keycloak:</strong> {text}
    </p>
  );
}
