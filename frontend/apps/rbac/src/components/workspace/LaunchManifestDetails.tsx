import { CopyButton, InlineLoading, InlineNotification, Tag } from "@carbon/react";

import { useExportRbacSystemManifestQuery } from "../../api";
import type { RbacManifestLaunch } from "../../types";
import { getApiErrorMessage } from "./workspace-helpers";

const modeLabels: Record<RbacManifestLaunch["mode"], string> = {
  microfrontend: "Microfrontend",
  internal: "Portal module",
  external: "External site",
};

type Row = { label: string; value: string; code?: boolean };

function DetailRows({ rows, label }: { rows: Row[]; label: string }) {
  return (
    <dl className="rbac-launch-manifest__rows" aria-label={label}>
      {rows.map((row) => (
        <div key={row.label} className="rbac-launch-manifest__row">
          <dt className={row.code ? "rbac-launch-manifest__key--code" : undefined}>{row.label}</dt>
          <dd>
            <span className="rbac-launch-manifest__value">{row.value}</span>
            <CopyButton
              className="rbac-launch-manifest__copy"
              iconDescription={`Copy ${row.label}`}
              feedback="Copied"
              onClick={() => void navigator.clipboard?.writeText(row.value)}
            />
          </dd>
        </div>
      ))}
    </dl>
  );
}

type LaunchManifestDetailsProps = {
  clientId: string;
};

/**
 * The launch details of an application imported from a manifest: how the
 * portal loads it and the runtime settings (launch.config) it passes in. They
 * are read-only here, because they change only through a manifest import.
 */
export function LaunchManifestDetails({ clientId }: LaunchManifestDetailsProps) {
  const { currentData, error, isFetching } = useExportRbacSystemManifestQuery(clientId, {
    refetchOnMountOrArgChange: true,
  });

  if (isFetching && !currentData) {
    return (
      <div className="rbac-launch-manifest">
        <InlineLoading description="Loading the manifest launch settings..." />
      </div>
    );
  }
  if (error) {
    return (
      <div className="rbac-launch-manifest">
        <InlineNotification
          kind="warning"
          lowContrast
          hideCloseButton
          title="Manifest launch settings not loaded"
          subtitle={getApiErrorMessage(error, "Try again later.")}
        />
      </div>
    );
  }

  const launch = currentData?.fromImport ? currentData.manifest?.spec?.launch : undefined;
  if (!launch) return null;

  const loading: Row[] = [
    { label: "Route", value: launch.route ?? "" },
    { label: "App name", value: launch.appName ?? "" },
    { label: "Entry URL", value: launch.entryUrl ?? "" },
    { label: "Backend module", value: launch.module ?? "" },
    { label: "URL", value: launch.url ?? "" },
  ].filter((row) => row.value);
  const settings: Row[] = Object.entries(launch.config ?? {})
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([key, value]) => ({ label: key, value, code: true }));
  const microfrontend = launch.mode === "microfrontend";

  return (
    <section className="rbac-launch-manifest" aria-labelledby="rbac-launch-manifest-title">
      <header className="rbac-launch-manifest__header">
        <div className="rbac-launch-manifest__title">
          <h4 id="rbac-launch-manifest-title">From the application manifest</h4>
          <Tag size="sm" type="cool-gray">
            Read-only
          </Tag>
        </div>
        <p>
          Set by the manifest this application was imported from. To change them, use Export
          manifest in the application actions, edit the file and import it again. An active
          application goes back through review.
        </p>
      </header>

      <div className="rbac-launch-manifest__columns">
        <div className="rbac-launch-manifest__group">
          <div className="rbac-launch-manifest__group-header">
            <h5>How the portal loads it</h5>
            <Tag size="sm" type={microfrontend ? "purple" : "gray"}>
              {modeLabels[launch.mode] ?? launch.mode}
            </Tag>
          </div>
          <DetailRows rows={loading} label="How the portal loads it" />
        </div>

        {microfrontend && (
          <div className="rbac-launch-manifest__group">
            <div className="rbac-launch-manifest__group-header">
              <h5>Runtime settings</h5>
              <code className="rbac-launch-manifest__source">launch.config</code>
              <Tag size="sm" type="gray">
                {settings.length}
              </Tag>
            </div>
            <p className="rbac-launch-manifest__note">
              Passed to the module as props.config. Every user who can open the application can read
              them, so they never hold secrets.
            </p>
            {settings.length ? (
              <DetailRows rows={settings} label="Runtime settings" />
            ) : (
              <p className="rbac-launch-manifest__empty">No runtime settings.</p>
            )}
          </div>
        )}
      </div>
    </section>
  );
}
