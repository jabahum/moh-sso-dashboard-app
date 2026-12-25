import { InlineLoading, InlineNotification, Tag } from "@carbon/react";

import { useExportRbacSystemManifestQuery } from "../../api";
import type { RbacManifestLaunch } from "../../types";
import { getApiErrorMessage } from "./workspace-helpers";

const modeLabels: Record<RbacManifestLaunch["mode"], string> = {
  microfrontend: "Microfrontend",
  internal: "Portal module",
  external: "External site",
};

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
    return <InlineLoading description="Loading the manifest launch settings..." />;
  }
  if (error) {
    return (
      <InlineNotification
        kind="warning"
        lowContrast
        hideCloseButton
        title="Manifest launch settings not loaded"
        subtitle={getApiErrorMessage(error, "Try again later.")}
      />
    );
  }

  const launch = currentData?.fromImport ? currentData.manifest?.spec?.launch : undefined;
  if (!launch) return null;

  const entries = Object.entries(launch.config ?? {}).sort(([a], [b]) => a.localeCompare(b));
  const details = [
    ["Mode", modeLabels[launch.mode] ?? launch.mode],
    ["Route", launch.route],
    ["App name", launch.appName],
    ["Entry URL", launch.entryUrl],
    ["Backend module", launch.module],
    ["URL", launch.url],
  ].filter((detail): detail is [string, string] => Boolean(detail[1]));

  return (
    <section className="rbac-launch-manifest" aria-labelledby="rbac-launch-manifest-title">
      <div className="rbac-launch-manifest__header">
        <h4 id="rbac-launch-manifest-title">From the application manifest</h4>
        <Tag size="sm" type="cool-gray">
          Read-only
        </Tag>
      </div>
      <p className="rbac-hint">
        Set by the manifest this application was imported from. To change them, export the manifest,
        edit it and import it again; an active application goes back through review.
      </p>
      <dl className="rbac-launch-manifest__list">
        {details.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      {launch.mode === "microfrontend" && (
        <>
          <h5 className="rbac-launch-manifest__subtitle">Runtime settings (launch.config)</h5>
          {entries.length ? (
            <dl className="rbac-launch-manifest__list" aria-label="Runtime settings">
              {entries.map(([key, value]) => (
                <div key={key}>
                  <dt>
                    <code>{key}</code>
                  </dt>
                  <dd>{value}</dd>
                </div>
              ))}
            </dl>
          ) : (
            <p className="rbac-hint">No runtime settings.</p>
          )}
          <p className="rbac-hint">
            The portal passes these to the module as props.config. Every user who can open the
            application can read them, so they never hold secrets.
          </p>
        </>
      )}
    </section>
  );
}
