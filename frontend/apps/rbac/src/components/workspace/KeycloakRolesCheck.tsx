import { Button, InlineNotification } from "@carbon/react";
import { useToast } from "@moh-sso/framework";

import {
  useCreateRbacSystemKeycloakRolesMutation,
  useGetRbacSystemKeycloakRolesQuery,
} from "../../api";
import type { RbacSystemDetail } from "../../types";
import { getApiErrorMessage } from "./workspace-helpers";

type KeycloakRolesCheckProps = {
  system: RbacSystemDetail;
  /** rbac:roles:write and clients:write: needed to create roles in Keycloak. */
  canCreate: boolean;
};

/**
 * Shows whether the application's Keycloak client exists with every access
 * role. The portal's access roles are only half of access: users are granted
 * the Keycloak client role of the same name, so a missing one means no one can
 * be given access. Validation, approval and activation refuse until it exists.
 */
export function KeycloakRolesCheck({ system, canCreate }: KeycloakRolesCheckProps) {
  const toast = useToast();
  const { data: status, isFetching } = useGetRbacSystemKeycloakRolesQuery(system.clientId);
  const [createRoles, { isLoading: creating }] = useCreateRbacSystemKeycloakRolesMutation();
  if (!status || system.lifecycleStatus === "retired") return null;

  if (!status.checked) {
    if (!status.error) return null;
    return (
      <InlineNotification
        kind="warning"
        lowContrast
        hideCloseButton
        title="Keycloak roles not checked"
        subtitle={`${status.error}. Validation, approval and activation check them again.`}
      />
    );
  }
  if (!status.clientExists) {
    return (
      <InlineNotification
        kind="warning"
        lowContrast
        hideCloseButton
        title={`Keycloak has no client ${system.clientId}`}
        subtitle="Onboard it on Admin → Clients, then create its access roles here. Until then this application can't be validated, approved or activated."
      />
    );
  }
  if (status.missingRoles.length === 0) {
    return (
      <p className="rbac-hint">
        Keycloak: client {system.clientId} has every access role ({system.accessRoles.join(", ")}).
      </p>
    );
  }

  const create = async () => {
    try {
      const result = await createRoles(system.clientId).unwrap();
      toast.success(
        "Created in Keycloak",
        `${(result.createdRoles ?? []).join(", ")} now exist on client ${system.clientId}.`,
      );
    } catch (failure) {
      toast.error(
        "Keycloak roles not created",
        getApiErrorMessage(failure, "Unable to create the client roles in Keycloak."),
      );
    }
  };

  return (
    <div className="rbac-lifecycle-keycloak">
      <InlineNotification
        kind="warning"
        lowContrast
        hideCloseButton
        title="Access roles missing in Keycloak"
        subtitle={`Client ${system.clientId} lacks ${status.missingRoles.join(", ")}. Users are granted these Keycloak roles, so no one can be given access, and this application can't be validated, approved or activated until they exist.`}
      />
      {canCreate ? (
        <Button kind="tertiary" size="sm" disabled={creating || isFetching} onClick={create}>
          {creating ? "Creating…" : "Create in Keycloak"}
        </Button>
      ) : (
        <small>
          Creating them here needs the rbac:roles:write and clients:write permissions; or add them
          on Admin → Clients → {system.clientId} → Client roles.
        </small>
      )}
    </div>
  );
}
