import { Button, InlineNotification, Tag, TextInput } from "@carbon/react";
import { useState } from "react";

import { useToast } from "@moh-sso/framework";
import { useSimulateRbacAccessMutation } from "../api";
import type { RbacSimulationResult } from "../types";
import { apiError, toClientRoles, toList } from "./governance/governance-utils";

const emptyForm = {
  user: "",
  realmRoles: "",
  clientRoles: "",
  addRealmRoles: "",
  removeRealmRoles: "",
  addClientRoles: "",
  removeClientRoles: "",
  addPermissions: "",
  removePermissions: "",
};

type Form = typeof emptyForm;

function userIdentity(value: string) {
  const user = value.trim();
  if (!user) return {};
  if (user.includes("@")) return { email: user };
  // Keycloak user IDs are UUIDs; anything shorter is a username.
  if (user.length > 30) return { userId: user };
  return { username: user };
}

export function PolicySimulatorPanel() {
  const toast = useToast();
  const [simulateAccess, { isLoading: simulating }] = useSimulateRbacAccessMutation();
  const [form, setForm] = useState<Form>(emptyForm);
  const [result, setResult] = useState<RbacSimulationResult | null>(null);

  const field = (key: keyof Form) => ({
    value: form[key],
    onChange: (event: React.ChangeEvent<HTMLInputElement>) =>
      setForm((current) => ({ ...current, [key]: event.target.value })),
  });

  const hasStart = Boolean(form.user.trim() || form.realmRoles.trim() || form.clientRoles.trim());

  const handleSimulate = async () => {
    try {
      setResult(
        await simulateAccess({
          ...userIdentity(form.user),
          realmRoles: toList(form.realmRoles),
          clientRoles: toClientRoles(form.clientRoles),
          addRealmRoles: toList(form.addRealmRoles),
          removeRealmRoles: toList(form.removeRealmRoles),
          addClientRoles: toClientRoles(form.addClientRoles),
          removeClientRoles: toClientRoles(form.removeClientRoles),
          addPermissions: toList(form.addPermissions),
          removePermissions: toList(form.removePermissions),
        }).unwrap(),
      );
    } catch (error) {
      toast.error(
        "Simulation failed",
        apiError(error, "Check the user and roles, then try again."),
      );
    }
  };

  const reset = () => {
    setForm(emptyForm);
    setResult(null);
  };

  return (
    <section className="rbac-governance-wide rbac-tool" aria-labelledby="rbac-simulator-title">
      <header className="rbac-tool__header">
        <h3 id="rbac-simulator-title">Policy simulator</h3>
        <p>See what someone could do before you change their roles. Nothing is saved.</p>
      </header>

      <div className="rbac-tool__split">
        <div className="rbac-tool__block">
          <h4>Start from</h4>
          <p className="rbac-tool__hint">
            A real user, or a set of roles. Separate several values with commas.
          </p>
          <TextInput
            id="rbac-sim-user"
            labelText="User ID, username, or email"
            placeholder="seed.amina.nakato"
            {...field("user")}
          />
          <TextInput
            id="rbac-sim-realm"
            labelText="Realm roles"
            placeholder="admin, viewer"
            {...field("realmRoles")}
          />
          <TextInput
            id="rbac-sim-client"
            labelText="Client roles (client:role)"
            placeholder="data-statistics:surveillance_viewer"
            {...field("clientRoles")}
          />
        </div>

        <div className="rbac-tool__block">
          <h4>What if</h4>
          <p className="rbac-tool__hint">
            The changes to try. Leave a field empty to keep things as they are.
          </p>
          <div className="rbac-tool__pair">
            <TextInput
              id="rbac-sim-add-realm"
              labelText="Add realm roles"
              {...field("addRealmRoles")}
            />
            <TextInput
              id="rbac-sim-remove-realm"
              labelText="Remove realm roles"
              {...field("removeRealmRoles")}
            />
            <TextInput
              id="rbac-sim-add-client"
              labelText="Add client roles"
              placeholder="client:role"
              {...field("addClientRoles")}
            />
            <TextInput
              id="rbac-sim-remove-client"
              labelText="Remove client roles"
              placeholder="client:role"
              {...field("removeClientRoles")}
            />
            <TextInput
              id="rbac-sim-add-permissions"
              labelText="Add permissions"
              placeholder="users:read"
              {...field("addPermissions")}
            />
            <TextInput
              id="rbac-sim-remove-permissions"
              labelText="Remove permissions"
              {...field("removePermissions")}
            />
          </div>
        </div>
      </div>

      <div className="rbac-sync-actions">
        <Button size="sm" disabled={!hasStart || simulating} onClick={handleSimulate}>
          {simulating ? "Simulating…" : "Simulate access"}
        </Button>
        <Button size="sm" kind="ghost" onClick={reset}>
          Clear
        </Button>
        {!hasStart ? (
          <small className="rbac-tool__hint">Enter a user or at least one role to start.</small>
        ) : null}
      </div>

      {result && (
        <div className="rbac-tool__block rbac-tool__result" aria-live="polite">
          <h4>Result</h4>
          <dl className="rbac-catalog__facts">
            <div>
              <dt>Permissions now</dt>
              <dd>{result.baselinePermissions.length}</dd>
            </div>
            <div>
              <dt>Permissions after</dt>
              <dd>{result.permissions.length}</dd>
            </div>
            <div>
              <dt>Gained</dt>
              <dd>{result.addedPermissions.length}</dd>
            </div>
            <div>
              <dt>Lost</dt>
              <dd>{result.removedPermissions.length}</dd>
            </div>
            <div>
              <dt>Systems they can open</dt>
              <dd>{result.accessibleSystems.length}</dd>
            </div>
          </dl>
          {result.warnings.map((warning) => (
            <InlineNotification
              key={warning}
              kind="warning"
              lowContrast
              hideCloseButton
              title="Check"
              subtitle={warning}
            />
          ))}
          {result.addedPermissions.length > 0 && (
            <div className="rbac-tool__tags">
              <small>Gained</small>
              <div className="rbac-effective-tags">
                {result.addedPermissions.map((key) => (
                  <Tag key={key} type="green">
                    + {key}
                  </Tag>
                ))}
              </div>
            </div>
          )}
          {result.removedPermissions.length > 0 && (
            <div className="rbac-tool__tags">
              <small>Lost</small>
              <div className="rbac-effective-tags">
                {result.removedPermissions.map((key) => (
                  <Tag key={key} type="red">
                    − {key}
                  </Tag>
                ))}
              </div>
            </div>
          )}
          <div className="rbac-tool__tags">
            <small>All permissions after the change</small>
            <div className="rbac-effective-tags">
              {result.permissions.length === 0 ? (
                <small>None</small>
              ) : (
                result.permissions.map((permission) => (
                  <Tag key={permission.key} type="gray">
                    {permission.key}
                  </Tag>
                ))
              )}
            </div>
          </div>
          {result.accessibleSystems.length > 0 && (
            <div className="rbac-tool__tags">
              <small>Systems they can open</small>
              <div className="rbac-effective-tags">
                {result.accessibleSystems.map((system) => (
                  <Tag key={system.clientId} type="blue">
                    {system.displayName || system.clientId}
                  </Tag>
                ))}
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
