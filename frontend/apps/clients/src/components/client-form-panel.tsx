// components/clients/panels/ClientFormPanel.tsx
import {
  Stack,
  Tabs,
  TabList,
  Tab,
  TabPanels,
  TabPanel,
  TextInput,
  Button,
  Checkbox,
  InlineLoading,
  Form,
  FormGroup,
  TextArea,
} from "@carbon/react";
import { ClientOnboardingPanel } from "./client-onboarding-panel";
import { useEffect, useState } from "react";

import { useUpdateClientMutation } from "../api";
import { ClientRolesPanel } from "./roles/client-roles-panel";
import { usePanelActions, FormInlineAlert, useToast } from "@moh-sso/framework";
import type { Client, UpdateClientPayload } from "@moh-sso/framework";

export type ClientFormMode = "create" | "edit";

type ClientFormState = {
  id: string;
  clientId: string;
  name: string;
  description?: string;
  publicClient: boolean;
  rootUrl?: string;
  baseUrl?: string;
  redirectUrisText: string;
  webOriginsText: string;
  icon?: string;
};

type Props = {
  mode: ClientFormMode;
  initialClient?: Client;
  onSuccess?: () => void;
};

const createFormState = (initialClient?: Client): ClientFormState => ({
  id: initialClient?.id ?? "",
  clientId: initialClient?.clientId ?? "",
  name: initialClient?.name ?? "",
  description: initialClient?.description ?? "",
  publicClient: initialClient?.publicClient ?? false,
  rootUrl: initialClient?.rootUrl ?? "",
  baseUrl: initialClient?.baseUrl ?? "",
  redirectUrisText: (initialClient?.redirectUris ?? []).join("\n"),
  webOriginsText: (initialClient?.webOrigins ?? []).join("\n"),
  // The backend keeps the icon in the ui.icon attribute.
  icon: initialClient?.icon || initialClient?.attributes?.["ui.icon"] || "",
});

// New clients, and clients set up through onboarding, use the onboarding
// panel; the settings form only edits other existing clients.
export function ClientFormPanel(props: Props) {
  return props.mode === "create" ||
    props.initialClient?.attributes?.["portal.onboarding.profile"] ? (
    <ClientOnboardingPanel initialClient={props.initialClient} onSuccess={props.onSuccess} />
  ) : (
    <LegacyClientFormPanel {...props} />
  );
}

