import { useDeferredValue, useEffect, useMemo, useState } from "react";
import {
  Button,
  ComboBox,
  InlineLoading,
  InlineNotification,
  Pagination,
  Search,
  Select,
  SelectItem,
  Tab,
  TabList,
  Tabs,
  Tag,
  TextInput,
  Toggle,
} from "@carbon/react";
import { Add, Renew, TrashCan } from "@carbon/react/icons";

import { HealthContextPicker } from "./HealthContextPicker";

import { useListUsersQuery } from "@moh-sso/users";
import { useModal, useToast } from "@moh-sso/framework";

import {
  useCreateHealthContextMutation,
  useApplyHealthContextSyncMutation,
  useDeleteHealthContextAliasMutation,
  useDeleteHealthContextMutation,
  useListGroupHealthContextsQuery,
  useGetHealthContextDriftQuery,
  useListHealthContextAliasesQuery,
  useListHealthContextsQuery,
  useListRbacGroupsQuery,
  useListUserHealthContextsQuery,
  useReplaceGroupHealthContextsMutation,
  useReplaceUserHealthContextsMutation,
  usePreviewHealthContextSyncMutation,
  useUpdateHealthContextMutation,
  useUpsertHealthContextAliasMutation,
} from "../api";
import type {
  HealthContextAssignment,
  HealthContextAssignmentPayload,
  HealthContextNode,
  HealthContextNodePayload,
  HealthContextScopeMode,
  HealthContextSyncMapping,
  HealthContextType,
} from "../types";
import { apiError } from "./governance/governance-utils";

const contextTypes: HealthContextType[] = [
  "NATIONAL",
  "REGION",
  "DISTRICT",
  "CITY",
  "DIVISION",
  "MUNICIPALITY",
  "COUNTY",
  "SUB_COUNTY",
  "PARISH",
  "FACILITY",
  "PROGRAM",
  "DEPARTMENT",
  "TEAM",
  "CUSTOM",
];

/** "SUB_COUNTY" reads as "Sub county". */
function typeLabel(type: string) {
  const text = type.replaceAll("_", " ").toLowerCase();
  return text.charAt(0).toUpperCase() + text.slice(1);
}

const scopeLabel: Record<HealthContextScopeMode, string> = {
  NODE_ONLY: "This context only",
  NODE_AND_DESCENDANTS: "This context and everything inside it",
};

const emptyDraft: HealthContextNodePayload = {
  code: "",
  name: "",
  contextType: "CUSTOM",
  parentId: null,
  source: "PORTAL",
  metadata: {},
  enabled: true,
};

function draftFrom(context: HealthContextNode): HealthContextNodePayload {
  return {
    code: context.code,
    name: context.name,
    contextType: context.contextType,
    parentId: context.parentId ?? null,
    source: context.source,
    metadata: context.metadata ?? {},
    enabled: context.enabled,
    version: context.version,
  };
}

function sameDraft(a: HealthContextNodePayload, b: HealthContextNodePayload) {
  return (
    a.code.trim() === b.code.trim() &&
    a.name.trim() === b.name.trim() &&
    a.contextType === b.contextType &&
    (a.parentId ?? null) === (b.parentId ?? null) &&
    a.source.trim() === b.source.trim() &&
    a.enabled === b.enabled
  );
}

function assignmentPayload(assignment: HealthContextAssignment): HealthContextAssignmentPayload {
  return {
    contextNodeId: assignment.contextNodeId,
    scopeMode: assignment.scopeMode,
    isDefault: assignment.isDefault,
    validFrom: assignment.validFrom,
    validUntil: assignment.validUntil,
    source: assignment.source || "PORTAL",
    sourceReference: assignment.sourceReference,
  };
}

type Target = { id: string; label: string; detail?: string };

/**
 * Gives one user or group access to the selected context, and lists every
 * context that user or group already has so it can be removed.
 */
