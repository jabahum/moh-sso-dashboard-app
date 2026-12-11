import { useEffect, useState } from "react";
import type { MicrofrontendRuntimeProps } from "@moh-sso/microfrontend";
import { assetUrl } from "./assets";
import "./styles.css";

/**
 * Props the shell passes. `config` is the manifest's spec.launch.config:
 * public, string-valued settings. Declared here as well so the template builds
 * against @moh-sso/microfrontend versions that predate the field.
 */
export type HostedProps = MicrofrontendRuntimeProps & {
  config?: Readonly<Record<string, string>>;
};

type SampleData = { title: string; items: string[] };

// The shell's user shape is not part of the module contract; read it defensively.
function displayName(user: unknown): string {
  if (user && typeof user === "object") {
    const { username, name } = user as { username?: unknown; name?: unknown };
    if (typeof name === "string" && name) return name;
    if (typeof username === "string" && username) return username;
  }
  return "unknown user";
}

export function HostedExampleRoot({
  apiBaseUrl,
  auth,
  basename,
  config,
}: HostedProps) {
  const [sample, setSample] = useState<SampleData | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    // Static data ships in public/ and resolves next to the entry file.
    fetch(assetUrl("data/sample.json"), { signal: controller.signal })
      .then((response) => {
        if (!response.ok)
          throw new Error(`Sample data returned ${response.status}`);
        return response.json() as Promise<SampleData>;
      })
      .then(setSample)
      .catch((reason: unknown) => {
        if (!controller.signal.aborted) setError(String(reason));
      });
    return () => controller.abort();
  }, []);

  return (
    <section className="hosted-example" aria-label="Hosted example">
      <h1>Hosted example</h1>
      <p>
        Signed in as <strong>{displayName(auth?.user)}</strong>, mounted at{" "}
        <code>{basename}</code>.
      </p>
      <dl>
        <dt>API base URL (manifest launch.config.apiBaseUrl)</dt>
        <dd>{apiBaseUrl ?? "not configured"}</dd>
        <dt>Other settings</dt>
        <dd>
          {Object.keys(config ?? {})
            .filter((key) => key !== "apiBaseUrl")
            .join(", ") || "none"}
        </dd>
      </dl>
      {error ? <p role="alert">{error}</p> : null}
      {sample ? (
        <>
          <h2>{sample.title}</h2>
          <ul>
            {sample.items.map((item) => (
              <li key={item}>{item}</li>
            ))}
          </ul>
        </>
      ) : null}
    </section>
  );
}
