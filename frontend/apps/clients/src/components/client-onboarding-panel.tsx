import { useState } from "react";
import {
  Button,
  Checkbox,
  FormGroup,
  InlineLoading,
  InlineNotification,
  Select,
  SelectItem,
  Stack,
  TextArea,
  TextInput,
  Tag,
} from "@carbon/react";
import { usePanelActions, FormInlineAlert, useHeaderPanel, useToast } from "@moh-sso/framework";
import type { Client } from "@moh-sso/framework";
import {
  useApplyOnboardingMutation,
  useOnboardingContextQuery,
  usePreviewOnboardingMutation,
} from "../api/onboarding.api";
import type { OnboardingPreview } from "../api/onboarding.api";
import { emptyDraft, exportOnboardingDraft, parseOnboardingDraft } from "./onboarding-draft";
import type { OnboardingDraft } from "./onboarding-draft";
import { ClientRolesPanel } from "./roles/client-roles-panel";
import { useListClientRolesQuery } from "../api/clientRoles.api";
import "./client-onboarding-panel.scss";

function message(error: unknown, loadingContext = false): string {
  if (loadingContext && typeof error === "object" && error && "status" in error) {
    const failure = error as {
      status: number | string;
      originalStatus?: number;
      data?: { error?: { code?: string } };
    };
    const status = failure.originalStatus ?? failure.status;
    if (status === 404)
      return "The backend does not provide the onboarding API. Update and restart the backend from the same release as this frontend, then retry.";
    if (status === 401) return "Your session has expired. Sign in again to onboard an application.";
    if (status === 403) return "You need permission to manage clients to onboard an application.";
    if (failure.data?.error?.code === "ENVIRONMENT_MISMATCH")
      return "This deployment is connected to a realm for a different environment. Configure the matching identity realm before onboarding clients.";
    if (failure.status === "FETCH_ERROR")
      return "Cannot reach the onboarding API. Check the backend connection, then retry.";
  }
  if (typeof error === "object" && error && "data" in error) {
    const data = error.data as { error?: { message?: string } };
    if (data?.error?.message) return data.error.message;
  }
  return error instanceof Error ? error.message : "Unable to complete this step. Please try again.";
}

function initialDraft(client?: Client): OnboardingDraft {
  const attrs = client?.attributes;
  return client
    ? {
        ...emptyDraft(attrs?.["portal.onboarding.environment"] ?? ""),
        clientId: client.clientId,
        name: client.name,
        description: client.description ?? "",
        profile: attrs?.["portal.onboarding.profile"] ?? "public-web",
        owner: attrs?.["portal.owner"] ?? "",
        supportEmail: attrs?.["portal.supportEmail"] ?? "",
        rootUrl: client.rootUrl ?? "",
        redirectUris: client.redirectUris,
        webOrigins: client.webOrigins ?? [],
        logoutUris: (attrs?.["post.logout.redirect.uris"] ?? "").split("##").filter(Boolean),
        backchannelLogoutUrl: attrs?.["backchannel.logout.url"] ?? "",
        launcher: attrs?.["portal.system"] === "true",
      }
    : emptyDraft("");
}