function ContextAccessEditor({
  kind,
  context,
  contextsById,
}: {
  kind: "user" | "group";
  context: HealthContextNode;
  contextsById: Map<string, HealthContextNode>;
}) {
  const toast = useToast();
  const { data: users = [], isLoading: usersLoading } = useListUsersQuery(undefined, {
    skip: kind !== "user",
  });
  const { data: groups = [], isLoading: groupsLoading } = useListRbacGroupsQuery(undefined, {
    skip: kind !== "group",
  });
  const targets: Target[] = useMemo(
    () =>
      kind === "user"
        ? users.map((user) => {
            const name = [user.firstName, user.lastName].filter(Boolean).join(" ");
            return {
              id: user.id,
              label: name || user.username || user.email || user.id,
              detail: name ? user.username || user.email : user.email,
            };
          })
        : groups.map((group) => ({
            id: group.id,
            label: group.displayName || group.name || group.path,
            detail: group.path,
          })),
    [kind, users, groups],
  );
  const [targetId, setTargetId] = useState("");
  const [scopeMode, setScopeMode] = useState<HealthContextScopeMode>("NODE_AND_DESCENDANTS");

  const userAssignments = useListUserHealthContextsQuery(targetId, {
    skip: kind !== "user" || !targetId,
  });
  const groupAssignments = useListGroupHealthContextsQuery(targetId, {
    skip: kind !== "group" || !targetId,
  });
  const assignments =
    kind === "user" ? (userAssignments.data ?? []) : (groupAssignments.data ?? []);
  const loading = kind === "user" ? userAssignments.isFetching : groupAssignments.isFetching;
  const [replaceUser, userMutation] = useReplaceUserHealthContextsMutation();
  const [replaceGroup, groupMutation] = useReplaceGroupHealthContextsMutation();
  const saving = userMutation.isLoading || groupMutation.isLoading;

  const target = targets.find((item) => item.id === targetId) ?? null;
  const alreadyHas = assignments.some((item) => item.contextNodeId === context.id);
  const noun = kind === "user" ? "user" : "group";

  const replace = async (next: HealthContextAssignmentPayload[], done: string) => {
    if (!targetId) return;
    try {
      if (kind === "user") {
        await replaceUser({ targetId, assignments: next }).unwrap();
      } else {
        await replaceGroup({ targetId, assignments: next }).unwrap();
      }
      toast.success(done);
    } catch (error) {
      toast.error("Access not changed", apiError(error, "Try again."));
    }
  };

  const assign = () => {
    if (!target || alreadyHas) return;
    void replace(
      [
        ...assignments.map(assignmentPayload),
        {
          contextNodeId: context.id,
          scopeMode,
          isDefault: kind === "user" && assignments.length === 0,
          source: "PORTAL",
        },
      ],
      `${target.label} can now work in ${context.name}.`,
    );
  };

  const remove = (assignment: HealthContextAssignment) => {
    const name = contextsById.get(assignment.contextNodeId)?.name ?? "that context";
    void replace(
      assignments.filter((item) => item.id !== assignment.id).map(assignmentPayload),
      `${target?.label ?? "Access"} no longer covers ${name}.`,
    );
  };

  return (
    <div className="rbac-tool__block health-context-access">
      <h4>{kind === "user" ? "A person" : "A group"}</h4>
      <ComboBox
        id={`health-context-${kind}-target`}
        titleText={kind === "user" ? "User" : "Group"}
        placeholder={
          (kind === "user" ? usersLoading : groupsLoading)
            ? "Loading…"
            : `Search ${kind === "user" ? "people" : "groups"}`
        }
        items={targets}
        itemToString={(item) => (item ? (item as Target).label : "")}
        itemToElement={(item: Target) => (
          <span className="health-context-access__option">
            {item.label}
            {item.detail ? <small>{item.detail}</small> : null}
          </span>
        )}
        selectedItem={target}
        onChange={({ selectedItem }) => setTargetId((selectedItem as Target | null)?.id ?? "")}
      />

      {target ? (
        <>
          <Select
            id={`health-context-${kind}-scope`}
            labelText="Covers"
            value={scopeMode}
            onChange={(event) => setScopeMode(event.target.value as HealthContextScopeMode)}
          >
            <SelectItem value="NODE_AND_DESCENDANTS" text={scopeLabel.NODE_AND_DESCENDANTS} />
            <SelectItem value="NODE_ONLY" text={scopeLabel.NODE_ONLY} />
          </Select>
          <div className="rbac-sync-actions">
            <Button
              size="sm"
              renderIcon={Add}
              disabled={alreadyHas || saving || loading}
              onClick={assign}
            >
              {alreadyHas ? "Already has access" : "Give access"}
            </Button>
          </div>

          <div className="health-context-access__current">
            <small>
              {loading
                ? `Loading the ${noun}'s contexts…`
                : assignments.length === 0
                  ? `This ${noun} has no contexts of its own yet.`
                  : `Contexts this ${noun} has`}
            </small>
            {assignments.length > 0 ? (
              <ul className="rbac-tool__list">
                {assignments.map((assignment) => {
                  const assigned = contextsById.get(assignment.contextNodeId);
                  const current = assignment.contextNodeId === context.id;
                  return (
                    <li
                      className={`rbac-tool__item health-context-access__row${current ? " is-current" : ""}`}
                      key={assignment.id}
                    >
                      <span>
                        <strong>{assigned?.name || assignment.contextNodeId}</strong>
                        <small>
                          {assigned ? `${typeLabel(assigned.contextType)} · ` : ""}
                          {scopeLabel[assignment.scopeMode]}
                          {assignment.isDefault ? " · Default" : ""}
                        </small>
                      </span>
                      <Button
                        hasIconOnly
                        kind="ghost"
                        size="sm"
                        renderIcon={TrashCan}
                        iconDescription="Remove access"
                        disabled={saving}
                        onClick={() => remove(assignment)}
                      />
                    </li>
                  );
                })}
              </ul>
            ) : null}
          </div>
        </>
      ) : null}
    </div>
  );
}

