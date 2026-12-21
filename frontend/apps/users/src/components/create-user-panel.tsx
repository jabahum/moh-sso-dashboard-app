// components/users/panels/UserFormPanel.tsx
import {
  Stack,
  TextInput,
  Button,
  Checkbox,
  InlineLoading,
  FilterableMultiSelect,
  Form,
  FormGroup,
} from "@carbon/react";
import { useEffect, useMemo, useState } from "react";
import { useSelector } from "react-redux";
import {
  usePanelActions,
  FormInlineAlert,
  selectUser,
  useAuthorization,
  useToast,
} from "@moh-sso/framework";

import { useCreateUserMutation, useSendUserEmailMutation, useUpdateUserMutation } from "../api";
import {
  rbacApi,
  useGetAssignableUserAccessQuery,
  useUpdateUserAccessMutation,
} from "@moh-sso/rbac/api";
import type { User } from "../types";

/** Keycloak's own username rule, so a bad name is caught before saving. */
const USERNAME_PATTERN = /^[a-z0-9][a-z0-9._@-]*$/;

export type UserFormMode = "create" | "edit";

/**
 * UI form state (NOT API payload)
 */
type UserFormState = {
  username: string;
  email: string;
  firstName: string;
  lastName: string;
  realmRoles: string[];
  enabled: boolean;
  emailVerified: boolean;
  /** Create only: email a link to set a password once the account exists. */
  sendInvite: boolean;
};

const createFormState = (initialUser?: User): UserFormState => ({
  username: initialUser?.username ?? "",
  email: initialUser?.email ?? "",
  firstName: initialUser?.firstName ?? "",
  lastName: initialUser?.lastName ?? "",
  realmRoles: initialUser?.realmRoles ?? [],
  enabled: initialUser?.enabled ?? initialUser?.isActive ?? true,
  emailVerified: initialUser?.emailVerified ?? true,
  sendInvite: !initialUser,
});

type Props = {
  mode: UserFormMode;
  initialUser?: User;
  onSuccess?: () => void;
};