export function ClientOnboardingPanel({
  initialClient,
  onSuccess,
}: {
  initialClient?: Client;
  onSuccess?: () => void;
}) {
  const {
    data: context,
    error: contextError,
    isLoading,
    isFetching,
    refetch,
  } = useOnboardingContextQuery();
  const [draft, setDraft] = useState(() => initialDraft(initialClient));
  const [step, setStep] = useState(0);
  const [error, setError] = useState("");
  const [preview, setPreview] = useState<OnboardingPreview | null>(null);
  const [result, setResult] = useState<{ client: Client; issuer: string; message: string } | null>(
    null,
  );
  const [reviewed, setReviewed] = useState(false);
  // The URL box being typed in keeps its raw text, blank lines included, so
  // Enter starts a new line; the draft always holds the cleaned list.
  const [urlText, setUrlText] = useState<{ key: string; text: string } | null>(null);
  const [previewDraft, { isLoading: previewing }] = usePreviewOnboardingMutation();
  const [apply, { isLoading: applying }] = useApplyOnboardingMutation();
  const toast = useToast();
  const { closePanel } = useHeaderPanel();
  const environment = draft.environment || context?.environment || "";
  const spec = { ...draft, environment };
  const change = <K extends keyof OnboardingDraft>(key: K, value: OnboardingDraft[K]) => {
    setDraft((current) => ({ ...current, [key]: value }));
    setPreview(null);
    setReviewed(false);
    setError("");
  };
  const download = () => {
    const blob = new Blob([exportOnboardingDraft(spec)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `${spec.clientId || "application"}-onboarding.json`;
    link.click();
    URL.revokeObjectURL(url);
  };
  const review = async () => {
    try {
      setError("");
      setPreview(await previewDraft(spec).unwrap());
      setReviewed(false);
      setStep(2);
    } catch (failure) {
      setError(message(failure));
    }
  };
  const provision = async () => {
    if (!preview || !reviewed) return;
    try {
      setError("");
      const saved = await apply({ spec, reviewToken: preview.reviewToken }).unwrap();
      setResult(saved);
      toast.success(
        "Client provisioned",
        "Configuration verified. Complete integration checks before enabling.",
      );
    } catch (failure) {
      setError(message(failure));
      setPreview(null);
      setReviewed(false);
      setStep(1);
    }
  };
  usePanelActions(
    result ? (
      <>
        <div className="moh-panel-actions__buttons">
          <Button kind="secondary" onClick={download}>
            Export onboarding draft
          </Button>
          <Button onClick={onSuccess ?? closePanel}>Done</Button>
        </div>
      </>
    ) : (
      <>
        {error && <FormInlineAlert title="Review required" subtitle={error} />}

        <small>
          Step {step + 1} of 3 ·{" "}
          {["Application identity", "Sign-in URLs and access", "Review before provisioning"][step]}
        </small>
        <div className="moh-panel-actions__buttons">
          {step > 0 && (
            <Button
              kind="secondary"
              disabled={applying || previewing}
              onClick={() => setStep(step - 1)}
            >
              Back
            </Button>
          )}
          {step === 0 && (
            <Button
              disabled={!draft.clientId || !draft.name || !draft.owner || !draft.supportEmail}
              onClick={() => setStep(1)}
            >
              Continue
            </Button>
          )}
          {step === 1 && (
            <Button
              disabled={
                previewing ||
                applying ||
                environment !== context?.environment ||
                initialClient?.enabled
              }
              onClick={review}
            >
              {previewing ? "Validating…" : "Validate & preview"}
            </Button>
          )}
          {step === 2 && (
            <Button disabled={!reviewed || applying} onClick={provision}>
              {applying ? "Provisioning…" : "Provision disabled client"}
            </Button>
          )}
        </div>
        <Button kind="ghost" size="sm" disabled={applying} onClick={download}>
          Export onboarding draft
        </Button>
      </>
    ),
    { active: !isLoading && !contextError && !!context },
  );

  if (isLoading) return <InlineLoading description="Loading this environment…" />;
  if (contextError || !context)
    return (
      <Stack gap={5}>
        <FormInlineAlert
          title="Client onboarding unavailable"
          subtitle={message(contextError, true)}
        />
        <Button kind="tertiary" disabled={isFetching} onClick={() => void refetch()}>
          {isFetching ? "Retrying…" : "Retry onboarding"}
        </Button>
      </Stack>
    );
  if (result)
    return (
      <Stack gap={5}>
        <h3>Application configured</h3>
        <Tag type="gray">Disabled pending integration checks</Tag>
        <p>{result.message}</p>
        <dl>
          <dt>Client ID</dt>
          <dd>{result.client.clientId}</dd>
          <dt>Issuer</dt>
          <dd>{result.issuer}</dd>
          <dt>Environment</dt>
          <dd>
            {context.environment} · {context.realm}
          </dd>
        </dl>
        <p>
          {spec.profile === "public-web"
            ? "This public client does not use a secret."
            : "Retrieve or rotate this client's secret privately through this realm's Keycloak administration. Secrets are never included in onboarding drafts."}
        </p>
        <p>Test sign-in, token validation and logout, then enable the client from Clients.</p>
        <OnboardedClientRoles client={result.client} />
      </Stack>
    );
  return (
    <div className="client-onboarding">
      <Stack gap={5}>
        <div>
          <Tag type={context.environment === "production" ? "red" : "blue"}>
            {context.environment}
          </Tag>
          <span>{context.realm}</span>
        </div>
        <ol className="client-onboarding__steps" aria-label="Onboarding progress">
          {["Application", "URLs & access", "Review"].map((label, index) => (
            <li key={label} aria-current={step === index ? "step" : undefined}>
              {index + 1}. {label}
            </li>
          ))}
        </ol>

        {initialClient?.enabled && (
          <FormInlineAlert
            title="Disable this client first"
            subtitle="Active integrations cannot be changed through onboarding. Disable the client from Clients before reviewing an update."
          />
        )}
        {step === 0 && (
          <>
            <FormGroup legendText="Register an application">
              <Stack gap={4}>
                <label htmlFor="onboarding-import">Import a draft from another environment</label>
                <input
                  id="onboarding-import"
                  type="file"
                  accept=".json,application/json"
                  onChange={async (event) => {
                    const file = event.target.files?.[0];
                    if (!file) return;
                    try {
                      if (file.size > 65536) throw new Error("Choose a draft smaller than 64 KB.");
                      const imported = parseOnboardingDraft(await file.text());
                      if (initialClient) {
                        // Editing changes this client only: a draft for another
                        // application would make Preview and Apply act on it.
                        if (imported.clientId !== initialClient.clientId)
                          throw new Error(
                            `This draft is for ${imported.clientId || "another application"}, not ${initialClient.clientId}. Import it from Onboard application instead.`,
                          );
                        imported.profile = draft.profile;
                        if (draft.profile === "service")
                          Object.assign(imported, {
                            rootUrl: "",
                            redirectUris: [],
                            logoutUris: [],
                            webOrigins: [],
                            backchannelLogoutUrl: "",
                            launcher: false,
                          });
                      }
                      setDraft(imported);
                      setPreview(null);
                      setReviewed(false);
                      setError("");
                    } catch (failure) {
                      setError(message(failure));
                    }
                    event.target.value = "";
                  }}
                />
                <TextInput
                  id="onboarding-client-id"
                  labelText="Client ID"
                  helperText="Use the same ID across environments."
                  value={draft.clientId}
                  disabled={Boolean(initialClient)}
                  onChange={(event) => change("clientId", event.target.value)}
                />
                <TextInput
                  id="onboarding-name"
                  labelText="Application name"
                  value={draft.name}
                  onChange={(event) => change("name", event.target.value)}
                />
                <TextArea
                  id="onboarding-description"
                  labelText="Description"
                  value={draft.description}
                  onChange={(event) => change("description", event.target.value)}
                />
                <TextInput
                  id="onboarding-owner"
                  labelText="Application owner or team"
                  value={draft.owner}
                  onChange={(event) => change("owner", event.target.value)}
                />
                <TextInput
                  id="onboarding-support"
                  type="email"
                  labelText="Support email"
                  value={draft.supportEmail}
                  onChange={(event) => change("supportEmail", event.target.value)}
                />
                <Select
                  id="onboarding-profile"
                  labelText="Client profile"
                  value={draft.profile}
                  disabled={Boolean(initialClient)}
                  onChange={(event) => {
                    const profile = event.target.value;
                    change("profile", profile);
                    if (profile === "service")
                      setDraft((current) => ({
                        ...current,
                        profile,
                        rootUrl: "",
                        redirectUris: [],
                        logoutUris: [],
                        webOrigins: [],
                        backchannelLogoutUrl: "",
                        launcher: false,
                      }));
                  }}
                >
                  {context.profiles.map((profile) => (
                    <SelectItem key={profile.id} value={profile.id} text={profile.name} />
                  ))}
                </Select>
              </Stack>
            </FormGroup>
          </>
        )}
        {step === 1 && (
          <>
            {environment !== context.environment ? (
              <FormInlineAlert
                title={`Draft belongs to ${environment}`}
                subtitle={`Review every URL for ${context.environment}, then select “Use this environment” before previewing.`}
              />
            ) : (
              <p>
                Review all addresses for <strong>{context.environment}</strong>. Callbacks and
                logout URLs must be exact. HTTPS is required outside development/test loopback.
              </p>
            )}
            {environment !== context.environment && (
              <Button kind="secondary" onClick={() => change("environment", context.environment)}>
                Use this environment
              </Button>
            )}
            {draft.profile !== "service" && (
              <Stack gap={4}>
                <TextInput
                  id="onboarding-root"
                  labelText="Application URL"
                  value={draft.rootUrl}
                  onChange={(event) => change("rootUrl", event.target.value)}
                />
                {(
                  [
                    ["redirectUris", "Sign-in callback URLs"],
                    ["logoutUris", "Post-logout URLs"],
                    ["webOrigins", "Allowed browser origins"],
                  ] as const
                ).map(([key, label]) => (
                  <TextArea
                    key={key}
                    id={`onboarding-${key}`}
                    labelText={label}
                    helperText="One exact address per line. No wildcards."
                    value={urlText?.key === key ? urlText.text : draft[key].join("\n")}
                    onChange={(event) => {
                      setUrlText({ key, text: event.target.value });
                      change(
                        key,
                        event.target.value
                          .split("\n")
                          .map((value) => value.trim())
                          .filter(Boolean),
                      );
                    }}
                    onBlur={() => setUrlText(null)}
                  />
                ))}
                <TextInput
                  id="onboarding-backchannel-logout"
                  labelText="Back-channel logout URL (optional)"
                  helperText="Keycloak calls this address when the person signs out, so the application ends its own sessions. Applications built on the portal core answer at /auth/sso/backchannel-logout."
                  value={draft.backchannelLogoutUrl ?? ""}
                  onChange={(event) => change("backchannelLogoutUrl", event.target.value.trim())}
                />
                <Checkbox
                  id="onboarding-launcher"
                  labelText="Register an external portal launcher entry"
                  checked={draft.launcher}
                  onChange={(_, { checked }) => change("launcher", checked)}
                />
                <p>
                  Launcher registration does not grant access. Configure access roles, approve and
                  activate the portal application separately in RBAC.
                </p>
              </Stack>
            )}
            {draft.profile === "service" && (
              <p>
                This profile enables client credentials only. It has no browser redirects, user
                scopes or automatic application-role grants.
              </p>
            )}
          </>
        )}
        {step === 2 && preview && (
          <>
            <h3>
              {preview.operation === "update"
                ? "Review configuration changes"
                : "Review new client"}
            </h3>
            <dl>
              <dt>Target</dt>
              <dd>
                {context.environment} · {preview.realm}
              </dd>
              <dt>Issuer</dt>
              <dd>{preview.issuer}</dd>
              <dt>Client ID</dt>
              <dd>{draft.clientId}</dd>
              <dt>Profile</dt>
              <dd>{draft.profile}</dd>
              <dt>Sign-in method</dt>
              <dd>
                {draft.profile === "service"
                  ? "Client credentials"
                  : "Authorization code with S256 PKCE"}
              </dd>
              <dt>Application owner</dt>
              <dd>
                {draft.owner} · {draft.supportEmail}
              </dd>
              {draft.profile !== "service" && (
                <>
                  <dt>Sign-in callbacks</dt>
                  <dd>
                    {draft.redirectUris.map((url) => (
                      <div key={url}>{url}</div>
                    ))}
                  </dd>
                  <dt>Post-logout addresses</dt>
                  <dd>
                    {draft.logoutUris.map((url) => (
                      <div key={url}>{url}</div>
                    ))}
                  </dd>
                  <dt>Browser origins</dt>
                  <dd>
                    {draft.webOrigins.map((url) => (
                      <div key={url}>{url}</div>
                    ))}
                  </dd>
                  <dt>Back-channel logout</dt>
                  <dd>
                    {draft.backchannelLogoutUrl ||
                      "None: signing out of the portal does not end this application's sessions"}
                  </dd>
                </>
              )}
              <dt>Portal launcher</dt>
              <dd>
                {draft.launcher
                  ? "Register for separate access mapping and activation"
                  : "Authentication only"}
              </dd>
              <dt>State after provisioning</dt>
              <dd>Disabled</dd>
            </dl>
            {preview.existing && (
              <details>
                <summary>Current configuration</summary>
                <pre>{JSON.stringify(preview.existing, null, 2)}</pre>
              </details>
            )}
            <details>
              <summary>Advanced configuration to apply</summary>
              <pre>{JSON.stringify(preview.client, null, 2)}</pre>
            </details>
            <Checkbox
              id="onboarding-reviewed"
              labelText={`I reviewed these URLs and settings for ${context.environment}.`}
              checked={reviewed}
              onChange={(_, { checked }) => setReviewed(checked)}
            />
          </>
        )}
      </Stack>
    </div>
  );
}

/**
 * Client roles are what users are granted in Keycloak, and an application's
 * access roles (its manifest's spec.access.roles) must exist here under the
 * same names, or no one can be given access. The step used to sit collapsed
 * under "optional" and was easy to miss.
 */
function OnboardedClientRoles({ client }: { client: Client }) {
  const { data: roles, isLoading } = useListClientRolesQuery(client.id);
  return (
    <section className="client-onboarding__roles" aria-labelledby="client-onboarding-roles-title">
      <h4 id="client-onboarding-roles-title">Client roles</h4>
      {!isLoading && (roles?.length ?? 0) === 0 && (
        <InlineNotification
          kind="warning"
          lowContrast
          hideCloseButton
          title="Add the application's access roles"
          subtitle={`Add a role for each access role the application's manifest lists, for example ${client.clientId}_access. Users are granted these Keycloak roles; without them no one can open the application. Importing the manifest also creates missing roles once this client exists.`}
        />
      )}
      <ClientRolesPanel clientUuid={client.id} clientId={client.clientId} active />
    </section>
  );
}
