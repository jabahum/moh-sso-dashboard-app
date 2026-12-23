import { Button, FileUploaderButton, InlineNotification, TextArea } from "@carbon/react";
import { Download } from "@carbon/react/icons";
import { useState } from "react";

import { PermissionGuard, PERMISSIONS, useToast } from "@moh-sso/framework";
import {
  useApplyRbacImportMutation,
  useExportRbacSeedQuery,
  usePreviewRbacImportMutation,
} from "../api";
import type { RbacImportPreview } from "../types";
import { apiError } from "./governance/governance-utils";
import { useConfirm } from "./workspace/feedback";

function parseSeed(text: string) {
  try {
    return JSON.parse(text);
  } catch {
    // YAML and other text go to the API as they are; it reports what it cannot read.
    return text;
  }
}

export function ImportExportPanel() {
  const toast = useToast();
  const confirmAction = useConfirm();
  const {
    data: exportedSeed,
    isFetching: exporting,
    isError: exportFailed,
  } = useExportRbacSeedQuery();
  const [previewImport, { isLoading: previewing }] = usePreviewRbacImportMutation();
  const [applyImport, { isLoading: applying }] = useApplyRbacImportMutation();

  const [seedText, setSeedText] = useState("");
  const [fileName, setFileName] = useState("");
  // The preview belongs to the exact text it was made from; editing the text clears it.
  const [preview, setPreview] = useState<{ text: string; result: RbacImportPreview } | null>(null);
  const [previewError, setPreviewError] = useState("");

  const currentPreview = preview && preview.text === seedText ? preview.result : null;

  const handleDownload = () => {
    if (!exportedSeed) return;
    const blob = new Blob([JSON.stringify(exportedSeed, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = "system-rbac.seed.json";
    anchor.click();
    URL.revokeObjectURL(url);
  };

  const handleUpload = async (_event: unknown, details?: { addedFiles?: Array<File> }) => {
    const file = details?.addedFiles?.[0];
    if (!file) return;
    setSeedText(await file.text());
    setFileName(file.name);
    setPreviewError("");
  };

  const handlePreview = async () => {
    setPreviewError("");
    try {
      const result = await previewImport({ payload: parseSeed(seedText) }).unwrap();
      setPreview({ text: seedText, result });
    } catch (error) {
      setPreview(null);
      setPreviewError(
        apiError(error, "The seed could not be read. Check that it is valid JSON or YAML."),
      );
    }
  };

  const handleApply = async () => {
    if (!currentPreview) return;
    const confirmed = await confirmAction({
      title: "Apply this RBAC seed?",
      body: (
        <p>
          This creates {currentPreview.systemsToCreate} systems, updates{" "}
          {currentPreview.systemsToUpdate} and creates {currentPreview.rolesToCreate} roles. Nothing
          is removed.
        </p>
      ),
      confirmLabel: "Apply import",
    });
    if (!confirmed) return;
    try {
      await applyImport({ payload: parseSeed(seedText) }).unwrap();
      toast.success("Seed imported", "Systems and roles are updated.");
      setSeedText("");
      setFileName("");
      setPreview(null);
    } catch (error) {
      toast.error("Import not applied", apiError(error, "Nothing was changed. Try again."));
    }
  };

  const nothingToDo =
    currentPreview &&
    currentPreview.systemsToCreate +
      currentPreview.systemsToUpdate +
      currentPreview.rolesToCreate ===
      0;

  return (
    <section className="rbac-governance-wide rbac-tool" aria-labelledby="rbac-import-title">
      <header className="rbac-tool__header">
        <h3 id="rbac-import-title">Import / Export</h3>
        <p>
          Download the portal's systems, roles and permissions as a seed file, or load one to add
          what is missing.
        </p>
      </header>

      <div className="rbac-tool__split">
        <div className="rbac-tool__block">
          <h4>Export</h4>
          <p className="rbac-tool__hint">
            A JSON file of every system, role and permission mapping as it is now.
          </p>
          {exportFailed && (
            <InlineNotification
              kind="error"
              lowContrast
              hideCloseButton
              title="Export unavailable"
              subtitle="The current seed could not be loaded."
            />
          )}
          <div className="rbac-sync-actions">
            <Button
              size="sm"
              kind="secondary"
              renderIcon={Download}
              disabled={!exportedSeed}
              onClick={handleDownload}
            >
              {exporting ? "Preparing…" : "Download seed"}
            </Button>
          </div>
        </div>

        <div className="rbac-tool__block">
          <h4>Import</h4>
          <ol className="rbac-steps">
            <li className={seedText.trim() ? "is-done" : ""}>Upload or paste a seed</li>
            <li className={currentPreview ? "is-done" : ""}>Preview the changes</li>
            <li>Apply</li>
          </ol>
          <div className="rbac-sync-actions">
            <FileUploaderButton
              accept={[".json", ".yaml", ".yml"]}
              buttonKind="tertiary"
              labelText="Upload seed file"
              multiple={false}
              disableLabelChanges
              onChange={handleUpload}
              size="sm"
            />
            {fileName ? <small className="rbac-tool__hint">Loaded {fileName}</small> : null}
          </div>
          <TextArea
            id="rbac-seed-import"
            labelText="Seed (JSON or YAML)"
            placeholder='{ "systems": [ … ], "realmRoles": [ … ] }'
            rows={8}
            value={seedText}
            onChange={(event) => {
              setSeedText(event.target.value);
              setFileName("");
            }}
          />
          {previewError && (
            <InlineNotification
              kind="error"
              lowContrast
              hideCloseButton
              title="Preview failed"
              subtitle={previewError}
            />
          )}
          {currentPreview && (
            <div className="rbac-tool__result" aria-live="polite">
              <dl className="rbac-catalog__facts">
                <div>
                  <dt>Systems to create</dt>
                  <dd>{currentPreview.systemsToCreate}</dd>
                </div>
                <div>
                  <dt>Systems to update</dt>
                  <dd>{currentPreview.systemsToUpdate}</dd>
                </div>
                <div>
                  <dt>Roles to create</dt>
                  <dd>{currentPreview.rolesToCreate}</dd>
                </div>
              </dl>
              {currentPreview.warnings?.map((warning) => (
                <InlineNotification
                  key={warning}
                  kind="warning"
                  lowContrast
                  hideCloseButton
                  title="Check"
                  subtitle={warning}
                />
              ))}
              {nothingToDo ? (
                <small className="rbac-tool__hint">The portal already matches this seed.</small>
              ) : null}
            </div>
          )}
          <div className="rbac-sync-actions">
            <Button
              size="sm"
              kind="secondary"
              disabled={!seedText.trim() || previewing}
              onClick={handlePreview}
            >
              {previewing ? "Previewing…" : "Preview import"}
            </Button>
            <PermissionGuard permission={PERMISSIONS.rbacWrite}>
              <Button
                size="sm"
                disabled={!currentPreview || Boolean(nothingToDo) || applying}
                onClick={handleApply}
              >
                {applying ? "Applying…" : "Apply import"}
              </Button>
            </PermissionGuard>
          </div>
          {!currentPreview && seedText.trim() ? (
            <small className="rbac-tool__hint">Preview the seed before you apply it.</small>
          ) : null}
        </div>
      </div>
    </section>
  );
}