function HealthContextDriftPanel({ contexts }: { contexts: HealthContextNode[] }) {
  const toast = useToast();
  const { openModal, closeModal } = useModal();
  const drift = useGetHealthContextDriftQuery();
  const [previewSync, preview] = usePreviewHealthContextSyncMutation();
  const [applySync, applyState] = useApplyHealthContextSyncMutation();
  const [mappings, setMappings] = useState<Record<string, HealthContextSyncMapping>>({});

  const driftedItems = (drift.data?.items ?? []).filter((item) => item.status !== "IN_SYNC");
  const selectedMappings = Object.values(mappings).filter((mapping) => mapping.contextNodeId);
  const request = { mappings: selectedMappings, replaceExisting: false };

  const updateMapping = (groupId: string, values: Partial<HealthContextSyncMapping>) => {
    setMappings((current) => ({
      ...current,
      [groupId]: {
        groupId,
        contextNodeId: current[groupId]?.contextNodeId ?? "",
        scopeMode: current[groupId]?.scopeMode ?? "NODE_ONLY",
        ...values,
      },
    }));
    preview.reset();
  };

  const confirmApply = () => {
    if (!preview.data?.valid || selectedMappings.length === 0) return;
    openModal({
      title: "Apply health-context mappings",
      content: (
        <p>
          Apply {selectedMappings.length} group mapping
          {selectedMappings.length === 1 ? "" : "s"}? Mappings not listed here stay as they are.
        </p>
      ),
      primaryAction: {
        label: "Apply mappings",
        onClick: async () => {
          try {
            const result = await applySync(request).unwrap();
            closeModal();
            setMappings({});
            preview.reset();
            toast.success(
              "Health-context mappings applied",
              `${result.appliedMappings} mappings across ${result.affectedGroups} groups.`,
            );
          } catch (error) {
            toast.error("Unable to apply mappings", apiError(error, "No mappings were changed."));
          }
        },
      },
      secondaryAction: { label: "Cancel", onClick: closeModal },
      onClose: closeModal,
    });
  };

  return (
    <div className="rbac-tool__block rbac-tool__block--ruled health-context-drift">
      <div className="rbac-tool__block-header">
        <div>
          <h4>Group mapping check</h4>
          <p className="rbac-tool__hint">
            Groups linked to Keycloak whose health-context mapping is missing or out of date.
          </p>
        </div>
        <Button kind="ghost" size="sm" renderIcon={Renew} onClick={() => void drift.refetch()}>
          Check again
        </Button>
      </div>
      {drift.isLoading ? <InlineLoading description="Checking mappings" /> : null}
      {drift.isError ? (
        <InlineNotification
          kind="error"
          lowContrast
          hideCloseButton
          title="Check unavailable"
          subtitle="The portal could not inspect group mappings."
        />
      ) : null}
      {drift.data ? (
        <div className="rbac-effective-tags">
          <Tag type="green">{drift.data.inSync} in sync</Tag>
          <Tag type={drift.data.drifted > 0 ? "red" : "gray"}>{drift.data.drifted} need review</Tag>
        </div>
      ) : null}
      {!drift.isLoading && driftedItems.length === 0 ? (
        <p className="rbac-empty rbac-empty--card">
          Every linked group with a health-context mapping is in sync.
        </p>
      ) : null}
      {driftedItems.length > 0 ? (
        <>
          <ul className="rbac-tool__list">
            {driftedItems.map((item) => (
              <li
                className="rbac-tool__item health-context-drift__item"
                key={`${item.groupId}:${item.contextNodeId ?? "none"}`}
              >
                <div>
                  <div className="rbac-request-row__summary">
                    <strong>{item.groupPath}</strong>
                    <Tag
                      size="sm"
                      type={item.status === "MISSING_KEYCLOAK_LINK" ? "red" : "warm-gray"}
                    >
                      {typeLabel(item.status)}
                    </Tag>
                  </div>
                  <small>{item.recommendedAction}</small>
                </div>
                <HealthContextPicker
                  id={`health-context-drift-context-${item.groupId}`}
                  titleText="Health context"
                  contexts={contexts}
                  enabledOnly
                  value={mappings[item.groupId]?.contextNodeId ?? ""}
                  disabled={
                    item.status === "MISSING_KEYCLOAK_LINK" || item.status === "DISABLED_GROUP"
                  }
                  onChange={(contextNodeId) => updateMapping(item.groupId, { contextNodeId })}
                />
                <Select
                  id={`health-context-drift-scope-${item.groupId}`}
                  labelText="Covers"
                  value={mappings[item.groupId]?.scopeMode ?? "NODE_ONLY"}
                  disabled={!mappings[item.groupId]?.contextNodeId}
                  onChange={(event) =>
                    updateMapping(item.groupId, {
                      scopeMode: event.target.value as HealthContextScopeMode,
                    })
                  }
                >
                  <SelectItem value="NODE_ONLY" text={scopeLabel.NODE_ONLY} />
                  <SelectItem value="NODE_AND_DESCENDANTS" text={scopeLabel.NODE_AND_DESCENDANTS} />
                </Select>
              </li>
            ))}
          </ul>
          <div className="rbac-sync-actions">
            <Button
              size="sm"
              kind="secondary"
              disabled={selectedMappings.length === 0 || preview.isLoading}
              onClick={async () => {
                try {
                  await previewSync(request).unwrap();
                  toast.success("Preview ready", "Apply the mappings when they look right.");
                } catch (error) {
                  toast.error(
                    "Unable to preview mappings",
                    apiError(error, "Review the selected contexts and try again."),
                  );
                }
              }}
            >
              {preview.isLoading ? "Previewing…" : "Preview mappings"}
            </Button>
            <Button
              size="sm"
              disabled={!preview.data?.valid || applyState.isLoading}
              onClick={confirmApply}
            >
              Apply mappings
            </Button>
            {selectedMappings.length === 0 ? (
              <small className="rbac-tool__hint">Pick a context for a group to start.</small>
            ) : null}
          </div>
        </>
      ) : null}
    </div>
  );
}

