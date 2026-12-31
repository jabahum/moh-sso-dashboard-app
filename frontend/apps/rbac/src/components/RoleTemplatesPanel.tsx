import { Button, ComboBox, Dropdown, FilterableMultiSelect, TextInput } from "@carbon/react";
import { useEffect, useMemo, useState } from "react";

import { PermissionGuard, PERMISSIONS, useToast } from "@moh-sso/framework";
import {
  useBulkAssignPermissionMutation,
  useBulkRemovePermissionMutation,
  useCopyRolePermissionsMutation,
  useCreateRoleFromTemplateMutation,
  useListRbacPermissionsQuery,
  useListRbacRoleTemplatesQuery,
  useListRbacSystemsQuery,
  useListSystemRolesQuery,
} from "../api";
import type { RbacSystem, RbacSystemRole } from "../types";
import { apiError } from "./governance/governance-utils";
import { useConfirm } from "./workspace/feedback";

type RoleTemplatesPanelProps = {
  activeClientId: string;
};

const roleLabel = (role?: RbacSystemRole | null) => (role ? role.displayName || role.name : "");
const systemLabel = (system?: RbacSystem | null) =>
  system ? `${system.displayName} (${system.clientId})` : "";

export function RoleTemplatesPanel({ activeClientId }: RoleTemplatesPanelProps) {
  const toast = useToast();
  const confirmAction = useConfirm();
  const { data: systems = [] } = useListRbacSystemsQuery();
  const { data: templates = [], isLoading: templatesLoading } = useListRbacRoleTemplatesQuery();
  const { data: permissions = [] } = useListRbacPermissionsQuery();

  const [clientId, setClientId] = useState(activeClientId);
  useEffect(() => {
    if (!clientId && activeClientId) setClientId(activeClientId);
  }, [activeClientId, clientId]);

  const { data: roles = [], isFetching: rolesLoading } = useListSystemRolesQuery(clientId, {
    skip: !clientId,
  });

  const [selectedTemplate, setSelectedTemplate] = useState("");
  const [roleName, setRoleName] = useState("");
  const [sourceRoleId, setSourceRoleId] = useState("");
  const [targetRoleId, setTargetRoleId] = useState("");
  const [bulkRoleIds, setBulkRoleIds] = useState<string[]>([]);
  const [bulkPermissionKey, setBulkPermissionKey] = useState("");

  // Roles belong to one system: picking another system clears what was picked from the old one.
  useEffect(() => {
    setSourceRoleId("");
    setTargetRoleId("");
    setBulkRoleIds([]);
  }, [clientId]);

  const [createRoleFromTemplate, { isLoading: creating }] = useCreateRoleFromTemplateMutation();
  const [copyPermissions, { isLoading: copying }] = useCopyRolePermissionsMutation();
  const [bulkAssignPermission, { isLoading: assigning }] = useBulkAssignPermissionMutation();
  const [bulkRemovePermission, { isLoading: removing }] = useBulkRemovePermissionMutation();

  const system = systems.find((item) => item.clientId === clientId) ?? null;
  const template = templates.find((item) => item.name === selectedTemplate);
  const roleById = useMemo(() => new Map(roles.map((role) => [role.id, role])), [roles]);
  const assignableRoles = useMemo(() => roles.filter((role) => !role.serviceOnly), [roles]);

  const handleCreateRole = async () => {
    if (!clientId || !template) return;
    const name = roleName.trim() || template.name;
    try {
      await createRoleFromTemplate({
        clientId,
        data: { templateName: template.name, roleName: roleName.trim() },
      }).unwrap();
      toast.success("Role created", `${name} now exists on ${system?.displayName || clientId}.`);
      setRoleName("");
    } catch (error) {
      toast.error("Role not created", apiError(error, "Try again."));
    }
  };

  const handleCopyPermissions = async () => {
    const source = roleById.get(sourceRoleId);
    const target = roleById.get(targetRoleId);
    if (!source || !target) return;
    const confirmed = await confirmAction({
      title: "Copy permissions?",
      body: (
        <p>
          {roleLabel(target)} gets every permission {roleLabel(source)} has (
          {source.permissions.length}). Its own permissions stay.
        </p>
      ),
      confirmLabel: "Copy permissions",
    });
    if (!confirmed) return;
    try {
      await copyPermissions({
        roleId: target.id,
        clientId: target.clientId || clientId,
        data: { sourceRoleId: source.id },
      }).unwrap();
      toast.success(
        "Permissions copied",
        `${roleLabel(target)} now has ${roleLabel(source)}'s permissions.`,
      );
    } catch (error) {
      toast.error("Permissions not copied", apiError(error, "Try again."));
    }
  };

  const handleBulkAssign = async () => {
    try {
      await bulkAssignPermission({
        roleIds: bulkRoleIds,
        permissionKey: bulkPermissionKey,
      }).unwrap();
      toast.success(
        "Permission assigned",
        `${bulkPermissionKey} is on ${bulkRoleIds.length} roles.`,
      );
    } catch (error) {
      toast.error("Permission not assigned", apiError(error, "Try again."));
    }
  };

  const handleBulkRemove = async () => {
    const confirmed = await confirmAction({
      title: "Remove permission from roles?",
      body: (
        <p>
          Remove <code>{bulkPermissionKey}</code> from {bulkRoleIds.length} roles? People with those
          roles lose it at their next sign-in.
        </p>
      ),
      confirmLabel: "Remove permission",
      danger: true,
    });
    if (!confirmed) return;
    try {
      await bulkRemovePermission({
        roleIds: bulkRoleIds,
        permissionKey: bulkPermissionKey,
      }).unwrap();
      toast.success(
        "Permission removed",
        `${bulkPermissionKey} is off ${bulkRoleIds.length} roles.`,
      );
    } catch (error) {
      toast.error("Permission not removed", apiError(error, "Try again."));
    }
  };

  const noRoles = Boolean(clientId) && !rolesLoading && roles.length === 0;

  return (
    <section className="rbac-governance-wide rbac-tool" aria-labelledby="rbac-templates-title">
      <header className="rbac-tool__header">
        <h3 id="rbac-templates-title">Role templates</h3>
        <p>
          Create roles from a template, copy permissions between roles, or change one permission on
          many roles.
        </p>
      </header>

      <ComboBox
        id="rbac-template-system"
        className="rbac-tool__system"
        titleText="System"
        helperText="Everything on this tab acts on this system's roles."
        placeholder="Choose a system"
        items={systems}
        itemToString={(item) => systemLabel(item as RbacSystem | null)}
        selectedItem={system}
        onChange={({ selectedItem }) =>
          setClientId((selectedItem as RbacSystem | null)?.clientId ?? "")
        }
      />

      <div className="rbac-tool__block rbac-tool__block--ruled">
        <h4>Create a role from a template</h4>
        {templatesLoading ? (
          <p className="rbac-empty">Loading templates…</p>
        ) : templates.length === 0 ? (
          <p className="rbac-empty rbac-empty--card">No templates are defined.</p>
        ) : (
          <div className="rbac-template-grid" role="radiogroup" aria-label="Template">
            {templates.map((item) => {
              const active = item.name === selectedTemplate;
              return (
                <button
                  key={item.name}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  className={`rbac-permission-catalog__row ${active ? "is-active" : ""}`}
                  onClick={() => setSelectedTemplate(item.name)}
                >
                  <strong>{item.displayName}</strong>
                  {item.description ? <small>{item.description}</small> : null}
                  <span className="rbac-permission-catalog__meta">
                    <span>{item.permissions.length} permissions</span>
                  </span>
                </button>
              );
            })}
          </div>
        )}
        <div className="rbac-tool__pair">
          <TextInput
            id="rbac-template-role-name"
            labelText="Role name (optional)"
            helperText="Leave empty to use the template's name."
            placeholder={template?.name || "viewer"}
            value={roleName}
            onChange={(event) => setRoleName(event.target.value)}
          />
        </div>
        {/* A template sets the new role's permissions, so it needs both. */}
        <PermissionGuard permission={PERMISSIONS.rbacRolesWrite}>
          <PermissionGuard permission={PERMISSIONS.rbacPermissionsWrite}>
            <div className="rbac-sync-actions">
              <Button
                size="sm"
                disabled={!clientId || !template || creating}
                onClick={handleCreateRole}
              >
                {creating ? "Creating…" : "Create role"}
              </Button>
              {!clientId ? <small className="rbac-tool__hint">Choose a system first.</small> : null}
            </div>
          </PermissionGuard>
        </PermissionGuard>
      </div>

      <div className="rbac-tool__split rbac-tool__split--ruled">
        <div className="rbac-tool__block">
          <h4>Copy permissions between roles</h4>
          {noRoles ? (
            <p className="rbac-empty rbac-empty--card">This system has no roles yet.</p>
          ) : null}
          <Dropdown
            id="rbac-copy-source-role"
            titleText="Copy from"
            label="Choose a role"
            items={roles}
            disabled={!clientId || roles.length === 0}
            itemToString={(item) => {
              const role = item as RbacSystemRole | null;
              return role ? `${roleLabel(role)} · ${role.permissions.length} permissions` : "";
            }}
            selectedItem={roleById.get(sourceRoleId) ?? null}
            onChange={({ selectedItem }) =>
              setSourceRoleId((selectedItem as RbacSystemRole | null)?.id ?? "")
            }
          />
          <Dropdown
            id="rbac-copy-target-role"
            titleText="Copy to"
            label="Choose a role"
            items={roles.filter((role) => role.id !== sourceRoleId)}
            disabled={!clientId || roles.length === 0}
            itemToString={(item) => roleLabel(item as RbacSystemRole | null)}
            selectedItem={roleById.get(targetRoleId) ?? null}
            onChange={({ selectedItem }) =>
              setTargetRoleId((selectedItem as RbacSystemRole | null)?.id ?? "")
            }
          />
          <PermissionGuard permission={PERMISSIONS.rbacPermissionsWrite}>
            <div className="rbac-sync-actions">
              <Button
                size="sm"
                disabled={!sourceRoleId || !targetRoleId || copying}
                onClick={handleCopyPermissions}
              >
                {copying ? "Copying…" : "Copy permissions"}
              </Button>
            </div>
          </PermissionGuard>
        </div>

        <div className="rbac-tool__block">
          <h4>One permission on many roles</h4>
          <ComboBox
            id="rbac-bulk-permission"
            titleText="Permission"
            placeholder="Search permissions"
            items={permissions.map((permission) => permission.key)}
            selectedItem={bulkPermissionKey || null}
            onChange={({ selectedItem }) =>
              setBulkPermissionKey((selectedItem as string | null) ?? "")
            }
          />
          <FilterableMultiSelect
            key={clientId}
            id="rbac-bulk-roles"
            titleText="Roles"
            placeholder="Search roles"
            items={assignableRoles}
            disabled={!clientId || assignableRoles.length === 0}
            itemToString={(item) => roleLabel(item as RbacSystemRole | null)}
            initialSelectedItems={assignableRoles.filter((role) => bulkRoleIds.includes(role.id))}
            onChange={({ selectedItems }) =>
              setBulkRoleIds(((selectedItems ?? []) as RbacSystemRole[]).map((role) => role.id))
            }
          />
          <PermissionGuard permission={PERMISSIONS.rbacPermissionsWrite}>
            <div className="rbac-sync-actions">
              <Button
                size="sm"
                disabled={bulkRoleIds.length === 0 || !bulkPermissionKey || assigning}
                onClick={handleBulkAssign}
              >
                {assigning
                  ? "Assigning…"
                  : bulkRoleIds.length
                    ? `Assign to ${bulkRoleIds.length} roles`
                    : "Assign to roles"}
              </Button>
              <Button
                size="sm"
                kind="danger--tertiary"
                disabled={bulkRoleIds.length === 0 || !bulkPermissionKey || removing}
                onClick={handleBulkRemove}
              >
                {removing ? "Removing…" : "Remove from roles"}
              </Button>
            </div>
          </PermissionGuard>
        </div>
      </div>
    </section>
  );
}
