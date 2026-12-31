import {
  Button,
  Checkbox,
  FilterableMultiSelect,
  InlineLoading,
  Search,
  Stack,
  Tag,
} from "@carbon/react";
import { useEffect, useMemo, useState } from "react";

import { useGetUserAccessProfileQuery, useUpdateUserAccessMutation } from "@moh-sso/rbac/api";
import type { RbacPermission, RbacUserAccessProfile } from "@moh-sso/rbac/types";
import { usePanelActions, FormInlineAlert, useToast } from "@moh-sso/framework";
import "../user-components.scss";
import { getApiErrorMessage } from "../api-error";

type Props = { userId: string; userLabel?: string };
type Selection = { realmRoles: string[]; clientRoles: Record<string, string[]> };
type Draft = { baseline: Selection; selection: Selection };
type Change = { label: string; added: boolean };
const emptySelection: Selection = { realmRoles: [], clientRoles: {} };

export function UserAccessPanel({ userId, userLabel }: Props) {
  const toast = useToast();
  const {
    data: profile,
    isLoading,
    isFetching,
    isError,
    error,
    refetch,
  } = useGetUserAccessProfileQuery(userId);
  const [updateAccess, { isLoading: saving }] = useUpdateUserAccessMutation();
  const [draft, setDraft] = useState<Draft | null>(null);
  const [search, setSearch] = useState("");
  const [selectedOnly, setSelectedOnly] = useState(false);
  const [saveError, setSaveError] = useState("");

  useEffect(() => {
    if (!profile?.directAccess) return;
    const next = selectionFromProfile(profile);
    // A background refresh must not replace an administrator's unsaved edits.
    setDraft((current) =>
      current && selectionKey(current.selection) !== selectionKey(current.baseline)
        ? current
        : { baseline: next, selection: next },
    );
  }, [profile]);

  const selection = draft?.selection ?? emptySelection;
  const changes = profile && draft ? accessChanges(profile, draft.baseline, selection) : [];
  const dirty = changes.length > 0;
  const added = changes.filter((change) => change.added).length;
  const removed = changes.length - added;
  const realmRoleItems = (profile?.assignable.realmRoles ?? []).map((role) => ({
    id: role.name,
    text: role.displayName || role.name,
  }));
  const selectedRealm = realmRoleItems.filter((role) => selection.realmRoles.includes(role.id));
  const selectedSystems = (profile?.assignable.systems ?? []).filter((system) =>
    system.roles.some((role) => selection.clientRoles[system.clientId]?.includes(role.name)),
  );
  const query = search.trim().toLowerCase();
  const visibleSystems = (profile?.assignable.systems ?? []).filter((system) => {
    if (selectedOnly && !selectedSystems.includes(system)) return false;
    return (
      !query ||
      [
        system.displayName,
        system.clientId,
        ...system.roles.flatMap((role) => [role.name, role.displayName, role.description]),
      ].some((text) => text?.toLowerCase().includes(query))
    );
  });
  const effectivePermissions = useMemo(
    () => groupPermissions(profile?.effectiveAccess.permissions ?? []),
    [profile?.effectiveAccess.permissions],
  );
  const inheritedSources = (profile?.effectiveAccess.grantSources ?? []).filter((source) =>
    source.grantedByType.startsWith("group"),
  );
  const inheritedByGroup = groupInheritedSources(inheritedSources);
  const groups = profile?.effectiveAccess.groups ?? [];
  const locked = saving || !profile?.directAccess || !draft;

  useEffect(() => {
    if (!dirty) return;
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const edit = (next: Selection) => {
    setSaveError("");
    setDraft((current) => (current ? { ...current, selection: next } : current));
  };
  const reset = () => {
    setSaveError("");
    setDraft((current) => (current ? { ...current, selection: current.baseline } : current));
  };
  const handleSave = async () => {
    if (!dirty || locked || isFetching) return;
    setSaveError("");
    try {
      const result = await updateAccess({ userId, data: selection }).unwrap();
      const next = selectionFromProfile(result);
      setDraft({ baseline: next, selection: next });
      toast.success(
        "Access updated",
        "Role changes were saved. Permissions below reflect saved access.",
      );
    } catch (err) {
      setSaveError(
        getApiErrorMessage(
          err,
          "Unable to update user access. Your changes are still here; try again.",
        ),
      );
    }
  };

  usePanelActions(
    <>
      {saveError && <FormInlineAlert title="Access update failed" subtitle={saveError} />}
      <div className="user-role-editor__save-status" role="status">
        {dirty
          ? `${countLabel(added, "role")} to add · ${countLabel(removed, "role")} to remove`
          : "No unsaved changes"}
      </div>

      <div className="user-role-editor__actions">
        <Button kind="secondary" disabled={!dirty || saving} onClick={reset}>
          Reset changes
        </Button>
        <Button kind="primary" disabled={!dirty || locked || isFetching} onClick={handleSave}>
          {saving ? "Saving access…" : "Save access"}
        </Button>
      </div>
    </>,
    { className: "user-role-editor__footer", active: !isLoading && !isError && !!profile },
  );

  if (isLoading) return <InlineLoading description="Loading user access…" />;
  if (isError || !profile)
    return (
      <Stack gap={4}>
        <FormInlineAlert
          title="Unable to load user access"
          subtitle={getApiErrorMessage(error, "Try loading the access profile again.")}
        />
        <Button kind="secondary" size="sm" onClick={() => refetch()}>
          Retry
        </Button>
      </Stack>
    );

  return (
    <div className="user-role-editor">
      <div className="user-role-editor__intro">
        {userLabel && <strong className="user-role-editor__identity">{userLabel}</strong>}
        <p>Assign roles directly to this user. Access inherited from groups is shown separately.</p>
        <div className="user-role-editor__stats">
          <Tag type="blue">{countLabel(selectedRealm.length, "portal role")}</Tag>
          <Tag type="cyan">
            {countLabel(selectedSystems.length, "application")} with selected roles
          </Tag>
          <Tag type="purple">{countLabel(groups.length, "group")}</Tag>
        </div>
      </div>
      {isFetching && <InlineLoading description="Refreshing saved access…" />}
      {!profile.directAccess && (
        <FormInlineAlert
          title="Direct roles are unavailable"
          subtitle="Reload the profile before editing. Inherited roles cannot be saved as direct assignments."
        />
      )}

      <section className="user-role-editor__section" aria-labelledby={`realm-heading-${userId}`}>
        <h3 id={`realm-heading-${userId}`}>Portal roles</h3>
        <p>Roles that apply across the portal.</p>
        <FilterableMultiSelect
          id={`user-${userId}-realm-roles`}
          titleText="Portal roles"
          autoAlign
          placeholder="Find and select portal roles"
          items={realmRoleItems}
          itemToString={(item) => item?.text ?? ""}
          selectedItems={selectedRealm}
          disabled={locked}
          onChange={({ selectedItems }) =>
            edit({
              ...selection,
              realmRoles: replaceEditable(
                selection.realmRoles,
                (selectedItems ?? []).map((role) => role.id),
                realmRoleItems.map((role) => role.id),
              ),
            })
          }
        />
        {selectedRealm.length > 0 ? (
          <TagList values={selectedRealm.map((role) => role.text)} type="cyan" />
        ) : (
          <p className="user-role-editor__empty">No direct portal roles selected.</p>
        )}
      </section>

      <section
        className="user-role-editor__applications"
        aria-labelledby={`apps-heading-${userId}`}
      >
        <h3 id={`apps-heading-${userId}`}>Application roles</h3>
        <p>
          Find an application and expand it to edit its roles. Only selected roles are assigned.
        </p>
        <Search
          id={`role-search-${userId}`}
          labelText="Search applications and roles"
          placeholder="Search applications or roles"
          size="md"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          onClear={() => setSearch("")}
        />
        <Checkbox
          id={`selected-apps-${userId}`}
          labelText="Selected applications only"
          checked={selectedOnly}
          onChange={(_, { checked }) => setSelectedOnly(checked)}
        />
        <p className="user-role-editor__results" aria-live="polite">
          {visibleSystems.length} of {profile.assignable.systems.length} applications
        </p>
        {visibleSystems.map((system) => {
          const roleItems = system.roles.map((role) => ({
            id: role.name,
            text: role.displayName || role.name,
          }));
          const selected = roleItems.filter((role) =>
            selection.clientRoles[system.clientId]?.includes(role.id),
          );
          return (
            <details className="user-role-editor__application" key={system.clientId}>
              <summary>
                <span>
                  <strong>{system.displayName || system.clientId}</strong>
                  <small>{system.clientId}</small>
                </span>
                <Tag type={selected.length ? "blue" : "gray"}>{selected.length} selected</Tag>
              </summary>
              <div className="user-role-editor__application-body">
                {roleItems.length > 0 ? (
                  <>
                    <FilterableMultiSelect
                      id={`user-${userId}-${system.clientId}-roles`}
                      autoAlign
                      titleText={`${system.displayName || system.clientId} roles`}
                      placeholder="Find and select roles"
                      items={roleItems}
                      itemToString={(item) => item?.text ?? ""}
                      selectedItems={selected}
                      disabled={locked}
                      onChange={({ selectedItems }) =>
                        edit({
                          ...selection,
                          clientRoles: {
                            ...selection.clientRoles,
                            [system.clientId]: replaceEditable(
                              selection.clientRoles[system.clientId] ?? [],
                              (selectedItems ?? []).map((role) => role.id),
                              roleItems.map((role) => role.id),
                            ),
                          },
                        })
                      }
                    />
                    {selected.length ? (
                      <TagList values={selected.map((role) => role.text)} type="cyan" />
                    ) : (
                      <p className="user-role-editor__empty">
                        No direct roles selected for this application.
                      </p>
                    )}
                    {selected.map((item) => {
                      const role = system.roles.find((role) => role.name === item.id);
                      return role?.description ? (
                        <p className="user-role-editor__role-description" key={item.id}>
                          <strong>{item.text}:</strong> {role.description}
                        </p>
                      ) : null;
                    })}
                  </>
                ) : (
                  <p className="user-role-editor__empty">
                    No assignable roles are configured for this application.
                  </p>
                )}
              </div>
            </details>
          );
        })}
        {visibleSystems.length === 0 && (
          <div className="user-role-editor__section">
            <p>No applications match these filters.</p>
            <Button
              kind="ghost"
              size="sm"
              onClick={() => {
                setSearch("");
                setSelectedOnly(false);
              }}
            >
              Clear filters
            </Button>
          </div>
        )}
      </section>

      <details className="user-role-editor__reference">
        <summary>
          Groups and inherited access <Tag type="purple">{countLabel(groups.length, "group")}</Tag>
        </summary>
        <div className="user-role-editor__reference-body">
          <p>Read-only here. Change group membership or group roles to update inherited access.</p>
          {groups.length ? (
            groups.map((group) => (
              <div className="user-access-group" key={group.id || group.path}>
                <strong>{group.displayName || group.name || group.path}</strong>
                <small>{group.path}</small>
                <InheritedSourceList sources={inheritedByGroup[group.id] ?? []} />
              </div>
            ))
          ) : (
            <p className="user-role-editor__empty">This user has no synced groups.</p>
          )}
        </div>
      </details>
      <details className="user-role-editor__reference">
        <summary>
          Effective permissions{" "}
          <Tag type="green">
            {countLabel(profile.effectiveAccess.permissions.length, "permission")}
          </Tag>
        </summary>
        <div className="user-role-editor__reference-body">
          <p>Based on saved roles and group access. Save your changes to refresh this list.</p>
          {Object.entries(effectivePermissions).map(([category, permissions]) => (
            <div key={category}>
              <strong>{category}</strong>
              <TagList values={permissions.map((permission) => permission.key)} type="green" />
            </div>
          ))}
          {!profile.effectiveAccess.permissions.length && (
            <p className="user-role-editor__empty">No permissions resolved for this user.</p>
          )}
        </div>
      </details>
      {dirty && (
        <details className="user-role-editor__review">
          <summary>Review changes</summary>
          <ul>
            {changes.map((change) => (
              <li key={`${change.added}-${change.label}`}>
                <strong>{change.added ? "Add" : "Remove"}</strong> {change.label}
              </li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}

function countLabel(count: number, noun: string) {
  return `${count} ${noun}${count === 1 ? "" : "s"}`;
}

function selectionFromProfile(profile: RbacUserAccessProfile): Selection {
  return {
    realmRoles: profile.directAccess?.realmRoles ?? [],
    clientRoles: profile.directAccess?.clientRoles ?? {},
  };
}
function selectionKey(selection: Selection) {
  return JSON.stringify([
    [...selection.realmRoles].sort(),
    Object.entries(selection.clientRoles)
      .map(([id, roles]) => [id, [...roles].sort()])
      .sort(([a], [b]) => String(a).localeCompare(String(b))),
  ]);
}
function replaceEditable(current: string[], selected: string[], editable: string[]) {
  return [...current.filter((role) => !editable.includes(role)), ...selected];
}
function accessChanges(
  profile: RbacUserAccessProfile,
  before: Selection,
  after: Selection,
): Change[] {
  const changes: Change[] = [];
  const compare = (
    roles: { name: string; displayName?: string }[],
    oldRoles: string[],
    newRoles: string[],
    label: string,
  ) => {
    for (const role of roles)
      if (oldRoles.includes(role.name) !== newRoles.includes(role.name))
        changes.push({
          label: `${label}: ${role.displayName || role.name}`,
          added: newRoles.includes(role.name),
        });
  };
  compare(profile.assignable.realmRoles, before.realmRoles, after.realmRoles, "Portal");
  for (const system of profile.assignable.systems)
    compare(
      system.roles,
      before.clientRoles[system.clientId] ?? [],
      after.clientRoles[system.clientId] ?? [],
      system.displayName || system.clientId,
    );
  return changes;
}

function groupPermissions(permissions: RbacPermission[]) {
  return permissions.reduce<Record<string, RbacPermission[]>>((groups, permission) => {
    const category = permission.category || permission.key.split(":")[0] || "other";
    groups[category] = [...(groups[category] ?? []), permission];
    return groups;
  }, {});
}

function TagList({ values, type }: { values: string[]; type: "cyan" | "green" }) {
  return (
    <div className="user-access-tag-list">
      {values.map((value) => (
        <Tag key={value} size="sm" type={type}>
          {value}
        </Tag>
      ))}
    </div>
  );
}

type InheritedSource = {
  permissionKey: string;
  grantedByType: string;
  role: string;
  systemClientId?: string;
  systemName?: string;
  groupId?: string;
};

function groupInheritedSources(sources: InheritedSource[]) {
  return sources.reduce<Record<string, InheritedSource[]>>((groups, source) => {
    const groupID = source.groupId || "unknown";
    groups[groupID] = [...(groups[groupID] ?? []), source];
    return groups;
  }, {});
}

function InheritedSourceList({ sources }: { sources: InheritedSource[] }) {
  if (sources.length === 0) {
    return <small>Groups synced, but no group-derived permissions are mapped yet.</small>;
  }

  return (
    <div className="user-access-inherited-list">
      {sources.map((source) => (
        <Tag
          key={`${source.grantedByType}-${source.permissionKey}-${source.role}-${source.systemClientId ?? ""}`}
          size="sm"
          type="purple"
        >
          {source.permissionKey}
          {source.role ? ` via ${source.role}` : ""}
          {source.systemName || source.systemClientId
            ? ` (${source.systemName || source.systemClientId})`
            : ""}
        </Tag>
      ))}
    </div>
  );
}
