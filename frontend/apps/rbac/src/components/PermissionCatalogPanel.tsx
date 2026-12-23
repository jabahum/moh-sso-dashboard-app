import { Button, Search, Tag, TextArea } from "@carbon/react";
import { useEffect, useMemo, useState } from "react";

import { PermissionGuard, PERMISSIONS, useToast } from "@moh-sso/framework";
import { useUpdateRbacPermissionMetadataMutation } from "../api";
import type { RbacPermission } from "../types";
import { apiError } from "./governance/governance-utils";

type PermissionCatalogPanelProps = {
  permissions: RbacPermission[];
  loading?: boolean;
};

function categoryOf(permission: RbacPermission) {
  return permission.category || permission.key.split(":")[0] || "other";
}

export function PermissionCatalogPanel({
  permissions,
  loading = false,
}: PermissionCatalogPanelProps) {
  const toast = useToast();
  const [search, setSearch] = useState("");
  const [selectedKey, setSelectedKey] = useState("");
  const [description, setDescription] = useState("");
  const [updatePermission, { isLoading: saving }] = useUpdateRbacPermissionMetadataMutation();

  const selected = useMemo(
    () => permissions.find((permission) => permission.key === selectedKey),
    [permissions, selectedKey],
  );

  // Start the editor from the saved description whenever another permission is picked.
  useEffect(() => {
    setDescription(selected?.description ?? "");
  }, [selected?.key, selected?.description]);

  const { groups, shown } = useMemo(() => {
    const query = search.trim().toLowerCase();
    const matches = permissions.filter((permission) => {
      if (!query) return true;
      return [
        permission.key,
        permission.displayName,
        permission.description,
        permission.category,
        permission.status,
      ].some((value) => value?.toLowerCase().includes(query));
    });
    const grouped = matches.reduce<Record<string, RbacPermission[]>>((acc, permission) => {
      const category = categoryOf(permission);
      acc[category] = [...(acc[category] ?? []), permission];
      return acc;
    }, {});
    return {
      groups: Object.entries(grouped).sort(([a], [b]) => a.localeCompare(b)),
      shown: matches.length,
    };
  }, [permissions, search]);

  const dirty = Boolean(selected) && description.trim() !== (selected?.description ?? "").trim();

  const handleSave = async () => {
    if (!selected) return;
    try {
      await updatePermission({
        permissionKey: selected.key,
        data: {
          displayName: selected.displayName,
          category: selected.category,
          status: selected.status || "active",
          description: description.trim(),
        },
      }).unwrap();
      toast.success("Description saved", `${selected.displayName || selected.key} is updated.`);
    } catch (error) {
      toast.error("Description not saved", apiError(error, "Try again."));
    }
  };

  return (
    <section className="rbac-governance-wide rbac-tool" aria-labelledby="rbac-catalog-title">
      <header className="rbac-tool__header">
        <h3 id="rbac-catalog-title">Permission catalog</h3>
        <p>
          Every permission the portal knows about. Pick one to see where it is used and to describe
          it.
        </p>
      </header>

      <div className="rbac-catalog">
        <div className="rbac-catalog__list">
          <Search
            id="rbac-permission-search"
            labelText="Search permissions"
            placeholder="Search by key, category, description, or status"
            size="md"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
          <small className="rbac-tool__count" aria-live="polite">
            {loading
              ? "Loading permissions…"
              : search.trim()
                ? `${shown} of ${permissions.length} permissions`
                : `${permissions.length} permissions`}
          </small>

          {!loading && shown === 0 && (
            <p className="rbac-empty rbac-empty--card">
              {permissions.length === 0
                ? "No permissions are registered yet."
                : "No permissions match your search."}
            </p>
          )}

          {groups.map(([category, items]) => (
            <div className="rbac-permission-catalog__group" key={category}>
              <h4>
                {category} <span>{items.length}</span>
              </h4>
              {items.map((permission) => {
                const active = permission.key === selectedKey;
                return (
                  <button
                    aria-pressed={active}
                    className={`rbac-permission-catalog__row ${active ? "is-active" : ""}`}
                    key={permission.key}
                    onClick={() => setSelectedKey(permission.key)}
                    type="button"
                  >
                    <strong>{permission.displayName || permission.key}</strong>
                    {permission.displayName && permission.displayName !== permission.key ? (
                      <code>{permission.key}</code>
                    ) : null}
                    <small>{permission.description || "No description yet"}</small>
                    <span className="rbac-permission-catalog__meta">
                      <span>
                        {permission.systemRoleUsageCount ?? 0} system roles ·{" "}
                        {permission.realmRoleUsageCount ?? 0} realm roles
                      </span>
                      {permission.status && permission.status !== "active" ? (
                        <Tag size="sm" type="gray">
                          {permission.status}
                        </Tag>
                      ) : null}
                    </span>
                  </button>
                );
              })}
            </div>
          ))}
        </div>

        <aside className="rbac-catalog__detail" aria-label="Selected permission">
          {!selected ? (
            <p className="rbac-empty">
              Select a permission to see its details and edit its description.
            </p>
          ) : (
            <>
              <div className="rbac-catalog__detail-title">
                <h4>{selected.displayName || selected.key}</h4>
                {selected.displayName && selected.displayName !== selected.key ? (
                  <code>{selected.key}</code>
                ) : null}
              </div>
              <dl className="rbac-catalog__facts">
                <div>
                  <dt>Category</dt>
                  <dd>{categoryOf(selected)}</dd>
                </div>
                <div>
                  <dt>Status</dt>
                  <dd>
                    <Tag
                      size="sm"
                      type={(selected.status || "active") === "active" ? "green" : "gray"}
                    >
                      {selected.status || "active"}
                    </Tag>
                  </dd>
                </div>
                <div>
                  <dt>System roles</dt>
                  <dd>{selected.systemRoleUsageCount ?? 0}</dd>
                </div>
                <div>
                  <dt>Realm roles</dt>
                  <dd>{selected.realmRoleUsageCount ?? 0}</dd>
                </div>
              </dl>
              <TextArea
                id="rbac-permission-description"
                labelText="Description"
                helperText="Shown to admins when they assign this permission."
                rows={4}
                maxCount={500}
                enableCounter
                value={description}
                onChange={(event) => setDescription(event.target.value)}
              />
              <PermissionGuard permission={PERMISSIONS.rbacPermissionsWrite}>
                <div className="rbac-sync-actions">
                  <Button size="sm" disabled={!dirty || saving} onClick={handleSave}>
                    {saving ? "Saving…" : "Save description"}
                  </Button>
                  <Button
                    size="sm"
                    kind="ghost"
                    disabled={!dirty || saving}
                    onClick={() => setDescription(selected.description ?? "")}
                  >
                    Discard changes
                  </Button>
                </div>
              </PermissionGuard>
            </>
          )}
        </aside>
      </div>
    </section>
  );
}
