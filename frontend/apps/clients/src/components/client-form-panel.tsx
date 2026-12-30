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
import { useEffect, useMemo, useState } from "react";

import { useCreateClientMutation, useUpdateClientMutation } from "../api";
import { ClientRolesPanel } from "./roles/client-roles-panel";
import { usePanelActions, FormInlineAlert, useToast } from "@moh-sso/framework";
import type { Client, CreateClientPayload } from "@moh-sso/framework";

export type ClientFormMode = "create" | "edit";

type ClientFormState = {
  id: string;
  clientId: string;
  name: string;
  description?: string;
  publicClient: boolean;
  enabled: boolean;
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
  enabled: initialClient?.enabled ?? true,
  rootUrl: initialClient?.rootUrl ?? "",
  baseUrl: initialClient?.baseUrl ?? "",
  redirectUrisText: (initialClient?.redirectUris ?? []).join("\n"),
  webOriginsText: (initialClient?.webOrigins ?? []).join("\n"),
  // The backend keeps the icon in the ui.icon attribute.
  icon: initialClient?.icon || initialClient?.attributes?.["ui.icon"] || "",
});

export function ClientFormPanel(props: Props) {
  return props.mode === "create" ||
    props.initialClient?.attributes?.["portal.onboarding.profile"] ? (
    <ClientOnboardingPanel initialClient={props.initialClient} onSuccess={props.onSuccess} />
  ) : (
    <LegacyClientFormPanel {...props} />
  );
}

function LegacyClientFormPanel({ mode, initialClient, onSuccess }: Props) {
  const toast = useToast();
  const [activeTab, setActiveTab] = useState(0);
  const formId = `client-settings-${initialClient?.id ?? "new"}`;

  const [createdClient, setCreatedClient] = useState<Client | null>(null);

  const effectiveClientUuid = mode === "edit" ? initialClient?.id : createdClient?.id;
  const effectiveClientId = mode === "edit" ? initialClient?.clientId : createdClient?.clientId;

  const [form, setForm] = useState<ClientFormState>(() => createFormState(initialClient));

  const [error, setError] = useState<string | null>(null);

  const [createClient, { isLoading: creating }] = useCreateClientMutation();
  const [updateClient, { isLoading: updating }] = useUpdateClientMutation();

  const submitting = creating || updating;
  const dirty = JSON.stringify(form) !== JSON.stringify(createFormState(initialClient));

  useEffect(() => {
    setForm(createFormState(initialClient));
    setCreatedClient(null);
    setError(null);
  }, [initialClient, mode]);

  /* -----------------------------
   * Helpers
   * ----------------------------- */
  const normalizeList = (value: string): string[] =>
    value
      .split("\n")
      .map((v) => v.trim())
      .filter(Boolean);

  const buildPayload = (): Omit<CreateClientPayload, "clientId"> => ({
    name: form.name.trim(),
    description: form.description?.trim() || undefined,
    icon: form.icon?.trim() || undefined,
    publicClient: form.publicClient,
    // Edit leaves enabled alone: switching a client on or off goes through the
    // row menu's enable/disable, which confirms and alerts.
    ...(mode === "create" ? { enabled: form.enabled } : {}),
    rootUrl: form.rootUrl?.trim() || undefined,
    baseUrl: form.baseUrl?.trim() || undefined,
    redirectUris: normalizeList(form.redirectUrisText),
    webOrigins: normalizeList(form.webOriginsText),
  });

  /* -----------------------------
   * Validation
   * ----------------------------- */
  const isClientIdValid = /^[a-z0-9-]+$/.test(form.clientId);

  const isValid = useMemo(() => {
    if (!form.name.trim()) return false;
    if (mode === "create") {
      if (!form.clientId.trim()) return false;
      if (!isClientIdValid) return false;
    }
    return true;
  }, [form, mode, isClientIdValid]);

  const handleChange = <K extends keyof ClientFormState>(field: K, value: ClientFormState[K]) => {
    setError(null);
    setForm((prev) => ({ ...prev, [field]: value }));
  };

  /* -----------------------------
   * Submit
   * ----------------------------- */
  const handleSubmit = async () => {
    if (!isValid || submitting || (mode === "edit" && !dirty)) return;

    setError(null);

    try {
      if (mode === "create") {
        const created = await createClient({
          clientId: form.clientId.toLowerCase().trim(),
          ...buildPayload(),
        }).unwrap();

        setCreatedClient(created);

        toast.success("Client created", `Client "${form.name}" was created`);
      } else {
        await updateClient({
          id: form.id,
          data: buildPayload(),
        }).unwrap();

        toast.success("Client updated", `Changes to "${form.name}" saved`);
      }

      onSuccess?.();
    } catch (err: unknown) {
      const message = getApiErrorMessage(
        err,
        mode === "create" ? "Failed to create client" : "Failed to update client",
      );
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
          disabled={!isValid || submitting || (mode === "edit" && !dirty)}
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
                    helperText={
                      mode === "create"
                        ? "Lowercase letters, numbers, and dashes only"
                        : "Client ID cannot be changed"
                    }
                    required
                    readOnly={mode === "edit"}
                    disabled={submitting}
                    value={form.clientId}
                    invalid={mode === "create" && form.clientId.length > 0 && !isClientIdValid}
                    invalidText="Only lowercase letters, numbers, and dashes allowed"
                    onChange={(e) => {
                      handleChange("clientId", e.target.value.toLowerCase());
                    }}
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

                  {mode === "create" && (
                    <Checkbox
                      disabled={submitting}
                      id="enabled"
                      labelText="Client enabled"
                      checked={form.enabled}
                      onChange={(_, { checked }) => {
                        handleChange("enabled", checked);
                      }}
                    />
                  )}
                </Stack>
              </FormGroup>

              {/* -----------------------------
               * Actions
               * ----------------------------- */}

              {/* -----------------------------
               * Client roles (post-create / edit)
               * ----------------------------- */}
            </Stack>
          </Form>
        </TabPanel>
        <TabPanel>
          {effectiveClientUuid && effectiveClientId && (
            <ClientRolesPanel
              clientUuid={effectiveClientUuid}
              clientId={effectiveClientId}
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
