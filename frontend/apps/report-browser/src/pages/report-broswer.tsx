import { useEffect, useRef, useState } from "react";
import { useModuleConfig, type MicrofrontendRuntimeProps } from "@moh-sso/framework";

import { healthBiBaseUrl, healthBiModuleUrl, reportBrowserConfig } from "../config";
import "./report-browser.scss";

type Lifecycle = {
  bootstrap: (props: Record<string, unknown>) => Promise<void> | void;
  mount: (props: Record<string, unknown>) => Promise<void> | void;
  unmount: (props: Record<string, unknown>) => Promise<void> | void;
};

/**
 * Health BI's single-spa module mounted in this page, without an iframe. The module
 * reads the page and its API from the Health BI server (apiBaseUrl) and signs in with
 * the server's Keycloak client.
 */
function HealthBiModule({
  moduleUrl,
  baseUrl,
  runtime,
}: {
  moduleUrl: string;
  baseUrl: string;
  runtime: MicrofrontendRuntimeProps;
}) {
  const host = useRef<HTMLDivElement | null>(null);
  const [error, setError] = useState<string | null>(null);
  const { basename, auth } = runtime;

  useEffect(() => {
    const domElement = host.current;
    if (!domElement) return;
    let disposed = false;
    let lifecycle: Lifecycle | null = null;
    const props = { domElement, basename, auth, apiBaseUrl: baseUrl };

    (async () => {
      try {
        setError(null);
        const loaded: Partial<Lifecycle> = await import(/* @vite-ignore */ moduleUrl);
        if (typeof loaded.bootstrap !== "function" || typeof loaded.mount !== "function" || typeof loaded.unmount !== "function") {
          throw new Error("The Health BI module must export bootstrap, mount and unmount.");
        }
        if (disposed) return;
        lifecycle = loaded as Lifecycle;
        await lifecycle.bootstrap(props);
        if (disposed) return;
        await lifecycle.mount(props);
      } catch (cause) {
        console.error("Failed to load Health BI", cause);
        if (!disposed) setError(cause instanceof Error ? cause.message : String(cause));
      }
    })();

    return () => {
      disposed = true;
      if (lifecycle) {
        Promise.resolve(lifecycle.unmount(props)).catch((cause) => console.error("Health BI unmount failed", cause));
      }
    };
  }, [moduleUrl, baseUrl, basename, auth]);

  return (
    <div className="report-browser report-browser--module">
      {error ? (
        <div role="alert" className="report-browser__error">
          Health BI could not be loaded: {error}{" "}
          <a href={`${baseUrl}/`} target="_blank" rel="noopener noreferrer">
            Open Health BI in a new tab
          </a>
        </div>
      ) : null}
      <div ref={host} className="report-browser__host" />
    </div>
  );
}

const ReportBrowser = ({ runtime }: { runtime: MicrofrontendRuntimeProps }) => {
  const config = useModuleConfig(reportBrowserConfig);
  const baseUrl = healthBiBaseUrl(config.healthBiBaseUrl);
  const moduleUrl = healthBiModuleUrl(config.moduleUrl);

  if (moduleUrl) {
    return <HealthBiModule moduleUrl={moduleUrl} baseUrl={baseUrl} runtime={runtime} />;
  }
  return (
    <div className="report-browser">
      <iframe
        src={`${baseUrl}/`}
        title="Health Dashboard Report Browser"
        className="report-browser__frame"
        allowFullScreen
      />
    </div>
  );
};

export default ReportBrowser;
