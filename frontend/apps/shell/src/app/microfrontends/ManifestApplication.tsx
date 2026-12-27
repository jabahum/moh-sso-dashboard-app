import { InlineLoading } from "@carbon/react";
import { useLayoutEffect, useMemo } from "react";
import { useParams } from "react-router-dom";
import { useAuthorization } from "@moh-sso/auth";
import { useGetApplicationManifestRuntimeQuery } from "@/app/systems/api/application-manifests.api";
import type { MicrofrontendLifecycle } from "@moh-sso/microfrontend";
import { ErrorState } from "@moh-sso/ui";
import { moduleNavigationFor } from "./moduleNavigation";
import { moduleStylesheetFolders, setModuleStylesheetsEnabled } from "./moduleStylesheets";
import { SingleSpaApp } from "./SingleSpaApp";

export function ManifestApplication() {
  const { clientId = "" } = useParams();
  const { data, isFetching, isError, refetch } = useGetApplicationManifestRuntimeQuery(clientId, {
    refetchOnMountOrArgChange: true,
  });
  // An unexpected reply must not take the rest of the portal down with it.
  const entryUrl = data?.launch?.entryUrl;
  const config = data?.launch?.config;
  const route = data?.launch?.route;
  // With the portal's side navigation off for this application, the module gets no
  // `navigation` and keeps its own menu, as it does in portals without that prop.
  const { accessibleSystems } = useAuthorization();
  const portalNavigation =
    accessibleSystems.find((system) => system.clientId === clientId)?.displayInSideNav !== false;
  const navigation = useMemo(
    () => (route && portalNavigation ? moduleNavigationFor(clientId, route) : undefined),
    [clientId, route, portalNavigation],
  );
  // The module's stylesheets apply only while it is open; see moduleStylesheets.ts.
  // A layout effect, so they are back on before the module mounts again.
  const assetsBaseUrl = config?.assetsBaseUrl;
  const stylesheetFolders = useMemo(
    () => moduleStylesheetFolders(entryUrl, assetsBaseUrl, window.location.href),
    [entryUrl, assetsBaseUrl],
  );
  useLayoutEffect(() => {
    setModuleStylesheetsEnabled(stylesheetFolders, true);
    return () => setModuleStylesheetsEnabled(stylesheetFolders, false);
  }, [stylesheetFolders]);
  const loader = useMemo(
    () => async (): Promise<MicrofrontendLifecycle> => {
      if (!entryUrl) throw new Error("The application entry URL is unavailable.");
      const lifecycle: Partial<MicrofrontendLifecycle> = await import(/* @vite-ignore */ entryUrl);
      if (
        typeof lifecycle.bootstrap !== "function" ||
        typeof lifecycle.mount !== "function" ||
        typeof lifecycle.unmount !== "function"
      ) {
        throw new Error("The application must export bootstrap, mount and unmount functions.");
      }
      return lifecycle as MicrofrontendLifecycle;
    },
    [entryUrl],
  );

  if (isFetching) return <InlineLoading description="Checking application access…" />;
  if (
    isError ||
    !data?.launch ||
    data.launch.mode !== "microfrontend" ||
    data.launch.route !== `/apps/extensions/${clientId}` ||
    !data.launch.appName
  ) {
    return (
      <ErrorState
        title="Application unavailable"
        description="This application is unavailable or your account does not have access."
        primaryAction={{ label: "Retry", onClick: refetch }}
      />
    );
  }

  return (
    <SingleSpaApp
      key={`${clientId}:${entryUrl}`}
      appName={data.launch.appName}
      basename={data.launch.route}
      apiBaseUrl={config?.apiBaseUrl}
      config={config}
      lifecycles={loader}
      navigation={navigation}
      orchestrate={false}
    />
  );
}