type DetailTab = "details" | "identifiers" | "access";

export function HealthContextsPanel() {
  const toast = useToast();
  const { openModal, closeModal } = useModal();
  const {
    data: contexts = [],
    isLoading,
    isError,
    refetch,
  } = useListHealthContextsQuery({
    includeDisabled: true,
  });
  const [selectedId, setSelectedId] = useState("");
  const [search, setSearch] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const deferredSearch = useDeferredValue(search);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);
  const [creating, setCreating] = useState(false);
  const [detailTab, setDetailTab] = useState<DetailTab>("details");
  const [draft, setDraft] = useState<HealthContextNodePayload>(emptyDraft);
  const [aliasNamespace, setAliasNamespace] = useState("");
  const [aliasExternalId, setAliasExternalId] = useState("");

  const contextsById = useMemo(
    () => new Map(contexts.map((context) => [context.id, context])),
    [contexts],
  );
  const childCounts = useMemo(() => {
    const counts = new Map<string, number>();
    for (const context of contexts) {
      if (context.parentId) counts.set(context.parentId, (counts.get(context.parentId) ?? 0) + 1);
    }
    return counts;
  }, [contexts]);
  const typesInUse = useMemo(
    () => contextTypes.filter((type) => contexts.some((context) => context.contextType === type)),
    [contexts],
  );

  const selected = contextsById.get(selectedId);
  const aliases = useListHealthContextAliasesQuery(selectedId, {
    skip: !selectedId || creating,
  });
  const [createContext, createState] = useCreateHealthContextMutation();
  const [updateContext, updateState] = useUpdateHealthContextMutation();
  const [deleteContext] = useDeleteHealthContextMutation();
  const [upsertAlias, aliasState] = useUpsertHealthContextAliasMutation();
  const [deleteAlias] = useDeleteHealthContextAliasMutation();

  useEffect(() => {
    if (!selected || creating) return;
    setDraft(draftFrom(selected));
  }, [creating, selected]);

  /** The chain of parents above a context, from the top down. */
  const ancestors = useMemo(() => {
    const chain: HealthContextNode[] = [];
    const seen = new Set<string>();
    let parentId = creating ? (draft.parentId ?? undefined) : selected?.parentId;
    while (parentId && !seen.has(parentId)) {
      seen.add(parentId);
      const parent = contextsById.get(parentId);
      if (!parent) break;
      chain.unshift(parent);
      parentId = parent.parentId;
    }
    return chain;
  }, [contextsById, creating, draft.parentId, selected?.parentId]);

  const visibleContexts = useMemo(() => {
    const term = deferredSearch.trim().toLowerCase();
    return contexts.filter((context) => {
      if (typeFilter && context.contextType !== typeFilter) return false;
      if (!term) return true;
      return [context.code, context.name, context.contextType]
        .join(" ")
        .toLowerCase()
        .includes(term);
    });
  }, [contexts, deferredSearch, typeFilter]);

  const currentPage = Math.min(page, Math.max(1, Math.ceil(visibleContexts.length / pageSize)));
  const pageContexts = visibleContexts.slice((currentPage - 1) * pageSize, currentPage * pageSize);

  const select = (id: string) => {
    setCreating(false);
    setSelectedId(id);
    setDetailTab("details");
  };

  const beginCreate = () => {
    setCreating(true);
    setSelectedId("");
    setDetailTab("details");
    // A new context usually sits under the one being looked at.
    setDraft({ ...emptyDraft, parentId: selected?.id ?? null });
  };

  const dirty = creating ? true : selected ? !sameDraft(draft, draftFrom(selected)) : false;
  const saving = createState.isLoading || updateState.isLoading;

  const save = async () => {
    try {
      if (creating) {
        const result = await createContext(draft).unwrap();
        setSelectedId(result.id);
        setCreating(false);
        toast.success("Health context created", `${result.name} is ready to use.`);
      } else if (selected) {
        await updateContext({
          contextId: selected.id,
          body: { ...draft, version: selected.version },
        }).unwrap();
        toast.success("Changes saved", `${draft.name} is updated.`);
      }
    } catch (error) {
      toast.error(
        "Health context not saved",
        apiError(error, "Check the code, name and parent, then try again."),
      );
    }
  };

  const cancel = () => {
    if (creating) {
      setCreating(false);
      setDraft(emptyDraft);
    } else if (selected) {
      setDraft(draftFrom(selected));
    }
  };

  const confirmDelete = () => {
    if (!selected) return;
    const children = childCounts.get(selected.id) ?? 0;
    openModal({
      title: "Delete health context",
      content: (
        <p>
          Delete <strong>{selected.name}</strong>?{" "}
          {children > 0
            ? `It has ${children} contexts inside it, so move or delete those first.`
            : "A context that people or groups are assigned to cannot be deleted."}
        </p>
      ),
      primaryAction: {
        label: "Delete",
        kind: "danger",
        onClick: async () => {
          try {
            await deleteContext(selected.id).unwrap();
            closeModal();
            setSelectedId("");
            toast.success("Health context deleted");
          } catch (error) {
            toast.error(
              "Health context not deleted",
              apiError(error, "Remove the contexts inside it and its assignments first."),
            );
          }
        },
      },
      secondaryAction: { label: "Cancel", onClick: closeModal },
      onClose: closeModal,
    });
  };

  const saveAlias = async () => {
    if (!selected || !aliasNamespace.trim() || !aliasExternalId.trim()) return;
    try {
      await upsertAlias({
        contextId: selected.id,
        namespace: aliasNamespace.trim(),
        externalId: aliasExternalId.trim(),
      }).unwrap();
      setAliasNamespace("");
      setAliasExternalId("");
      toast.success("Identifier added");
    } catch (error) {
      toast.error("Identifier not added", apiError(error, "Try again."));
    }
  };

  const removeAlias = async (aliasId: string) => {
    if (!selected) return;
    try {
      await deleteAlias({ contextId: selected.id, aliasId }).unwrap();
      toast.success("Identifier removed");
    } catch (error) {
      toast.error("Identifier not removed", apiError(error, "Try again."));
    }
  };

  const aliasList = aliases.data ?? [];
  const detailTabs: { id: DetailTab; label: string }[] = [
    { id: "details", label: "Details" },
    {
      id: "identifiers",
      label: aliasList.length ? `External IDs (${aliasList.length})` : "External IDs",
    },
    { id: "access", label: "Who has access" },
  ];
  const children = selected ? (childCounts.get(selected.id) ?? 0) : 0;

  return (
    <section className="rbac-governance-wide rbac-tool" aria-labelledby="health-contexts-title">
      <header className="rbac-tool__header">
        <h3 id="health-contexts-title">Health contexts</h3>
        <p>
          The places, programs and teams that limit what people see. Pick one to edit it, map
          outside IDs to it, or give people and groups access.
        </p>
      </header>

      <div className="health-context-admin">
        <div className="health-context-admin__browser">
          <div className="health-context-admin__browser-head">
            <small className="rbac-tool__count" aria-live="polite">
              {isLoading
                ? "Loading…"
                : visibleContexts.length === contexts.length
                  ? `${contexts.length.toLocaleString()} contexts`
                  : `${visibleContexts.length.toLocaleString()} of ${contexts.length.toLocaleString()}`}
            </small>
            <Button size="sm" kind="tertiary" renderIcon={Add} onClick={beginCreate}>
              New context
            </Button>
          </div>
          <div className="health-context-admin__filters">
            <Search
              id="health-context-search"
              labelText="Search health contexts"
              placeholder="Search name or code"
              size="md"
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);
                setPage(1);
              }}
            />
            <Select
              id="health-context-type-filter"
              labelText="Type"
              hideLabel
              size="md"
              value={typeFilter}
              onChange={(event) => {
                setTypeFilter(event.target.value);
                setPage(1);
              }}
            >
              <SelectItem value="" text="All types" />
              {typesInUse.map((type) => (
                <SelectItem key={type} value={type} text={typeLabel(type)} />
              ))}
            </Select>
          </div>
          {isLoading ? <InlineLoading description="Loading hierarchy" /> : null}
          {isError ? (
            <div className="health-context-admin__notice">
              <InlineNotification
                kind="error"
                lowContrast
                title="Unable to load hierarchy"
                subtitle="Try loading the health contexts again."
                hideCloseButton
              />
              <Button kind="ghost" size="sm" onClick={() => void refetch()}>
                Retry hierarchy
              </Button>
            </div>
          ) : null}
          {!isLoading && !isError && visibleContexts.length === 0 ? (
            <p className="rbac-empty">No health contexts match your search.</p>
          ) : null}
          <div className="health-context-admin__nodes">
            {pageContexts.map((context) => {
              const parent = context.parentId ? contextsById.get(context.parentId) : undefined;
              return (
                <button
                  type="button"
                  key={context.id}
                  title={context.code}
                  aria-pressed={context.id === selectedId}
                  className={context.id === selectedId ? "is-active" : ""}
                  onClick={() => select(context.id)}
                >
                  <span>{context.name}</span>
                  <small>
                    {typeLabel(context.contextType)}
                    {parent ? ` · in ${parent.name}` : ""}
                  </small>
                  {!context.enabled ? (
                    <Tag size="sm" type="gray">
                      Disabled
                    </Tag>
                  ) : null}
                </button>
              );
            })}
          </div>
          <Pagination
            size="sm"
            page={currentPage}
            pageSize={pageSize}
            pageSizes={[25, 50, 100]}
            totalItems={visibleContexts.length}
            onChange={({ page: nextPage, pageSize: nextSize }) => {
              setPage(nextPage);
              setPageSize(nextSize);
            }}
          />
        </div>

        <div className="health-context-admin__detail">
          {selected || creating ? (
            <>
              <div className="health-context-admin__title">
                <div>
                  {ancestors.length > 0 ? (
                    <nav
                      className="health-context-admin__path"
                      aria-label="Where this context sits"
                    >
                      {ancestors.map((ancestor) => (
                        <button type="button" key={ancestor.id} onClick={() => select(ancestor.id)}>
                          {ancestor.name}
                        </button>
                      ))}
                    </nav>
                  ) : null}
                  <h4>{creating ? "New health context" : selected?.name}</h4>
                  {!creating && selected ? (
                    <div className="rbac-effective-tags">
                      <Tag size="sm" type="blue">
                        {typeLabel(selected.contextType)}
                      </Tag>
                      <Tag size="sm" type={selected.enabled ? "green" : "gray"}>
                        {selected.enabled ? "Enabled" : "Disabled"}
                      </Tag>
                      <Tag size="sm" type="gray">
                        {selected.source}
                      </Tag>
                      {children > 0 ? (
                        <Tag size="sm" type="outline">
                          {children.toLocaleString()} inside
                        </Tag>
                      ) : null}
                    </div>
                  ) : null}
                </div>
                {!creating && selected ? (
                  <Button
                    kind="danger--ghost"
                    size="sm"
                    renderIcon={TrashCan}
                    onClick={confirmDelete}
                  >
                    Delete
                  </Button>
                ) : null}
              </div>

              {!creating ? (
                <Tabs
                  selectedIndex={detailTabs.findIndex((item) => item.id === detailTab)}
                  onChange={({ selectedIndex }) => setDetailTab(detailTabs[selectedIndex].id)}
                >
                  <TabList aria-label="Health context sections">
                    {detailTabs.map((item) => (
                      <Tab key={item.id}>{item.label}</Tab>
                    ))}
                  </TabList>
                </Tabs>
              ) : null}

              {(creating || detailTab === "details") && (
                <div className="rbac-tool__block">
                  <div className="rbac-tool__pair">
                    <TextInput
                      id="health-context-name"
                      labelText="Name"
                      value={draft.name}
                      onChange={(event) =>
                        setDraft((value) => ({ ...value, name: event.target.value }))
                      }
                    />
                    <Select
                      id="health-context-type"
                      labelText="Type"
                      value={draft.contextType}
                      onChange={(event) =>
                        setDraft((value) => ({
                          ...value,
                          contextType: event.target.value as HealthContextType,
                        }))
                      }
                    >
                      {contextTypes.map((type) => (
                        <SelectItem key={type} value={type} text={typeLabel(type)} />
                      ))}
                    </Select>
                  </div>
                  <HealthContextPicker
                    id="health-context-parent"
                    titleText="Parent"
                    contexts={contexts}
                    excludeId={selectedId}
                    value={draft.parentId ?? ""}
                    onChange={(parentId) =>
                      setDraft((value) => ({ ...value, parentId: parentId || null }))
                    }
                  />
                  <div className="rbac-tool__pair">
                    <TextInput
                      id="health-context-code"
                      labelText="Code"
                      helperText="Unique. Other systems use it to refer to this context."
                      className="health-context-admin__code"
                      value={draft.code}
                      onChange={(event) =>
                        setDraft((value) => ({ ...value, code: event.target.value }))
                      }
                    />
                    <TextInput
                      id="health-context-source"
                      labelText="Source"
                      helperText="Where this context comes from, such as PORTAL."
                      value={draft.source}
                      onChange={(event) =>
                        setDraft((value) => ({ ...value, source: event.target.value }))
                      }
                    />
                  </div>
                  <Toggle
                    id="health-context-enabled"
                    labelText="Can be assigned"
                    labelA="No, disabled"
                    labelB="Yes, enabled"
                    toggled={draft.enabled}
                    onToggle={(enabled) => setDraft((value) => ({ ...value, enabled }))}
                  />
                  <div className="rbac-sync-actions">
                    <Button
                      size="sm"
                      disabled={!draft.code.trim() || !draft.name.trim() || !dirty || saving}
                      onClick={() => void save()}
                    >
                      {saving ? "Saving…" : creating ? "Create context" : "Save changes"}
                    </Button>
                    <Button size="sm" kind="ghost" disabled={!dirty || saving} onClick={cancel}>
                      {creating ? "Cancel" : "Discard changes"}
                    </Button>
                  </div>
                </div>
              )}

              {!creating && selected && detailTab === "identifiers" && (
                <div className="rbac-tool__block">
                  <p className="rbac-tool__hint">
                    IDs other systems use for {selected.name}, so their data lands in the right
                    place.
                  </p>
                  {aliases.isLoading ? <InlineLoading description="Loading identifiers" /> : null}
                  {!aliases.isLoading && aliasList.length === 0 ? (
                    <p className="rbac-empty rbac-empty--card">No external IDs are mapped yet.</p>
                  ) : null}
                  {aliasList.length > 0 ? (
                    <ul className="rbac-tool__list">
                      {aliasList.map((alias) => (
                        <li className="rbac-tool__item health-context-alias" key={alias.id}>
                          <span>
                            <strong>{alias.namespace}</strong>
                            <code>{alias.externalId}</code>
                          </span>
                          <Button
                            hasIconOnly
                            kind="ghost"
                            size="sm"
                            renderIcon={TrashCan}
                            iconDescription={`Remove ${alias.namespace} ID`}
                            onClick={() => void removeAlias(alias.id)}
                          />
                        </li>
                      ))}
                    </ul>
                  ) : null}
                  <h4>Add an external ID</h4>
                  <div className="rbac-tool__pair">
                    <TextInput
                      id="health-context-alias-namespace"
                      labelText="System or namespace"
                      placeholder="dhis2-org-unit"
                      value={aliasNamespace}
                      onChange={(event) => setAliasNamespace(event.target.value)}
                    />
                    <TextInput
                      id="health-context-alias-id"
                      labelText="ID in that system"
                      value={aliasExternalId}
                      onChange={(event) => setAliasExternalId(event.target.value)}
                    />
                  </div>
                  <div className="rbac-sync-actions">
                    <Button
                      size="sm"
                      kind="secondary"
                      renderIcon={Add}
                      disabled={
                        !aliasNamespace.trim() || !aliasExternalId.trim() || aliasState.isLoading
                      }
                      onClick={() => void saveAlias()}
                    >
                      Add ID
                    </Button>
                  </div>
                </div>
              )}

              {!creating && selected && detailTab === "access" && (
                <div className="rbac-tool__block">
                  <p className="rbac-tool__hint">
                    Give a person or a group access to {selected.name}. People also get the contexts
                    of the groups they belong to.
                  </p>
                  <div className="rbac-tool__split">
                    <ContextAccessEditor
                      kind="user"
                      context={selected}
                      contextsById={contextsById}
                    />
                    <ContextAccessEditor
                      kind="group"
                      context={selected}
                      contextsById={contextsById}
                    />
                  </div>
                </div>
              )}
            </>
          ) : (
            <div className="health-context-admin__empty">
              <p>Pick a health context on the left to see and edit it.</p>
              <Button size="sm" kind="tertiary" renderIcon={Add} onClick={beginCreate}>
                New context
              </Button>
            </div>
          )}
        </div>
      </div>

      <HealthContextDriftPanel contexts={contexts} />
    </section>
  );
}