function LegacyClientFormPanel({ initialClient, onSuccess }: Props) {
  const toast = useToast();
  const [activeTab, setActiveTab] = useState(0);
  const formId = `client-settings-${initialClient?.id ?? "new"}`;

  const [form, setForm] = useState<ClientFormState>(() => createFormState(initialClient));

  const [error, setError] = useState<string | null>(null);

  const [updateClient, { isLoading: submitting }] = useUpdateClientMutation();

  const dirty = JSON.stringify(form) !== JSON.stringify(createFormState(initialClient));

  useEffect(() => {
    setForm(createFormState(initialClient));
    setError(null);
  }, [initialClient]);

  /* -----------------------------
   * Helpers
   * ----------------------------- */
  const normalizeList = (value: string): string[] =>
    value
      .split("\n")
      .map((v) => v.trim())
      .filter(Boolean);

  // Leaves enabled alone: switching a client on or off goes through the row
  // menu's enable/disable, which confirms and alerts.
  const buildPayload = (): UpdateClientPayload => ({
    name: form.name.trim(),
    description: form.description?.trim() || undefined,
    icon: form.icon?.trim() || undefined,
    publicClient: form.publicClient,
    rootUrl: form.rootUrl?.trim() || undefined,
    baseUrl: form.baseUrl?.trim() || undefined,
    redirectUris: normalizeList(form.redirectUrisText),
    webOrigins: normalizeList(form.webOriginsText),
  });

  /* -----------------------------
   * Validation
   * ----------------------------- */
  const isValid = form.name.trim() !== "";

  const handleChange = <K extends keyof ClientFormState>(field: K, value: ClientFormState[K]) => {
    setError(null);
    setForm((prev) => ({ ...prev, [field]: value }));
  };

  /* -----------------------------
   * Submit
   * ----------------------------- */
  const handleSubmit = async () => {
    if (!isValid || submitting || !dirty) return;

    setError(null);

    try {
      await updateClient({
        id: form.id,
        data: buildPayload(),
      }).unwrap();

      toast.success("Client updated", `Changes to "${form.name}" saved`);
      onSuccess?.();
    } catch (err: unknown) {
      const message = getApiErrorMessage(err, "Failed to update client");
      setError(message);
      toast.error("Operation failed", "Please review the form and try again");
    }
  };

  usePanelActions(
    <>
      {error && <FormInlineAlert title="Unable to save client" subtitle={error} />}
      <small role="status">
        {!isValid
          ? "Enter an application name to continue."
          : dirty
            ? "You have unsaved changes."
            : "No unsaved changes."}
      </small>
      <div className="moh-panel-actions__buttons">
        <Button
          kind="secondary"
          type="button"
          disabled={!dirty || submitting}
          onClick={() => {
            setForm(createFormState(initialClient));
            setError(null);
          }}
        >
          Reset changes
        </Button>
        <Button
          kind="primary"
          form={formId}
          type="submit"
          disabled={!isValid || submitting || !dirty}
        >
          {submitting ? <InlineLoading description="Saving changes…" /> : "Save changes"}
        </Button>
      </div>
    </>,
    { active: activeTab === 0 },
  );

  return (
    <Tabs selectedIndex={activeTab} onChange={({ selectedIndex }) => setActiveTab(selectedIndex)}>
      <TabList aria-label="Client configuration">
        <Tab>{dirty ? "Settings · Unsaved" : "Settings"}</Tab>
        <Tab>Client roles</Tab>
      </TabList>
      <TabPanels>
        <TabPanel>
          <Form
            id={formId}
            className="moh-panel-form"
            onSubmit={(event) => {
              event.preventDefault();
              void handleSubmit();
            }}
          >
            <Stack gap={7}>
              <div className="moh-panel-intro">
                <strong>{initialClient?.name || "Application details"}</strong>
                <small>{initialClient?.clientId}</small>
                <p>
                  Update application identity, sign-in URLs and security settings. Client roles are
                  managed separately below.
                </p>
              </div>

              {/* -----------------------------
               * Client details
               * ----------------------------- */}
              <FormGroup legendText="Client details">
                <Stack gap={4}>
                  <TextInput
                    id="clientId"
                    labelText="Client ID"
                    helperText="Client ID cannot be changed"
                    readOnly
                    disabled={submitting}
                    value={form.clientId}
                  />

                  <TextInput
                    id="name"
                    disabled={submitting}
                    labelText="Client name *"
                    required
                    value={form.name}
                    onChange={(e) => {
                      handleChange("name", e.target.value);
                    }}
                  />

                  <TextArea
                    id="description"
                    disabled={submitting}
                    labelText="Description"
                    value={form.description}
                    onChange={(e) => {
                      handleChange("description", e.target.value);
                    }}
                  />

                  <TextInput
                    id="icon"
                    disabled={submitting}
                    labelText="Icon (optional)"
                    value={form.icon}
                    onChange={(e) => {
                      handleChange("icon", e.target.value);
                    }}
                  />
                </Stack>
              </FormGroup>

              {/* -----------------------------
               * URLs & Redirects
               * ----------------------------- */}
              <FormGroup legendText="URLs & redirects">
                <Stack gap={4}>
                  <TextInput
                    id="rootUrl"
                    disabled={submitting}
                    labelText="Root URL"
                    value={form.rootUrl}
                    onChange={(e) => {
                      handleChange("rootUrl", e.target.value);
                    }}
                  />

                  <TextInput
                    id="baseUrl"
                    disabled={submitting}
                    labelText="Base URL"
                    value={form.baseUrl}
                    onChange={(e) => {
                      handleChange("baseUrl", e.target.value);
                    }}
                  />

                  <TextArea
                    id="redirectUris"
                    disabled={submitting}
                    labelText="Redirect URIs"
                    helperText="One per line"
                    value={form.redirectUrisText}
                    onChange={(e) => {
                      handleChange("redirectUrisText", e.target.value);
                    }}
                  />

                  <TextArea
                    id="webOrigins"
                    disabled={submitting}
                    labelText="Web origins"
                    helperText="One per line"
                    value={form.webOriginsText}
                    onChange={(e) => {
                      handleChange("webOriginsText", e.target.value);
                    }}
                  />
                </Stack>
              </FormGroup>

              {/* -----------------------------
               * Access & Security
               * ----------------------------- */}
              <FormGroup legendText="Access & security">
                <Stack gap={4}>
                  <Checkbox
                    disabled={submitting}
                    id="publicClient"
                    labelText="Public client (no client secret)"
                    checked={form.publicClient}
                    onChange={(_, { checked }) => {
                      handleChange("publicClient", checked);
                    }}
                  />
                </Stack>
              </FormGroup>
            </Stack>
          </Form>
        </TabPanel>
        <TabPanel>
          {initialClient && (
            <ClientRolesPanel
              clientUuid={initialClient.id}
              clientId={initialClient.clientId}
              active={activeTab === 1}
            />
          )}
        </TabPanel>
      </TabPanels>
    </Tabs>
  );
}

function getApiErrorMessage(error: unknown, fallback: string): string {
  if (typeof error !== "object" || error === null) {
    return fallback;
  }

  const data = "data" in error ? error.data : undefined;
  if (
    typeof data === "object" &&
    data !== null &&
    "error" in data &&
    typeof data.error === "object" &&
    data.error !== null &&
    "message" in data.error &&
    typeof data.error.message === "string"
  )
    return data.error.message;
  if (typeof data === "object" && data !== null && "message" in data) {
    const message = data.message;
    if (typeof message === "string" && message.trim() !== "") {
      return message;
    }
  }

  if ("message" in error && typeof error.message === "string" && error.message.trim() !== "") {
    return error.message;
  }

  return fallback;
}