export function UserFormPanel({ mode, initialUser, onSuccess }: Props) {
  const currentUser = useSelector(selectUser);
  const isCurrentUser = mode === "edit" && initialUser?.id === currentUser?.id;
  const toast = useToast();
  const { can } = useAuthorization();
  // Roles are granted through the access endpoint, which checks rbac:roles:write
  // and that each role may be assigned; editing changes them in Roles and access.
  const canGrantRoles = mode === "create" && can("rbac:roles:write") && can("rbac:read");

  const [form, setForm] = useState<UserFormState>(() => createFormState(initialUser));

  const [error, setError] = useState<string | null>(null);

  const [createUser, { isLoading: creating }] = useCreateUserMutation();
  const [updateUser, { isLoading: updating }] = useUpdateUserMutation();
  const [sendUserEmail, { isLoading: inviting }] = useSendUserEmailMutation();
  const [loadAccess, { isFetching: loadingAccess }] = rbacApi.useLazyGetUserAccessProfileQuery();
  const [updateAccess, { isLoading: granting }] = useUpdateUserAccessMutation();
  const { data: assignableAccess, isLoading: loadingAssignableAccess } =
    useGetAssignableUserAccessQuery(undefined, { skip: !canGrantRoles });

  const formId = `user-details-${initialUser?.id ?? "new"}`;
  const submitting = creating || updating || inviting || loadingAccess || granting;
  const dirty = JSON.stringify(form) !== JSON.stringify(createFormState(initialUser));

  const realmRoleItems = useMemo(
    () =>
      (assignableAccess?.realmRoles ?? []).map((role) => ({
        id: role.name,
        text: role.displayName || role.name,
      })),
    [assignableAccess?.realmRoles],
  );

  useEffect(() => {
    setForm(createFormState(initialUser));
    setError(null);
  }, [initialUser, mode]);

  /* -----------------------------
   * Helpers
   * ----------------------------- */
  const isValidEmail = (email: string) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email);
  const username = form.username.trim();
  const usernameInvalid = mode === "create" && username !== "" && !USERNAME_PATTERN.test(username);

  // Roles are not part of the profile save: the user endpoints ignore them.
  const buildPayload = () => ({
    email: form.email.trim().toLowerCase(),
    firstName: form.firstName.trim(),
    lastName: form.lastName.trim(),
    enabled: form.enabled,
    emailVerified: form.emailVerified,
  });

  /**
   * Adds the chosen portal roles to a new account. The access endpoint replaces
   * the whole set, so the account's current roles (such as the standard user
   * role given on creation) are read first and kept.
   */
  const grantRoles = async (userId: string) => {
    const profile = await loadAccess(userId).unwrap();
    const current = profile.directAccess;
    if (!current) throw new Error("The account's current access could not be read.");
    await updateAccess({
      userId,
      data: {
        realmRoles: [...new Set([...current.realmRoles, ...form.realmRoles])],
        clientRoles: current.clientRoles,
      },
    }).unwrap();
  };

  /* -----------------------------
   * Validation
   * ----------------------------- */
  const isValid = useMemo(() => {
    if (!form.username.trim()) return false;
    if (mode === "create" && !USERNAME_PATTERN.test(form.username.trim())) return false;
    if (!form.firstName.trim()) return false;
    if (!form.lastName.trim()) return false;
    if (!isValidEmail(form.email)) return false;
    return true;
  }, [form, mode]);

  const handleChange = <K extends keyof UserFormState>(field: K, value: UserFormState[K]) => {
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
        const created = await createUser({
          username: form.username.trim().toLowerCase(),
          ...buildPayload(),
        }).unwrap();

        // The account exists from here on; later steps report what is left to do
        // instead of failing the whole form.
        const unfinished: string[] = [];
        if (canGrantRoles && form.realmRoles.length > 0) {
          try {
            await grantRoles(created.id);
          } catch (err) {
            unfinished.push(
              `portal roles were not given (${getApiErrorMessage(err) ?? "request failed"}); give them from Roles and access`,
            );
          }
        }
        if (form.sendInvite) {
          try {
            await sendUserEmail({ id: created.id, kind: "onboarding" }).unwrap();
          } catch (err) {
            unfinished.push(
              `the email to set a password was not sent (${getApiErrorMessage(err) ?? "request failed"}); send it from the user's actions`,
            );
          }
        }

        if (unfinished.length > 0) {
          toast.warning({
            title: `User "${created.username}" created`,
            subtitle: `But ${unfinished.join(", and ")}.`,
            timeout: 0,
          });
        } else {
          toast.success(
            "User created",
            form.sendInvite
              ? `${created.username} was emailed a link to set their password.`
              : `${created.username} can sign in once they have a password; send it from the user's actions.`,
          );
        }
      } else if (initialUser?.id) {
        await updateUser({
          id: initialUser.id,
          data: buildPayload(),
        }).unwrap();

        toast.success("User updated", `Changes to "${form.username}" were saved`);
      }

      onSuccess?.();
    } catch (err) {
      const message =
        getApiErrorMessage(err) ??
        (mode === "create" ? "Failed to create user" : "Failed to update user");

      setError(message);
      toast.error("Operation failed", "Please review the form and try again");
    }
  };

  usePanelActions(
    <>
      {error && <FormInlineAlert title="Unable to save user" subtitle={error} />}
      <small role="status">
        {!isValid
          ? "Complete all required fields with a valid email address."
          : dirty
            ? "You have unsaved changes."
            : mode === "edit"
              ? "No unsaved changes."
              : "Ready for a new user."}
      </small>
      <div className="moh-panel-actions__buttons">
        <Button
          kind="secondary"
          type="button"
          disabled={!dirty || submitting}
          onClick={() => {
            setForm(createFormState(initialUser));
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
          {submitting ? (
            <InlineLoading
              description={
                mode === "edit"
                  ? "Saving changes…"
                  : granting || loadingAccess
                    ? "Giving roles…"
                    : inviting
                      ? "Sending email…"
                      : "Creating user…"
              }
            />
          ) : mode === "create" ? (
            "Create user"
          ) : (
            "Save changes"
          )}
        </Button>
      </div>
    </>,
  );

  return (
    <Form
      id={formId}
      className="moh-panel-form"
      onSubmit={(event) => {
        event.preventDefault();
        void handleSubmit();
      }}
    >
      <Stack gap={6}>
        <div className="moh-panel-intro">
          <strong>{mode === "edit" ? initialUser?.username : "Create a user account"}</strong>
          <p>
            {mode === "edit"
              ? "Update identity and account settings. Manage application access from Roles and access."
              : "Add identity details, then choose account settings. Required fields are marked with an asterisk."}
          </p>
        </div>

        {/* -----------------------------
         * User details
         * ----------------------------- */}
        <FormGroup legendText="User details">
          <Stack gap={4}>
            <TextInput
              id="username"
              labelText="Username *"
              required
              readOnly={mode === "edit"}
              disabled={submitting}
              helperText={
                mode === "edit"
                  ? "Username cannot be changed"
                  : "Lowercase letters, numbers and . _ @ -; it cannot be changed later"
              }
              invalid={usernameInvalid}
              invalidText="Start with a letter or number; use only lowercase letters, numbers and . _ @ -"
              value={form.username}
              onChange={(e) => {
                handleChange("username", e.target.value.toLowerCase());
              }}
            />

            <TextInput
              id="email"
              disabled={submitting}
              labelText="Email *"
              type="email"
              required
              value={form.email}
              invalid={Boolean(form.email) && !isValidEmail(form.email)}
              invalidText="Enter a valid email address"
              onChange={(e) => {
                handleChange("email", e.target.value);
              }}
            />

            <div className="moh-panel-field-pair">
              <TextInput
                id="firstName"
                disabled={submitting}
                labelText="First name *"
                required
                value={form.firstName}
                onChange={(e) => {
                  handleChange("firstName", e.target.value);
                }}
              />

              <TextInput
                id="lastName"
                disabled={submitting}
                labelText="Last name *"
                required
                value={form.lastName}
                onChange={(e) => {
                  handleChange("lastName", e.target.value);
                }}
              />
            </div>
          </Stack>
        </FormGroup>

        {/* -----------------------------
         * Access & Roles
         * ----------------------------- */}
        <FormGroup legendText={canGrantRoles ? "Access and account" : "Account settings"}>
          <Stack gap={4}>
            {canGrantRoles && (
              <FilterableMultiSelect
                id="realmRoles"
                titleText="Portal roles"
                autoAlign
                placeholder={loadingAssignableAccess ? "Loading roles…" : "Find portal roles"}
                items={realmRoleItems}
                itemToString={(item) => item?.text ?? ""}
                selectedItems={realmRoleItems.filter((r) => form.realmRoles.includes(r.id))}
                disabled={loadingAssignableAccess || submitting}
                onChange={({ selectedItems }) => {
                  handleChange("realmRoles", [
                    ...form.realmRoles.filter(
                      (name) => !realmRoleItems.some((role) => role.id === name),
                    ),
                    ...(selectedItems ?? []).map((r) => r.id),
                  ]);
                }}
                helperText="Every account gets the standard user role. Application access is given afterwards from Roles and access."
              />
            )}

            <Checkbox
              id="enabled"
              labelText="User enabled"
              disabled={isCurrentUser || submitting}
              checked={form.enabled}
              onChange={(_, { checked }) => {
                handleChange("enabled", checked);
              }}
            />

            <Checkbox
              disabled={submitting}
              id="emailVerified"
              labelText="Email verified"
              checked={form.emailVerified}
              onChange={(_, { checked }) => {
                handleChange("emailVerified", checked);
              }}
            />

            {mode === "create" && (
              <Checkbox
                id="sendInvite"
                disabled={submitting}
                labelText="Email them a link to set their password"
                helperText="Without it, send the onboarding email later from the user's actions."
                checked={form.sendInvite}
                onChange={(_, { checked }) => {
                  handleChange("sendInvite", checked);
                }}
              />
            )}
          </Stack>
        </FormGroup>

        {/* -----------------------------
         * Actions
         * ----------------------------- */}
      </Stack>
    </Form>
  );
}

function getApiErrorMessage(error: unknown): string | undefined {
  if (!error || typeof error !== "object") {
    return undefined;
  }

  const maybeError = error as {
    data?: {
      message?: unknown;
      error?: {
        message?: unknown;
      };
    };
    error?: unknown;
  };

  if (typeof maybeError.data?.message === "string") {
    return maybeError.data.message;
  }

  if (typeof maybeError.data?.error?.message === "string") {
    return maybeError.data.error.message;
  }

  if (typeof maybeError.error === "string") {
    return maybeError.error;
  }

  return undefined;
}
